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
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}

// Exercise the covered branch independently of WindowServer's occlusion
// heuristics (a captured desktop can report even a covered window as visible).
// occlusion_covered.m tests the separate real two-window visibility policy.
// Keep the window offscreen. Only the visibility inputs are controlled here,
// the production worker still acquires a real drawable from the Metal layer.
@interface CoveredPaintWindow : NSWindow
@property(nonatomic, assign) BOOL reportedVisible;
@property(nonatomic, assign) BOOL covered;
@end

@implementation CoveredPaintWindow
- (BOOL)isVisible { return self.reportedVisible; }
- (BOOL)isOnActiveSpace { return YES; }
- (NSScreen *)screen { return [NSScreen mainScreen]; }
- (NSWindowOcclusionState)occlusionState {
    return self.covered ? 0 : NSWindowOcclusionStateVisible;
}
@end

// CoveredPaintView counts the drawable requests and never gets one, so the
// test can see whether a covered window asks the layer for a drawable without
// ever blocking in -nextDrawable.
@interface CoveredPaintView : VivaMetalView {
@public
    int _takeDrawableCalls;
    int _renderDrawableCalls;
}
- (void)resetCalls;
- (void)markDeferred;
- (void)markInFlight:(NSInteger)inFlight;
- (BOOL)isDeferred;
- (BOOL)redrawsAfterPresent;
@end

@implementation CoveredPaintView

- (id<CAMetalDrawable>)takeDrawable {
    _takeDrawableCalls++;
    return nil;
}

- (void)renderWithDrawable:(id<CAMetalDrawable>)drawable wait:(BOOL)wait probe:(BOOL)probe {
    (void)drawable;
    (void)wait;
    (void)probe;
    _renderDrawableCalls++;
    _drawDeferred = NO;
    _redrawAfterPresent = NO;
    [self cancelDrawRetry];
}

- (void)resetCalls {
    _takeDrawableCalls = 0;
    _renderDrawableCalls = 0;
}

- (void)markDeferred {
    _drawDeferred = YES;
}

- (void)markInFlight:(NSInteger)inFlight {
    _framesInFlight = inFlight;
    _frameInFlightSince = mach_continuous_time();
}

- (BOOL)isDeferred {
    return _drawDeferred;
}

- (BOOL)redrawsAfterPresent {
    return _redrawAfterPresent;
}

@end

static void pump(double seconds);

static BOOL waitForRender(CoveredPaintView *view, int want, double seconds) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:seconds];
    while (view->_renderDrawableCalls < want && [deadline timeIntervalSinceNow] > 0) {
        pump(0.02);
    }
    return view->_renderDrawableCalls >= want;
}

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

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        assert(device != nil);

        CoveredPaintView *view = [[CoveredPaintView alloc]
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

        CoveredPaintWindow *window = [[CoveredPaintWindow alloc]
            initWithContentRect:NSMakeRect(320, 300, 320, 200)
                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable
                        backing:NSBackingStoreBuffered
                          defer:NO];
        window.releasedWhenClosed = NO;
        window.contentView = view;
        window.reportedVisible = YES;
        window.covered = YES;
        assert(viva_window_paint_visible(window));
        assert((window.occlusionState & NSWindowOcclusionStateVisible) == 0);

        // A covered window paints without asking for a drawable on the window
        // thread: -nextDrawable can block up to a second when the window server
        // gives a covered window none. The frame is drawn once the worker's
        // drawable reaches the main queue.
        [view resetCalls];
        [view markInFlight:0];
        [view render];
        assert(view->_takeDrawableCalls == 0);
        assert(waitForRender(view, 1, 3.0));

        // A newer scene painted while one request is in flight is coalesced
        // into the frame its drawable draws.
        [view resetCalls];
        [view render];
        [view render];
        assert(view->_takeDrawableCalls == 0);
        assert(waitForRender(view, 1, 3.0));
        pump(0.10);
        assert(view->_renderDrawableCalls == 1);

        // The system occlusion state must not stop a covered window's deferred
        // scene from being retried and drawn, either directly or from a timer.
        [view resetCalls];
        [view markDeferred];
        [view markInFlight:0];
        [view renderDeferredIfNeeded];
        assert(view->_takeDrawableCalls == 0);
        assert(waitForRender(view, 1, 3.0));

        [view resetCalls];
        [view markDeferred];
        [view markInFlight:0];
        [view deferDrawAfter:0.05];
        assert(waitForRender(view, 1, 3.0));
        assert(view->_takeDrawableCalls == 0);

        // A window nobody can see still paints nothing.
        window.reportedVisible = NO;
        assert(!viva_window_paint_visible(window));
        [view resetCalls];
        [view markDeferred];
        [view markInFlight:0];
        [view render];
        pump(0.30);
        assert(view->_takeDrawableCalls == 0);
        assert(view->_renderDrawableCalls == 0);

        // Positive control: the same view requests a drawable directly
        // when the window is visible and uncovered.
        window.reportedVisible = YES;
        window.covered = NO;
        [view resetCalls];
        [view render];
        assert(view->_takeDrawableCalls == 1);
        [view cancelDrawRetry];
        window.reportedVisible = NO;
        [window close];
        printf("covered paint: paints off the window thread, retries deferred scenes, hidden stays stopped\n");
    }
    return 0;
}
