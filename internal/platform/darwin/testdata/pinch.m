#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>
#include <math.h>

static int pinch_calls;
static int pinch_phase;
static double pinch_scale;
static double pinch_delta;
static double pinch_x;
static double pinch_y;
static int pinch_modifiers;

void vivaOpenURL(const char *url) {}
void vivaOpenURLs(const char *urls, size_t length) {}
void vivaOpenFile(const char *path) {}
void vivaOpenFiles(const char *paths, size_t length) {}
int vivaApplicationQuitRequested(void) { return 0; }
int vivaApplicationReopenRequested(void) { return 0; }
int vivaFileDropEvent(uintptr_t handle, void *view, int phase, double x, double y, const char *paths, size_t length) { return 0; }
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
void vivaScrollEvent(uintptr_t handle, void *view, double deltaX, double deltaY, double x, double y, int modifiers, int precise) {}
void vivaPinchEvent(uintptr_t handle, void *view, int phase, double scale, double delta, double x, double y, int modifiers) {
    pinch_calls++;
    pinch_phase = phase;
    pinch_scale = scale;
    pinch_delta = delta;
    pinch_x = x;
    pinch_y = y;
    pinch_modifiers = modifiers;
}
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

static int near(double a, double b) {
    return fabs(a - b) < 1e-6;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        VivaMetalView *view = [[VivaMetalView alloc] initWithFrame:NSMakeRect(0, 0, 400, 300)];
        [view setValue:[NSNumber numberWithUnsignedLong:7] forKey:@"_callbackHandle"];

        // Disabled by default: no work, no callback.
        [view emitPinchPhase:1 magnification:0.0 x:100 y:120 modifiers:0];
        [view emitPinchPhase:2 magnification:0.25 x:100 y:120 modifiers:0];
        [view emitPinchPhase:3 magnification:0.0 x:100 y:120 modifiers:0];
        assert(pinch_calls == 0);

        [view setPinchEventsEnabled:YES];

        // Begin resets cumulative scale to 1.0 even if a nonzero magnification is passed.
        [view emitPinchPhase:1 magnification:0.5 x:150 y:80 modifiers:VIVA_MODIFIER_CONTROL];
        assert(pinch_calls == 1);
        assert(pinch_phase == 1);
        assert(near(pinch_scale, 1.0) && near(pinch_delta, 1.0));
        assert(near(pinch_x, 150.0) && near(pinch_y, 80.0));
        assert(pinch_modifiers == VIVA_MODIFIER_CONTROL);

        // Two positive changes accumulate multiplicatively.
        [view emitPinchPhase:2 magnification:0.25 x:160 y:90 modifiers:0];
        assert(pinch_calls == 2 && pinch_phase == 2);
        assert(near(pinch_scale, 1.25) && near(pinch_delta, 1.25));

        [view emitPinchPhase:2 magnification:0.2 x:170 y:100 modifiers:0];
        assert(pinch_calls == 3 && pinch_phase == 2);
        assert(near(pinch_scale, 1.5) && near(pinch_delta, 1.2));

        // End keeps the last scale with delta 1.0 and resets for the next gesture.
        [view emitPinchPhase:3 magnification:0.4 x:170 y:100 modifiers:0];
        assert(pinch_calls == 4 && pinch_phase == 3);
        assert(near(pinch_scale, 1.5) && near(pinch_delta, 1.0));

        // A new gesture starts back at scale 1.0.
        [view emitPinchPhase:1 magnification:0.0 x:200 y:100 modifiers:0];
        assert(pinch_calls == 5 && pinch_phase == 1 && near(pinch_scale, 1.0));

        // Huge negative magnification never produces <= 0 scale or delta.
        [view emitPinchPhase:2 magnification:-2.5 x:200 y:100 modifiers:0];
        assert(pinch_calls == 6 && pinch_phase == 2);
        assert(pinch_scale > 0.0 && pinch_delta > 0.0);

        // NaN / Inf keep scale finite and positive.
        [view emitPinchPhase:2 magnification:NAN x:200 y:100 modifiers:0];
        assert(pinch_calls == 7 && isfinite(pinch_scale) && pinch_scale > 0.0 && near(pinch_delta, 1.0));

        [view emitPinchPhase:2 magnification:INFINITY x:200 y:100 modifiers:0];
        assert(pinch_calls == 8 && isfinite(pinch_scale) && pinch_scale > 0.0 && near(pinch_delta, 1.0));

        // Unknown phase is ignored.
        [view emitPinchPhase:0 magnification:0.5 x:0 y:0 modifiers:0];
        assert(pinch_calls == 8);

        // Disabling resets state so re-enabling starts clean at 1.0.
        [view setPinchEventsEnabled:NO];
        [view setPinchEventsEnabled:YES];
        [view emitPinchPhase:3 magnification:0.0 x:0 y:0 modifiers:0];
        assert(pinch_calls == 9 && pinch_phase == 3 && near(pinch_scale, 1.0));
    }
    printf("pinch gesture: ok\n");
    return 0;
}

int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
