//go:build !ios

#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include <math.h>
#include "native.h"

#define VIVA_WINDOW_BORDER_CORNER_RADIUS 10.0

static CGFloat viva_border_component(double value) {
    return fmin(1, fmax(0, value));
}

/* The radius of the window mask the content view is clipped to. A border
 * drawn with a smaller radius sits outside that mask at the corners and is
 * cut away there; macOS 26 and later use a larger, style-dependent radius. */
static CGFloat viva_window_border_corner_radius(NSView *nativeView) {
    NSWindow *window = nativeView.window;
    if (window == nil) {
        return VIVA_WINDOW_BORDER_CORNER_RADIUS;
    }
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 270000
    if (@available(macOS 27.0, *)) {
        NSView *container = window.contentView;
        NSViewCornerRadii *radii = container.effectiveCornerRadii;
        if (radii == nil && container.superview != nil) {
            radii = container.superview.effectiveCornerRadii;
        }
        if (radii != nil) {
            CGFloat radius = fmax(fmax(radii.topLeft, radii.topRight), fmax(radii.bottomLeft, radii.bottomRight));
            if (isfinite(radius) && radius >= 0) {
                return radius;
            }
        }
    }
#endif
    /* Before macOS 27 AppKit has no public corner radius accessor;
     * -[NSWindow _cornerRadius] is what its corner mask is built from. */
    SEL selector = NSSelectorFromString(@"_cornerRadius");
    if ([window respondsToSelector:selector]) {
        CGFloat (*read)(id, SEL) = (CGFloat (*)(id, SEL))[window methodForSelector:selector];
        if (read != NULL) {
            CGFloat radius = read(window, selector);
            if (isfinite(radius) && radius > 0) {
                return radius;
            }
        }
    }
    return VIVA_WINDOW_BORDER_CORNER_RADIUS;
}

int viva_view_set_window_border_color(void *view, double red, double green, double blue,
                                      double alpha, int visible) {
    if (view == NULL) {
        return 1;
    }
    NSView *nativeView = (NSView *)view;
    CALayer *layer = nativeView.layer;
    if (layer == nil) {
        return 1;
    }
    if (!isfinite(red) || !isfinite(green) || !isfinite(blue) || !isfinite(alpha)) {
        return 3;
    }

    CGFloat components[] = {
        viva_border_component(red),
        viva_border_component(green),
        viva_border_component(blue),
        viva_border_component(alpha),
    };
    CGColorSpaceRef colorSpace = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    if (colorSpace == NULL) {
        return 2;
    }
    CGColorRef color = CGColorCreate(colorSpace, components);
    CGColorSpaceRelease(colorSpace);
    if (color == NULL) {
        return 2;
    }

    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    layer.cornerRadius = viva_window_border_corner_radius(nativeView);
    layer.borderColor = color;
    layer.borderWidth = visible && components[3] >= 1 ? 1 : 0;
    [CATransaction commit];
    CGColorRelease(color);
    return 0;
}
