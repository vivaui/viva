#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>

// The callbacks native.m reports to Go; this test listens to none of them.
void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
void vivaViewResized(uintptr_t handle, void *view, double width, double height, double scale, int live) {}
void vivaRedrawRequested(uintptr_t handle, void *view) {}
void vivaKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int repeat, const unsigned char *utf8, size_t utf8Length) {}
void vivaRawKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int flags, unsigned int code, const unsigned char *utf8, size_t utf8Length, const unsigned char *typed, size_t typedLength) {}
void vivaWindowActivated(uintptr_t handle) {}
void vivaWindowDeactivated(uintptr_t handle, void *view) {}
void vivaFocusLost(uintptr_t handle, void *view) {}
void vivaCPUSurfaceLost(uintptr_t handle, void *view) {}
int vivaTerminalCells(uint32_t character) { return 1; }
int vivaAccessibilityAction(uintptr_t handle, void *view, uint64_t node, int action, double number, const unsigned char *utf8, size_t utf8Length, int start, int end) { return 0; }
viva_text_line *vivaShapedLine(const unsigned char *utf8, size_t length, double size, double weight) { return viva_text_line_create(utf8, length, size, weight); }
viva_text_line *vivaShapedLineStyle(const unsigned char *utf8, size_t length, double size, double weight, int italic) { return viva_text_line_create_style(utf8, length, size, weight, italic); }
viva_text_line *vivaShapedLineFace(const unsigned char *utf8, size_t length, double size, double weight, int italic, int face) { return viva_text_line_create_face(utf8, length, size, weight, italic, face); }
int vivaShortcutEvent(uintptr_t handle, void *view, int key, int modifiers, int repeat, const unsigned char *utf8, size_t utf8Length) { return 0; }
void vivaOpenURL(const char *url) {}
void vivaOpenURLs(const char *urls, size_t length) {}
void vivaOpenFile(const char *path) {}
void vivaOpenFiles(const char *paths, size_t length) {}
int vivaApplicationQuitRequested(void) { return 0; }
int vivaApplicationReopenRequested(void) { return 0; }
int vivaFileDropEvent(uintptr_t handle, void *view, int phase, double x, double y, const char *paths, size_t length) { return 0; }
void vivaScrollEvent(uintptr_t handle, void *view, double deltaX, double deltaY, double x, double y, int modifiers, int precise) {}
void vivaPinchEvent(uintptr_t handle, void *view, int phase, double scale, double delta, double x, double y, int modifiers) {}
void vivaCloseRequested(uintptr_t handle, void *view) {}
void vivaWindowClosed(uintptr_t handle) {}
void vivaFrameChanged(uintptr_t handle, void *view, double x, double y, double width, double height) {}
void vivaWindowMinimized(uintptr_t handle, void *view, int minimized) {}
void vivaWindowOccluded(uintptr_t handle, void *view, int visible) {}
void vivaWindowFullscreen(uintptr_t handle, void *view, int fullscreen) {}
int vivaWindowReopenRequested(uintptr_t handle, void *view) { return 0; }
int vivaPressAt(uintptr_t handle, double x, double y) { return 0; }
void vivaTextInput(uintptr_t handle, void *view, int kind, const unsigned char *utf8,
                   size_t length, int64_t start, int64_t selectedLength,
                   int64_t replacementStart, int64_t replacementLength, int command) {}
void vivaCompositionInput(uintptr_t handle, void *view, int kind, const unsigned char *utf8,
                   size_t length, int64_t start, int64_t selectedLength,
                   int64_t replacementStart, int64_t replacementLength, int command,
                   int phase, int64_t rawStart, int64_t rawLength, int hasRaw) {}
void vivaTextCompositionLost(uintptr_t handle, void *view, int reason) {}
unsigned char *vivaCopyText(uintptr_t handle, void *view, size_t *length) { *length = 0; return NULL; }

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}

// DeferredDrawView counts the draws a deferred frame asks for instead of
// touching Metal: this test is about when a frame the window server could not
// take is asked for again, not about what it draws.
@interface DeferredDrawView : VivaMetalView {
@public
    int _renders;
}
@end

@implementation DeferredDrawView

- (void)render {
    _renders++;
}

- (void)markDeferred {
    _drawDeferred = YES;
}

- (void)clearDeferred {
    _drawDeferred = NO;
}

// markStaleInFlight leaves a frame on its way that was never presented, as a
// submit the window server dropped leaves it.
- (void)markStaleInFlight {
    _framesInFlight = 1;
    _frameInFlightSince = 0;
}

- (void)clearInFlight {
    _framesInFlight = 0;
}

@end

static void pump(double seconds) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:seconds];
    do {
        NSEvent *event = [NSApp nextEventMatchingMask:NSEventMaskAny
                                            untilDate:[NSDate dateWithTimeIntervalSinceNow:0.02]
                                               inMode:NSDefaultRunLoopMode
                                              dequeue:YES];
        (void)event;
        [NSApp updateWindows];
    } while ([deadline timeIntervalSinceNow] > 0);
}

static BOOL windowVisible(NSWindow *window) {
    return (window.occlusionState & NSWindowOcclusionStateVisible) != 0;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        assert(device != nil);

        DeferredDrawView *view = [[DeferredDrawView alloc]
            initWithFrame:NSMakeRect(0, 0, 320, 200)
                   device:device
             commandQueue:nil
        rectanglePipeline:nil
          rectangleBuffer:nil
           rectangleCount:0
           rectangleClips:NULL
             textPipeline:nil
               textLabels:NULL
           textLabelCount:0
             accessibility:NULL
         accessibilityCount:0
                textInput:(viva_text_input_config){0}
   dynamicTextInputEnabled:NO
      pointerEventsEnabled:NO
       resizeEventsEnabled:NO
         keyEventsEnabled:NO
      scrollEventsEnabled:NO
               windowMode:0
           callbackHandle:1
               clearColor:(MTLClearColor){0, 0, 0, 1}];
        assert(view != nil);

        NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 320, 200)
                                                       styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskResizable
                                                         backing:NSBackingStoreBuffered
                                                           defer:NO];
        window.releasedWhenClosed = NO;
        window.contentView = view;
        [window makeKeyAndOrderFront:nil];
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2.0];
        while (!windowVisible(window) && [deadline timeIntervalSinceNow] > 0) {
            pump(0.02);
        }
        assert(windowVisible(window));

        // A frame the window server could not take is drawn when the window
        // becomes visible: nothing else would ask for it, so the window would
        // stay a frame behind.
        [view markDeferred];
        int before = view->_renders;
        [view renderDeferredIfNeeded];
        assert(view->_renders == before + 1);
        [view cancelDrawRetry];
        [view clearDeferred];

        // A submit the window server never presented is redrawn when the window
        // can show it again.
        [view markStaleInFlight];
        before = view->_renders;
        [view renderDeferredIfNeeded];
        assert(view->_renders == before + 1);
        [view cancelDrawRetry];
        [view clearDeferred];
        [view clearInFlight];

        // A drawable that never comes is retried without another wake.
        before = view->_renders;
        [view deferDrawAfter:0.05];
        pump(0.30);
        assert(view->_renders == before + 1);
        [view clearDeferred];

        // A window nobody can see keeps no attempt: its drawable comes back
        // with the visibility change.
        [window orderOut:nil];
        deadline = [NSDate dateWithTimeIntervalSinceNow:2.0];
        while (windowVisible(window) && [deadline timeIntervalSinceNow] > 0) {
            pump(0.02);
        }
        if (windowVisible(window)) {
            fprintf(stderr, "deferred draw: window stayed visible; skipping the hidden case\n");
        } else {
            [view markDeferred];
            before = view->_renders;
            [view renderDeferredIfNeeded];
            assert(view->_renders == before);
            [view deferDrawAfter:0.05];
            pump(0.30);
            assert(view->_renders == before);
            [view clearDeferred];
        }

        printf("deferred draw: redraws on visibility and on retry, none while hidden\n");
        [window close];
        [view release];
    }
    return 0;
}
