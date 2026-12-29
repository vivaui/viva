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

// Lets the run loop go round once: AppKit reports some titlebar moves as frame
// changes a turn late, and the window is drawn only after they are handled.
static void settle(void) {
    [[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.05]];
}

static void assertCenter(NSWindow *window, CGFloat want, const char *when) {
    [window layoutIfNeeded]; // what the next display pass would do
    settle();
    CGFloat got = viva_traffic_light_center(window);
    if (fabs(got - want) > 0.01) {
        fprintf(stderr, "traffic lights centered %.2f points below the top %s, want %.2f\n", got, when, want);
        abort();
    }
}

// Every button is where the others are, at the same height.
static void assertAligned(NSWindow *window, const char *when) {
    settle();
    CGFloat first = 0;
    for (int index = 0; index < 3; index++) {
        NSButton *button = [window standardWindowButton:viva_traffic_buttons[index]];
        CGFloat y = [button convertRect:button.bounds toView:nil].origin.y;
        if (index == 0) {
            first = y;
        } else if (fabs(y - first) > 0.01) {
            fprintf(stderr, "traffic light %d is at y=%.2f, the close button at %.2f %s\n", index, y, first, when);
            abort();
        }
    }
}

static void assertSystemTitlebarUpdates(CGFloat scale) {
    NSWindow *window = customTitlebarWindow(800, 600);
    VivaAppDelegate *delegate = [VivaAppDelegate alloc];
    [delegate setValue:window forKey:@"_window"];
    [delegate setValue:@36 forKey:@"_titlebarHeight"];
    [delegate setValue:@(scale) forKey:@"_trafficLightScale"];
    [delegate setValue:@(VIVA_WINDOW_CUSTOM_TITLEBAR) forKey:@"_windowMode"];
    window.delegate = delegate;
    [delegate keepTrafficLightsCentered];
    CGFloat centers[3];
    for (int index = 0; index < 3; index++) {
        centers[index] = NSMidX([window standardWindowButton:viva_traffic_buttons[index]].frame);
    }
    for (int pass = 0; pass < 4; pass++) {
        // A system-initiated update (such as window sharing) bypasses
        // setWindowTitle:. Native title changes exercise the same AppKit
        // button layout using public APIs. A burst also exercises coalescing.
        for (int update = 0; update < 8; update++) {
            window.title = [NSString stringWithFormat:@"system update %d/%d", pass, update];
        }
        assertAligned(window, "after a system titlebar update");
        assertCenter(window, 18, "after a system titlebar update");
        for (int index = 0; index < 3; index++) {
            NSButton *button = [window standardWindowButton:viva_traffic_buttons[index]];
            NSRect rect = [button convertRect:button.bounds toView:nil];
            // AppKit owns horizontal spacing and may reset a scaled button's
            // x origin on its first layout. Subsequent updates must not drift.
            if (pass == 0 && scale > 0) {
                centers[index] = NSMidX(button.frame);
            }
            if (fabs(NSMidX(button.frame) - centers[index]) >= 0.01) {
                fprintf(stderr, "scale %.2f pass %d button %d center x %.2f, want %.2f, frame %s bounds %s\n",
                    scale, pass, index, NSMidX(button.frame), centers[index],
                    NSStringFromRect(button.frame).UTF8String, NSStringFromRect(button.bounds).UTF8String);
                abort();
            }
            assert(NSMinX(rect) >= 0 && NSMaxX(rect) <= NSWidth(window.frame));
            assert(NSMinY(rect) >= 0 && NSMaxY(rect) <= NSHeight(window.frame));
            assert(fabs(NSWidth(button.frame) / NSWidth(button.bounds) - (scale > 0 ? scale : 1)) < 0.01);
        }
    }
    window.delegate = nil;
    [delegate release];
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];

        // A strip no taller than the system's leaves the traffic lights alone.
        NSWindow *window = customTitlebarWindow(800, 600);
        CGFloat system = viva_traffic_light_center(window);
        assert(system > 0);
        viva_place_traffic_lights(window, VIVA_DEFAULT_TITLEBAR_HEIGHT, 0);
        assertCenter(window, system, "in a strip of the system's height");
        viva_place_traffic_lights(window, 20, 0);
        assertCenter(window, system, "in a strip shorter than the system's");

        // A taller strip centers them in it, and placing again changes nothing.
        viva_place_traffic_lights(window, 36, 0);
        assertCenter(window, 18, "in a 36 point strip");
        assertAligned(window, "in a 36 point strip");
        assert(fabs(NSHeight(viva_titlebar_container(window).frame) - 36) < 0.01);
        NSRect container = viva_titlebar_container(window).frame;
        viva_place_traffic_lights(window, 36, 0);
        assert(NSEqualRects(container, viva_titlebar_container(window).frame));
        viva_place_traffic_lights(window, 44, 0);
        assertCenter(window, 22, "in a 44 point strip");

        // Shrinking preserves centers and drawing bounds, and never compounds.
        NSButton *close = [window standardWindowButton:NSWindowCloseButton];
        NSSize originalSize = close.bounds.size;
        CGFloat originalCenterX = NSMidX(close.frame);
        const CGFloat compactScale = 0.9;
        viva_place_traffic_lights(window, 44, compactScale);
        assert(fabs(NSWidth(close.frame) - originalSize.width * compactScale) < 0.01);
        assert(fabs(NSMidX(close.frame) - originalCenterX) < 0.01);
        assert(NSEqualSizes(close.bounds.size, originalSize));
        viva_place_traffic_lights(window, 44, compactScale);
        assert(fabs(NSWidth(close.frame) - originalSize.width * compactScale) < 0.01);
        assertCenter(window, 22, "after shrinking the native buttons");

        // A strip of the system's height needs no placement, but the scale
        // still shrinks the buttons around their original centers.
        window = customTitlebarWindow(800, 600);
        NSButton *systemClose = [window standardWindowButton:NSWindowCloseButton];
        NSSize systemSize = systemClose.bounds.size;
        CGFloat systemCenterX = NSMidX(systemClose.frame);
        CGFloat systemCenterY = NSMidY(systemClose.frame);
        viva_place_traffic_lights(window, VIVA_DEFAULT_TITLEBAR_HEIGHT, compactScale);
        assert(fabs(NSWidth(systemClose.frame) - systemSize.width * compactScale) < 0.01);
        assert(fabs(NSMidX(systemClose.frame) - systemCenterX) < 0.01);
        assert(fabs(NSMidY(systemClose.frame) - systemCenterY) < 0.01);
        assert(NSEqualSizes(systemClose.bounds.size, systemSize));
        viva_place_traffic_lights(window, VIVA_DEFAULT_TITLEBAR_HEIGHT, compactScale);
        assert(fabs(NSWidth(systemClose.frame) - systemSize.width * compactScale) < 0.01);

        // AppKit puts the buttons back whenever it lays the titlebar out, a
        // resize being one; the delegate puts them back in the same pass.
        window = customTitlebarWindow(800, 600);
        VivaAppDelegate *delegate = [VivaAppDelegate alloc];
        [delegate setValue:window forKey:@"_window"];
        [delegate setValue:[NSNumber numberWithDouble:36] forKey:@"_titlebarHeight"];
        [delegate setValue:[NSNumber numberWithInt:VIVA_WINDOW_CUSTOM_TITLEBAR] forKey:@"_windowMode"];
        window.delegate = delegate;
        [delegate performSelector:@selector(keepTrafficLightsCentered)];
        assertCenter(window, 18, "once the delegate keeps them centered");
        // Changing scale after observers are installed must not reenter while
        // frame and drawing bounds are temporarily out of sync.
        [delegate setValue:[NSNumber numberWithDouble:compactScale] forKey:@"_trafficLightScale"];
        [delegate performSelector:@selector(keepTrafficLightsCentered)];
        assertCenter(window, 18, "after scaling with active frame observers");
        NSButton *scaledClose = [window standardWindowButton:NSWindowCloseButton];
        assert(fabs(NSWidth(scaledClose.frame) / NSWidth(scaledClose.bounds) - compactScale) < 0.01);

        [window setFrame:NSMakeRect(0, 85, 1000, 700) display:NO];
        assertCenter(window, 18, "after the window grew");
        assertAligned(window, "after the window grew");
        [window setFrame:NSMakeRect(0, 85, 500, 400) display:NO];
        assertCenter(window, 18, "after the window shrank");
        window.titlebarAppearsTransparent = NO;
        window.titlebarAppearsTransparent = YES;
        assertCenter(window, 18, "after the titlebar was restyled");
        // A new title lays the titlebar out too, and AppKit moves the zoom
        // button back without reporting it as a frame change.
        [delegate setWindowTitle:@"project"];
        assertCenter(window, 18, "after the title changed");
        assertAligned(window, "after the title changed");
        [delegate setWindowTitle:@"project - file"];
        assertAligned(window, "after the title changed again");
        assert(fabs(NSWidth(scaledClose.frame) / NSWidth(scaledClose.bounds) - compactScale) < 0.01);

        NSRect before = window.frame;
        viva_view_hide_traffic_lights(window.contentView, 1);
        [delegate setWindowTitle:@"Hidden controls"];
        settle();
        for (int i = 0; i < 3; i++) {
            assert([window standardWindowButton:viva_traffic_buttons[i]].hidden);
        }
        viva_view_hide_traffic_lights(window.contentView, 0);
        assertCenter(window, 18, "after revealing the controls");
        for (int i = 0; i < 3; i++) {
            assert(![window standardWindowButton:viva_traffic_buttons[i]].hidden);
        }
        assert(NSEqualRects(window.frame, before));

        [delegate setAlwaysOnTop:YES];
        assert(window.level == NSFloatingWindowLevel);
        [delegate setAlwaysOnTop:NO];
        assert(window.level == NSNormalWindowLevel);
        [delegate release];

        assertSystemTitlebarUpdates(0);
        assertSystemTitlebarUpdates(compactScale);

        // A window with no traffic lights to move is left alone.
        viva_place_traffic_lights(nil, 36, 0);
        printf("traffic lights: ok (system center %.1f, strip 36 -> 18, strip 44 -> 22)\n", system);
    }
    return 0;
}

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
