#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

#include <assert.h>

// Stub Go exports referenced by web_darwin.m so this test compiles standalone.
void vivaWebMessage(uintptr_t handle, uint32_t id, char *utf8) { (void)handle; (void)id; (void)utf8; }
void vivaWebLoad(uintptr_t handle, uint32_t id, int phase, char *url, char *domain, int code, char *description) {
    (void)handle; (void)id; (void)phase; (void)url; (void)domain; (void)code; (void)description;
}
void vivaWebProcessTerminated(uintptr_t handle, uint32_t id) { (void)handle; (void)id; }
int vivaWebNavigate(uintptr_t handle, uint32_t id, char *url, int mainFrame, int userGesture) {
    (void)handle; (void)id; (void)url; (void)mainFrame; (void)userGesture; return 1;
}
int vivaWebNewWindow(uintptr_t handle, uint32_t id, char *url) { (void)handle; (void)id; (void)url; return 0; }
int vivaWebDownload(uintptr_t handle, uint32_t id, char *url) { (void)handle; (void)id; (void)url; return 0; }
char *vivaWebDownloadPath(uintptr_t handle, uint32_t id, uint64_t downloadID, char *folder, char *disposition, char *suggested, char *address) {
    (void)handle; (void)id; (void)downloadID; (void)folder; (void)disposition; (void)suggested; (void)address; return NULL;
}
void vivaWebDownloadDone(uint64_t downloadID, int succeeded) { (void)downloadID; (void)succeeded; }
void vivaWebCookies(uint64_t request, char *payload) { (void)request; (void)payload; }
int vivaWebServe(uintptr_t handle, uint32_t id, char *scheme, char *path, int *status,
                 char **headers, unsigned char **data, size_t *length) {
    (void)handle; (void)id; (void)scheme; (void)path; (void)status; (void)headers; (void)data; (void)length; return 0;
}
int vivaWebServeAsync(uintptr_t handle, uint32_t id, char *scheme, char *path, uint64_t request) {
    (void)handle; (void)id; (void)scheme; (void)path; (void)request; return 0;
}
void vivaWebReady(uintptr_t handle) { (void)handle; }
void viva_raise_watermark(void *host) { (void)host; }

#include "../web_darwin.m"

static int selectAllCount;
static int copyCount;
static int cutCount;
static int pasteCount;
static int undoCount;
static int redoCount;

@interface RecordingWebView : VivaWebView
@end

@implementation RecordingWebView
- (void)selectAll:(id)sender { (void)sender; selectAllCount++; }
- (void)copy:(id)sender { (void)sender; copyCount++; }
- (void)cut:(id)sender { (void)sender; cutCount++; }
- (void)paste:(id)sender { (void)sender; pasteCount++; }
@end

@interface RecordingWebChild : NSView
@end

@implementation RecordingWebChild
- (BOOL)acceptsFirstResponder { return YES; }
@end

@interface RecordingWebWindow : NSWindow
@end

@implementation RecordingWebWindow
- (void)undo:(id)sender { (void)sender; undoCount++; }
- (void)redo:(id)sender { (void)sender; redoCount++; }
@end

static NSEvent *shortcutEvent(NSString *characters, NSEventModifierFlags modifiers, NSWindow *window) {
    return [NSEvent keyEventWithType:NSEventTypeKeyDown
                            location:NSZeroPoint
                       modifierFlags:modifiers
                           timestamp:0
                        windowNumber:window.windowNumber
                             context:nil
                          characters:characters
         charactersIgnoringModifiers:characters
                           isARepeat:NO
                             keyCode:0];
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        RecordingWebWindow *window = [[RecordingWebWindow alloc]
            initWithContentRect:NSMakeRect(0, 0, 400, 300)
                      styleMask:NSWindowStyleMaskTitled
                        backing:NSBackingStoreBuffered
                          defer:NO];
        WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
        config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
        RecordingWebView *web = [[RecordingWebView alloc] initWithFrame:NSMakeRect(0, 0, 400, 300) configuration:config];
        [config release];
        [window.contentView addSubview:web];

        NSEventModifierFlags cmd = NSEventModifierFlagCommand;
        NSEventModifierFlags cmdShift = NSEventModifierFlagCommand | NSEventModifierFlagShift;

        // Focused web view dispatches standard macOS edit shortcuts.
        assert([window makeFirstResponder:web]);
        assert([web performKeyEquivalent:shortcutEvent(@"a", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"c", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"x", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"v", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"z", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"Z", cmdShift, window)]);
        assert(selectAllCount == 1 && copyCount == 1 && cutCount == 1 &&
               pasteCount == 1 && undoCount == 1 && redoCount == 1);

        // Caps Lock must not break Command shortcuts.
        assert([web performKeyEquivalent:shortcutEvent(@"C", cmd | NSEventModifierFlagCapsLock, window)]);
        assert(copyCount == 2);

        // Descendant responder inside the web view (mirroring WKContentView) also dispatches.
        RecordingWebChild *child = [[RecordingWebChild alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
        [web addSubview:child];
        assert([window makeFirstResponder:child]);
        assert([web performKeyEquivalent:shortcutEvent(@"a", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"c", cmd, window)]);
        assert([web performKeyEquivalent:shortcutEvent(@"z", cmd, window)]);
        assert(selectAllCount == 2 && copyCount == 3 && undoCount == 2);

        // Unrelated modifier combinations must not trigger edit actions.
        (void)[web performKeyEquivalent:shortcutEvent(@"c", cmd | NSEventModifierFlagOption, window)];
        (void)[web performKeyEquivalent:shortcutEvent(@"a", cmdShift, window)];
        assert(selectAllCount == 2 && copyCount == 3);

        // Hidden web view must ignore edit shortcuts.
        web.hidden = YES;
        (void)[web performKeyEquivalent:shortcutEvent(@"c", cmd, window)];
        assert(copyCount == 3);
        web.hidden = NO;

        // Unfocused web view must not steal shortcuts from the host view.
        assert([window makeFirstResponder:window.contentView]);
        (void)[web performKeyEquivalent:shortcutEvent(@"a", cmd, window)];
        (void)[web performKeyEquivalent:shortcutEvent(@"c", cmd, window)];
        assert(selectAllCount == 2 && copyCount == 3);

        [child release];
        [web removeFromSuperview];
        [web release];
        [window release];
    }
    return 0;
}
