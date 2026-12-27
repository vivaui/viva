#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include "../native.h"
#include <assert.h>
#include <math.h>

static CGFloat expectedCornerRadius(NSWindow *window, NSView *view) {
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 270000
    if (@available(macOS 27.0, *)) {
        NSViewCornerRadii *radii = view.effectiveCornerRadii;
        if (radii != nil) {
            return fmax(fmax(radii.topLeft, radii.topRight), fmax(radii.bottomLeft, radii.bottomRight));
        }
    }
#endif
    SEL selector = NSSelectorFromString(@"_cornerRadius");
    if ([window respondsToSelector:selector]) {
        CGFloat (*read)(id, SEL) = (CGFloat (*)(id, SEL))[window methodForSelector:selector];
        if (read != NULL) {
            return read(window, selector);
        }
    }
    return 10.0;
}

static void checkColor(CALayer *layer, CGFloat red, CGFloat green, CGFloat blue, CGFloat alpha) {
    CGColorRef color = layer.borderColor;
    assert(color != NULL);
    assert(CGColorGetNumberOfComponents(color) == 4);
    const CGFloat *components = CGColorGetComponents(color);
    assert(fabs(components[0] - red) < 0.001);
    assert(fabs(components[1] - green) < 0.001);
    assert(fabs(components[2] - blue) < 0.001);
    assert(fabs(components[3] - alpha) < 0.001);
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSView *view = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
        view.wantsLayer = YES;
        CALayer *layer = view.layer;
        assert(layer != nil);
        assert(layer.borderWidth == 0);

        assert(viva_view_set_window_border_color(view, 0.2, 0.4, 0.6, 1, 1) == 0);
        assert(layer.borderWidth > 0);
        assert(layer.cornerRadius > 0);
        checkColor(layer, 0.2, 0.4, 0.6, 1);

        assert(viva_view_set_window_border_color(view, 0.2, 0.4, 0.6, 1, 0) == 0);
        assert(layer.borderWidth == 0);
        assert(viva_view_set_window_border_color(view, 0.2, 0.4, 0.6, 1, 1) == 0);
        assert(layer.borderWidth > 0);

        assert(viva_view_set_window_border_color(view, 0.2, 0.4, 0.6, 0.5, 1) == 0);
        assert(layer.borderWidth == 0);
        checkColor(layer, 0.2, 0.4, 0.6, 0.5);
        assert(viva_view_set_window_border_color(view, 2, -1, 0.6, 1, 1) == 0);
        checkColor(layer, 1, 0, 0.6, 1);
        assert(viva_view_set_window_border_color(view, NAN, 0.4, 0.6, 1, 1) == 3);
        checkColor(layer, 1, 0, 0.6, 1);
        [view release];

        NSWindow *window = [[NSWindow alloc]
            initWithContentRect:NSMakeRect(0, 0, 200, 150)
                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
                                NSWindowStyleMaskResizable | NSWindowStyleMaskFullSizeContentView
                        backing:NSBackingStoreBuffered
                          defer:NO];
        window.titlebarAppearsTransparent = YES;
        window.titleVisibility = NSWindowTitleHidden;
        NSView *framed = window.contentView;
        framed.wantsLayer = YES;
        assert(viva_view_set_window_border_color(framed, 0.2, 0.4, 0.6, 1, 1) == 0);
        CGFloat windowRadius = expectedCornerRadius(window, framed);
        assert(windowRadius > 0);
        assert(fabs(framed.layer.cornerRadius - windowRadius) < 0.001);
        [window close];
    }
    return 0;
}
