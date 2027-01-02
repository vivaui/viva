#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>
#include <math.h>

// The callbacks native.m reports to Go. This test reads only the resize one.
void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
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

static int resize_events;
static double resize_width, resize_height, resize_scale;

void vivaViewResized(uintptr_t handle, void *view, double width, double height, double scale, int live) {
    (void)handle;
    (void)view;
    resize_events++;
    resize_width = width;
    resize_height = height;
    resize_scale = scale;
}

static void deliverQueuedResize(VivaMetalView *view) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2.0];
    NSEvent *event = [[NSApplication sharedApplication]
        nextEventMatchingMask:NSEventMaskApplicationDefined
                    untilDate:deadline
                       inMode:NSDefaultRunLoopMode
                      dequeue:YES];
    assert(event != nil);
    assert(event.type == NSEventTypeApplicationDefined && event.subtype == VIVA_RESIZE_EVENT);
    assert(event.data1 == 42);
    [view reportPendingResize];
}

static VivaMetalView *metalView(NSRect frame, id<MTLDevice> device) {
    return [[VivaMetalView alloc]
        initWithFrame:frame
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
    resizeEventsEnabled:YES
      keyEventsEnabled:NO
   scrollEventsEnabled:NO
           windowMode:VIVA_WINDOW_FRAMELESS
       callbackHandle:42
           clearColor:(MTLClearColor){0, 0, 0, 1}];
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        assert(device != nil);

        NSWindow *window = [[NSWindow alloc]
            initWithContentRect:NSMakeRect(200, 200, 320, 240)
                      styleMask:NSWindowStyleMaskTitled
                        backing:NSBackingStoreBuffered
                          defer:NO];
        assert(window != nil);

        VivaMetalView *view = metalView(NSMakeRect(0, 0, 320, 240), device);
        assert(view != nil);
        window.contentView = view;
        assert(view.window == window);

        NSScreen *screen = window.screen ?: NSScreen.mainScreen;
        assert(screen != nil);
        CGFloat expected = MAX(screen.backingScaleFactor, 1.0);

        // The frame the application painted before the window existed carries no
        // scale; the window reports the size and scale it really has before its
        // first draw. This is the open path, run directly.
        // Entering the window reports the scale once (see viewDidChangeBackingProperties).
        resize_events = 0;
        [view reportSize];
        assert(resize_events == 1);
        assert(fabs(resize_width - 320) < 0.5 && fabs(resize_height - 240) < 0.5);
        assert(fabs(resize_scale - expected) < 0.001);

        // A resize carries the display scale with the new size, so cells and
        // icons are rounded for the display they land on.
        [view setFrameSize:NSMakeSize(400, 300)];
        deliverQueuedResize(view);
        assert(resize_events == 2);
        assert(fabs(resize_width - 400) < 0.5 && fabs(resize_height - 300) < 0.5);
        assert(fabs(resize_scale - expected) < 0.001);

        // Moving to a display of another scale changes no size, so the backing
        // properties report the same size at the scale again to repaint for it.
        [view viewDidChangeBackingProperties];
        assert(resize_events == 3);
        assert(fabs(resize_width - 400) < 0.5 && fabs(resize_height - 300) < 0.5);
        assert(fabs(resize_scale - expected) < 0.001);

        printf("resize scale: %d events at %.1fx, last %.0fx%.0f\n",
               resize_events, resize_scale, resize_width, resize_height);
        [view release];
        [window release];
    }
    return 0;
}

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
