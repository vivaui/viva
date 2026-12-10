//go:build !ios

#import <Cocoa/Cocoa.h>
#include "recent_documents_darwin.h"

static int viva_note_recent_document(id controller, const char *path) {
    NSString *value = path != NULL ? [NSString stringWithUTF8String:path] : nil;
    if (value == nil) { return 0; }
    NSURL *url = [NSURL fileURLWithPath:value];
    [controller noteNewRecentDocumentURL:url];
    return 1;
}

int viva_add_recent_document(const char *path) {
    __block int accepted = 0;
    void (^work)(void) = ^{
        @autoreleasepool {
            accepted = viva_note_recent_document(NSDocumentController.sharedDocumentController, path);
        }
    };
    if ([NSThread isMainThread]) { work(); }
    else { dispatch_sync(dispatch_get_main_queue(), work); }
    return accepted;
}
