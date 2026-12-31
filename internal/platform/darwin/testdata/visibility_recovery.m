#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>

static int visibilityCallbackCount;
static int lastVisibilityReported = -1;

void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
void vivaViewResized(uintptr_t handle, void *view, double width, double height, double scale, int live) {}
void vivaRedrawRequested(uintptr_t handle, void *view) {}
void vivaCPUSurfaceLost(uintptr_t handle, void *view) {}
void vivaKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int repeat, const unsigned char *utf8, size_t utf8Length) {}
void vivaRawKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int flags, unsigned int code, const unsigned char *utf8, size_t utf8Length, const unsigned char *typed, size_t typedLength) {}
void vivaWindowActivated(uintptr_t handle) {}
void vivaWindowDeactivated(uintptr_t handle, void *view) {}
void vivaFocusLost(uintptr_t handle, void *view) {}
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
void vivaCloseRequested(uintptr_t handle, void *view) {}
void vivaWindowClosed(uintptr_t handle) {}
void vivaFrameChanged(uintptr_t handle, void *view, double x, double y, double width, double height) {}
void vivaWindowMinimized(uintptr_t handle, void *view, int minimized) {}
void vivaWindowOccluded(uintptr_t handle, void *view, int visible) {
    (void)handle;
    (void)view;
    visibilityCallbackCount++;
    lastVisibilityReported = visible;
}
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

// Stub application and window never order a window onto the screen.
@interface VisibilityStubApplication : NSApplication
@end
@implementation VisibilityStubApplication
- (void)activateIgnoringOtherApps:(BOOL)flag { (void)flag; }
@end

@interface VisibilityStubWindow : NSWindow {
@public
    BOOL _stubVisible;
    BOOL _stubMiniaturized;
    BOOL _stubHasScreen;
    BOOL _stubActiveSpace;
    BOOL _stubKeyWindow;
    NSWindowOcclusionState _stubOcclusion;
    NSScreen *_fallbackScreen;
}
@end

@implementation VisibilityStubWindow
- (instancetype)initStubWindow {
    self = [super initWithContentRect:NSMakeRect(0, 0, 320, 200)
                            styleMask:NSWindowStyleMaskTitled
                              backing:NSBackingStoreBuffered
                                defer:YES];
    if (self != nil) {
        self.releasedWhenClosed = NO;
        _fallbackScreen = [[NSScreen mainScreen] retain];
        if (_fallbackScreen == nil) {
            _fallbackScreen = (NSScreen *)[[NSObject alloc] init];
        }
        _stubHasScreen = YES;
    }
    return self;
}
- (void)dealloc {
    [_fallbackScreen release];
    [super dealloc];
}
- (BOOL)isVisible { return _stubVisible; }
- (BOOL)isMiniaturized { return _stubMiniaturized; }
- (NSScreen *)screen { return _stubHasScreen ? _fallbackScreen : nil; }
- (BOOL)isOnActiveSpace { return _stubActiveSpace; }
- (BOOL)isKeyWindow { return _stubKeyWindow; }
- (NSWindowOcclusionState)occlusionState { return _stubOcclusion; }
- (void)makeKeyAndOrderFront:(id)sender {
    (void)sender;
    _stubVisible = YES;
    _stubMiniaturized = NO;
    _stubKeyWindow = YES;
}
- (void)orderFrontRegardless {
    _stubVisible = YES;
    _stubMiniaturized = NO;
}
- (void)orderOut:(id)sender {
    (void)sender;
    _stubVisible = NO;
    _stubKeyWindow = NO;
}
- (void)miniaturize:(id)sender {
    (void)sender;
    _stubVisible = NO;
    _stubMiniaturized = YES;
    _stubKeyWindow = NO;
}
- (void)deminiaturize:(id)sender {
    (void)sender;
    _stubVisible = YES;
    _stubMiniaturized = NO;
}
@end

@interface StubMetalTexture : NSObject {
    NSUInteger _stubWidth;
    NSUInteger _stubHeight;
}
- (instancetype)initWithWidth:(NSUInteger)width height:(NSUInteger)height;
- (NSUInteger)width;
- (NSUInteger)height;
@end

@implementation StubMetalTexture
- (instancetype)initWithWidth:(NSUInteger)width height:(NSUInteger)height {
    self = [super init];
    if (self != nil) {
        _stubWidth = width;
        _stubHeight = height;
    }
    return self;
}
- (NSUInteger)width { return _stubWidth; }
- (NSUInteger)height { return _stubHeight; }
@end

@interface StubMetalDrawable : NSObject <CAMetalDrawable> {
    id<MTLTexture> _stubTexture;
    CAMetalLayer *_stubLayer;
    NSMutableArray *_handlers;
}
- (instancetype)initWithTexture:(id<MTLTexture>)texture layer:(CAMetalLayer *)layer;
- (void)firePresented;
@end

@implementation StubMetalDrawable
- (instancetype)initWithTexture:(id<MTLTexture>)texture layer:(CAMetalLayer *)layer {
    self = [super init];
    if (self != nil) {
        _stubTexture = [texture retain];
        _stubLayer = [layer retain];
        _handlers = [[NSMutableArray alloc] init];
    }
    return self;
}
- (void)dealloc {
    [_handlers release];
    [_stubLayer release];
    [_stubTexture release];
    [super dealloc];
}
- (id<MTLTexture>)texture { return _stubTexture; }
- (CAMetalLayer *)layer { return _stubLayer; }
- (CFTimeInterval)presentedTime { return CACurrentMediaTime(); }
- (NSUInteger)drawableID { return 1; }
- (void)present {}
- (void)presentAtTime:(CFTimeInterval)presentationTime { (void)presentationTime; }
- (void)presentAfterMinimumDuration:(CFTimeInterval)duration { (void)duration; }
- (void)addPresentedHandler:(MTLDrawablePresentedHandler)block {
    if (block != nil) {
        MTLDrawablePresentedHandler copied = [block copy];
        [_handlers addObject:copied];
        [copied release];
    }
}
- (void)firePresented {
    NSArray *pending = [_handlers copy];
    [_handlers removeAllObjects];
    for (MTLDrawablePresentedHandler handler in pending) {
        handler(self);
    }
    [pending release];
}
@end

@interface VisibilityStubView : VivaMetalView {
@public
    int _mainTakeCalls;
    int _layerNextCalls;
    int _renderedFrames;
    id<CAMetalDrawable> _nextStubDrawable;
    NSLock *_stubLock;
}
- (instancetype)initStubViewWithFrame:(NSRect)frame callbackHandle:(uintptr_t)handle;
- (void)resetCounters;
- (void)resetRenderState;
- (void)setNextStubDrawable:(id<CAMetalDrawable>)drawable;
- (void)simulateInFlight:(NSInteger)count ageMilliseconds:(uint64_t)ageMs;
- (void)triggerRetryTimerNow;
- (BOOL)isDrawDeferred;
- (BOOL)isRedrawAfterPresent;
- (BOOL)hasRetryTimer;
- (NSTimeInterval)retryTimerRemaining;
- (BOOL)isDrawablePending;
- (BOOL)isDrawableStalledState;
- (NSUInteger)drawableFailureCount;
- (double)backoffMilliseconds;
@end

@implementation VisibilityStubView
- (instancetype)initStubViewWithFrame:(NSRect)frame callbackHandle:(uintptr_t)handle {
    self = [super initWithFrame:frame];
    if (self != nil) {
        _cpuMode = NO;
        _callbackHandle = handle;
        _metalLayer = [[CAMetalLayer alloc] init];
        _metalLayer.maximumDrawableCount = VIVA_DRAWABLES_IDLE;
        _metalLayer.allowsNextDrawableTimeout = YES;
        self.wantsLayer = YES;
        self.layer = _metalLayer;
        [self updateDrawableSize];
    }
    return self;
}
- (void)dealloc {
    [_nextStubDrawable release];
    [_stubLock release];
    [super dealloc];
}
- (CGFloat)displayScale {
    return 1.0;
}
- (void)resetCounters {
    _mainTakeCalls = 0;
    _layerNextCalls = 0;
    _renderedFrames = 0;
}
- (void)resetRenderState {
    [self cancelDrawRetry];
    _framesInFlight = 0;
    _drawDeferred = NO;
    _redrawAfterPresent = NO;
    _drawableStalled = NO;
    _drawableFailures = 0;
    _drawableBackoffSince = 0;
    _drawableBackoffMs = 0;
}
- (void)setNextStubDrawable:(id<CAMetalDrawable>)drawable {
    if (_stubLock == nil) {
        _stubLock = [[NSLock alloc] init];
    }
    [_stubLock lock];
    if (_nextStubDrawable != drawable) {
        [drawable retain];
        [_nextStubDrawable release];
        _nextStubDrawable = drawable;
    }
    [_stubLock unlock];
}
- (id<CAMetalDrawable>)takeDrawable {
    _mainTakeCalls++;
    return [super takeDrawable];
}
- (id<CAMetalDrawable>)nextLayerDrawable:(CAMetalLayer *)layer {
    (void)layer;
    if (_stubLock == nil) {
        _stubLock = [[NSLock alloc] init];
    }
    [_stubLock lock];
    _layerNextCalls++;
    id<CAMetalDrawable> result = [[_nextStubDrawable retain] autorelease];
    [_stubLock unlock];
    return result;
}
- (void)renderWithDrawable:(id<CAMetalDrawable>)drawable wait:(BOOL)wait probe:(BOOL)probe {
    (void)probe;
    if (!wait) {
        if (_framesInFlight == 0) {
            _frameInFlightSince = mach_continuous_time();
        }
        _framesInFlight++;
        [self trackPresentedDrawable:drawable];
    }
    _renderedFrames++;
    _drawableFailures = 0;
    _drawableBackoffMs = 0;
    _drawDeferred = NO;
    _redrawAfterPresent = NO;
    [self cancelDrawRetry];
}
- (void)simulateInFlight:(NSInteger)count ageMilliseconds:(uint64_t)ageMs {
    mach_timebase_info_data_t timebase;
    mach_timebase_info(&timebase);
    uint64_t now = mach_continuous_time();
    uint64_t ticks = (uint64_t)((double)ageMs * 1000000.0 * (double)timebase.denom / (double)timebase.numer);
    _framesInFlight = count;
    _frameInFlightSince = now > ticks ? (now - ticks) : 0;
}
- (void)triggerRetryTimerNow {
    assert(_drawRetryTimer != nil);
    [self drawRetryTimerFired:_drawRetryTimer];
}
- (BOOL)isDrawDeferred { return _drawDeferred; }
- (BOOL)isRedrawAfterPresent { return _redrawAfterPresent; }
- (BOOL)hasRetryTimer { return _drawRetryTimer != nil; }
- (NSTimeInterval)retryTimerRemaining {
    if (_drawRetryTimer == nil) {
        return 0;
    }
    return [_drawRetryTimer.fireDate timeIntervalSinceNow];
}
- (BOOL)isDrawablePending { return _drawableRequestPending; }
- (BOOL)isDrawableStalledState { return _drawableStalled; }
- (NSUInteger)drawableFailureCount { return _drawableFailures; }
- (double)backoffMilliseconds { return _drawableBackoffMs; }
@end

static void pumpRunLoop(double seconds) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:seconds];
    do {
        [[NSRunLoop mainRunLoop] runMode:NSDefaultRunLoopMode
                              beforeDate:[NSDate dateWithTimeIntervalSinceNow:0.005]];
    } while ([deadline timeIntervalSinceNow] > 0);
}

static void waitUntilWorkerSettles(VisibilityStubView *view) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2.0];
    while ([view isDrawablePending] && [deadline timeIntervalSinceNow] > 0) {
        pumpRunLoop(0.005);
    }
    assert(![view isDrawablePending]);
}

int main(void) {
    @autoreleasepool {
        [VisibilityStubApplication sharedApplication];

        VisibilityStubWindow *window = [[VisibilityStubWindow alloc] initStubWindow];

        // 1. Verify viva_window_paint_visible across Sequoia false-negative and genuine hidden states.
        window->_stubVisible = YES;
        window->_stubMiniaturized = NO;
        window->_stubHasScreen = YES;
        window->_stubActiveSpace = YES;
        window->_stubKeyWindow = NO;
        window->_stubOcclusion = 0;
        assert(viva_window_paint_visible(window));

        // Off-space background window stops painting.
        window->_stubActiveSpace = NO;
        assert(!viva_window_paint_visible(window));

        // False-negative isOnActiveSpace still paints when visible or key.
        window->_stubOcclusion = NSWindowOcclusionStateVisible;
        assert(viva_window_paint_visible(window));
        window->_stubOcclusion = 0;
        window->_stubKeyWindow = YES;
        assert(viva_window_paint_visible(window));

        // Hidden, miniaturized or screenless windows never paint.
        window->_stubOcclusion = NSWindowOcclusionStateVisible;
        window->_stubVisible = NO;
        assert(!viva_window_paint_visible(window));
        window->_stubVisible = YES;
        window->_stubMiniaturized = YES;
        assert(!viva_window_paint_visible(window));
        window->_stubMiniaturized = NO;
        window->_stubHasScreen = NO;
        assert(!viva_window_paint_visible(window));
        window->_stubHasScreen = YES;
        window->_stubVisible = NO;
        window->_stubKeyWindow = NO;
        window->_stubOcclusion = 0;

        VisibilityStubView *view = [[VisibilityStubView alloc]
            initStubViewWithFrame:NSMakeRect(0, 0, 320, 200)
                   callbackHandle:1];
        assert(view != nil);
        StubMetalTexture *texture = [[StubMetalTexture alloc] initWithWidth:320 height:200];
        CAMetalLayer *metalLayer = (CAMetalLayer *)view.layer;
        StubMetalDrawable *stubDrawable = [[StubMetalDrawable alloc] initWithTexture:(id<MTLTexture>)texture layer:metalLayer];
        [view setNextStubDrawable:stubDrawable];
        window.contentView = view;
        [view updateDrawableSize];
        [view resetRenderState];

        VivaAppDelegate *delegate = [[VivaAppDelegate alloc] init];
        [delegate setValue:window forKey:@"_window"];
        [delegate setValue:@YES forKey:@"_running"];
        [delegate setValue:@YES forKey:@"_visibilityEventsEnabled"];
        [delegate setValue:@(VIVA_WINDOW_TITLED) forKey:@"_windowMode"];
        [delegate setValue:@1 forKey:@"_callbackHandle"];

        // 2. Dropped-frame recovery when Go renders while native still judges the window invisible.
        window->_stubVisible = YES;
        window->_stubMiniaturized = NO;
        window->_stubActiveSpace = NO;
        window->_stubKeyWindow = NO;
        window->_stubOcclusion = 0;
        [view resetCounters];
        [view resetRenderState];
        assert(![view isDrawDeferred]);
        [view render];
        assert(view->_renderedFrames == 0);
        assert(view->_mainTakeCalls == 0);
        assert([view isDrawDeferred]);
        assert(![view hasRetryTimer]);

        window->_stubKeyWindow = YES;
        window->_stubOcclusion = NSWindowOcclusionStateVisible;
        visibilityCallbackCount = 0;
        lastVisibilityReported = -1;
        NSNotification *becomeKeyNote = [NSNotification notificationWithName:NSWindowDidBecomeKeyNotification object:window];
        [delegate windowDidBecomeKey:becomeKeyNote];
        assert(visibilityCallbackCount == 1 && lastVisibilityReported == 1);
        assert(view->_renderedFrames == 1);
        assert(![view isDrawDeferred]);
        [stubDrawable firePresented];
        pumpRunLoop(0.02);

        // Miniaturize, deminiaturize, screen change, hideWindow and showWindow sync visibility.
        NSNotification *minNote = [NSNotification notificationWithName:NSWindowDidMiniaturizeNotification object:window];
        [window miniaturize:nil];
        [delegate windowDidMiniaturize:minNote];
        assert(lastVisibilityReported == 0);
        NSNotification *deminNote = [NSNotification notificationWithName:NSWindowDidDeminiaturizeNotification object:window];
        [window deminiaturize:nil];
        window->_stubActiveSpace = YES;
        [delegate windowDidDeminiaturize:deminNote];
        assert(lastVisibilityReported == 1);
        [delegate hideWindow];
        assert(lastVisibilityReported == 0);
        [delegate showWindow];
        assert(lastVisibilityReported == 1);

        // 3. activeSpaceChanged: and workspaceDidWake: re-check on the next run-loop turn.
        window->_stubActiveSpace = NO;
        window->_stubKeyWindow = NO;
        window->_stubOcclusion = 0;
        [view resetCounters];
        [view render];
        assert([view isDrawDeferred] && view->_renderedFrames == 0);

        NSNotification *spaceNote = [NSNotification notificationWithName:NSWorkspaceActiveSpaceDidChangeNotification object:nil];
        visibilityCallbackCount = 0;
        [delegate activeSpaceChanged:spaceNote];
        [delegate activeSpaceChanged:spaceNote]; // coalesced while _spaceVisibilityPending is YES
        assert(visibilityCallbackCount == 2 && lastVisibilityReported == 0);
        assert(view->_renderedFrames == 0);
        window->_stubActiveSpace = YES;
        window->_stubOcclusion = NSWindowOcclusionStateVisible;
        pumpRunLoop(0.03);
        assert(visibilityCallbackCount == 3 && lastVisibilityReported == 1);
        assert(view->_renderedFrames == 1);
        assert(![view isDrawDeferred]);
        [stubDrawable firePresented];
        pumpRunLoop(0.02);

        window->_stubActiveSpace = NO;
        window->_stubKeyWindow = NO;
        window->_stubOcclusion = 0;
        [view resetCounters];
        [view render];
        assert([view isDrawDeferred]);
        NSNotification *wakeNote = [NSNotification notificationWithName:NSWorkspaceScreensDidWakeNotification object:nil];
        visibilityCallbackCount = 0;
        [delegate workspaceDidWake:wakeNote];
        assert(visibilityCallbackCount == 1 && lastVisibilityReported == 0);
        window->_stubActiveSpace = YES;
        window->_stubOcclusion = NSWindowOcclusionStateVisible;
        pumpRunLoop(0.03);
        assert(visibilityCallbackCount == 2 && lastVisibilityReported == 1);
        assert(view->_renderedFrames == 1);
        [stubDrawable firePresented];
        pumpRunLoop(0.02);

        // 4. In-flight stall at 300ms arms retry timer for the remaining ~1.7s without taking a drawable.
        [view resetCounters];
        [view simulateInFlight:2 ageMilliseconds:300];
        [view render];
        assert(view->_mainTakeCalls == 0);
        assert(view->_layerNextCalls == 0);
        assert([view isDrawDeferred]);
        assert([view isRedrawAfterPresent]);
        assert([view hasRetryTimer]);
        NSTimeInterval remaining = [view retryTimerRemaining];
        assert(remaining > 1.2 && remaining <= 1.8);
        [view cancelDrawRetry];

        // 5. Stall > 2s followed by 5 consecutive renders never blocks the main thread and backs off exponentially.
        [view resetCounters];
        [view setNextStubDrawable:nil];
        [view simulateInFlight:2 ageMilliseconds:2200];
        for (int i = 0; i < 5; i++) {
            [view render];
        }
        assert(view->_mainTakeCalls == 0);
        waitUntilWorkerSettles(view);
        assert(view->_mainTakeCalls == 0);
        assert(view->_layerNextCalls == 1);
        assert([view isDrawableStalledState]);
        assert([view drawableFailureCount] == 1);
        assert([view backoffMilliseconds] == 250.0);
        assert([view hasRetryTimer]);

        // 5 more renders during the 250ms backoff window do not request any drawable on main or worker thread.
        for (int i = 0; i < 5; i++) {
            [view render];
        }
        assert(view->_mainTakeCalls == 0);
        assert(view->_layerNextCalls == 1);

        // Consecutive nil drawables double backoff up to 2000ms while staying off the main thread.
        double expectedBackoffs[4] = {500.0, 1000.0, 2000.0, 2000.0};
        for (int step = 0; step < 4; step++) {
            [view triggerRetryTimerNow];
            waitUntilWorkerSettles(view);
            assert(view->_mainTakeCalls == 0);
            assert(view->_layerNextCalls == step + 2);
            assert([view backoffMilliseconds] == expectedBackoffs[step]);
        }

        // Once a drawable returns, the deferred scene draws; main-thread pacing stays off until presented.
        [view setNextStubDrawable:stubDrawable];
        [view triggerRetryTimerNow];
        waitUntilWorkerSettles(view);
        assert(view->_mainTakeCalls == 0);
        assert(view->_renderedFrames == 1);
        assert(![view isDrawDeferred]);
        assert([view backoffMilliseconds] == 0);
        assert([view isDrawableStalledState]);

        // Pre-presentation frame still probes off the main thread (guards the 3rd spare drawable).
        [view render];
        waitUntilWorkerSettles(view);
        assert(view->_mainTakeCalls == 0);
        assert(view->_renderedFrames == 2);

        // Presentation confirms compositor recovery and restores the main-thread fast path.
        [stubDrawable firePresented];
        pumpRunLoop(0.02);
        assert(![view isDrawableStalledState]);
        [view render];
        assert(view->_mainTakeCalls == 1);
        assert(view->_renderedFrames == 3);
        [stubDrawable firePresented];
        pumpRunLoop(0.02);

        // 6. Direct main-thread nil drawable from idle state also backs off on renders 2..5.
        [view resetCounters];
        [view setNextStubDrawable:nil];
        [view simulateInFlight:0 ageMilliseconds:0];
        for (int i = 0; i < 5; i++) {
            [view render];
        }
        assert(view->_mainTakeCalls == 1);
        assert(view->_layerNextCalls == 1);
        assert([view backoffMilliseconds] == 250.0);
        [view cancelDrawRetry];

        [view detachCallbacks];
        [delegate release];
        [stubDrawable release];
        [texture release];
        [view release];
        [window release];
        printf("visibility recovery: visibility matrix, deferred hidden frame, space/wake recheck and off-thread drawable backoff ok\n");
    }
    return 0;
}
