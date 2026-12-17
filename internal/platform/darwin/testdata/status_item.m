#import <Cocoa/Cocoa.h>

#include "../status_item_darwin.h"

@interface NSObject (VivaStatusItemTest)
- (BOOL)shouldPopMenuForEvent:(NSEvent *)event;
- (void)handleStatusEvent:(NSEvent *)event;
@end

double viva_panel_dismissed_at = 0.0;
static void (*status_remove_hook)(void *item);
static void (*status_clear_hook)(void);

void viva_install_status_hooks(void (*remove)(void *item), void (*clear)(void)) {
    status_remove_hook = remove;
    status_clear_hook = clear;
}

static int last_chosen_id = 0;
static int update_menu_called = 0;
static void *update_menu_item = NULL;
static int clicked_count = 0;
static uintptr_t last_clicked_handle = 0;
static int last_clicked_button = 0;

void vivaStatusItemClicked(uintptr_t callbackHandle, int button, float x, float y, float width, float height, int panelDismissed) {
    (void)x; (void)y; (void)width; (void)height; (void)panelDismissed;
    clicked_count++;
    last_clicked_handle = callbackHandle;
    last_clicked_button = button;
}

void vivaStatusItemHovered(uintptr_t callbackHandle, int entered, float x, float y, float width, float height) {
    (void)callbackHandle; (void)entered; (void)x; (void)y; (void)width; (void)height;
}

void vivaStatusItemUpdateMenu(uintptr_t callbackHandle) {
    (void)callbackHandle;
    update_menu_called++;
    /* The second open must ask the application again, not reuse the first list. */
    if (update_menu_called == 2 && update_menu_item != NULL) {
        viva_menu_entry refreshed[] = {
            {"Refreshed Item", 201, 0, 0, 0},
        };
        viva_status_item_set_menu_entries(update_menu_item, refreshed, 1);
    }
}

void vivaStatusItemMenuChosen(uintptr_t callbackHandle, int id) {
    (void)callbackHandle;
    last_chosen_id = id;
}

static int failures = 0;

static void check(int condition, const char *msg) {
    if (!condition) {
        fprintf(stderr, "FAIL: %s\n", msg);
        failures++;
    }
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];

        // 18x18 dummy RGBA icon
        unsigned char rgba[18 * 18 * 4] = {0};
        for (int i = 0; i < 18 * 18 * 4; i += 4) {
            rgba[i] = 255;
            rgba[i + 3] = 255;
        }
        viva_status_icon icon = {18, rgba, 0};

        NSImage *originalIcon = [[NSApp applicationIconImage] retain];
        for (int color = 0; color < 2; color++) {
            for (int i = 0; i < 18 * 18 * 4; i += 4) {
                rgba[i] = color == 0 ? 255 : 0;
                rgba[i + 1] = 0;
                rgba[i + 2] = color == 0 ? 0 : 255;
            }
            check(viva_application_update_icon(icon) == 1, "Dock update accepted");
            NSImage *dockIcon = [NSApp applicationIconImage];
            NSSize points = NSMakeSize(viva_dock_icon_points(icon), viva_dock_icon_points(icon));
            check(NSEqualSizes(dockIcon.size, points), "Dock keeps the expected size in points");
            NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:[dockIcon TIFFRepresentation]];
            NSColor *pixel = [[rep colorAtX:rep.pixelsWide / 2 y:rep.pixelsHigh / 2]
                             colorUsingColorSpace:[NSColorSpace deviceRGBColorSpace]];
            // AppKit can resample and color-manage the snapshot for the current display.
            // Distinguish the two icon colors independently of scale and color profile.
            CGFloat primary = color == 0 ? pixel.redComponent : pixel.blueComponent;
            CGFloat other = color == 0 ? pixel.blueComponent : pixel.redComponent;
            int matches = pixel != nil && primary > 0.5 && primary - other > 0.2 &&
                          primary > pixel.greenComponent && pixel.alphaComponent > 0;
            if (!matches) {
                fprintf(stderr, "Dock image %ldx%ld center: %s\n", (long)rep.pixelsWide, (long)rep.pixelsHigh,
                        [[pixel description] UTF8String]);
            }
            check(matches,
                  "Dock stores the new pixels, including a second change");
        }
        // The first window turns the program regular and creates the Dock tile;
        // reapplying must put the startup callback's last choice on it even if
        // the system had restored its own icon in the meantime.
        [NSApp setApplicationIconImage:originalIcon];
        viva_application_reapply_icon();
        NSImage *reapplied = [NSApp applicationIconImage];
        NSSize reappliedPoints = NSMakeSize(viva_dock_icon_points(icon), viva_dock_icon_points(icon));
        check(NSEqualSizes(reapplied.size, reappliedPoints), "reapply restores the chosen Dock icon");
        NSBitmapImageRep *reappliedRep = [NSBitmapImageRep imageRepWithData:[reapplied TIFFRepresentation]];
        NSColor *reappliedPixel = [[reappliedRep colorAtX:reappliedRep.pixelsWide / 2 y:reappliedRep.pixelsHigh / 2]
                                  colorUsingColorSpace:[NSColorSpace deviceRGBColorSpace]];
        check(reappliedPixel != nil && reappliedPixel.blueComponent > 0.5 &&
              reappliedPixel.blueComponent - reappliedPixel.redComponent > 0.2,
              "reapply keeps the last chosen colors");
        [NSApp setApplicationIconImage:originalIcon];
        [originalIcon release];

        // 1. Create status item with Menu only
        void *item = viva_status_item_create("Test Tooltip", icon, 1234, 1, 0);
        check(item != NULL, "item created");
        update_menu_item = item;

        NSStatusItem *statusItem = [(id)item valueForKey:@"_item"];
        check(statusItem != nil, "NSStatusItem exists");
        check([statusItem.button.toolTip isEqualToString:@"Test Tooltip"], "tooltip set");

        icon.template_image = 1;
        check(viva_status_item_set_icon(item, icon) == 1, "menu bar template update accepted");
        check(statusItem.button.image.isTemplate, "menu bar preserves system monochrome template policy");

        viva_status_item_set_title(item, "12");
        check(statusItem.length == NSVariableStatusItemLength, "non-empty title switches to variable width");
        check(statusItem.button.imagePosition == NSImageLeft, "non-empty title places icon left of text");
        check([statusItem.button.title isEqualToString:@"12"], "non-empty title text is set");

        viva_status_item_set_title(item, "");
        check([statusItem.button.title isEqualToString:@""], "empty title clears button text");
        check(statusItem.button.imagePosition == NSImageOnly, "empty title restores icon-only layout");
        check(statusItem.length == NSSquareStatusItemLength, "empty title restores square width");

        viva_status_item_set_title(item, "99+");
        viva_status_item_set_title(item, NULL);
        check([statusItem.button.title isEqualToString:@""], "NULL title clears button text");
        check(statusItem.button.imagePosition == NSImageOnly, "NULL title restores icon-only layout");
        check(statusItem.length == NSSquareStatusItemLength, "NULL title restores square width");

        NSMenu *menu = statusItem.menu;
        check(menu != nil, "NSStatusItem has menu");
        check(menu.delegate == (id<NSMenuDelegate>)item, "NSMenu delegate is item");

        // 2. Trigger menuNeedsUpdate
        [menu.delegate menuNeedsUpdate:menu];
        check(update_menu_called == 1, "menuNeedsUpdate called vivaStatusItemUpdateMenu");

        // 3. Set menu entries from application
        viva_menu_entry entries[] = {
            {"First Item", 101, 0, 0, 0},
            {NULL, 0, 0, 0, 0}, // separator
            {"Submenu Parent", 102, 0, 0, 2},
            {"Child 1", 103, 0, 0, 0},
            {"Child 2", 104, 1, 1, 0}, // disabled, checked
            {"Quit Item", 105, 0, 0, 0},
        };
        viva_status_item_set_menu_entries(item, entries, 4); // 4 top-level items (First, Separator, Submenu, Quit)

        check(menu.numberOfItems == 4, "menu has 4 items (including separator)");
        check([[menu itemAtIndex:0].title isEqualToString:@"First Item"], "item 0 title");
        check([menu itemAtIndex:0].tag == 101, "item 0 tag");
        check([menu itemAtIndex:1].isSeparatorItem, "item 1 is separator");
        check([menu itemAtIndex:2].hasSubmenu, "item 2 has submenu");
        check([menu itemAtIndex:2].submenu.numberOfItems == 2, "submenu has 2 children");
        check([[menu itemAtIndex:2].submenu itemAtIndex:1].state == NSControlStateValueOn, "child 2 is checked");
        check(![[menu itemAtIndex:2].submenu itemAtIndex:1].isEnabled, "child 2 is disabled");
        check([[menu itemAtIndex:3].title isEqualToString:@"Quit Item"], "item 3 is Quit");

        // 4. Simulate choosing Quit item
        NSMenuItem *quitItem = [menu itemAtIndex:3];
        #pragma clang diagnostic push
        #pragma clang diagnostic ignored "-Warc-performSelector-leaks"
        [quitItem.target performSelector:quitItem.action withObject:quitItem];
        #pragma clang diagnostic pop
        check(last_chosen_id == 105, "menuChosen reported Quit Item tag 105");

        // 5. Opening the menu again asks for fresh entries instead of reusing
        // the first list.
        [menu.delegate menuNeedsUpdate:menu];
        check(update_menu_called == 2, "menuNeedsUpdate asked again");
        check(menu.numberOfItems == 1 && [[menu itemAtIndex:0].title isEqualToString:@"Refreshed Item"],
              "the menu refreshed from the delegate");

        // 6. An empty answer clears the menu rather than leaving stale items.
        viva_status_item_set_menu_entries(item, NULL, 0);
        check(menu.numberOfItems == 0, "an empty update clears the menu");

        // 7. Create status item without Menu (OnClick only)
        void *clickItem = viva_status_item_create("Click Item", icon, 5678, 0, 1);
        check(clickItem != NULL, "clickItem created");
        NSStatusItem *clickStatusItem = [(id)clickItem valueForKey:@"_item"];
        check(clickStatusItem != nil, "clickStatusItem exists");
        check(clickStatusItem.menu == nil, "clickStatusItem has no menu");
        check(clickStatusItem.button.target == (id)clickItem, "button target is clickItem");

        // 8. Create status item with both OnClick and Menu: primary single/double clicks
        // invoke OnClick while secondary clicks open the context menu.
        void *hybridItem = viva_status_item_create("Hybrid Item", icon, 9012, 1, 1);
        check(hybridItem != NULL, "hybridItem created");
        NSStatusItem *hybridStatusItem = [(id)hybridItem valueForKey:@"_item"];
        NSMenu *hybridMenu = [(id)hybridItem valueForKey:@"_menu"];
        check(hybridStatusItem != nil, "hybridStatusItem exists");
        check(hybridStatusItem.menu == nil, "hybridStatusItem keeps menu detached for primary clicks");
        check(hybridMenu != nil, "hybridItem still owns context menu");
        check(hybridStatusItem.button.target == (id)hybridItem, "hybrid button target is hybridItem");

        NSEvent *leftSingle = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown
                                                 location:NSZeroPoint
                                            modifierFlags:0
                                                timestamp:1.0
                                             windowNumber:0
                                                  context:nil
                                              eventNumber:1
                                               clickCount:1
                                                 pressure:1.0];
        NSEvent *leftDouble = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown
                                                 location:NSZeroPoint
                                            modifierFlags:0
                                                timestamp:1.1
                                             windowNumber:0
                                                  context:nil
                                              eventNumber:2
                                               clickCount:2
                                                 pressure:1.0];
        NSEvent *rightClick = [NSEvent mouseEventWithType:NSEventTypeRightMouseDown
                                                 location:NSZeroPoint
                                            modifierFlags:0
                                                timestamp:1.2
                                             windowNumber:0
                                                  context:nil
                                              eventNumber:3
                                               clickCount:1
                                                 pressure:1.0];
        NSEvent *ctrlLeftClick = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown
                                                    location:NSZeroPoint
                                               modifierFlags:NSEventModifierFlagControl
                                                   timestamp:1.3
                                                windowNumber:0
                                                     context:nil
                                                 eventNumber:4
                                                  clickCount:1
                                                    pressure:1.0];

        clicked_count = 0;
        [(id)hybridItem handleStatusEvent:leftSingle];
        check(clicked_count == 1 && last_clicked_handle == 9012 && last_clicked_button == 1,
              "hybrid primary single click triggers OnClick");
        [(id)hybridItem handleStatusEvent:leftDouble];
        check(clicked_count == 2 && last_clicked_handle == 9012 && last_clicked_button == 1,
              "hybrid primary double click triggers OnClick");
        check([(id)hybridItem shouldPopMenuForEvent:rightClick],
              "hybrid right click routes to context menu");
        check([(id)hybridItem shouldPopMenuForEvent:ctrlLeftClick],
              "hybrid Ctrl+left click routes to context menu");
        check(![(id)hybridItem shouldPopMenuForEvent:leftSingle],
              "hybrid left click does not route to context menu");

        // Closing the popped menu detaches it again so subsequent left clicks stay direct.
        hybridStatusItem.menu = hybridMenu;
        [hybridMenu.delegate menuDidClose:hybridMenu];
        check(hybridStatusItem.menu == nil, "menuDidClose detaches menu in hybrid mode");

        // 9. Clean up
        if (status_clear_hook) {
            status_clear_hook();
        }
    }
    return failures == 0 ? 0 : 1;
}
