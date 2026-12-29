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
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}

// A custom-titlebar window that is never ordered front: nothing appears on screen.
static NSWindow *customTitlebarWindow(CGFloat width, CGFloat height) {
    NSWindowStyleMask style = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                              NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable |
                              NSWindowStyleMaskFullSizeContentView;
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, width, height)
                                                   styleMask:style
                                                     backing:NSBackingStoreBuffered
                                                       defer:NO];
    window.titlebarAppearsTransparent = YES;
    window.titleVisibility = NSWindowTitleHidden;
    return window;
}

// Accessibility frames are screen coordinates. A client places the element by
// them, and a window manager reads them right after it moved the window, so the
// frame must follow a window the application has not painted again.
static void assertScreenFrame(VivaAccessibleElement *element, NSWindow *window,
                              NSRect local, const char *when) {
    NSRect want = [window convertRectToScreen:local];
    NSRect got = element.accessibilityFrame;
    if (!NSEqualRects(got, want)) {
        fprintf(stderr,
                "accessibility frame is %.0f,%.0f %.0fx%.0f %s, want %.0f,%.0f %.0fx%.0f\n",
                got.origin.x, got.origin.y, got.size.width, got.size.height, when,
                want.origin.x, want.origin.y, want.size.width, want.size.height);
        abort();
    }
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];

        NSWindow *window = customTitlebarWindow(1400, 900);
        [window setFrameOrigin:NSMakePoint(240, 140)];
        NSView *view = [window contentView];
        assert(NSEqualSizes(view.bounds.size, NSMakeSize(1400, 900)));

        // A node as the paint gives it: top-left window coordinates.
        viva_accessibility_node config;
        memset(&config, 0, sizeof(config));
        config.id = 7;
        config.role = 3; // button
        config.x = 1366;
        config.y = 4;
        config.width = 28;
        config.height = 28;
        config.label = "Settings";
        config.label_length = 8;
        viva_accessibility_rect selectionBounds[] = {
            {.x = 10, .y = 20, .width = 12, .height = 10},
            {.x = 24, .y = 20, .width = 14, .height = 10},
        };
        config.selection_valid = 1;
        config.selection_start = 8;
        config.selection_end = 10;
        config.text_length = 30;
        config.selection_bounds = selectionBounds;
        config.selection_bounds_count = 2;
        VivaAccessibleElement *element = [[VivaAccessibleElement alloc] initWithConfig:config
                                                                         windowFrame:view.bounds
                                                                             focused:NO
                                                                      callbackHandle:0
                                                                                view:view];
        // Bottom-left window coordinates, as AppKit reads the frame.
        NSRect local = NSMakeRect(1366, 900 - 4 - 28, 28, 28);
        NSRect screen = [window convertRectToScreen:local];
        if (NSEqualRects(screen, local)) {
            fprintf(stderr, "the fixture must sit away from the screen's corner\n");
            abort();
        }
        assertScreenFrame(element, window, local, "before the window moves");
        NSRect selectionLocal = NSMakeRect(10, 900 - 20 - 10, 28, 10);
        NSRect selectionScreen = [window convertRectToScreen:selectionLocal];
        NSRect selected = [element accessibilityFrameForRange:NSMakeRange(8, 2)];
        if (!NSEqualRects(selected, selectionScreen)) {
            fprintf(stderr, "selection frame is %.0f,%.0f %.0fx%.0f, want %.0f,%.0f %.0fx%.0f\n",
                    selected.origin.x, selected.origin.y, selected.size.width, selected.size.height,
                    selectionScreen.origin.x, selectionScreen.origin.y, selectionScreen.size.width, selectionScreen.size.height);
            abort();
        }

        // A window manager moves the window and reads the tree before the
        // application has painted again.
        [window setFrameOrigin:NSMakePoint(320, 210)];
        assertScreenFrame(element, window, local, "after the window moved without a repaint");
        selectionLocal = NSMakeRect(10, 900 - 20 - 10, 28, 10);
        selectionScreen = [window convertRectToScreen:selectionLocal];
        selected = [element accessibilityFrameForRange:NSMakeRange(8, 2)];
        if (!NSEqualRects(selected, selectionScreen)) {
            fprintf(stderr, "selection frame did not follow the window\n");
            abort();
        }
        [element release];

        // Without a window there is no screen space; the paint's rectangle is
        // the best answer rather than a crash.
        VivaAccessibleElement *orphan = [[VivaAccessibleElement alloc] initWithConfig:config
                                                                        windowFrame:NSMakeRect(0, 0, 1400, 900)
                                                                            focused:NO
                                                                     callbackHandle:0
                                                                               view:NULL];
        NSRect orphanFrame = orphan.accessibilityFrame;
        if (!NSEqualRects(orphanFrame, local)) {
            fprintf(stderr, "a view with no window reported %.0f,%.0f\n", orphanFrame.origin.x, orphanFrame.origin.y);
            abort();
        }
        [orphan release];
        // Exercise the real native replacement and notification paths. This
        // view needs no renderer, and is never placed on screen.
        VivaMetalView *tree = [[VivaMetalView alloc] initWithFrame:NSMakeRect(0, 0, 400, 300)];
        viva_accessibility_node nodes[3] = {config, config, config};
        for (unsigned i = 0; i < 3; i++) nodes[i].id = i + 1;
        assert(viva_view_update_accessibility(tree, nodes, 3, 0, 3, 1) == 0);
        NSArray *original = [[tree accessibilityChildren] retain];
        nodes[1].label = "Changed";
        nodes[1].label_length = 7;
        nodes[1].focused = 1;
        assert(viva_view_update_accessibility(tree, nodes+1, 1, 1, 3, 2) == 0);
        NSArray *updated = [[tree accessibilityChildren] retain];
        assert(original[0] == updated[0] && original[2] == updated[2]);
        assert(original[1] != updated[1] && [updated[1] nodeFocused]);
        assert([[updated[1] accessibilityLabel] isEqualToString:@"Changed"]);
        assert([[original[1] accessibilityLabel] isEqualToString:@"Settings"]);
        assert(viva_view_update_accessibility(tree, nodes, 1, 0, 3, 4) == 3);
        assert(viva_view_update_accessibility(tree, nodes, 1, 0, 2, 3) == 3);
        assert(viva_view_update_accessibility(tree, nodes, 1, 3, 3, 3) == 1);
        [tree setBoundsSize:NSMakeSize(400, 500)];
        assert(viva_view_update_accessibility(tree, nodes, 1, 0, 3, 3) == 3);
        assert([tree accessibilityChildren] == updated);
        assert(viva_view_update_accessibility(tree, nodes, 3, 0, 3, 3) == 0);
        assert([tree accessibilityChildren][0] != updated[0]);
        assert(viva_view_update_accessibility(tree, NULL, 0, 0, 0, 4) == 0);
        assert([tree accessibilityChildren].count == 0);
        [original release];
        [updated release];
        [tree release];

        printf("accessibility frames and selection bounds follow the window's place on screen\n");
    }
    return 0;
}
