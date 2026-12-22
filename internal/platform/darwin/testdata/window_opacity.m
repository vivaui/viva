#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>

void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
#include "window_test_callbacks.h"

@interface OpacityBackground : NSView
@end

@implementation OpacityBackground
- (BOOL)isOpaque { return YES; }
@end

static VivaMetalView *makeViewWithDevice(int mode, double alpha, id<MTLDevice> device) {
    return [[VivaMetalView alloc]
        initWithFrame:NSMakeRect(0, 0, 160, 100)
        device:device commandQueue:nil rectanglePipeline:nil rectangleBuffer:nil
        rectangleCount:0 rectangleClips:NULL textPipeline:nil textLabels:NULL
        textLabelCount:0 accessibility:NULL accessibilityCount:0
        textInput:(viva_text_input_config){0}
        dynamicTextInputEnabled:NO pointerEventsEnabled:NO resizeEventsEnabled:NO
        keyEventsEnabled:NO scrollEventsEnabled:NO windowMode:mode callbackHandle:0
        clearColor:MTLClearColorMake(0, 0, 0, alpha)];
}

static VivaMetalView *makeView(int mode, double alpha) {
    return makeViewWithDevice(mode, alpha, nil);
}

static void check(int mode, double alpha) {
    OpacityBackground *background = [[OpacityBackground alloc] initWithFrame:NSMakeRect(0, 0, 160, 100)];
    VivaMetalView *view = makeView(mode, alpha);
    assert(view != nil);
    [background addSubview:view];
    BOOL expected = alpha >= 1 && mode != VIVA_WINDOW_PANEL &&
        mode != VIVA_WINDOW_PREVIEW && mode != VIVA_WINDOW_NOTIFICATION;
    if (view.isOpaque != expected || view.opaqueAncestor != (expected ? view : background)) {
        fprintf(stderr, "mode=%d alpha=%.2f viewOpaque=%d layerOpaque=%d selfOpaqueAncestor=%d expected=%d\n",
            mode, alpha, view.isOpaque, view.layer.isOpaque, view.opaqueAncestor == view, expected);
        abort();
    }
    if (view.mouseDownCanMoveWindow) {
        fprintf(stderr, "mode=%d alpha=%.2f: a press in the view would move the window\n", mode, alpha);
        abort();
    }
    [view removeFromSuperview];
    [view release];
    [background release];
}

static void checkDynamicComposition(id<MTLDevice> device) {
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 160, 100)
                                                   styleMask:NSWindowStyleMaskTitled
                                                     backing:NSBackingStoreBuffered defer:NO];
    VivaMetalView *view = makeViewWithDevice(VIVA_WINDOW_CUSTOM_TITLEBAR, 1.0, device);
    assert(view != nil);
    window.contentView = view;
    viva_view_set_clear_composition(view, 0.2, 0.3, 0.4, 1.0);
    assert(window.opaque && window.hasShadow && view.isOpaque && view.layer.isOpaque);
    assert(window.backgroundColor.alphaComponent == 1.0);

    viva_view_set_clear_composition(view, 0.0, 0.0, 0.0, 0.0);
    assert(!window.opaque && !window.hasShadow && !view.isOpaque && !view.layer.isOpaque);
    assert(window.backgroundColor.alphaComponent == 0.0);
    viva_window_blur_apply_background(window, 25);
    assert(window.backgroundColor.alphaComponent > 0.0);

    viva_view_set_clear_composition(view, 0.2, 0.3, 0.4, 1.0);
    viva_window_blur_apply_background(window, 0);
    assert(window.opaque && window.hasShadow && view.isOpaque && view.layer.isOpaque);
    assert(window.backgroundColor.alphaComponent == 1.0);
    assert(window.contentView == view);
    assert(!window.isVisible);
    [view release];
    [window release];
}

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        const int modes[] = {
            VIVA_WINDOW_TITLED, VIVA_WINDOW_CUSTOM_TITLEBAR, VIVA_WINDOW_FRAMELESS,
            VIVA_WINDOW_PANEL, VIVA_WINDOW_PREVIEW, VIVA_WINDOW_NOTIFICATION
        };
        const double alphas[] = {0, 0.35, 1};
        for (size_t mode = 0; mode < sizeof(modes) / sizeof(modes[0]); mode++) {
            for (size_t alpha = 0; alpha < sizeof(alphas) / sizeof(alphas[0]); alpha++) {
                check(modes[mode], alphas[alpha]);
            }
        }
        checkDynamicComposition(nil);
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        if (device != nil) {
            checkDynamicComposition(device);
            [device release];
        }
        if (argc == 2 && strcmp(argv[1], "--benchmark") == 0) {
            VivaMetalView *view = makeView(VIVA_WINDOW_CUSTOM_TITLEBAR, 0.35);
            const NSUInteger iterations = 1000000;
            volatile NSUInteger opaqueCount = 0;
            uint64_t start = mach_continuous_time();
            for (NSUInteger index = 0; index < iterations; index++) {
                opaqueCount += view.isOpaque;
            }
            double elapsed = viva_elapsed_milliseconds(start, mach_continuous_time());
            assert(opaqueCount == 0);
            printf("%.3f ns/query\n", elapsed * 1000000 / iterations);
            [view release];
        }
        puts("PASS: transparent views preserve the opaque ancestor behind them");
    }
    return 0;
}
