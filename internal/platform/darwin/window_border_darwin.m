//go:build !ios

#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include <math.h>
#include "native.h"

#define VIVA_WINDOW_BORDER_CORNER_RADIUS 10.0

static CGFloat viva_border_component(double value) {
    return fmin(1, fmax(0, value));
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
    layer.cornerRadius = VIVA_WINDOW_BORDER_CORNER_RADIUS;
    layer.borderColor = color;
    layer.borderWidth = visible && components[3] >= 1 ? 1 : 0;
    [CATransaction commit];
    CGColorRelease(color);
    return 0;
}
