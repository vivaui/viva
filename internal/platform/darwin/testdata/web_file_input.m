#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

#include <assert.h>
#include "web_stubs.h"

// Record the sheet and let the test dismiss it after the delegate returns.
@interface RecordingPanel : NSObject
@property BOOL allowsMultipleSelection, canChooseDirectories, canChooseFiles;
@property(assign) NSWindow *owner;
@property(copy) void (^dismiss)(NSModalResponse);
@property(copy) NSArray<NSURL *> *URLs;
@end

static RecordingPanel *panel;
@implementation RecordingPanel
+ (instancetype)openPanel {
    panel = [[[self alloc] init] autorelease];
    return panel;
}
- (void)beginSheetModalForWindow:(NSWindow *)window completionHandler:(void (^)(NSModalResponse))handler {
    self.owner = window;
    self.dismiss = handler;
}
- (void)dealloc {
    [_dismiss release];
    [_URLs release];
    [super dealloc];
}
@end

#define NSOpenPanel RecordingPanel
#include "../web_darwin.m"
#undef NSOpenPanel

@interface FileInput : NSObject
@property BOOL allowsMultipleSelection, allowsDirectories;
@end
@implementation FileInput
@end

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 320, 240)
            styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:YES];
        WKWebView *web = [[WKWebView alloc] initWithFrame:window.contentView.bounds];
        VivaWebBridge *bridge = [[VivaWebBridge alloc] init];
        web.UIDelegate = bridge;
        FileInput *input = [[FileInput alloc] init];
        NSArray *files = @[[NSURL fileURLWithPath:@"/a"], [NSURL fileURLWithPath:@"/b"]];
        __block int calls = 0;
        __block NSArray *result = nil;
        id frame = [[[NSObject alloc] init] autorelease];
        void (^request)(void) = ^{
            [bridge webView:web runOpenPanelWithParameters:(id)input initiatedByFrame:frame
                completionHandler:^(NSArray<NSURL *> *urls) { calls++; result = urls; }];
        };
        request();
        assert(panel == nil && calls == 1 && result == nil);
        [window.contentView addSubview:web];
        web.hidden = YES;
        request();
        assert(panel == nil && calls == 2 && result == nil);
        web.hidden = NO;
        request();
        assert(panel.owner == window && calls == 2);
        assert(panel.canChooseFiles && !panel.canChooseDirectories && !panel.allowsMultipleSelection);
        panel.URLs = files;
        panel.dismiss(NSModalResponseCancel);
        panel.dismiss = nil;
        assert(calls == 3 && result == nil);

        input.allowsMultipleSelection = YES;
        request();
        assert(panel.allowsMultipleSelection);
        panel.URLs = files;
        panel.dismiss(NSModalResponseOK);
        panel.dismiss = nil;
        assert(calls == 4 && [result isEqual:files]);

        input.allowsDirectories = YES;
        request();
        assert(panel.canChooseDirectories && !panel.canChooseFiles);
        panel.URLs = files;
        web.UIDelegate = nil;
        panel.dismiss(NSModalResponseOK);
        panel.dismiss = nil;
        assert(calls == 5 && result == nil);
        [input release];
        [bridge release];
        [web release];
        [window release];
    }
    return 0;
}
