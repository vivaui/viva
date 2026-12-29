#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>
#include <math.h>

// The callbacks native.m reports to Go; this test listens to none of them.
void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
int resizeReports;
double resizeWidth;
double resizeHeight;
int resizeLive;
void vivaViewResized(uintptr_t handle, void *view, double width, double height, double scale, int live) {
    (void)scale;
    resizeReports++;
    resizeWidth = width;
    resizeHeight = height;
    resizeLive = live;
}
void vivaRedrawRequested(uintptr_t handle, void *view) {}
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
void vivaCPUSurfaceLost(uintptr_t handle, void *view) {}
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

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        assert(device != nil);

        VivaMetalView *view = [[VivaMetalView alloc]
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
       resizeEventsEnabled:YES
         keyEventsEnabled:NO
      scrollEventsEnabled:NO
               windowMode:0
           callbackHandle:1
               clearColor:(MTLClearColor){0, 0, 0, 1}];
        assert(view != nil);

        // A window manager animates a geometry change in many steps. Reporting
        // each step means a layout pass and a draw per step; the report belongs
        // to the run loop, once, for the size the window stops at.
        [view setFrameSize:NSMakeSize(400, 300)];
        [view setFrameSize:NSMakeSize(520, 360)];
        [view setFrameSize:NSMakeSize(640, 480)];
        assert(resizeReports == 0);
        [view reportPendingResize];
        assert(resizeReports == 1);
        assert(resizeWidth == 640 && resizeHeight == 480);
        assert(resizeLive == 0);

        // The same size is not reported again.
        [view setFrameSize:NSMakeSize(640, 480)];
        assert(resizeReports == 1);

        // A live resize is reported inside the pass that changes the bounds,
        // because its frame has to land in the same transaction.
        [view beginLiveResizeRelaxation];
        [view setFrameSize:NSMakeSize(800, 600)];
        assert(resizeReports == 2 && resizeWidth == 800 && resizeHeight == 600);
        assert(resizeLive == 1);
        [view endLiveResizeRelaxation];

        // From macOS 26 a window manager's animated resize runs inside a live
        // resize session as well (t8y2/motty#2176). With no mouse button held it
        // is not the user dragging an edge, so its steps keep the coalesced
        // report instead of each laying out and waiting for its frame.
        if (([NSEvent pressedMouseButtons] & 1) == 0) {
            NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 800, 600)
                                                           styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskResizable
                                                             backing:NSBackingStoreBuffered
                                                               defer:YES];
            window.contentView = view;
            VivaAppDelegate *delegate = [[VivaAppDelegate alloc] init];
            [delegate setValue:window forKey:@"_window"];
            NSNotification *started = [NSNotification notificationWithName:NSWindowWillStartLiveResizeNotification object:window];
            [delegate windowWillStartLiveResize:started];
            // Moving into a window reports the size once; count from there.
            int before = resizeReports;
            [view setFrameSize:NSMakeSize(900, 640)];
            [view setFrameSize:NSMakeSize(960, 700)];
            assert(resizeReports == before);
            [view reportPendingResize];
            assert(resizeReports == before + 1 && resizeWidth == 960 && resizeHeight == 700);
            assert(resizeLive == 0);
            [delegate windowDidEndLiveResize:[NSNotification notificationWithName:NSWindowDidEndLiveResizeNotification object:window]];
        }

        printf("resize report: 3 animated steps became 1 report, live reported at once\n");
        [view release];
    }
    return 0;
}

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
