//go:build !ios

#import <AppKit/AppKit.h>
#import <dispatch/dispatch.h>

#include <string.h>

#include "native.h"
#include "status_item_darwin.h"

/* The side of a menu bar icon in points. The bar is 22 points tall on every
 * Mac; AppKit draws a status image at its own size, so the icon is described
 * at the size the bar shows it and its pixels are as dense as the application
 * supplied them. */
#define VIVA_STATUS_ICON_POINTS 18.0

/* A click within this long after a panel dismissed itself is the press that
 * dismissed it: the press makes the panel lose focus, then the click arrives. */
#define VIVA_PANEL_DISMISS_WINDOW 0.35

extern double viva_panel_dismissed_at;
extern void viva_install_status_hooks(void (*remove)(void *item), void (*clear)(void));

extern void vivaStatusItemClicked(
    uintptr_t callbackHandle,
    int button,
    float x,
    float y,
    float width,
    float height,
    int panelDismissed
);
extern void vivaStatusItemUpdateMenu(uintptr_t callbackHandle);
extern void vivaStatusItemMenuChosen(uintptr_t callbackHandle, int id);
extern void vivaStatusItemHovered(uintptr_t callbackHandle, int entered, float x, float y, float width, float height);

enum {
    VIVA_STATUS_BUTTON_PRIMARY = 1,
    VIVA_STATUS_BUTTON_SECONDARY = 2,
};

/* viva_icon_image wraps RGBA pixels as an image drawn at points x points. */
static NSImage *viva_icon_image(viva_status_icon icon, CGFloat points) {
    if (icon.size < 1 || icon.rgba == NULL) {
        return nil;
    }
    NSBitmapImageRep *representation = [[[NSBitmapImageRep alloc]
        initWithBitmapDataPlanes:NULL
                      pixelsWide:icon.size
                      pixelsHigh:icon.size
                   bitsPerSample:8
                 samplesPerPixel:4
                        hasAlpha:YES
                        isPlanar:NO
                  colorSpaceName:NSDeviceRGBColorSpace
                    bitmapFormat:NSBitmapFormatAlphaNonpremultiplied
                     bytesPerRow:(NSInteger)icon.size * 4
                    bitsPerPixel:32] autorelease];
    if (representation == nil) {
        return nil;
    }
    memcpy(representation.bitmapData, icon.rgba, (size_t)icon.size * (size_t)icon.size * 4);
    representation.size = NSMakeSize(points, points);
    NSImage *image = [[[NSImage alloc] initWithSize:representation.size] autorelease];
    [image addRepresentation:representation];
    return image;
}

static NSImage *viva_status_image(viva_status_icon icon) {
    NSImage *image = viva_icon_image(icon, VIVA_STATUS_ICON_POINTS);
    image.template = icon.template_image != 0;
    return image;
}

@interface VivaStatusItem : NSObject <NSMenuDelegate> {
    NSStatusItem *_item;
    uintptr_t _callbackHandle;
    NSMenu *_menu;
    NSTrackingArea *_tracking;
    NSString *_tooltip;
    BOOL _hasClick;
    BOOL _poppingMenu;
}
- (instancetype)initWithTooltip:(NSString *)tooltip icon:(viva_status_icon)icon callbackHandle:(uintptr_t)callbackHandle hasMenu:(BOOL)hasMenu hasClick:(BOOL)hasClick;
- (BOOL)setIcon:(viva_status_icon)icon;
- (void)setTooltip:(NSString *)tooltip;
- (void)setStatusTitle:(NSString *)title;
- (void)trackHover:(BOOL)enabled;
- (void)remove;
- (void)setMenuEntries:(const viva_menu_entry *)entries count:(int)count;
- (void)menuChosen:(NSMenuItem *)sender;
- (BOOL)shouldPopMenuForEvent:(NSEvent *)event;
- (void)handleStatusEvent:(NSEvent *)event;
@end

@implementation VivaStatusItem

- (instancetype)initWithTooltip:(NSString *)tooltip icon:(viva_status_icon)icon callbackHandle:(uintptr_t)callbackHandle hasMenu:(BOOL)hasMenu hasClick:(BOOL)hasClick {
    self = [super init];
    if (self == nil) {
        return nil;
    }
    NSImage *image = viva_status_image(icon);
    if (image == nil) {
        [self release];
        return nil;
    }
    _callbackHandle = callbackHandle;
    _hasClick = hasClick;
    _item = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
    _item.button.image = image;
    [self setTooltip:tooltip];
    if (hasMenu) {
        _menu = [[NSMenu alloc] initWithTitle:@""];
        _menu.autoenablesItems = NO;
        _menu.delegate = self;
    }
    if (hasMenu && !hasClick) {
        _item.menu = _menu;
    } else {
        _item.button.target = self;
        _item.button.action = @selector(clicked:);
        [_item.button sendActionOn:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown];
    }
    return self;
}

- (void)dealloc {
    [self remove];
    [_tooltip release];
    [super dealloc];
}

- (BOOL)setIcon:(viva_status_icon)icon {
    NSImage *image = viva_status_image(icon);
    if (image == nil || _item == nil) {
        return NO;
    }
    _item.button.image = image;
    return YES;
}

- (void)setTooltip:(NSString *)tooltip {
    NSString *text = [tooltip copy];
    [_tooltip release];
    _tooltip = text;
    if (_tracking == nil) {
        _item.button.toolTip = _tooltip;
    }
}

- (void)setStatusTitle:(NSString *)title {
    if (_item == nil) {
        return;
    }
    if (title != nil && title.length > 0) {
        _item.length = NSVariableStatusItemLength;
        _item.button.imagePosition = NSImageLeft;
        _item.button.title = title;
    } else {
        _item.button.title = @"";
        _item.button.imagePosition = NSImageOnly;
        _item.length = NSSquareStatusItemLength;
    }
}

- (void)trackHover:(BOOL)enabled {
    if ((_tracking != nil) == enabled) {
        return;
    }
    NSStatusBarButton *button = _item.button;
    if (enabled) {
        _tracking = [[NSTrackingArea alloc] initWithRect:NSZeroRect
            options:NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect
            owner:self userInfo:nil];
        [button addTrackingArea:_tracking];
    } else {
        [button removeTrackingArea:_tracking];
        [_tracking release];
        _tracking = nil;
    }
    button.toolTip = enabled ? nil : _tooltip;
}

- (void)mouseEntered:(NSEvent *)event {
    if (_tracking == nil || event.trackingArea != _tracking || _callbackHandle == 0) {
        return;
    }
    NSStatusBarButton *button = _item.button;
    NSRect anchor = [button.window convertRectToScreen:[button convertRect:button.bounds toView:nil]];
    vivaStatusItemHovered(_callbackHandle, 1, anchor.origin.x, anchor.origin.y, anchor.size.width, anchor.size.height);
}

- (void)mouseExited:(NSEvent *)event {
    if (_tracking != nil && event.trackingArea == _tracking && _callbackHandle != 0) {
        vivaStatusItemHovered(_callbackHandle, 0, 0, 0, 0, 0);
    }
}

- (void)remove {
    [self trackHover:NO];
    if (_item != nil) {
        _item.menu = nil;
        if (_menu != nil) {
            _menu.delegate = nil;
            [_menu release];
            _menu = nil;
        }
        [[NSStatusBar systemStatusBar] removeStatusItem:_item];
        [_item release];
        _item = nil;
    }
    _callbackHandle = 0;
}

- (void)populateMenu:(NSMenu *)menu from:(const viva_menu_entry *)entries cursor:(int *)cursor count:(int)count {
    [menu removeAllItems];
    menu.autoenablesItems = NO;
    for (int index = 0; index < count; index++) {
        const viva_menu_entry *entry = &entries[(*cursor)++];
        if (entry->title == NULL) {
            [menu addItem:[NSMenuItem separatorItem]];
            continue;
        }
        NSString *title = [NSString stringWithUTF8String:entry->title];
        NSMenuItem *item = [[[NSMenuItem alloc] initWithTitle:title ?: @"" action:nil keyEquivalent:@""] autorelease];
        item.tag = entry->id;
        item.enabled = !entry->disabled;
        item.state = entry->checked ? NSControlStateValueOn : NSControlStateValueOff;
        if (entry->children > 0) {
            NSMenu *submenu = [[[NSMenu alloc] initWithTitle:title ?: @""] autorelease];
            [self populateMenu:submenu from:entries cursor:cursor count:entry->children];
            item.submenu = submenu;
        } else {
            item.target = self;
            item.action = @selector(menuChosen:);
        }
        [menu addItem:item];
    }
}

- (void)setMenuEntries:(const viva_menu_entry *)entries count:(int)count {
    if (_menu == nil) {
        return;
    }
    if (entries == NULL || count <= 0) {
        [_menu removeAllItems];
        return;
    }
    int cursor = 0;
    [self populateMenu:_menu from:entries cursor:&cursor count:count];
}

- (void)menuNeedsUpdate:(NSMenu *)menu {
    if (menu == _menu && _callbackHandle != 0) {
        vivaStatusItemUpdateMenu(_callbackHandle);
    }
}

- (void)menuDidClose:(NSMenu *)menu {
    if (menu == _menu && _hasClick && _item != nil) {
        _item.menu = nil;
    }
}

- (void)menuChosen:(NSMenuItem *)sender {
    if (_callbackHandle != 0) {
        vivaStatusItemMenuChosen(_callbackHandle, (int)sender.tag);
    }
}

- (BOOL)isSecondaryEvent:(NSEvent *)event {
    return event != nil && (event.type == NSEventTypeRightMouseDown ||
                            event.type == NSEventTypeRightMouseUp ||
                            (event.modifierFlags & NSEventModifierFlagControl) != 0);
}

- (BOOL)shouldPopMenuForEvent:(NSEvent *)event {
    return _menu != nil && [self isSecondaryEvent:event];
}

- (void)popUpMenu {
    if (_item == nil || _menu == nil || _poppingMenu) {
        return;
    }
    [[self retain] autorelease];
    _poppingMenu = YES;
    _item.menu = _menu;
    [_item.button performClick:nil];
    _poppingMenu = NO;
    if (_item != nil && _hasClick) {
        _item.menu = nil;
    }
}

- (void)handleStatusEvent:(NSEvent *)event {
    if (_callbackHandle == 0 || _item == nil) {
        return;
    }
    if ([self shouldPopMenuForEvent:event]) {
        [self popUpMenu];
        return;
    }
    int button = [self isSecondaryEvent:event] ? VIVA_STATUS_BUTTON_SECONDARY : VIVA_STATUS_BUTTON_PRIMARY;
    NSRect frame = _item.button.window.frame;
    int dismissed = NSProcessInfo.processInfo.systemUptime - viva_panel_dismissed_at < VIVA_PANEL_DISMISS_WINDOW;
    vivaStatusItemClicked(_callbackHandle, button, frame.origin.x, frame.origin.y, frame.size.width, frame.size.height, dismissed);
}

- (void)clicked:(id)sender {
    (void)sender;
    [self handleStatusEvent:NSApp.currentEvent];
}

@end

static NSMutableArray<VivaStatusItem *> *viva_status_items;
static void viva_status_item_remove_now(void *item);
static void viva_status_items_remove_all(void);

/* The icon chosen through viva_application_update_icon. The Dock creates its
 * tile when the application becomes regular, after the startup callback may
 * have set the icon while it was accessory; that transition can leave the
 * tile showing the bundle's packaged icon, so the chosen image is kept and
 * applied again once the tile exists. */
static NSImage *viva_application_icon_image;

double viva_dock_icon_points(viva_status_icon icon) {
    return (double)icon.size / 2.0;
}

int viva_application_update_icon(viva_status_icon icon) {
    __block int result = 0;
    void (^work)(void) = ^{
        @autoreleasepool {
            /* The Dock draws an icon at up to 128 points, on a 2x screen from twice
             * the pixels, so the image is declared at half its pixel size. */
            NSImage *image = viva_icon_image(icon, (CGFloat)viva_dock_icon_points(icon));
            if (image == nil) {
                return;
            }
            [image retain];
            [viva_application_icon_image release];
            viva_application_icon_image = image;
            [NSApp setApplicationIconImage:image];
            result = 1;
        }
    };
    if ([NSThread isMainThread]) {
        work();
    } else {
        dispatch_sync(dispatch_get_main_queue(), work);
    }
    return result;
}

void viva_application_reapply_icon(void) {
    if (![NSThread isMainThread] || viva_application_icon_image == nil) {
        return;
    }
    [NSApp setApplicationIconImage:viva_application_icon_image];
}

int viva_application_set_icon(viva_status_icon icon) {
    /* At startup a bundle keeps its packaged icon. Explicit user changes use
     * viva_application_update_icon and apply to bundled applications too. */
    if ([[[NSBundle mainBundle] bundlePath] hasSuffix:@".app"]) {
        return 0;
    }
    return viva_application_update_icon(icon);
}

void *viva_status_item_create(const char *tooltip, viva_status_icon icon, uintptr_t callback_handle, int has_menu, int has_click) {
    @autoreleasepool {
        NSString *text = tooltip != NULL ? [NSString stringWithUTF8String:tooltip] : @"";
        VivaStatusItem *item = [[VivaStatusItem alloc] initWithTooltip:text icon:icon callbackHandle:callback_handle hasMenu:has_menu != 0 hasClick:has_click != 0];
        if (item == nil) {
            return NULL;
        }
        if (viva_status_items == nil) {
            viva_status_items = [[NSMutableArray alloc] init];
            viva_install_status_hooks(viva_status_item_remove_now, viva_status_items_remove_all);
        }
        [viva_status_items addObject:item];
        [item release];
        return item;
    }
}

int viva_status_item_set_icon(void *item, viva_status_icon icon) {
    @autoreleasepool {
        return [(VivaStatusItem *)item setIcon:icon] ? 1 : 0;
    }
}

void viva_status_item_set_menu_entries(void *item, const viva_menu_entry *entries, int count) {
    @autoreleasepool {
        [(VivaStatusItem *)item setMenuEntries:entries count:count];
    }
}

void viva_status_item_set_tooltip(void *item, const char *tooltip) {
    @autoreleasepool {
        [(VivaStatusItem *)item setTooltip:tooltip != NULL ? [NSString stringWithUTF8String:tooltip] : @""];
    }
}

void viva_status_item_set_title(void *item, const char *title) {
    @autoreleasepool {
        [(VivaStatusItem *)item setStatusTitle:title != NULL ? [NSString stringWithUTF8String:title] : @""];
    }
}

void viva_status_item_track_hover(void *item, int enabled) {
    [(VivaStatusItem *)item trackHover:enabled != 0];
}

/* Takes the item off the bar and forgets it. Called on the event-loop thread. */
static void viva_status_item_remove_now(void *item) {
    @autoreleasepool {
        VivaStatusItem *found = nil;
        for (VivaStatusItem *candidate in viva_status_items) {
            if ((void *)candidate == item) {
                found = candidate;
                break;
            }
        }
        if (found != nil) {
            [found remove];
            [viva_status_items removeObject:found];
        }
    }
}

static void viva_status_items_remove_all(void) {
    @autoreleasepool {
        for (VivaStatusItem *item in viva_status_items) {
            [item remove];
        }
        [viva_status_items removeAllObjects];
    }
}
