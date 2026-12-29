#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>
#include <unistd.h>

static int quitRequestedCalls;
static int handleQuitRequest;
static int closedCalls;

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
int vivaApplicationReopenRequested(void) { return 0; }
int vivaWindowReopenRequested(uintptr_t handle, void *view) { return 0; }
int vivaFileDropEvent(uintptr_t handle, void *view, int phase, double x, double y, const char *paths, size_t length) { return 0; }
void vivaScrollEvent(uintptr_t handle, void *view, double deltaX, double deltaY, double x, double y, int modifiers, int precise) {}
void vivaPinchEvent(uintptr_t handle, void *view, int phase, double scale, double delta, double x, double y, int modifiers) {}
void vivaCloseRequested(uintptr_t handle, void *view) {}
void vivaFrameChanged(uintptr_t handle, void *view, double x, double y, double width, double height) {}
void vivaWindowMinimized(uintptr_t handle, void *view, int minimized) {}
void vivaWindowOccluded(uintptr_t handle, void *view, int visible) {}
void vivaWindowFullscreen(uintptr_t handle, void *view, int fullscreen) {}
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

int vivaApplicationQuitRequested(void) {
    quitRequestedCalls++;
    return handleQuitRequest;
}

void vivaWindowClosed(uintptr_t handle) {
    assert(handle == 1);
    closedCalls++;
}

static VivaAppDelegate *makeTestWindowDelegate(void) {
    NSWindow *window = [[NSWindow alloc]
        initWithContentRect:NSMakeRect(0, 0, 320, 200)
                  styleMask:NSWindowStyleMaskTitled
                    backing:NSBackingStoreBuffered
                      defer:NO];
    window.releasedWhenClosed = NO;
    VivaAppDelegate *delegate = [[VivaAppDelegate alloc] init];
    window.delegate = delegate;
    [delegate setValue:window forKey:@"_window"];
    [delegate setValue:@YES forKey:@"_running"];
    [delegate setValue:@1 forKey:@"_callbackHandle"];
    [window release];
    return delegate;
}

int main(void) {
    @autoreleasepool {
        assert(viva_application_begin() == 0);
        // Demoting a regular app discards the Dock tile that Launch Services
        // created. A correct NSApp.applicationIconImage alone cannot detect it.
        if ([NSBundle.mainBundle.bundlePath hasSuffix:@".app"]) {
            if (NSApp.activationPolicy != NSApplicationActivationPolicyRegular) {
                fprintf(stderr, "regular app lost its Dock tile during startup\n");
                return 1;
            }
            return 0;
        }
        // A command-line executable still waits for its first window.
        assert(NSApp.activationPolicy == NSApplicationActivationPolicyAccessory);
        viva_application_become_regular();
        assert(NSApp.activationPolicy == NSApplicationActivationPolicyRegular);
        VivaAppDelegate *window = makeTestWindowDelegate();
        [viva_application_windows addObject:window];
        [window release];

        // When a quit handler intercepts the request, windows remain open and
        // the delegate waits for the application to decide.
        handleQuitRequest = 1;
        NSApplicationTerminateReply intercepted = [NSApp.delegate applicationShouldTerminate:NSApp];
        assert(intercepted == NSTerminateCancel);
        assert(quitRequestedCalls == 1);
        assert(closedCalls == 0);
        assert(viva_application_windows.count == 1);

        // Drain initial AppKit launch events so viva_application_run enters
        // nextEventMatchingMask: idle, matching a running app receiving Dock Quit.
        while ([NSApp nextEventMatchingMask:NSEventMaskAny
                                  untilDate:[NSDate dateWithTimeIntervalSinceNow:0.15]
                                     inMode:NSDefaultRunLoopMode
                                    dequeue:YES] != nil) {
        }

        // Simulate Dock Quit arriving inside nextEventMatchingMask: as a non-NSEvent
        // run-loop source callback when no OnQuitRequest handler is installed.
        handleQuitRequest = 0;
        __block uint64_t terminateDoneNs = 0;
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(50 * NSEC_PER_MSEC)),
                       dispatch_get_main_queue(), ^{
            NSApplicationTerminateReply reply = [NSApp.delegate applicationShouldTerminate:NSApp];
            assert(reply == NSTerminateCancel);
            assert(closedCalls == 1);
            assert(viva_application_windows.count == 0);
            terminateDoneNs = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
        });

        // Fail fast if viva_application_run stays blocked after all windows close.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(2 * NSEC_PER_SEC)),
                       dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
            fprintf(stderr, "viva_application_run stayed blocked after applicationShouldTerminate:\n");
            fflush(stderr);
            _exit(2);
        });

        int status = viva_application_run();
        uint64_t loopExitNs = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
        assert(status == 0);
        assert(quitRequestedCalls == 2);
        assert(closedCalls == 1);
        assert(terminateDoneNs != 0);
        double wakeMs = (double)(loopExitNs - terminateDoneNs) / 1e6;
        printf("system quit: viva_application_run exited %.2f ms after applicationShouldTerminate\n", wakeMs);
    }
    return 0;
}

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
