//go:build !ios

#import <Cocoa/Cocoa.h>
#include "recent_documents_darwin.h"

static int viva_note_recent_document_value(id controller, NSString *value) {
    if (value == nil) { return 0; }
    NSURL *url = [NSURL fileURLWithPath:value];
    [controller noteNewRecentDocumentURL:url];
    return 1;
}

static int viva_note_recent_document(id controller, const char *path) {
    NSString *value = path != NULL ? [NSString stringWithUTF8String:path] : nil;
    return viva_note_recent_document_value(controller, value);
}

static int viva_schedule_recent_document(NSString *value, void (^note)(NSString *)) {
    if (value == nil) { return 0; }
    if ([NSThread isMainThread]) {
        @autoreleasepool {
            note(value);
        }
        return 1;
    }
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            note(value);
        }
    });
    return 1;
}

int viva_add_recent_document(const char *path) {
    NSString *value = path != NULL ? [[NSString alloc] initWithUTF8String:path] : nil;
    if (value == nil) { return 0; }
    int accepted = viva_schedule_recent_document(value, ^(NSString *documentPath) {
        viva_note_recent_document_value(NSDocumentController.sharedDocumentController, documentPath);
    });
    [value release];
    return accepted;
}
