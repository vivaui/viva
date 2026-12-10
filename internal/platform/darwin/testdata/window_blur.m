#import <AppKit/AppKit.h>
#include "../native.h"
#include <assert.h>
#include <math.h>

static CGFloat backgroundColorAlpha(NSWindow *window) {
    NSColor *color = [window.backgroundColor colorUsingColorSpace:[NSColorSpace sRGBColorSpace]];
    assert(color != nil);
    return color.alphaComponent;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 200, 200)
                                                       styleMask:NSWindowStyleMaskTitled
                                                         backing:NSBackingStoreBuffered
                                                           defer:NO];
        window.opaque = NO;
        window.backgroundColor = [NSColor clearColor];
        assert(backgroundColorAlpha(window) == 0.0);

        // Turning the blur on gives the window a near-transparent background so
        // AppKit keeps clipping the backdrop to the rounded corners.
        viva_window_blur_apply_background((void *)window, 20);
        CGFloat on = backgroundColorAlpha(window);
        assert(on > 0.0 && on < 0.01);

        // Changing the radius while the blur stays on keeps the same background.
        viva_window_blur_apply_background((void *)window, 60);
        assert(fabs(backgroundColorAlpha(window) - on) < 1e-9);

        // Turning it off restores the fully clear background exactly.
        viva_window_blur_apply_background((void *)window, 0);
        assert(backgroundColorAlpha(window) == 0.0);

        // A window whose background already clips the blur (any alpha) is left
        // untouched, and turning the blur off must not rewrite it either.
        window.backgroundColor = [NSColor colorWithSRGBRed:0.2 green:0.3 blue:0.4 alpha:0.5];
        viva_window_blur_apply_background((void *)window, 20);
        assert(fabs(backgroundColorAlpha(window) - 0.5) < 1e-6);
        viva_window_blur_apply_background((void *)window, 0);
        assert(fabs(backgroundColorAlpha(window) - 0.5) < 1e-6);

        [window release];
    }
    return 0;
}
