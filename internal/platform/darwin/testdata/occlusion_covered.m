#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"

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

// A window that another window wholly covers is still on the active space and
// still visible, so it must keep painting: a screen share, remote desktop or
// recorder still captures it. Only a hidden, minimized or off-space window
// stops. This is what keeps a remote session from freezing on a stale frame
// when the local screen is covered (t8y2/motty#2425).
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

static BOOL waitPaintVisible(NSWindow *window, BOOL want, double seconds) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:seconds];
    while (viva_window_paint_visible(window) != want && [deadline timeIntervalSinceNow] > 0) {
        pump(0.02);
    }
    return viva_window_paint_visible(window) == want;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];

        NSWindow *content = [[NSWindow alloc] initWithContentRect:NSMakeRect(320, 300, 360, 240)
                                                        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable
                                                          backing:NSBackingStoreBuffered
                                                            defer:NO];
        content.releasedWhenClosed = NO;
        content.title = @"content";
        [NSApp activateIgnoringOtherApps:YES];
        [content makeKeyAndOrderFront:nil];
        if (!waitPaintVisible(content, YES, 3.0)) {
            printf("FAIL: a shown window is not paint-visible\n");
            return 1;
        }

        // A second opaque window, slightly larger, in front of content.
        NSWindow *cover = [[NSWindow alloc] initWithContentRect:NSMakeRect(300, 280, 400, 290)
                                                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable
                                                        backing:NSBackingStoreBuffered
                                                          defer:NO];
        cover.releasedWhenClosed = NO;
        cover.title = @"cover";
        cover.backgroundColor = [NSColor blackColor];
        cover.opaque = YES;
        [cover makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
        pump(1.0);
        if (!viva_window_paint_visible(content)) {
            printf("FAIL: a covered window stopped painting\n");
            return 1;
        }

        [content orderOut:nil];
        pump(0.6);
        if (viva_window_paint_visible(content)) {
            printf("FAIL: a hidden window still paints\n");
            return 1;
        }

        [content makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
        pump(0.4);
        [content miniaturize:nil];
        NSDate *minDeadline = [NSDate dateWithTimeIntervalSinceNow:2.0];
        while (!content.isMiniaturized && [minDeadline timeIntervalSinceNow] > 0) {
            pump(0.02);
        }
        if (viva_window_paint_visible(content)) {
            printf("FAIL: a minimized window still paints\n");
            return 1;
        }

        [content close];
        [cover close];
        printf("occlusion covered: paints while only covered, stops when hidden or minimized\n");
    }
    return 0;
}
