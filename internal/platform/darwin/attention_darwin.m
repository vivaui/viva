//go:build !ios

#include "attention_darwin.h"

#import <Cocoa/Cocoa.h>
#include <dispatch/dispatch.h>

void viva_application_request_attention(void) {
    void (^work)(void) = ^{
        @autoreleasepool {
            /* The informational request bounces the tile once. AppKit ignores
             * it while the application is active, which is the window's own
             * state to report; the Dock tile belongs to the application, not
             * to one window. */
            [NSApp requestUserAttention:NSInformationalRequest];
        }
    };
    if ([NSThread isMainThread]) {
        work();
    } else {
        /* The public API may be called from any goroutine; AppKit may not. */
        dispatch_async(dispatch_get_main_queue(), work);
    }
}
