#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../main_menu_darwin.m"
#include "../menu_bar_darwin.m"
#include <assert.h>

void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {}
#include "window_test_callbacks.h"
static int selectedAction = 0;
void vivaMenuAction(int32_t action) { selectedAction = action; }

@interface DesktopDocumentWindow : NSWindow
@property(nonatomic) int minimizeRequests;
@end
@implementation DesktopDocumentWindow
- (void)miniaturize:(id)sender { self.minimizeRequests++; }
@end

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        DesktopDocumentWindow *window = [[DesktopDocumentWindow alloc]
            initWithContentRect:NSMakeRect(0, 0, 300, 200)
            styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskMiniaturizable
            backing:NSBackingStoreBuffered defer:NO];
        VivaAppDelegate *delegate = [[VivaAppDelegate alloc] init];
        [delegate setValue:window forKey:@"_window"];
        [delegate setValue:@YES forKey:@"_running"];
        viva_application_windows = [[NSMutableArray alloc] initWithObjects:delegate, nil];

        const char *path = "/tmp/中文 ' notes.md";
        assert(viva_application_set_document_identity((void *)delegate, path, 1) == 1);
        assert(window.representedURL.isFileURL);
        assert([window.representedURL.path isEqualToString:@"/tmp/中文 ' notes.md"]);
        assert(window.documentEdited);
        assert(viva_application_set_document_identity((void *)delegate, "", 0) == 1);
        assert(window.representedURL == nil && !window.documentEdited);
        assert(viva_application_minimize_window((void *)delegate) == 1);
        assert(window.minimizeRequests == 1);
        assert([delegate isRunning]);

        void *menu = viva_menu_create("Dock");
        viva_menu_add_item(menu, "New Window", "", 0, 1, 0, -1);
        viva_menu_dock_install(menu);
        VivaApplicationDelegate *application = [[VivaApplicationDelegate alloc] init];
        NSMenu *dock = [application applicationDockMenu:NSApp];
        assert(dock.numberOfItems == 1);
        NSMenuItem *item = [dock itemAtIndex:0];
        assert([item.title isEqualToString:@"New Window"]);
        [NSApp sendAction:item.action to:item.target from:item];
        assert(selectedAction == -1);
        viva_menu_dock_install(NULL);
        assert([application applicationDockMenu:NSApp] == nil);

        [viva_application_windows removeAllObjects];
        assert(viva_application_set_document_identity((void *)delegate, path, 1) == 0);
        [viva_application_windows release];
        viva_application_windows = nil;
        [application release];
        [delegate release];
        [window release];
    }
    return 0;
}
