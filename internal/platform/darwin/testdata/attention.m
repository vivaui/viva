#import <Cocoa/Cocoa.h>

#include "../attention_darwin.h"

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        viva_application_request_attention();
    }
    return 0;
}
