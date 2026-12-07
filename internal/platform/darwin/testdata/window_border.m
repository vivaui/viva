#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include "../native.h"
#include <assert.h>
#include <math.h>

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
    }
    return 0;
}
