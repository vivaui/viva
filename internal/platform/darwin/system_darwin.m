#import <AppKit/AppKit.h>
#import <CoreServices/CoreServices.h>
#import <UserNotifications/UserNotifications.h>
#import <dispatch/dispatch.h>

#include <stdlib.h>
#include <string.h>

#include "system_darwin.h"
#include "cursor_owner_darwin.h"
#include "save_panel_darwin.h"

static const size_t viva_max_clipboard_bytes = 64u << 20;

static char *viva_copy_utf8(NSString *value) {
    if (value == nil) {
        return NULL;
    }
    const char *utf8 = value.UTF8String;
    if (utf8 == NULL) {
        return NULL;
    }
    return strdup(utf8);
}

static void viva_set_error(char **error_message, NSString *message) {
    if (error_message == NULL) {
        return;
    }
    *error_message = viva_copy_utf8(message ?: @"unknown macOS system error");
}

static NSString *viva_string(const char *value) {
    if (value == NULL) {
        return @"";
    }
    return [NSString stringWithUTF8String:value];
}

// The pasteboard has no change notification on macOS: what a clipboard viewer watches is its
// change count, so this polls it on the main queue for as long as a caller wants the news, and
// only while the application is active. Another application's copy while this one is in the
// background is found by the comparison made the moment it becomes active again, which is when
// the news can first matter to the user; a background application, or one that sits in the
// status area, wakes for nothing. The timer and the observers exist only between
// viva_system_watch_clipboard(1) and (0); an application that never asks pays nothing.
extern void vivaSystemClipboardChanged(void);

static dispatch_source_t viva_clipboard_timer = NULL;
static NSInteger viva_clipboard_count = 0;
static BOOL viva_clipboard_watching = NO;
static id viva_clipboard_became_active = nil;
static id viva_clipboard_resigned_active = nil;

static void viva_clipboard_poll(void *unused) {
    (void)unused;
    @autoreleasepool {
        NSInteger count = [NSPasteboard generalPasteboard].changeCount;
        if (count != viva_clipboard_count) {
            viva_clipboard_count = count;
            vivaSystemClipboardChanged();
        }
    }
}

static void viva_on_main_sync(dispatch_block_t operation) {
    if (NSThread.isMainThread) {
        operation();
        return;
    }
    dispatch_sync(dispatch_get_main_queue(), operation);
}

// viva_on_main_async runs operation on the main thread without waiting for it: at once when
// the caller is that thread, queued otherwise. Nothing waits on the result, so a process whose
// main thread runs no event loop (a test with a fake host) is not blocked by it.
static void viva_on_main_async(dispatch_block_t operation) {
    if (NSThread.isMainThread) {
        operation();
        return;
    }
    dispatch_async(dispatch_get_main_queue(), operation);
}

static void viva_clipboard_start_timer(void) {
    if (viva_clipboard_timer != NULL) {
        return;
    }
    viva_clipboard_timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, dispatch_get_main_queue());
    dispatch_source_set_timer(viva_clipboard_timer, dispatch_time(DISPATCH_TIME_NOW, 250 * NSEC_PER_MSEC), 250 * NSEC_PER_MSEC, 50 * NSEC_PER_MSEC);
    dispatch_source_set_event_handler_f(viva_clipboard_timer, viva_clipboard_poll);
    dispatch_resume(viva_clipboard_timer);
}

static void viva_clipboard_stop_timer(void) {
    if (viva_clipboard_timer != NULL) {
        dispatch_source_cancel(viva_clipboard_timer);
        viva_clipboard_timer = NULL;
    }
}

// viva_system_watch_clipboard starts (enable 1) or stops (0) reporting changes of the
// pasteboard. Starting twice does nothing. The watch changes on the main queue in the order
// the calls were made; a notification after a stop is dropped on the Go side, which clears its
// callback before this runs.
void viva_system_watch_clipboard(int enable) {
    viva_on_main_async(^{
        NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
        if (!enable) {
            if (!viva_clipboard_watching) {
                return;
            }
            viva_clipboard_watching = NO;
            viva_clipboard_stop_timer();
            [center removeObserver:viva_clipboard_became_active];
            [center removeObserver:viva_clipboard_resigned_active];
            [viva_clipboard_became_active release];
            [viva_clipboard_resigned_active release];
            viva_clipboard_became_active = nil;
            viva_clipboard_resigned_active = nil;
            return;
        }
        if (viva_clipboard_watching) {
            return;
        }
        viva_clipboard_watching = YES;
        viva_clipboard_count = [NSPasteboard generalPasteboard].changeCount;
        NSOperationQueue *main = [NSOperationQueue mainQueue];
        viva_clipboard_became_active = [[center addObserverForName:NSApplicationDidBecomeActiveNotification
                                                            object:nil
                                                             queue:main
                                                        usingBlock:^(NSNotification *note) {
            (void)note;
            viva_clipboard_poll(NULL);
            viva_clipboard_start_timer();
        }] retain];
        viva_clipboard_resigned_active = [[center addObserverForName:NSApplicationDidResignActiveNotification
                                                              object:nil
                                                               queue:main
                                                          usingBlock:^(NSNotification *note) {
            (void)note;
            viva_clipboard_stop_timer();
        }] retain];
        if (NSApp == nil || NSApp.active) {
            viva_clipboard_start_timer();
        }
    });
}

// viva_run_panel shows a native panel modally and then makes the window that was
// key before it key again. The panel leaves the application without a key window
// on some systems, and the first click afterwards goes to activating one instead
// of to the control under the pointer.
static NSModalResponse viva_run_panel(NSSavePanel *panel) {
    NSWindow *previous = NSApp.keyWindow;
    NSModalResponse response = [panel runModal];
    if (previous != nil && previous.visible) {
        [previous makeKeyAndOrderFront:nil];
    }
    return response;
}

static NSArray<NSString *> *viva_extensions(
    const char *const *extensions,
    size_t extension_count,
    NSString **error
) {
    if (extension_count == 0) {
        return nil;
    }
    NSMutableArray<NSString *> *values = [NSMutableArray arrayWithCapacity:extension_count];
    for (size_t index = 0; index < extension_count; index++) {
        NSString *value = viva_string(extensions[index]);
        if (value == nil) {
            if (error != NULL) {
                *error = [NSString stringWithFormat:@"file extension %zu is not valid UTF-8", index];
            }
            return nil;
        }
        [values addObject:value];
    }
    return values;
}

int viva_system_clipboard_text(char **text, char **error_message) {
    if (text == NULL) {
        viva_set_error(error_message, @"clipboard output is missing");
        return -1;
    }
    *text = NULL;
    __block int status = 0;
    __block char *result = NULL;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSPasteboard *pasteboard = NSPasteboard.generalPasteboard;
            NSString *value = [pasteboard stringForType:NSPasteboardTypeString];
            if (value == nil) {
                result = strdup("");
            } else if ([value lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > viva_max_clipboard_bytes) {
                failure = viva_copy_utf8(@"clipboard text exceeds 64 MiB");
                status = -1;
            } else {
                result = viva_copy_utf8(value);
            }
            if (status == 0 && result == NULL) {
                failure = viva_copy_utf8(@"failed to allocate clipboard text");
                status = -1;
            }
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
        return status;
    }
    *text = result;
    return 0;
}

int viva_system_set_clipboard_text(const char *text, uint32_t expected, uint32_t *sequence, char **error_message) {
    __block int status = 0;
    __block uint32_t written_sequence = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *value = viva_string(text);
            if (value == nil) {
                failure = viva_copy_utf8(@"clipboard text is not valid UTF-8");
                status = -1;
                return;
            }
            NSPasteboard *pasteboard = NSPasteboard.generalPasteboard;
            if (expected != 0 && (uint32_t)pasteboard.changeCount + 1 != expected) {
                status = 1;
                return;
            }
            // Capture the count when taking ownership, before another app can replace the data.
            NSInteger count = [pasteboard clearContents];
            if (![pasteboard setString:value forType:NSPasteboardTypeString]) {
                failure = viva_copy_utf8(@"AppKit refused clipboard text");
                status = -1;
                return;
            }
            written_sequence = (uint32_t)count + 1;
        }
    });
    if (status < 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    } else if (status == 0 && sequence != NULL) {
        *sequence = written_sequence;
    }
    return status;
}

static NSPasteboard *viva_pasteboard_named(const char *name) {
    if (name == NULL) {
        return NSPasteboard.generalPasteboard;
    }
    return [NSPasteboard pasteboardWithName:viva_string(name)];
}

uint32_t viva_system_pasteboard_sequence(const char *pasteboard) {
    __block uint32_t sequence = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            if (board != nil) {
                sequence = (uint32_t)board.changeCount + 1;
            }
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    return sequence;
}

int viva_system_pasteboard_put_sensitive_text(const char *pasteboard, const char *text, long *change_count, char **error_message) {
    if (change_count == NULL) {
        viva_set_error(error_message, @"clipboard change count output is missing");
        return -1;
    }
    *change_count = 0;
    __block int status = 0;
    __block long resulting_count = 0;
    __block char *failure = NULL;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSString *value = viva_string(text);
            if (value == nil) {
                failure = viva_copy_utf8(@"clipboard text is not valid UTF-8");
                status = -1;
                return;
            }
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            [board prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly];
            NSData *marker = [NSData data];
            BOOL ok = [board setData:marker forType:@"org.nspasteboard.ConcealedType"] &&
                [board setData:marker forType:@"org.nspasteboard.TransientType"] &&
                [board setString:value forType:NSPasteboardTypeString];
            if (!ok) {
                [board clearContents];
                failure = viva_copy_utf8(@"AppKit refused concealed clipboard text");
                status = -1;
                return;
            }
            resulting_count = (long)board.changeCount;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
        return status;
    }
    *change_count = resulting_count;
    return 0;
}

int viva_system_pasteboard_clear_if_count(const char *pasteboard, long change_count, int *cleared, char **error_message) {
    if (cleared == NULL) {
        viva_set_error(error_message, @"clipboard clear output is missing");
        return -1;
    }
    *cleared = 0;
    __block int did_clear = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            if ((long)board.changeCount == change_count) {
                [board clearContents];
                did_clear = 1;
            }
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    *cleared = did_clear;
    return 0;
}

int viva_system_pasteboard_has_type(const char *pasteboard, const char *uti) {
    if (uti == NULL) {
        return 0;
    }
    __block int present = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSString *target = viva_string(uti);
            if (target == nil) {
                return;
            }
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            present = [board.types containsObject:target] ? 1 : 0;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    return present;
}

// viva_system_pasteboard_put_html writes html as public.html beside alt as
// public.utf8-plain-text, the pair a rich copy leaves: a reader takes whichever
// flavour it knows, and a plain reader still pastes.
int viva_system_pasteboard_put_html(const char *pasteboard, const char *html, const char *alt) {
    __block char *failure = NULL;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSString *rich = viva_string(html);
            NSString *plain = viva_string(alt);
            if (rich == nil || plain == nil) {
                failure = viva_copy_utf8(@"clipboard html is not valid UTF-8");
                return;
            }
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSData *data = [rich dataUsingEncoding:NSUTF8StringEncoding];
            [board clearContents];
            if (![board setData:data forType:NSPasteboardTypeHTML]) {
                failure = viva_copy_utf8(@"AppKit refused clipboard html");
                return;
            }
            [board setString:plain forType:NSPasteboardTypeString];
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (failure != NULL) {
        free(failure);
        return -1;
    }
    return 0;
}

// viva_system_pasteboard_html reads a named pasteboard's public.html as UTF-8,
// "" when it holds none. Status: 0 html in *value, -1 failure with *error_message.
int viva_system_pasteboard_html(const char *pasteboard, char **value, char **error_message) {
    if (value == NULL) {
        viva_set_error(error_message, @"clipboard output is missing");
        return -1;
    }
    *value = NULL;
    __block int status = 0;
    __block char *result = NULL;
    __block char *failure = NULL;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSData *data = [board dataForType:NSPasteboardTypeHTML];
            if (data == nil) {
                return;
            }
            if (data.length > viva_max_clipboard_bytes) {
                failure = viva_copy_utf8(@"clipboard html exceeds 64 MiB");
                status = -1;
                return;
            }
            NSString *html = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
            if (html == nil) {
                failure = viva_copy_utf8(@"clipboard html is not valid UTF-8");
                status = -1;
                return;
            }
            result = viva_copy_utf8(html);
            if (result == NULL) {
                failure = viva_copy_utf8(@"failed to allocate clipboard html");
                status = -1;
            }
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
        return status;
    }
    if (result == NULL) {
        result = strdup("");
    }
    *value = result;
    return 0;
}

// viva_system_pasteboard_text is viva_system_clipboard_text for a named
// pasteboard, the plain flavour of the pair put_html writes.
int viva_system_pasteboard_text(const char *pasteboard, char **value, char **error_message) {
    if (value == NULL) {
        viva_set_error(error_message, @"clipboard output is missing");
        return -1;
    }
    *value = NULL;
    __block int status = 0;
    __block char *result = NULL;
    __block char *failure = NULL;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSString *text = [board stringForType:NSPasteboardTypeString];
            if (text == nil) {
                return;
            }
            if ([text lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > viva_max_clipboard_bytes) {
                failure = viva_copy_utf8(@"clipboard text exceeds 64 MiB");
                status = -1;
                return;
            }
            result = viva_copy_utf8(text);
            if (result == NULL) {
                failure = viva_copy_utf8(@"failed to allocate clipboard text");
                status = -1;
            }
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
        return status;
    }
    if (result == NULL) {
        result = strdup("");
    }
    *value = result;
    return 0;
}

static NSArray<NSPasteboardType> *viva_image_types(void) {
    return @[NSPasteboardTypePNG, NSPasteboardTypeTIFF];
}

int viva_system_clipboard_has_image(const char *pasteboard) {
    __block int has = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            has = [viva_pasteboard_named(pasteboard) availableTypeFromArray:viva_image_types()] != nil;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    return has;
}

int viva_system_clipboard_image_png(const char *pasteboard, size_t max_png, size_t max_raw, uint8_t **data, size_t *length, char **error_message) {
    if (data == NULL || length == NULL) {
        viva_set_error(error_message, @"clipboard image output is missing");
        return -1;
    }
    *data = NULL;
    *length = 0;
    __block int status = 0;
    __block uint8_t *result = NULL;
    __block size_t result_length = 0;
    __block char *failure = NULL;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSData *png = [board dataForType:NSPasteboardTypePNG];
            if (png == nil) {
                NSData *tiff = [board dataForType:NSPasteboardTypeTIFF];
                if (tiff == nil) {
                    status = 1;
                    return;
                }
                if (tiff.length > max_raw) {
                    status = 2;
                    return;
                }
                NSBitmapImageRep *representation = [NSBitmapImageRep imageRepWithData:tiff];
                if (representation == nil) {
                    failure = viva_copy_utf8(@"clipboard TIFF could not be decoded");
                    status = -1;
                    return;
                }
                png = [representation representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
                if (png == nil) {
                    failure = viva_copy_utf8(@"clipboard image could not be converted to PNG");
                    status = -1;
                    return;
                }
            }
            if (png.length == 0) {
                status = 1;
                return;
            }
            if (png.length > max_png) {
                status = 2;
                return;
            }
            result = malloc(png.length);
            if (result == NULL) {
                failure = viva_copy_utf8(@"failed to allocate clipboard image");
                status = -1;
                return;
            }
            memcpy(result, png.bytes, png.length);
            result_length = png.length;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
        return status;
    }
    *data = result;
    *length = result_length;
    return 0;
}

int viva_system_pasteboard_put_image(const char *pasteboard, const uint8_t *png, size_t length, int as_tiff) {
    @autoreleasepool {
        NSPasteboard *board = viva_pasteboard_named(pasteboard);
        NSData *bytes = [NSData dataWithBytes:png length:length];
        [board clearContents];
        if (!as_tiff) {
            return [board setData:bytes forType:NSPasteboardTypePNG] ? 0 : -1;
        }
        NSBitmapImageRep *representation = [NSBitmapImageRep imageRepWithData:bytes];
        NSData *tiff = representation.TIFFRepresentation;
        return tiff != nil && [board setData:tiff forType:NSPasteboardTypeTIFF] ? 0 : -1;
    }
}

// viva_system_pasteboard_put_image_flavours writes png as public.png beside its
// public.tiff conversion, the pair an image copy leaves: a reader that knows PNG
// takes the original bytes, and an application that asks only for TIFF (Mail,
// TextEdit, Notes) still pastes the picture.
int viva_system_pasteboard_put_image_flavours(const char *pasteboard, const uint8_t *png, size_t length, uint32_t expected, uint32_t *sequence) {
    __block int status = 0;
    __block char *failure = NULL;
    __block uint32_t written_sequence = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSData *bytes = [NSData dataWithBytes:png length:length];
            NSBitmapImageRep *representation = [NSBitmapImageRep imageRepWithData:bytes];
            NSData *tiff = representation.TIFFRepresentation;
            if (tiff == nil) {
                failure = viva_copy_utf8(@"clipboard image is not a picture AppKit reads");
                status = -1;
                return;
            }
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            if (expected != 0 && (uint32_t)board.changeCount + 1 != expected) {
                status = 1;
                return;
            }
            NSInteger count = [board clearContents];
            if (![board setData:bytes forType:NSPasteboardTypePNG]) {
                failure = viva_copy_utf8(@"AppKit refused clipboard PNG");
                status = -1;
                return;
            }
            // The conversion is the flavour older readers ask for; the PNG stays
            // the original, so a refusal here only costs that compatibility.
            [board setData:tiff forType:NSPasteboardTypeTIFF];
            written_sequence = (uint32_t)count + 1;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (failure != NULL) {
        free(failure);
        return -1;
    }
    if (status == 0 && sequence != NULL) {
        *sequence = written_sequence;
    }
    return status;
}

int viva_system_clipboard_files(const char *pasteboard, size_t max, viva_system_string_array *paths, char **error_message) {
    if (paths == NULL) {
        viva_set_error(error_message, @"clipboard files output is missing");
        return -1;
    }
    paths->items = NULL;
    paths->count = 0;
    __block int status = 1;
    __block char **items = NULL;
    __block size_t count = 0;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSArray *urls = [board readObjectsForClasses:@[NSURL.class]
                                                 options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
            NSUInteger wanted = MIN(urls.count, (NSUInteger)max);
            if (wanted == 0) {
                return;
            }
            items = calloc(wanted, sizeof(char *));
            if (items == NULL) {
                status = -1;
                return;
            }
            for (NSURL *url in urls) {
                if (count == wanted) {
                    break;
                }
                // A file reference URL (file:///.file/id=...) names the file by
                // identity; its file path URL is the path the file has now.
                NSURL *located = url.isFileReferenceURL ? url.filePathURL : url;
                NSString *path = located.path;
                char *copy = path.length > 0 ? viva_copy_utf8(path) : NULL;
                if (copy != NULL) {
                    items[count++] = copy;
                }
            }
            if (count > 0) {
                status = 0;
            }
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    if (status == 0) {
        paths->items = items;
        paths->count = count;
        return 0;
    }
    viva_system_string_array partial = {items, count};
    viva_system_free_string_array(partial);
    if (status != 1) {
        viva_set_error(error_message, @"failed to allocate clipboard files");
    }
    return status;
}

int viva_system_pasteboard_put_files(const char *pasteboard, const char *const *paths, size_t count, const char *names) {
    __block int status = -1;
    dispatch_block_t operation = ^{
        @autoreleasepool {
            NSPasteboard *board = viva_pasteboard_named(pasteboard);
            NSMutableArray<NSURL *> *urls = [NSMutableArray arrayWithCapacity:count];
            for (size_t index = 0; index < count; index++) {
                NSString *path = viva_string(paths[index]);
                if (path == nil) {
                    return;
                }
                [urls addObject:[NSURL fileURLWithPath:path]];
            }
            [board clearContents];
            if (![board writeObjects:urls]) {
                return;
            }
            if (names != NULL) {
                NSString *text = viva_string(names);
                if (text != nil) {
                    [board setString:text forType:NSPasteboardTypeString];
                }
            }
            status = 0;
        }
    };
    if (pasteboard == NULL) {
        viva_on_main_sync(operation);
    } else {
        operation();
    }
    return status;
}

static NSCursor *viva_cursor(uint8_t shape, NSString **error) {
    switch (shape) {
        case 0:
            return NSCursor.arrowCursor;
        case 1:
            return NSCursor.IBeamCursor;
        case 2:
            return NSCursor.pointingHandCursor;
        case 3:
            return NSCursor.crosshairCursor;
        case 4:
            if (error != NULL) {
                *error = @"macOS does not expose a public wait cursor";
            }
            return nil;
        case 5:
            return NSCursor.resizeLeftRightCursor;
        case 6:
            return NSCursor.resizeUpDownCursor;
        case 7:
            // An SDK older than 15 does not declare the symbols, so the
            // compile-time check has to come before @available: the runtime
            // check alone still needs the names to compile.
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 150000
            if (@available(macOS 15.0, *)) {
                return [NSCursor frameResizeCursorFromPosition:NSCursorFrameResizePositionTopLeft
                                                 inDirections:NSCursorFrameResizeDirectionsAll];
            }
#endif
            if (error != NULL) {
                *error = @"diagonal resize cursors require macOS 15 or newer";
            }
            return nil;
        case 8:
#if defined(__MAC_OS_X_VERSION_MAX_ALLOWED) && __MAC_OS_X_VERSION_MAX_ALLOWED >= 150000
            if (@available(macOS 15.0, *)) {
                return [NSCursor frameResizeCursorFromPosition:NSCursorFrameResizePositionTopRight
                                                 inDirections:NSCursorFrameResizeDirectionsAll];
            }
#endif
            if (error != NULL) {
                *error = @"diagonal resize cursors require macOS 15 or newer";
            }
            return nil;
        case 9:
            return NSCursor.operationNotAllowedCursor;
        case 13:
            return NSCursor.openHandCursor;
        case 10:
            return NSCursor.closedHandCursor;
        case 11: {
            // A fully transparent cursor: a surface that draws its own pointer
            // (a remote desktop picture) uses it to keep the system pointer
            // out of the way. Its masks touch no pixel of the screen.
            static NSCursor *hidden = nil;
            static dispatch_once_t once;
            dispatch_once(&once, ^{
                NSImage *image = [[NSImage alloc] initWithSize:NSMakeSize(1, 1)];
                [image lockFocus];
                [[NSColor clearColor] set];
                NSRectFill(NSMakeRect(0, 0, 1, 1));
                [image unlockFocus];
                hidden = [[NSCursor alloc] initWithImage:image hotSpot:NSMakePoint(0, 0)];
            });
            return hidden;
        }
        default:
            if (error != NULL) {
                *error = [NSString stringWithFormat:@"invalid cursor shape %u", shape];
            }
            return nil;
    }
}

// viva_apply_cursor shows cursor now and keeps it for every window, on the main thread.
static void viva_apply_cursor(NSCursor *cursor) {
    // Only the frontmost window under the pointer may defer cursor control to its native content.
    NSWindow *underPointer = viva_window_at_pointer();
    NSView *root = underPointer.contentView;
    BOOL native = root != nil && viva_view_has_native_cursor(root, [root convertPoint:underPointer.mouseLocationOutsideOfEventStream fromView:nil]);
    if (!native) {
        [cursor set];
    }
    for (NSWindow *window in NSApp.windows) {
        NSView *view = window.contentView;
        if (view == nil) {
            continue;
        }
        // A Viva view remembers the cursor and re-applies it whenever
        // AppKit rebuilds its cursor rectangles, which it does after any
        // layout change; a rectangle added once would be thrown away then.
        if ([view respondsToSelector:@selector(vivaSetCursor:)]) {
            [(id)view performSelector:@selector(vivaSetCursor:) withObject:cursor];
        } else {
            [view discardCursorRects];
            [view addCursorRect:view.bounds cursor:cursor];
        }
    }
}

int viva_system_set_cursor(uint8_t shape, char **error_message) {
    __block int status = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *error = nil;
            NSCursor *cursor = viva_cursor(shape, &error);
            if (cursor == nil) {
                failure = viva_copy_utf8(error);
                status = -1;
                return;
            }
            viva_apply_cursor(cursor);
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    }
    return status;
}

// viva_system_set_cursor_image makes a picture the pointer. The pixels are width by height rows
// top down, blue, green, red, alpha with the color multiplied by alpha; scale is how many of
// them cover a point, so the cursor is as many points as the picture was made for.
int viva_system_set_cursor_image(int width, int height, int hot_x, int hot_y, double scale, const uint8_t *pixels, char **error_message) {
    __block int status = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            size_t length = (size_t)width * (size_t)height * 4;
            CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
            NSData *data = [NSData dataWithBytes:pixels length:length];
            CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)data);
            CGImageRef image = CGImageCreate((size_t)width, (size_t)height, 8, 32, (size_t)width * 4, space,
                                             kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little,
                                             provider, NULL, false, kCGRenderingIntentDefault);
            CGDataProviderRelease(provider);
            CGColorSpaceRelease(space);
            if (image == NULL) {
                failure = viva_copy_utf8(@"macOS could not make an image of the cursor");
                status = -1;
                return;
            }
            NSBitmapImageRep *representation = [[NSBitmapImageRep alloc] initWithCGImage:image];
            CGImageRelease(image);
            NSImage *picture = [[NSImage alloc] initWithSize:NSMakeSize(width / scale, height / scale)];
            [picture addRepresentation:representation];
            NSCursor *cursor = [[NSCursor alloc] initWithImage:picture hotSpot:NSMakePoint(hot_x / scale, hot_y / scale)];
            viva_apply_cursor(cursor);
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    }
    return status;
}

int viva_system_open_files(
    const char *title,
    const char *initial_directory,
    const char *const *extensions,
    size_t extension_count,
    int allow_multiple,
    int choose_directories,
    int show_hidden_files,
    viva_system_string_array *paths,
    char **error_message
) {
    if (paths == NULL) {
        viva_set_error(error_message, @"open file output is missing");
        return -1;
    }
    paths->items = NULL;
    paths->count = 0;
    __block int status = 0;
    __block char *failure = NULL;
    __block char **items = NULL;
    __block size_t count = 0;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *extensionError = nil;
            NSArray<NSString *> *allowed = viva_extensions(extensions, extension_count, &extensionError);
            if (extension_count > 0 && allowed == nil) {
                failure = viva_copy_utf8(extensionError);
                status = -1;
                return;
            }
            NSString *panelTitle = viva_string(title);
            if (panelTitle == nil) {
                failure = viva_copy_utf8(@"open file title is not valid UTF-8");
                status = -1;
                return;
            }
            NSOpenPanel *panel = [NSOpenPanel openPanel];
            panel.canChooseFiles = choose_directories == 0;
            panel.canChooseDirectories = choose_directories != 0;
            panel.allowsMultipleSelection = allow_multiple != 0;
            panel.resolvesAliases = YES;
            panel.showsHiddenFiles = show_hidden_files != 0;
            NSString *directory = viva_string(initial_directory);
            if (directory.length > 0) {
                panel.directoryURL = [NSURL fileURLWithPath:directory isDirectory:YES];
            }
            if (panelTitle.length > 0) {
                panel.title = panelTitle;
            }
            if (allowed.count > 0) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
                panel.allowedFileTypes = allowed;
#pragma clang diagnostic pop
                panel.allowsOtherFileTypes = NO;
            }
            NSModalResponse response = viva_run_panel(panel);
            if (response == NSModalResponseCancel) {
                status = 1;
                return;
            }
            if (response != NSModalResponseOK) {
                failure = viva_copy_utf8(@"open file panel returned an unexpected result");
                status = -1;
                return;
            }
            NSArray<NSURL *> *urls = panel.URLs;
            count = urls.count;
            if (count == 0) {
                failure = viva_copy_utf8(@"open panel returned no paths");
                status = -1;
                return;
            }
            items = calloc(count, sizeof(char *));
            if (items == NULL) {
                failure = viva_copy_utf8(@"failed to allocate open file results");
                status = -1;
                return;
            }
            for (size_t index = 0; index < count; index++) {
                NSURL *url = urls[index];
                if (!url.isFileURL || url.path == nil) {
                    failure = viva_copy_utf8(@"open file panel returned a non-file URL");
                    status = -1;
                    return;
                }
                items[index] = viva_copy_utf8(url.path);
                if (items[index] == NULL) {
                    failure = viva_copy_utf8(@"failed to allocate an open file path");
                    status = -1;
                    return;
                }
            }
        }
    });
    if (status != 0) {
        if (items != NULL) {
            viva_system_string_array partial = {items, count};
            viva_system_free_string_array(partial);
        }
        if (status < 0) {
            if (error_message != NULL) {
                *error_message = failure;
            } else {
                free(failure);
            }
        }
        return status;
    }
    paths->items = items;
    paths->count = count;
    return 0;
}

static int viva_system_save_file_internal(
    const char *title,
    const char *suggested_name,
    const char *default_extension,
    const char *const *extensions,
    size_t extension_count,
    const char *checkbox_label,
    int checkbox_initial,
    int *checkbox_checked,
    char **path,
    char **error_message
) {
    if (path == NULL || (checkbox_label != NULL && checkbox_checked == NULL)) {
        viva_set_error(error_message, @"save file output is missing");
        return -1;
    }
    *path = NULL;
    if (checkbox_checked != NULL) {
        *checkbox_checked = 0;
    }
    __block int status = 0;
    __block int selected = 0;
    __block char *failure = NULL;
    __block char *result = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *extensionError = nil;
            NSArray<NSString *> *allowed = viva_extensions(extensions, extension_count, &extensionError);
            NSString *panelTitle = viva_string(title);
            NSString *name = viva_string(suggested_name);
            NSString *defaultType = viva_string(default_extension);
            NSString *checkboxLabel = checkbox_label != NULL ? viva_string(checkbox_label) : nil;
            if ((extension_count > 0 && allowed == nil) || panelTitle == nil || name == nil || defaultType == nil || (checkbox_label != NULL && checkboxLabel == nil)) {
                failure = viva_copy_utf8(extensionError ?: @"save file options are not valid UTF-8");
                status = -1;
                return;
            }
            if (defaultType.length > 0 && ![allowed containsObject:defaultType]) {
                allowed = [@[defaultType] arrayByAddingObjectsFromArray:allowed ?: @[]];
            }
            NSSavePanel *panel = [NSSavePanel savePanel];
            NSButton *checkbox = nil;
            if (checkboxLabel != nil) {
                NSView *accessory = [[[NSView alloc] initWithFrame:NSMakeRect(0, 0, 400, 32)] autorelease];
                checkbox = [NSButton checkboxWithTitle:checkboxLabel target:nil action:nil];
                checkbox.frame = NSMakeRect(0, 0, 400, 28);
                checkbox.state = checkbox_initial != 0 ? NSControlStateValueOn : NSControlStateValueOff;
                [accessory addSubview:checkbox];
                panel.accessoryView = accessory;
            }
            if (panelTitle.length > 0) {
                panel.title = panelTitle;
            }
            viva_configure_save_panel(panel, name, allowed);
            NSModalResponse response = viva_run_panel(panel);
            if (response == NSModalResponseCancel) {
                status = 1;
                return;
            }
            if (response != NSModalResponseOK) {
                failure = viva_copy_utf8(@"save file panel returned an unexpected result");
                status = -1;
                return;
            }
            NSURL *url = panel.URL;
            if (!url.isFileURL || url.path == nil) {
                failure = viva_copy_utf8(@"save file panel returned a non-file URL");
                status = -1;
                return;
            }
            result = viva_copy_utf8(url.path);
            if (result == NULL) {
                failure = viva_copy_utf8(@"failed to allocate save file path");
                status = -1;
            } else if (checkbox != nil) {
                selected = checkbox.state == NSControlStateValueOn ? 1 : 0;
            }
        }
    });
    if (status != 0) {
        free(result);
        if (status < 0) {
            if (error_message != NULL) {
                *error_message = failure;
            } else {
                free(failure);
            }
        }
        return status;
    }
    *path = result;
    if (checkbox_checked != NULL) {
        *checkbox_checked = selected;
    }
    return 0;
}

int viva_system_save_file(
    const char *title, const char *suggested_name, const char *default_extension,
    const char *const *extensions, size_t extension_count, char **path, char **error_message
) {
    return viva_system_save_file_internal(title, suggested_name, default_extension,
        extensions, extension_count, NULL, 0, NULL, path, error_message);
}

int viva_system_save_file_with_checkbox(
    const char *title, const char *suggested_name, const char *default_extension,
    const char *const *extensions, size_t extension_count, const char *checkbox_label,
    int checkbox_initial, int *checkbox_checked, char **path, char **error_message
) {
    return viva_system_save_file_internal(title, suggested_name, default_extension,
        extensions, extension_count, checkbox_label, checkbox_initial, checkbox_checked, path, error_message);
}

int viva_system_reduce_motion(void) {
    __block int reduce = 0;
    viva_on_main_sync(^{
        reduce = NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion ? 1 : 0;
    });
    return reduce;
}

// viva_system_preferred_languages is the user's language list, one tag per line,
// most preferred first. The caller frees it with viva_system_free.
char *viva_system_preferred_languages(void) {
    @autoreleasepool {
        NSString *joined = [NSLocale.preferredLanguages componentsJoinedByString:@"\n"];
        return viva_copy_utf8(joined == nil ? @"" : joined);
    }
}

// viva_system_dark_appearance reports whether the system is set to its dark look:
// what the application's own appearance resolves to, which follows the system
// unless the application pinned it.
// viva_appearance_override is what viva_system_set_appearance last pinned: 0 none,
// 1 light, 2 dark. While one is pinned the application's effective appearance
// is the pinned one, so the system's own setting is read from the user defaults.
static int viva_appearance_override = 0;

// viva_system_effective_dark is whether what the application draws resolves to
// dark: the system's look, or the pinned one.
int viva_system_effective_dark(void) {
    __block int dark = 0;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSAppearance *appearance = NSApplication.sharedApplication.effectiveAppearance;
            NSAppearanceName name = [appearance bestMatchFromAppearancesWithNames:@[
                NSAppearanceNameAqua, NSAppearanceNameDarkAqua,
            ]];
            dark = [name isEqualToString:NSAppearanceNameDarkAqua] ? 1 : 0;
        }
    });
    return dark;
}

int viva_system_dark_appearance(void) {
    if (viva_appearance_override == 0) {
        return viva_system_effective_dark();
    }
    __block int dark = 0;
    viva_on_main_sync(^{
        NSString *style = [NSUserDefaults.standardUserDefaults stringForKey:@"AppleInterfaceStyle"];
        dark = [style isEqualToString:@"Dark"] ? 1 : 0;
    });
    return dark;
}

// viva_system_set_appearance pins the look of everything the system draws for the
// application (its windows' buttons, menus, file dialogs, native text editing):
// 1 light, 2 dark, 0 gives it back to the system.
void viva_system_set_appearance(int mode) {
    viva_on_main_sync(^{
        viva_appearance_override = mode;
        NSAppearance *appearance = nil;
        if (mode == 1) {
            appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
        } else if (mode == 2) {
            appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        }
        NSApplication.sharedApplication.appearance = appearance;
    });
}

extern void vivaSystemAppearanceChanged(void);

// VivaAppearanceObserver hears the application's effective appearance change,
// which the system does when the user switches between light and dark, or when
// the setting follows the time of day.
@interface VivaAppearanceObserver : NSObject
@end

@implementation VivaAppearanceObserver
- (void)observeValueForKeyPath:(NSString *)keyPath
                      ofObject:(id)object
                        change:(NSDictionary *)change
                       context:(void *)context {
    vivaSystemAppearanceChanged();
}
@end

// viva_system_watch_appearance starts reporting changes of the system appearance.
// Calling it again does nothing.
void viva_system_watch_appearance(void) {
    static VivaAppearanceObserver *observer = nil;
    viva_on_main_sync(^{
        if (observer != nil) {
            return;
        }
        observer = [[VivaAppearanceObserver alloc] init];
        [NSApplication.sharedApplication addObserver:observer
                                          forKeyPath:@"effectiveAppearance"
                                             options:NSKeyValueObservingOptionNew
                                             context:NULL];
    });
}

int viva_system_open_url(const char *target, char **error_message) {
    __block int status = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *value = viva_string(target);
            NSURL *url = value == nil ? nil : [NSURL URLWithString:value];
            if (url == nil) {
                failure = viva_copy_utf8(@"external URL is not valid UTF-8 or is malformed");
                status = -1;
                return;
            }
            if (![NSWorkspace.sharedWorkspace openURL:url]) {
                failure = viva_copy_utf8(@"NSWorkspace could not open the external URL");
                status = -1;
            }
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    }
    return status;
}

// viva_system_move_to_trash asks the file manager's own trash to take an item,
// so Finder can put it back. NSFileManager is safe off the main thread, and
// the move can take as long as the volume does, so it runs on the caller's.
int viva_system_move_to_trash(const char *path, char **trashed_path, char **error_message) {
    @autoreleasepool {
        NSString *value = viva_string(path);
        if (value == nil) {
            if (error_message != NULL) {
                *error_message = viva_copy_utf8(@"file path is not valid UTF-8");
            }
            return -1;
        }
        NSURL *url = [NSURL fileURLWithPath:value];
        NSURL *resulting = nil;
        NSError *error = nil;
        if (![NSFileManager.defaultManager trashItemAtURL:url resultingItemURL:&resulting error:&error]) {
            if (error_message != NULL) {
                NSString *reason = error.localizedDescription ?: @"the item could not be moved to the Trash";
                *error_message = viva_copy_utf8(reason);
            }
            // NSFeatureUnsupportedError: the volume has no Trash.
            return (error != nil && [error.domain isEqualToString:NSCocoaErrorDomain] && error.code == NSFeatureUnsupportedError) ? -2 : -1;
        }
        if (trashed_path != NULL) {
            *trashed_path = resulting.path != nil ? viva_copy_utf8(resulting.path) : NULL;
        }
        return 0;
    }
}

int viva_system_reveal_path(const char *path, char **error_message) {
    __block int status = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            NSString *value = viva_string(path);
            if (value == nil) {
                failure = viva_copy_utf8(@"file path is not valid UTF-8");
                status = -1;
                return;
            }
            if (![NSWorkspace.sharedWorkspace selectFile:value inFileViewerRootedAtPath:@""]) {
                failure = viva_copy_utf8(@"Finder could not select the file");
                status = -1;
            }
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    }
    return status;
}

int viva_system_scheme_handler(const char *scheme, char **error_message) {
    // LaunchServices answers from any thread, so this does not wait for the main
    // thread, which a test binary or a caller already off it may never run.
    @autoreleasepool {
        NSString *value = viva_string(scheme);
        NSURL *url = value == nil ? nil : [NSURL URLWithString:[value stringByAppendingString:@":"]];
        if (url == nil) {
            if (error_message != NULL) {
                *error_message = viva_copy_utf8(@"URL scheme is not valid UTF-8 or is malformed");
            }
            return -1;
        }
        return [NSWorkspace.sharedWorkspace URLsForApplicationsToOpenURL:url].count > 0 ? 1 : 0;
    }
}

int viva_system_scheme_route(const char *scheme, char **handler, int *this_app, char **error_message) {
    // LaunchServices answers from any thread, as the lookup above does.
    @autoreleasepool {
        NSString *value = viva_string(scheme);
        if (value.length == 0) {
            viva_set_error(error_message, @"URL scheme is empty");
            return -1;
        }
        NSURL *probe = [NSURL URLWithString:[value stringByAppendingString:@":"]];
        NSURL *application = probe == nil ? nil : [NSWorkspace.sharedWorkspace URLForApplicationToOpenURL:probe];
        NSString *name = application == nil ? nil : [NSBundle bundleWithURL:application].bundleIdentifier;
        NSString *own = NSBundle.mainBundle.bundleIdentifier;
        if (name.length == 0) {
            if (handler != NULL) {
                *handler = viva_copy_utf8(@"");
            }
            if (this_app != NULL) {
                *this_app = 0;
            }
            return 0;
        }
        if (handler != NULL) {
            *handler = viva_copy_utf8(name);
        }
        if (this_app != NULL) {
            *this_app = (own != nil && [own caseInsensitiveCompare:name] == NSOrderedSame) ? 1 : 0;
        }
        return 0;
    }
}

int viva_system_scheme_claim(const char *scheme, char **error_message) {
    @autoreleasepool {
        NSString *value = viva_string(scheme);
        NSString *own = NSBundle.mainBundle.bundleIdentifier;
        if (value.length == 0 || own == nil) {
            viva_set_error(error_message, @"this application has no bundle identifier to claim the scheme");
            return -1;
        }
        OSStatus status = LSSetDefaultHandlerForURLScheme((__bridge CFStringRef)value, (__bridge CFStringRef)own);
        if (status != noErr) {
            viva_set_error(error_message, [NSString stringWithFormat:@"LaunchServices refused the scheme (OSStatus %d)", (int)status]);
            return -1;
        }
        return 0;
    }
}

int viva_system_scheme_release(const char *scheme, const char *previous, char **error_message) {
    @autoreleasepool {
        NSString *value = viva_string(scheme);
        NSString *back = viva_string(previous);
        NSString *own = NSBundle.mainBundle.bundleIdentifier;
        if (value.length == 0) {
            viva_set_error(error_message, @"URL scheme is empty");
            return -1;
        }
        // Put back the handler recorded before this application claimed the
        // scheme, when that names another application.
        if (back.length > 0 && (own == nil || ![back isEqualToString:own])) {
            OSStatus status = LSSetDefaultHandlerForURLScheme((__bridge CFStringRef)value, (__bridge CFStringRef)back);
            if (status == noErr) {
                return 0;
            }
        }
        // macOS has no call that clears a scheme's handler: while this
        // application declares the scheme in its Info.plist the system keeps it
        // as a candidate, so the scheme can never route to "nothing". Hand it to
        // another application that also handles it instead, the same choice
        // Finder's "Open With" makes. This is what a fresh install needs when it
        // became the handler without ever recording a previous one.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
        CFArrayRef handlers = LSCopyAllHandlersForURLScheme((__bridge CFStringRef)value);
#pragma clang diagnostic pop
        if (handlers != NULL) {
            CFIndex count = CFArrayGetCount(handlers);
            for (CFIndex index = 0; index < count; index++) {
                NSString *candidate = (__bridge NSString *)CFArrayGetValueAtIndex(handlers, index);
                if (candidate.length == 0 || (own != nil && [candidate isEqualToString:own])) {
                    continue;
                }
                OSStatus status = LSSetDefaultHandlerForURLScheme((__bridge CFStringRef)value, (__bridge CFStringRef)candidate);
                CFRelease(handlers);
                if (status == noErr) {
                    return 0;
                }
                viva_set_error(error_message, [NSString stringWithFormat:@"LaunchServices refused the scheme (OSStatus %d)", (int)status]);
                return -1;
            }
            CFRelease(handlers);
        }
        viva_set_error(error_message, @"no other application opens this URL scheme, and macOS cannot clear it while this application declares it");
        return -1;
    }
}

int viva_system_default_browser(char **path, char **error_message) {
    // Like the scheme lookup, LaunchServices answers this from any thread.
    @autoreleasepool {
        NSURL *probe = [NSURL URLWithString:@"https://example.invalid/"];
        NSURL *browser = [NSWorkspace.sharedWorkspace URLForApplicationToOpenURL:probe];
        if (browser == nil) {
            return 0;
        }
        NSString *value = browser.path;
        if (value.length == 0) {
            if (error_message != NULL) {
                *error_message = viva_copy_utf8(@"the default browser has no file path");
            }
            return -1;
        }
        *path = viva_copy_utf8(value);
        return 1;
    }
}

int viva_system_play_sound(uint8_t sound, char **error_message) {
    __block int status = 0;
    __block char *failure = NULL;
    viva_on_main_sync(^{
        @autoreleasepool {
            if (sound == 0) {
                NSBeep();
                return;
            }
            NSArray<NSString *> *names = @[@"", @"Glass", @"Purr", @"Basso", @"Pop"];
            if (sound >= names.count) {
                failure = viva_copy_utf8([NSString stringWithFormat:@"invalid system sound %u", sound]);
                status = -1;
                return;
            }
            NSSound *value = [NSSound soundNamed:names[sound]];
            if (value == nil || ![value play]) {
                failure = viva_copy_utf8([NSString stringWithFormat:@"system sound %@ is unavailable", names[sound]]);
                status = -1;
            }
        }
    });
    if (status != 0) {
        if (error_message != NULL) {
            *error_message = failure;
        } else {
            free(failure);
        }
    }
    return status;
}

// Standalone native fixtures do not link the Go callback bridge.
extern void vivaSystemNotificationActivated(char *) __attribute__((weak_import));
extern int vivaSystemNotificationIsActive(char *) __attribute__((weak_import));
extern void vivaSystemNotificationFailed(char *, char *, int) __attribute__((weak_import));

@interface VivaNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation VivaNotificationDelegate
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
    if (@available(macOS 11.0, *)) {
        completionHandler(UNNotificationPresentationOptionSound |
                          UNNotificationPresentationOptionList |
                          UNNotificationPresentationOptionBanner);
    } else {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
        completionHandler(UNNotificationPresentationOptionSound |
                          UNNotificationPresentationOptionAlert);
#pragma clang diagnostic pop
    }
}
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       didReceiveNotificationResponse:(UNNotificationResponse *)response
       withCompletionHandler:(void (^)(void))completionHandler {
    if ([response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier] &&
        vivaSystemNotificationActivated != NULL) {
        vivaSystemNotificationActivated((char *)response.notification.request.identifier.UTF8String);
    }
    completionHandler();
}

@end

static VivaNotificationDelegate *viva_notification_delegate(void) {
    static VivaNotificationDelegate *delegate = nil;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        delegate = [[VivaNotificationDelegate alloc] init];
    });
    return delegate;
}

static UNNotificationSettings *viva_notification_settings(UNUserNotificationCenter *center) {
    dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);
    __block UNNotificationSettings *result = nil;
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        result = [settings retain];
        dispatch_semaphore_signal(semaphore);
    }];
    dispatch_semaphore_wait(semaphore, DISPATCH_TIME_FOREVER);
    dispatch_release(semaphore);
    return [result autorelease];
}

static int viva_request_notification_authorization(
    UNUserNotificationCenter *center,
    char **error_message
) {
    dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);
    __block BOOL granted = NO;
    __block NSError *failure = nil;
    [center requestAuthorizationWithOptions:(UNAuthorizationOptionBadge | UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
                          completionHandler:^(BOOL allowed, NSError *error) {
        granted = allowed;
        failure = [error retain];
        dispatch_semaphore_signal(semaphore);
    }];
    dispatch_semaphore_wait(semaphore, DISPATCH_TIME_FOREVER);
    dispatch_release(semaphore);
    if (failure != nil) {
        viva_set_error(error_message, [NSString stringWithFormat:@"notification authorization failed: %@", failure.localizedDescription]);
        [failure release];
        return -1;
    }
    if (!granted) {
        viva_set_error(error_message, @"notification permission was denied");
        return -2;
    }
    return 0;
}

int viva_system_show_fatal_error(const char *title, const char *message) {
    if (!NSThread.isMainThread) {
        return -1;
    }
    @autoreleasepool {
        NSString *alertTitle = viva_string(title);
        NSString *alertMessage = viva_string(message);
        if (alertTitle == nil || alertMessage == nil) {
            return -1;
        }
        NSApplication *application = [NSApplication sharedApplication];
        [application activateIgnoringOtherApps:YES];
        NSAlert *alert = [[[NSAlert alloc] init] autorelease];
        alert.alertStyle = NSAlertStyleCritical;
        alert.messageText = alertTitle;
        alert.informativeText = alertMessage;
        [alert addButtonWithTitle:@"OK"];
        [alert runModal];
    }
    return 0;
}

int viva_system_send_notification(
    const char *title,
    const char *body,
    char **error_message
) {
    @autoreleasepool {
        NSString *bundleIdentifier = NSBundle.mainBundle.bundleIdentifier;
        if (bundleIdentifier.length == 0) {
            viva_set_error(error_message, @"notifications require an application bundle identifier");
            return -1;
        }
        NSString *notificationTitle = viva_string(title);
        NSString *notificationBody = viva_string(body);
        if (notificationTitle == nil || notificationBody == nil) {
            viva_set_error(error_message, @"notification text is not valid UTF-8");
            return -1;
        }
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        center.delegate = viva_notification_delegate();
        UNNotificationSettings *settings = viva_notification_settings(center);
        switch (settings.authorizationStatus) {
            case UNAuthorizationStatusNotDetermined:
                {
                    int authorization = viva_request_notification_authorization(center, error_message);
                    if (authorization != 0) {
                        return authorization;
                    }
                }
                break;
            case UNAuthorizationStatusDenied:
                viva_set_error(error_message, @"notification permission is denied in System Settings");
                return -2;
            case UNAuthorizationStatusAuthorized:
            case UNAuthorizationStatusProvisional:
                break;
            default:
                viva_set_error(error_message, @"notification authorization status is unsupported");
                return -1;
        }

        UNMutableNotificationContent *content = [[[UNMutableNotificationContent alloc] init] autorelease];
        content.title = notificationTitle;
        content.body = notificationBody;
        content.sound = UNNotificationSound.defaultSound;
        UNNotificationRequest *request = [UNNotificationRequest
            requestWithIdentifier:NSUUID.UUID.UUIDString
                          content:content
                          trigger:nil];
        dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);
        __block NSError *failure = nil;
        [center addNotificationRequest:request withCompletionHandler:^(NSError *error) {
            failure = [error retain];
            dispatch_semaphore_signal(semaphore);
        }];
        dispatch_semaphore_wait(semaphore, DISPATCH_TIME_FOREVER);
        dispatch_release(semaphore);
        if (failure != nil) {
            viva_set_error(error_message, [NSString stringWithFormat:@"send notification: %@", failure.localizedDescription]);
            [failure release];
            return -1;
        }
        return 0;
    }
}

static BOOL viva_interactive_notification_active(NSString *identifier) {
    return vivaSystemNotificationIsActive != NULL && vivaSystemNotificationIsActive((char *)identifier.UTF8String) != 0;
}

void viva_system_remove_notification(const char *identifier) {
    @autoreleasepool {
        if (NSBundle.mainBundle.bundleIdentifier.length == 0 || identifier == NULL) return;
        NSString *value = viva_string(identifier);
        if (value == nil) return;
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        [center removePendingNotificationRequestsWithIdentifiers:@[value]];
        [center removeDeliveredNotificationsWithIdentifiers:@[value]];
    }
}

static void viva_interactive_notification_failed(NSString *identifier, NSString *message, BOOL denied) {
    if (vivaSystemNotificationFailed != NULL) {
        vivaSystemNotificationFailed((char *)identifier.UTF8String, (char *)message.UTF8String, denied ? 1 : 0);
    }
}

static void viva_interactive_notification_schedule(UNUserNotificationCenter *center, NSString *identifier, NSString *title, NSString *body) {
    if (!viva_interactive_notification_active(identifier)) return;
    UNMutableNotificationContent *content = [[[UNMutableNotificationContent alloc] init] autorelease];
    content.title = title;
    content.body = body;
    content.sound = UNNotificationSound.defaultSound;
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier content:content trigger:nil];
    [center addNotificationRequest:request withCompletionHandler:^(NSError *error) {
        if (error != nil) {
            viva_interactive_notification_failed(identifier, error.localizedDescription, NO);
        }
        // Cancellation can race scheduling. Remove the request again after the
        // native completion so late authorization never reinstates a retired request.
        if (!viva_interactive_notification_active(identifier)) {
            viva_system_remove_notification(identifier.UTF8String);
        }
    }];
}

int viva_system_show_interactive_notification(const char *identifier, const char *title, const char *body, char **error_message) {
    @autoreleasepool {
        if (NSBundle.mainBundle.bundleIdentifier.length == 0) {
            viva_set_error(error_message, @"notifications require an application bundle identifier");
            return -1;
        }
        NSString *key = viva_string(identifier), *notificationTitle = viva_string(title), *notificationBody = viva_string(body);
        if (key == nil || notificationTitle == nil || notificationBody == nil) {
            viva_set_error(error_message, @"notification text is not valid UTF-8");
            return -1;
        }
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        center.delegate = viva_notification_delegate();
        [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
            if (!viva_interactive_notification_active(key)) return;
            if (settings.authorizationStatus == UNAuthorizationStatusNotDetermined) {
                [center requestAuthorizationWithOptions:(UNAuthorizationOptionBadge | UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
                                  completionHandler:^(BOOL allowed, NSError *error) {
                    if (!viva_interactive_notification_active(key)) return;
                    if (!allowed || error != nil) {
                        viva_interactive_notification_failed(key, error.localizedDescription ?: @"notification permission was denied", !allowed);
                        return;
                    }
                    viva_interactive_notification_schedule(center, key, notificationTitle, notificationBody);
                }];
            } else if (settings.authorizationStatus == UNAuthorizationStatusDenied) {
                viva_interactive_notification_failed(key, @"notification permission is denied in System Settings", YES);
            } else if (settings.authorizationStatus == UNAuthorizationStatusAuthorized ||
                       settings.authorizationStatus == UNAuthorizationStatusProvisional) {
                viva_interactive_notification_schedule(center, key, notificationTitle, notificationBody);
            } else {
                viva_interactive_notification_failed(key, @"notification authorization status is unsupported", NO);
            }
        }];
        return 0;
    }
}

void viva_system_free(void *memory) {
    free(memory);
}

void viva_system_free_string_array(viva_system_string_array values) {
    if (values.items == NULL) {
        return;
    }
    for (size_t index = 0; index < values.count; index++) {
        free(values.items[index]);
    }
    free(values.items);
}
