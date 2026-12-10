//go:build !ios

#import <AppKit/AppKit.h>
#import <objc/runtime.h>
#include <math.h>
#include "native.h"

/* The background a window had before the blur replaced it, keyed per window. */
static const void *viva_window_blur_background_key = &viva_window_blur_background_key;

/* A fully clear window background makes AppKit skip the window's rounded corner
 * mask, so the window server's background blur fills the square corners of the
 * frame and a rounded window shows extra right-angle corners. While the blur is
 * on, a near-transparent background keeps the desktop visible and lets the
 * native mask clip the blur to the window's rounded shape. The exact previous
 * color is put back when the blur returns to zero, or when the window already
 * had a background that clips the blur on its own. */
void viva_window_blur_apply_background(void *windowPointer, int radius) {
    NSWindow *window = (NSWindow *)windowPointer;
    if (window == nil) {
        return;
    }
    NSColor *previous = objc_getAssociatedObject(window, viva_window_blur_background_key);
    if (radius > 0) {
        if (previous != nil || window.opaque) {
            return;
        }
        NSColor *current = window.backgroundColor;
        if (current == nil) {
            current = [NSColor clearColor];
        }
        NSColor *converted = [current colorUsingColorSpace:[NSColorSpace sRGBColorSpace]];
        CGFloat alpha = converted != nil ? converted.alphaComponent : current.alphaComponent;
        if (alpha > 0.0) {
            return;
        }
        objc_setAssociatedObject(window, viva_window_blur_background_key, current, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
        [window setBackgroundColor:[NSColor colorWithSRGBRed:1.0 green:1.0 blue:1.0 alpha:0.001]];
        return;
    }
    if (previous != nil) {
        [window setBackgroundColor:previous];
        objc_setAssociatedObject(window, viva_window_blur_background_key, nil, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
    }
}
