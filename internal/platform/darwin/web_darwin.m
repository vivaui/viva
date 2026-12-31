#include "watermark_darwin.h"
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <WebKit/WebKit.h>
#import <Network/Network.h>

#import <objc/message.h>

#include <stdlib.h>
#include <string.h>

#include "web_darwin.h"
#include "cursor_owner_darwin.h"

// What the page does reaches Go through these (web_darwin.go).
extern void vivaWebMessage(uintptr_t handle, uint32_t id, char *utf8);
extern void vivaWebLoad(uintptr_t handle, uint32_t id, int phase, char *url, char *domain, int code, char *description);
extern void vivaWebProcessTerminated(uintptr_t handle, uint32_t id);
extern int vivaWebNavigate(uintptr_t handle, uint32_t id, char *url, int mainFrame, int userGesture);
extern int vivaWebNewWindow(uintptr_t handle, uint32_t id, char *url);
extern int vivaWebDownload(uintptr_t handle, uint32_t id, char *url);
extern char *vivaWebDownloadPath(uintptr_t handle, uint32_t id, uint64_t downloadID, char *folder, char *disposition, char *suggested, char *address);
extern void vivaWebDownloadDone(uint64_t downloadID, int succeeded);
extern void vivaWebCookies(uint64_t request, char *payload);
extern int vivaWebServe(uintptr_t handle, uint32_t id, char *scheme, char *path, int *status,
                        char **headers, unsigned char **data, size_t *length);
extern int vivaWebServeAsync(uintptr_t handle, uint32_t id, char *scheme, char *path, uint64_t request);
extern void vivaWebReady(uintptr_t handle);

static void viva_web_main(void (^work)(void)) {
    if ([NSThread isMainThread]) {
        work();
    } else {
        dispatch_sync(dispatch_get_main_queue(), work);
    }
}

// VivaWebBridge is everything the page may call: its script messages, its navigation, requests to
// its custom scheme, and the downloads it starts.
@interface VivaWebBridge : NSObject <WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate, WKURLSchemeHandler, WKDownloadDelegate> {
@public
    uintptr_t _handle;
    uint32_t _id;
    // The async requests still to be answered, by request id, and the reverse of the id by task, so
    // stopURLSchemeTask can find one. The dictionary retains the task: a task is never messaged
    // after it is removed from here, which is what keeps a late answer from touching a released one.
    NSMutableDictionary<NSNumber *, id<WKURLSchemeTask>> *_tasks;
    NSMutableDictionary<NSValue *, NSNumber *> *_taskIDs;
    NSMutableArray<WKDownload *> *_downloads; // kept until each finishes, since WKDownload keeps a weak delegate
    NSMutableDictionary<NSValue *, NSNumber *> *_downloadIDs;
}
- (void)answerRequest:(uint64_t)request status:(int)status headers:(char *)headers data:(unsigned char *)data length:(size_t)length;
- (void)cancelTasks;
@end

// The bridge that owns each outstanding request, and the request ids, both touched on the main thread
// only: start and stop are main-thread calls, and an answer from Go is marshaled there first.
static NSMutableDictionary<NSNumber *, VivaWebBridge *> *viva_web_answers;
static uint64_t viva_web_next_request;
static uint64_t viva_web_next_download;

@implementation VivaWebBridge

// WebKit cancels file inputs unless the UI delegate presents an open panel.
- (void)webView:(WKWebView *)web runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters
 initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))completionHandler {
    NSWindow *window = web.window;
    if (window == nil || web.hiddenOrHasHiddenAncestor) {
        completionHandler(nil);
        return;
    }
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowsMultipleSelection = parameters.allowsMultipleSelection;
    panel.canChooseDirectories = parameters.allowsDirectories;
    panel.canChooseFiles = !parameters.allowsDirectories;
    [panel beginSheetModalForWindow:window completionHandler:^(NSModalResponse response) {
        BOOL accepted = response == NSModalResponseOK && web.UIDelegate == self && web.window == window;
        completionHandler(accepted ? panel.URLs : nil);
    }];
}

- (instancetype)init {
    self = [super init];
    if (self != nil) {
        _tasks = [[NSMutableDictionary alloc] init];
        _taskIDs = [[NSMutableDictionary alloc] init];
        _downloads = [[NSMutableArray alloc] init];
        _downloadIDs = [[NSMutableDictionary alloc] init];
    }
    return self;
}

- (void)dealloc {
    [_tasks release];
    [_taskIDs release];
    [_downloads release];
    [_downloadIDs release];
    [super dealloc];
}

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    (void)controller;
    if (![message.body isKindOfClass:[NSString class]]) {
        return;
    }
    vivaWebMessage(_handle, _id, (char *)[(NSString *)message.body UTF8String]);
}

- (void)notify:(WKWebView *)web phase:(int)phase {
    NSString *address = web.URL.absoluteString;
    vivaWebLoad(_handle, _id, phase, (char *)(address != nil ? address.UTF8String : ""), NULL, 0, NULL);
}

// reportFailure reports a navigation the engine could not load, with the reason it gave: the domain
// and code of its error, and the engine's own words for it.
- (void)reportFailure:(WKWebView *)web error:(NSError *)error {
    NSString *address = web.URL.absoluteString;
    vivaWebLoad(_handle, _id, 2,
                (char *)(address != nil ? address.UTF8String : ""),
                (char *)(error.domain != nil ? error.domain.UTF8String : ""),
                (int)error.code,
                (char *)(error.localizedDescription != nil ? error.localizedDescription.UTF8String : ""));
}

// The application answers before the request leaves the engine: a refused navigation fetches
// nothing and runs no script. The navigation is decided first, and only an allowed one is put to
// Download: a refused Navigate cancels the navigation without asking Download. A nil target frame
// is a new window, which createWebView decides; letting the policy through fetches nothing until
// that returns nil.
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    (void)web;
    if (action.targetFrame == nil) {
        decisionHandler(WKNavigationActionPolicyAllow);
        return;
    }
    NSString *address = action.request.URL.absoluteString;
    char *url = (char *)(address != nil ? address.UTF8String : "");
    // WKWebView has no public user-gesture flag. The navigation type is the closest it gets: a
    // click on a link and a form submission are gestures, while a script's location change is
    // Other. A form a script submits is therefore reported as a gesture on this engine.
    BOOL gesture = action.navigationType == WKNavigationTypeLinkActivated || action.navigationType == WKNavigationTypeFormSubmitted;
    if (!vivaWebNavigate(_handle, _id, url, action.targetFrame.isMainFrame ? 1 : 0, gesture ? 1 : 0)) {
        decisionHandler(WKNavigationActionPolicyCancel);
        return;
    }
    if (@available(macOS 11.3, *)) {
        if (action.shouldPerformDownload) {
            decisionHandler(vivaWebDownload(_handle, _id, url) ? WKNavigationActionPolicyDownload : WKNavigationActionPolicyCancel);
            return;
        }
    }
    decisionHandler(WKNavigationActionPolicyAllow);
}

// The page never opens a window of its own: an allowed window.open or target=_blank goes to the
// system's browser, and nil refuses it before anything is fetched. This is the WKUIDelegate method
// WebKit calls for a new window, so the bridge is the page's UIDelegate as well as its navigation
// delegate.
- (WKWebView *)webView:(WKWebView *)web createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)windowFeatures {
    (void)web;
    (void)configuration;
    (void)windowFeatures;
    NSString *address = action.request.URL.absoluteString;
    if (address != nil) {
        vivaWebNewWindow(_handle, _id, (char *)address.UTF8String);
    }
    return nil;
}

// A response WebKit cannot show, or one the server marks as an attachment, is a download the
// application decides before its body is written.
- (void)webView:(WKWebView *)web decidePolicyForNavigationResponse:(WKNavigationResponse *)response decisionHandler:(void (^)(WKNavigationResponsePolicy))decisionHandler {
    (void)web;
    NSURLResponse *nativeResponse = response.response;
    NSHTTPURLResponse *http = [nativeResponse isKindOfClass:[NSHTTPURLResponse class]] ? (NSHTTPURLResponse *)nativeResponse : nil;
    NSString *disposition = [http valueForHTTPHeaderField:@"Content-Disposition"];
    BOOL attachment = disposition != nil && [disposition.lowercaseString hasPrefix:@"attachment"];
    if (response.canShowMIMEType && !attachment) {
        decisionHandler(WKNavigationResponsePolicyAllow);
        return;
    }
    if (@available(macOS 11.3, *)) {
        NSString *address = nativeResponse.URL.absoluteString;
        char *url = (char *)(address != nil ? address.UTF8String : "");
        decisionHandler(vivaWebDownload(_handle, _id, url) ? WKNavigationResponsePolicyDownload : WKNavigationResponsePolicyCancel);
        return;
    }
    // WKDownload is 11.3; before it a download cannot be saved, and a page does not write files on
    // its own, so the response is refused instead.
    decisionHandler(WKNavigationResponsePolicyCancel);
}

// A download keeps its delegate alive from here to its last byte: the bridge holds it, because
// WKDownload's delegate is weak.
- (void)webView:(WKWebView *)web navigationResponse:(WKNavigationResponse *)response didBecomeDownload:(WKDownload *)download API_AVAILABLE(macos(11.3)) {
    (void)web;
    (void)response;
    download.delegate = self;
    [_downloads addObject:download];
}

- (void)webView:(WKWebView *)web navigationAction:(WKNavigationAction *)action didBecomeDownload:(WKDownload *)download API_AVAILABLE(macos(11.3)) {
    (void)web;
    (void)action;
    download.delegate = self;
    [_downloads addObject:download];
}

// Resolves the download destination on Go's side: either a temporary sibling path for an
// application-chosen DownloadDestination (committed atomically on finish and cleaned up on failure),
// or a free name in the user's downloads folder so a second download never replaces the first.
- (void)download:(WKDownload *)download decideDestinationUsingResponse:(NSURLResponse *)response suggestedFilename:(NSString *)suggestedFilename completionHandler:(void (^)(NSURL * _Nullable))completionHandler API_AVAILABLE(macos(11.3)) {
    NSString *folder = NSSearchPathForDirectoriesInDomains(NSDownloadsDirectory, NSUserDomainMask, YES).firstObject;
    NSString *address = response.URL.absoluteString;
    NSHTTPURLResponse *http = [response isKindOfClass:[NSHTTPURLResponse class]] ? (NSHTTPURLResponse *)response : nil;
    NSString *disposition = [http valueForHTTPHeaderField:@"Content-Disposition"];
    uint64_t downloadID = ++viva_web_next_download;
    char *path = vivaWebDownloadPath(_handle, _id, downloadID,
                                     (char *)(folder != nil ? folder.UTF8String : ""),
                                     (char *)(disposition != nil ? disposition.UTF8String : ""),
                                     (char *)(suggestedFilename != nil ? suggestedFilename.UTF8String : ""),
                                     (char *)(address != nil ? address.UTF8String : ""));
    if (path == NULL) {
        completionHandler(nil);
        return;
    }
    NSString *destination = [NSString stringWithUTF8String:path];
    free(path);
    if (destination == nil) {
        vivaWebDownloadDone(downloadID, 0);
        completionHandler(nil);
        return;
    }
    [_downloadIDs setObject:@(downloadID) forKey:[NSValue valueWithPointer:download]];
    completionHandler([NSURL fileURLWithPath:destination]);
}

- (void)downloadDidFinish:(WKDownload *)download API_AVAILABLE(macos(11.3)) {
    NSValue *key = [NSValue valueWithPointer:download];
    NSNumber *downloadID = [_downloadIDs objectForKey:key];
    if (downloadID != nil) {
        uint64_t idValue = downloadID.unsignedLongLongValue;
        [_downloadIDs removeObjectForKey:key];
        vivaWebDownloadDone(idValue, 1);
    }
    [_downloads removeObject:download];
}

- (void)download:(WKDownload *)download didFailWithError:(NSError *)error resumeData:(NSData *)resumeData API_AVAILABLE(macos(11.3)) {
    (void)error;
    (void)resumeData;
    NSValue *key = [NSValue valueWithPointer:download];
    NSNumber *downloadID = [_downloadIDs objectForKey:key];
    if (downloadID != nil) {
        uint64_t idValue = downloadID.unsignedLongLongValue;
        [_downloadIDs removeObjectForKey:key];
        vivaWebDownloadDone(idValue, 0);
    }
    [_downloads removeObject:download];
}

- (void)webView:(WKWebView *)web didStartProvisionalNavigation:(WKNavigation *)navigation {
    (void)navigation;
    [self notify:web phase:0];
}

- (void)webView:(WKWebView *)web didCommitNavigation:(WKNavigation *)navigation {
    (void)navigation;
    [self notify:web phase:1];
}

- (void)webView:(WKWebView *)web didFinishNavigation:(WKNavigation *)navigation {
    (void)navigation;
    [self notify:web phase:2];
}

- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    (void)navigation;
    [self reportFailure:web error:error];
}

- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    (void)navigation;
    [self reportFailure:web error:error];
}

// The page's content process is gone: it crashed, or the system reclaimed it. That is not a
// navigation that failed (WebKit reports those through the two methods above), and the delegate
// names no reason: Go reports the page as WebProcessUnknown and the page draws nothing until it is
// loaded again.
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    (void)web;
    vivaWebProcessTerminated(_handle, _id);
}

// finishTask answers task and lets it go. headers is the header block Go resolved: one "Name: value"
// line each.
- (void)finishTask:(id<WKURLSchemeTask>)task status:(int)status headers:(char *)headers data:(unsigned char *)data length:(size_t)length {
    NSMutableDictionary *fields = [NSMutableDictionary dictionary];
    if (headers != NULL) {
        NSString *block = [NSString stringWithUTF8String:headers];
        for (NSString *line in [block componentsSeparatedByString:@"\r\n"]) {
            NSRange colon = [line rangeOfString:@":"];
            if (colon.location == NSNotFound) {
                continue;
            }
            NSString *name = [[line substringToIndex:colon.location] stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];
            NSString *value = [[line substringFromIndex:colon.location + 1] stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];
            if (name.length > 0) {
                [fields setObject:value forKey:name];
            }
        }
    }
    NSHTTPURLResponse *response = [[NSHTTPURLResponse alloc] initWithURL:task.request.URL
                                                              statusCode:status
                                                             HTTPVersion:@"HTTP/1.1"
                                                            headerFields:fields];
    [task didReceiveResponse:response];
    [response release];
    if (data != NULL && length > 0) {
        [task didReceiveData:[NSData dataWithBytes:data length:length]];
    }
    [task didFinish];
}

// answerRequest is the answer to an async request, on the main queue. A request that was stopped is
// no longer in the dictionaries, and its task is not touched.
- (void)answerRequest:(uint64_t)request status:(int)status headers:(char *)headers data:(unsigned char *)data length:(size_t)length {
    NSNumber *key = [NSNumber numberWithUnsignedLongLong:request];
    // The task is let go of only after it is answered: removing the dictionary's reference before
    // messaging it could release the task the last time anyone holds it.
    id<WKURLSchemeTask> task = [[_tasks objectForKey:key] retain];
    if (task == nil) {
        return;
    }
    [_taskIDs removeObjectForKey:[NSValue valueWithNonretainedObject:task]];
    [_tasks removeObjectForKey:key];
    [viva_web_answers removeObjectForKey:key];
    [self finishTask:task status:status headers:headers data:data length:length];
    [task release];
}

// cancelTasks lets go of the requests of a page that is closing. WebKit may not stop each one, and the
// registry would otherwise keep the bridge alive.
- (void)cancelTasks {
    for (NSNumber *key in _tasks) {
        id<WKURLSchemeTask> task = [_tasks objectForKey:key];
        [_taskIDs removeObjectForKey:[NSValue valueWithNonretainedObject:task]];
        [viva_web_answers removeObjectForKey:key];
    }
    [_tasks removeAllObjects];
}

- (void)webView:(WKWebView *)web startURLSchemeTask:(id<WKURLSchemeTask>)task {
    (void)web;
    NSURL *url = task.request.URL;
    NSString *path = url.path != nil ? url.path : @"";
    if ([path hasPrefix:@"/"]) {
        path = [path substringFromIndex:1];
    }
    char *scheme = (char *)url.scheme.UTF8String;
    char *chars = (char *)path.UTF8String;
    if (viva_web_answers == nil) {
        viva_web_answers = [[NSMutableDictionary alloc] init];
    }
    viva_web_next_request++;
    uint64_t request = viva_web_next_request;
    NSNumber *key = [NSNumber numberWithUnsignedLongLong:request];
    // Register the task before the call: ServeAsync may close its own page, and Close cancels the
    // tasks registered at that moment. The answer always hops to the main queue, so it is delivered
    // after this method returns even when ServeAsync answers synchronously.
    [_tasks setObject:task forKey:key];
    [_taskIDs setObject:key forKey:[NSValue valueWithNonretainedObject:task]];
    [viva_web_answers setObject:self forKey:key];
    if (vivaWebServeAsync(_handle, _id, scheme, chars, request)) {
        return;
    }
    // The scheme has no asynchronous form (or this page is not its): withdraw the registration before
    // the synchronous answer, which finishes the task here and now.
    [_taskIDs removeObjectForKey:[NSValue valueWithNonretainedObject:task]];
    [_tasks removeObjectForKey:key];
    [viva_web_answers removeObjectForKey:key];
    int status = 404;
    char *headers = NULL;
    unsigned char *data = NULL;
    size_t length = 0;
    if (!vivaWebServe(_handle, _id, scheme, chars, &status, &headers, &data, &length)) {
        status = 404;
        headers = strdup("Content-Type: text/plain\r\nContent-Length: 0\r\nAccess-Control-Allow-Origin: *");
    }
    [self finishTask:task status:status headers:headers data:data length:length];
    free(headers);
    free(data);
}

- (void)webView:(WKWebView *)web stopURLSchemeTask:(id<WKURLSchemeTask>)task {
    (void)web;
    NSValue *key = [NSValue valueWithNonretainedObject:task];
    NSNumber *request = [_taskIDs objectForKey:key];
    if (request == nil) {
        return;
    }
    [_taskIDs removeObjectForKey:key];
    [_tasks removeObjectForKey:request]; // releases the task: a later answer finds no entry
    [viva_web_answers removeObjectForKey:request];
}

@end

// viva_web_scheme_answer takes the answer from Go, on any thread, and touches the task on the main
// queue only, after the page may have closed. The buffers are freed here either way.
void viva_web_scheme_answer(uint64_t request, int status, char *headers, unsigned char *data, size_t length) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSNumber *key = [NSNumber numberWithUnsignedLongLong:request];
        VivaWebBridge *bridge = [viva_web_answers objectForKey:key];
        if (bridge != nil) {
            [bridge answerRequest:request status:status headers:headers data:data length:length];
        }
        free(headers);
        free(data);
    });
}

// Build the outline in native logical coordinates, respecting isFlipped without multiplying by display density.
static CGPathRef viva_web_outline(NSRect bounds, CGFloat requested, BOOL flipped) {
    CGFloat radius = MAX(0, MIN(requested, MIN(bounds.size.width / 2, bounds.size.height)));
    CGFloat left = NSMinX(bounds), right = NSMaxX(bounds);
    CGFloat top = flipped ? NSMinY(bounds) : NSMaxY(bounds);
    CGFloat bottom = flipped ? NSMaxY(bounds) : NSMinY(bounds);
    CGFloat direction = flipped ? 1 : -1;
    CGMutablePathRef path = CGPathCreateMutable();
    CGPathMoveToPoint(path, NULL, left + radius, top);
    CGPathAddLineToPoint(path, NULL, right - radius, top);
    if (radius > 0) {
        CGPathAddArcToPoint(path, NULL, right, top, right, top + direction * radius, radius);
    }
    CGPathAddLineToPoint(path, NULL, right, bottom);
    CGPathAddLineToPoint(path, NULL, left, bottom);
    CGPathAddLineToPoint(path, NULL, left, top + direction * radius);
    if (radius > 0) {
        CGPathAddArcToPoint(path, NULL, left, top, left + radius, top, radius);
    }
    CGPathCloseSubpath(path);
    return path;
}

@interface VivaWebView : WKWebView {
    VivaWebBridge *_bridge;
    BOOL _devToolsOpened;
}
- (void)setBridge:(VivaWebBridge *)bridge;
- (void)cancelSchemeTasks;
- (void)setDevToolsOpened:(BOOL)opened;
- (void)closeDevTools;
@end

// The window's menu has no Edit items, so a focused page handles standard macOS
// editing shortcuts here, matching VivaView's own performKeyEquivalent:.
static SEL viva_web_edit_action(NSEvent *event) {
    if (event.type != NSEventTypeKeyDown) {
        return NULL;
    }
    NSEventModifierFlags modifiers = event.modifierFlags &
        (NSEventModifierFlagCommand | NSEventModifierFlagControl |
         NSEventModifierFlagOption | NSEventModifierFlagShift);
    NSString *characters = event.characters;
    if (characters.length == 0) {
        characters = event.charactersIgnoringModifiers;
    }
    if (characters.length != 1) {
        return NULL;
    }
    NSString *lower = characters.lowercaseString;
    if (modifiers == NSEventModifierFlagCommand) {
        if ([lower isEqualToString:@"a"]) {
            return @selector(selectAll:);
        }
        if ([lower isEqualToString:@"c"]) {
            return @selector(copy:);
        }
        if ([lower isEqualToString:@"x"]) {
            return @selector(cut:);
        }
        if ([lower isEqualToString:@"v"]) {
            return @selector(paste:);
        }
        if ([lower isEqualToString:@"z"]) {
            return @selector(undo:);
        }
    } else if (modifiers == (NSEventModifierFlagCommand | NSEventModifierFlagShift)) {
        if ([lower isEqualToString:@"z"]) {
            return @selector(redo:);
        }
    }
    return NULL;
}

static BOOL viva_web_dispatch_edit_action(NSView *web, NSResponder *first, SEL action) {
    if (web.window.isKeyWindow && [NSApp sendAction:action to:nil from:web]) {
        return YES;
    }
    for (NSResponder *responder = first; responder != nil; responder = responder.nextResponder) {
        if ([responder respondsToSelector:action]) {
            ((void (*)(id, SEL, id))objc_msgSend)(responder, action, web);
            return YES;
        }
        if (responder == web.window) {
            break;
        }
    }
    return NO;
}

@implementation VivaWebView

- (void)dealloc {
    [_bridge release];
    [super dealloc];
}

- (void)setBridge:(VivaWebBridge *)bridge {
    [bridge retain];
    [_bridge release];
    _bridge = bridge;
}

- (void)cancelSchemeTasks {
    [_bridge cancelTasks];
}

- (void)setDevToolsOpened:(BOOL)opened {
    _devToolsOpened = opened;
}

- (void)closeDevTools {
    if (!_devToolsOpened) {
        return;
    }
    _devToolsOpened = NO;
    SEL inspectorSelector = NSSelectorFromString(@"_inspector");
    if (![self respondsToSelector:inspectorSelector]) {
        return;
    }
    id inspector = ((id (*)(id, SEL))objc_msgSend)(self, inspectorSelector);
    SEL closeSelector = NSSelectorFromString(@"close");
    if (inspector != nil && [inspector respondsToSelector:closeSelector]) {
        ((void (*)(id, SEL))objc_msgSend)(inspector, closeSelector);
    }
}

- (BOOL)performKeyEquivalent:(NSEvent *)event {
    if (!self.hiddenOrHasHiddenAncestor && self.window != nil) {
        NSResponder *first = self.window.firstResponder;
        BOOL focused = (first == self) ||
            ([first isKindOfClass:[NSView class]] && [(NSView *)first isDescendantOf:self]);
        if (focused) {
            SEL action = viva_web_edit_action(event);
            if (action != NULL && viva_web_dispatch_edit_action(self, first, action)) {
                return YES;
            }
        }
    }
    return [super performKeyEquivalent:event];
}

@end

// WebKit lays out the page and docked Inspector in the page's superview.
// Give them a shared parent so Viva places, clips and hides the pair as one.
@interface VivaWebViewport : NSView {
    NSArray<NSValue *> *_cuts;   // the parts that refuse the pointer
    NSArray<NSNumber *> *_radii; // one per visible cut, before the input-only covers
    NSTrackingArea *_tracking;
    CGFloat _topCornerRadius;
}
- (void)setTopCornerRadius:(CGFloat)radius;
- (void)setCutRects:(NSArray<NSValue *> *)cuts radii:(NSArray<NSNumber *> *)radii;
@end

@implementation VivaWebViewport

- (void)dealloc {
    [_cuts release];
    [_radii release];
    [_tracking release];
    [super dealloc];
}

- (void)setTopCornerRadius:(CGFloat)radius {
    _topCornerRadius = radius;
    self.wantsLayer = YES;
    [self applyMask];
}

- (NSView *)hitTest:(NSPoint)point {
    // The point is in the superview's coordinates.
    if (_topCornerRadius > 0) {
        CGPathRef outline = viva_web_outline(self.bounds, _topCornerRadius, self.isFlipped);
        BOOL inside = CGPathContainsPoint(outline, NULL, [self convertPoint:point fromView:self.superview], NO);
        CGPathRelease(outline);
        if (!inside) { return nil; }
    }
    for (NSValue *value in _cuts) {
        if (NSPointInRect(point, value.rectValue)) {
            return nil;
        }
    }
    NSView *hit = [super hitTest:point];
    return hit == self ? nil : hit;
}

- (void)applyMask {
    if (self.layer == nil) {
        return;
    }
    if (_radii.count == 0 && _topCornerRadius == 0) {
        self.layer.mask = nil;
        return;
    }
    CAShapeLayer *mask = [CAShapeLayer layer];
    mask.frame = self.layer.bounds;
    CGMutablePathRef path = CGPathCreateMutable();
    CGPathAddRect(path, NULL, self.bounds);
    for (NSUInteger i = 0; i < _radii.count; i++) {
        NSRect cut = [self convertRect:_cuts[i].rectValue fromView:self.superview];
        CGFloat radius = _radii[i].doubleValue;
        if (radius > 0) {
            CGPathAddRoundedRect(path, NULL, cut, radius, radius);
        } else {
            CGPathAddRect(path, NULL, cut);
        }
    }
    mask.path = path;
    mask.fillRule = kCAFillRuleEvenOdd;
    CGPathRelease(path);
    if (_topCornerRadius > 0) {
        // Intersect separate masks: putting corners and menu cuts in one even-odd path
        // would fill transparent corner areas again when a cut crosses the outline.
        CAShapeLayer *outline = [CAShapeLayer layer];
        outline.frame = self.layer.bounds;
        CGPathRef rounded = viva_web_outline(self.bounds, _topCornerRadius, self.isFlipped);
        outline.path = rounded;
        CGPathRelease(rounded);
        mask.mask = outline;
    }
    self.layer.mask = mask;
}

- (void)setCutRects:(NSArray<NSValue *> *)cuts radii:(NSArray<NSNumber *> *)radii {
    if ([cuts isEqualToArray:_cuts] && [radii isEqualToArray:_radii]) {
        return;
    }
    [cuts retain];
    [_cuts release];
    _cuts = cuts;
    [radii retain];
    [_radii release];
    _radii = radii;
    [self applyMask];
}

- (void)setFrame:(NSRect)frame {
    [super setFrame:frame];
    [self applyMask];
}

- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (_tracking != nil) {
        [self removeTrackingArea:_tracking];
        [_tracking release];
    }
    _tracking = [[NSTrackingArea alloc] initWithRect:self.bounds
                                             options:NSTrackingMouseEnteredAndExited | NSTrackingActiveInActiveApp | NSTrackingInVisibleRect
                                               owner:self
                                            userInfo:nil];
    [self addTrackingArea:_tracking];
}

// The pointer entering the page leaves Viva's drawing, which would otherwise keep the control it
// was over hovered.

- (BOOL)vivaManagesCursor {
    return YES;
}

- (void)mouseEntered:(NSEvent *)event {
    [super mouseEntered:event];
    [self.superview mouseExited:event];
    // Record ownership even when the parent did not receive moved events over the child.
    [self.superview mouseMoved:event];
    [self.window invalidateCursorRectsForView:self.superview];
}

- (void)mouseExited:(NSEvent *)event {
    [super mouseExited:event];
    NSView *host = self.superview;
    NSPoint point = [host convertPoint:event.locationInWindow fromView:nil];
    // Restore only when returning to this host; leaving it must not override another window or application.
    if (host.window != nil && viva_window_at_pointer() == host.window && NSPointInRect(point, host.bounds)) {
        [host mouseMoved:event];
    }
}

@end

static void viva_web_attach(NSView *host, NSView *web) {
    VivaWebViewport *viewport = [[VivaWebViewport alloc] initWithFrame:web.frame];
    viewport.autoresizingMask = NSViewMinYMargin;
    viewport.wantsLayer = YES;
    viewport.layer.masksToBounds = YES;
    viewport.hidden = YES;
    web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [viewport addSubview:web];
    [host addSubview:viewport positioned:NSWindowAbove relativeTo:nil];
    [viewport release];
}

int viva_web_direct_supported(void) {
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 140000
    if (@available(macOS 14.0, *)) {
        return 1;
    }
#endif
    return 0;
}

// viva_web_partition_supported answers whether this system can name a persistent
// storage store, which is what a partition needs.
int viva_web_partition_supported(void) {
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 140000
    if (@available(macOS 14.0, *)) {
        return 1;
    }
#endif
    return 0;
}

// viva_web_named_store gives the configuration the persistent store of the identifier, and says
// whether it did: a system too old to name a store, or an identifier that is not one, is reported
// through error, and no page is opened in a store the application did not ask for.
static int viva_web_named_store(WKWebViewConfiguration *configuration, const char *identifier, char **error) {
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 140000
    if (@available(macOS 14.0, *)) {
        NSString *text = [NSString stringWithUTF8String:identifier];
        NSUUID *uuid = text == nil ? nil : [[NSUUID alloc] initWithUUIDString:text];
        if (uuid == nil) {
            if (error != NULL) {
                *error = strdup("the storage partition is not an identifier");
            }
            return 0;
        }
        WKWebsiteDataStore *store = [WKWebsiteDataStore dataStoreForIdentifier:uuid];
        [uuid release];
        if (store == nil) {
            if (error != NULL) {
                *error = strdup("the system made no store for the storage partition");
            }
            return 0;
        }
        configuration.websiteDataStore = store;
        return 1;
    }
#endif
    if (error != NULL) {
        *error = strdup("a named storage partition needs macOS 14 or newer");
    }
    return 0;
}

void *viva_web_open(void *view, uint32_t id, uintptr_t handle, const char *url, const char *html,
                    const char *base, const char *script, int mainFrameOnly, const char *scheme, int ephemeral, int direct,
                    const char *user_agent_suffix, const char *partition, char **error) {
    __block VivaWebView *web = nil;
    viva_web_main(^{
        NSView *host = (NSView *)view;
        if (host == nil) {
            return;
        }
        VivaWebBridge *bridge = [[VivaWebBridge alloc] init];
        bridge->_handle = handle;
        bridge->_id = id;
        WKWebViewConfiguration *configuration = [[WKWebViewConfiguration alloc] init];
        if (user_agent_suffix != NULL && user_agent_suffix[0] != 0) {
            // Set the application product before creating the page or its first request.
            configuration.applicationNameForUserAgent = [NSString stringWithUTF8String:user_agent_suffix];
        }
        if (partition != NULL && partition[0] != 0) {
            // A named partition is a store of its own, which WebKit keeps under an identifier: pages
            // of one identifier share their cookies and storage, pages of another do not.
            if (!viva_web_named_store(configuration, partition, error)) {
                [configuration release];
                [bridge release];
                return;
            }
        } else if (ephemeral || direct) {
            // Ephemeral pages keep nothing on disk. Direct pages also need a private store so
            // their proxy policy cannot change another page's in-flight requests or data store.
            configuration.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
        }
        if (direct) {
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 140000
            if (@available(macOS 14.0, *)) {
                // An empty proxyConfigurations array restores system proxies. Excluding every
                // domain selects direct connections; the excluded endpoint is never contacted.
                nw_endpoint_t endpoint = nw_endpoint_create_host("127.0.0.1", "9");
                nw_proxy_config_t policy = nw_proxy_config_create_http_connect(endpoint, NULL);
                nw_proxy_config_add_excluded_domain(policy, "*");
                configuration.websiteDataStore.proxyConfigurations = @[policy];
                nw_release(policy);
                nw_release(endpoint);
            }
#endif
        }
        WKUserContentController *controller = configuration.userContentController;
        [controller addScriptMessageHandler:bridge name:@"viva"];
        WKUserScript *bridgeScript = [[WKUserScript alloc] initWithSource:[NSString stringWithUTF8String:script]
                                                            injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                                         forMainFrameOnly:mainFrameOnly ? YES : NO];
        [controller addUserScript:bridgeScript];
        [bridgeScript release];
        BOOL failed = NO;
        if (scheme != NULL && scheme[0] != 0) {
            @try {
                [configuration setURLSchemeHandler:bridge forURLScheme:[NSString stringWithUTF8String:scheme]];
            } @catch (NSException *exception) {
                failed = YES;
                if (error != NULL) {
                    *error = strdup(exception.reason.UTF8String);
                }
            }
        }
        if (!failed) {
            web = [[VivaWebView alloc] initWithFrame:NSMakeRect(0, 0, 1, 1) configuration:configuration];
            [web setBridge:bridge];
            web.navigationDelegate = bridge;
            web.UIDelegate = bridge; // createWebViewWithConfiguration is a WKUIDelegate method
            viva_web_attach(host, web);
            viva_raise_watermark(host);
            [web release]; // the view hierarchy owns it
        } else {
            [controller removeScriptMessageHandlerForName:@"viva"];
        }
        [configuration release];
        [bridge release];
        if (web == nil) {
            return;
        }
        if (html != NULL && html[0] != 0) {
            NSURL *baseURL = base != NULL && base[0] != 0 ? [NSURL URLWithString:[NSString stringWithUTF8String:base]] : nil;
            [web loadHTMLString:[NSString stringWithUTF8String:html] baseURL:baseURL];
        } else if (url != NULL && url[0] != 0) {
            NSURL *address = [NSURL URLWithString:[NSString stringWithUTF8String:url]];
            if (address != nil) {
                [web loadRequest:[NSURLRequest requestWithURL:address]];
            }
        }
    });
    return web;
}

void viva_web_load(void *web, const char *url) {
    viva_web_main(^{
        NSURL *address = [NSURL URLWithString:[NSString stringWithUTF8String:url]];
        if (address != nil) {
            [(VivaWebView *)web loadRequest:[NSURLRequest requestWithURL:address]];
        }
    });
}

void viva_web_load_html(void *web, const char *html, const char *base) {
    viva_web_main(^{
        NSURL *baseURL = base != NULL && base[0] != 0 ? [NSURL URLWithString:[NSString stringWithUTF8String:base]] : nil;
        [(VivaWebView *)web loadHTMLString:[NSString stringWithUTF8String:html] baseURL:baseURL];
    });
}

void viva_web_reload(void *web) {
    viva_web_main(^{ [(VivaWebView *)web reload]; });
}

void viva_web_back(void *web) {
    viva_web_main(^{ [(VivaWebView *)web goBack]; });
}

void viva_web_forward(void *web) {
    viva_web_main(^{ [(VivaWebView *)web goForward]; });
}

void viva_web_eval(void *web, const char *script) {
    viva_web_main(^{
        [(VivaWebView *)web evaluateJavaScript:[NSString stringWithUTF8String:script] completionHandler:nil];
    });
}

void viva_web_set_top_corner_radius(void *web, double radius) {
    viva_web_main(^{ [(VivaWebViewport *)[(NSView *)web superview] setTopCornerRadius:radius]; });
}

void viva_web_focus(void *web) {
    viva_web_main(^{
        VivaWebView *view = (VivaWebView *)web;
        if (!view.hiddenOrHasHiddenAncestor) {
            [view.window makeFirstResponder:view];
        }
    });
}

int viva_web_show_dev_tools(void *web) {
    __block int shown = 0;
    viva_web_main(^{
        VivaWebView *view = (VivaWebView *)web;
        // The public API only makes a page inspectable (macOS 13.3): the user then opens Web
        // Inspector from the context menu or Safari's Develop menu. developerExtrasEnabled is the
        // preference behind that menu entry on every release; the configuration copy shares the
        // page's preferences object. Neither is turned on before the application asks.
        @try {
            [view.configuration.preferences setValue:@YES forKey:@"developerExtrasEnabled"];
        } @catch (NSException *exception) {
        }
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 130300
        if (@available(macOS 13.3, *)) {
            view.inspectable = YES;
        }
#endif
        // Opening the inspector itself has no public API: WKWebView's _inspector (WKInspector) is
        // WebKit SPI, used only when this WebKit answers it.
        SEL inspectorSelector = NSSelectorFromString(@"_inspector");
        if (![view respondsToSelector:inspectorSelector]) {
            return;
        }
        id inspector = ((id (*)(id, SEL))objc_msgSend)(view, inspectorSelector);
        SEL showSelector = NSSelectorFromString(@"show");
        if (inspector == nil || ![inspector respondsToSelector:showSelector]) {
            return;
        }
        ((void (*)(id, SEL))objc_msgSend)(inspector, showSelector);
        [view setDevToolsOpened:YES];
        shown = 1;
    });
    return shown;
}

static NSData *viva_web_encode_cookies(NSArray<NSHTTPCookie *> *cookies) {
    NSMutableArray<NSDictionary<NSString *, id> *> *items = [NSMutableArray arrayWithCapacity:cookies.count];
    for (NSHTTPCookie *cookie in cookies) {
        NSString *domain = cookie.domain ?: @"";
        // In NSHTTPCookie, domain-wide cookies carry a leading '.' while host-only cookies do not.
        BOOL hostOnly = domain.length > 0 && ![domain hasPrefix:@"."];
        BOOL sessionOnly = cookie.isSessionOnly || cookie.expiresDate == nil;
        double expiresUnix = sessionOnly ? 0.0 : cookie.expiresDate.timeIntervalSince1970;
        int sameSite = 0;
        if (@available(macOS 10.15, *)) {
            NSHTTPCookieStringPolicy policy = cookie.sameSitePolicy;
            if ([policy isEqualToString:NSHTTPCookieSameSiteLax]) {
                sameSite = 1;
            } else if ([policy isEqualToString:NSHTTPCookieSameSiteStrict]) {
                sameSite = 2;
            }
        }
        [items addObject:@{
            @"name": cookie.name ?: @"",
            @"value": cookie.value ?: @"",
            @"domain": domain,
            @"path": cookie.path ?: @"",
            @"hostOnly": @(hostOnly),
            @"secure": @(cookie.isSecure),
            @"httpOnly": @(cookie.isHTTPOnly),
            @"sessionOnly": @(sessionOnly),
            @"expiresUnix": @(expiresUnix),
            @"sameSite": @(sameSite),
        }];
    }
    return [NSJSONSerialization dataWithJSONObject:items options:0 error:nil];
}

void viva_web_cookies(void *web, uint64_t request) {
    viva_web_main(^{
        VivaWebView *view = (VivaWebView *)web;
        WKHTTPCookieStore *store = view.configuration.websiteDataStore.httpCookieStore;
        if (store == nil) {
            vivaWebCookies(request, NULL);
            return;
        }
        [store getAllCookies:^(NSArray<NSHTTPCookie *> *cookies) {
            NSData *encoded = viva_web_encode_cookies(cookies);
            if (encoded == nil) {
                vivaWebCookies(request, NULL);
                return;
            }
            NSString *json = [[[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding] autorelease];
            vivaWebCookies(request, (char *)(json != nil ? json.UTF8String : NULL));
        }];
    });
}

char *viva_web_decode_charset(const unsigned char *data, size_t length, const char *charset) {
    if (data == NULL || length == 0 || charset == NULL) {
        return NULL;
    }
    CFStringEncoding cfEncoding = kCFStringEncodingInvalidId;
    if (strcasecmp(charset, "gb18030") == 0 || strcasecmp(charset, "gbk") == 0 ||
        strcasecmp(charset, "gb2312") == 0 || strcasecmp(charset, "gb_2312-80") == 0 ||
        strcasecmp(charset, "csgb2312") == 0) {
        cfEncoding = kCFStringEncodingGB_18030_2000;
    } else if (strcasecmp(charset, "big5") == 0 || strcasecmp(charset, "big5-hkscs") == 0) {
        cfEncoding = kCFStringEncodingBig5;
    } else {
        return NULL;
    }
    NSStringEncoding encoding = CFStringConvertEncodingToNSStringEncoding(cfEncoding);
    @autoreleasepool {
        NSString *decoded = [[NSString alloc] initWithBytes:data length:length encoding:encoding];
        if (decoded == nil) {
            return NULL;
        }
        const char *utf8 = decoded.UTF8String;
        char *copy = utf8 != NULL ? strdup(utf8) : NULL;
        [decoded release];
        return copy;
    }
}

char *viva_web_title(void *web) {
    __block char *title = NULL;
    viva_web_main(^{
        NSString *text = [(VivaWebView *)web title];
        const char *utf8 = text != nil ? text.UTF8String : "";
        title = strdup(utf8 != NULL ? utf8 : "");
    });
    return title;
}

int viva_web_can_go_back(void *web) {
    __block int can = 0;
    viva_web_main(^{ can = [(VivaWebView *)web canGoBack] ? 1 : 0; });
    return can;
}

int viva_web_can_go_forward(void *web) {
    __block int can = 0;
    viva_web_main(^{ can = [(VivaWebView *)web canGoForward] ? 1 : 0; });
    return can;
}

int viva_web_is_loading(void *web) {
    __block int loading = 0;
    viva_web_main(^{ loading = [(VivaWebView *)web isLoading] ? 1 : 0; });
    return loading;
}

void viva_web_close(void *web) {
    viva_web_main(^{
        VivaWebView *view = (VivaWebView *)web;
        [view closeDevTools];
        [view cancelSchemeTasks];
        [view.configuration.userContentController removeScriptMessageHandlerForName:@"viva"];
        view.navigationDelegate = nil;
        view.UIDelegate = nil;
        [view.superview removeFromSuperview];
    });
}

void viva_web_cancel_scheme_tasks(void *web) {
    viva_web_main(^{
        [(VivaWebView *)web cancelSchemeTasks];
    });
}

void viva_web_place(void *web, int shown, double x, double y, double width, double height,
                    const double *cuts, size_t visibleCount, size_t count) {
    viva_web_main(^{
        VivaWebViewport *view = (VivaWebViewport *)[(NSView *)web superview];
        NSView *host = view.superview;
        if (host == nil) {
            return;
        }
        CGFloat top = host.bounds.size.height;
        NSMutableArray<NSValue *> *rects = [NSMutableArray arrayWithCapacity:count];
        NSMutableArray<NSNumber *> *radii = [NSMutableArray arrayWithCapacity:visibleCount];
        for (size_t index = 0; index < count; index++) {
            const double *cut = cuts + index * 5;
            NSValue *rect = [NSValue valueWithRect:NSMakeRect(cut[0], top - cut[1] - cut[3], cut[2], cut[3])];
            [rects addObject:rect];
            if (index < visibleCount) {
                [radii addObject:@(cut[4])];
            }
        }
        [view setCutRects:rects radii:radii];
        if (!shown) {
            view.hidden = YES;
            return;
        }
        NSRect frame = NSMakeRect(x, top - y - height, width, height);
        if (!NSEqualRects(frame, view.frame)) {
            view.frame = frame;
        }
        view.hidden = NO;
    });
}

void viva_web_ready_later(uintptr_t handle) {
    dispatch_async(dispatch_get_main_queue(), ^{
        vivaWebReady(handle);
    });
}
