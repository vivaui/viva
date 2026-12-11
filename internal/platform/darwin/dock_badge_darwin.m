//go:build !ios

#include "dock_badge_darwin.h"

#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>
#import <dispatch/dispatch.h>

static NSString *viva_dock_badge_latest = nil;
static BOOL viva_dock_badge_auth_requested = NO;
static BOOL viva_dock_badge_observer_installed = NO;

static BOOL viva_dock_badge_is_bundled(void) {
    return NSBundle.mainBundle.bundleIdentifier.length > 0;
}

static BOOL viva_dock_badge_parse_count(NSString *text, NSInteger *outCount) {
    if (text == nil || text.length == 0) {
        *outCount = 0;
        return YES;
    }
    NSUInteger length = text.length;
    NSInteger value = 0;
    for (NSUInteger i = 0; i < length; i++) {
        unichar ch = [text characterAtIndex:i];
        if (ch < '0' || ch > '9') {
            return NO;
        }
        NSInteger digit = (NSInteger)(ch - '0');
        if (value > (NSIntegerMax - digit) / 10) {
            value = NSIntegerMax;
        } else {
            value = value * 10 + digit;
        }
    }
    *outCount = value;
    return YES;
}

static NSInteger viva_dock_badge_notification_count(NSString *text) {
    NSInteger count = 0;
    if (!viva_dock_badge_parse_count(text, &count)) {
        return 0;
    }
    return count;
}

static UNAuthorizationOptions viva_dock_badge_authorization_options(void) {
    return UNAuthorizationOptionBadge;
}

static void viva_dock_badge_sync_notification_center(NSString *text) {
    if (!viva_dock_badge_is_bundled()) {
        return;
    }
    NSInteger count = viva_dock_badge_notification_count(text);
    if (@available(macOS 13.0, *)) {
        [UNUserNotificationCenter.currentNotificationCenter setBadgeCount:count
                                                    withCompletionHandler:^(NSError *error) {
            (void)error;
        }];
    }
}

static void viva_dock_badge_refresh_tile(NSString *text, BOOL forceReset) {
    NSDockTile *tile = [NSApp dockTile];
    if (forceReset && text != nil) {
        [tile setBadgeLabel:nil];
    }
    [tile setBadgeLabel:text];
    [tile display];
    viva_dock_badge_sync_notification_center(text);
}

static void viva_dock_badge_install_active_observer(void) {
    if (viva_dock_badge_observer_installed || !viva_dock_badge_is_bundled()) {
        return;
    }
    viva_dock_badge_observer_installed = YES;
    [[NSNotificationCenter defaultCenter]
        addObserverForName:NSApplicationDidBecomeActiveNotification
                    object:nil
                     queue:[NSOperationQueue mainQueue]
                usingBlock:^(NSNotification *note) {
        (void)note;
        if (viva_dock_badge_latest != nil) {
            viva_dock_badge_refresh_tile(viva_dock_badge_latest, YES);
        }
    }];
}

static void viva_dock_badge_apply(NSString *text) {
    NSString *copied = [text copy];
    [viva_dock_badge_latest release];
    viva_dock_badge_latest = copied;

    viva_dock_badge_install_active_observer();
    viva_dock_badge_refresh_tile(copied, NO);
}

/* On macOS, a bundled application whose notification authorization never
 * included UNAuthorizationOptionBadge has its Dock badge suppressed by the
 * system and lacks the "Badge application icon" switch in System Settings.
 * Request badge authorization once (or upgrade an alert/sound-only grant whose
 * badgeSetting is still UNNotificationSettingNotSupported), then refresh both
 * NSDockTile and UNUserNotificationCenter so the latest badge becomes visible
 * immediately. */
static void viva_dock_badge_ensure_authorization(void) {
    if (viva_dock_badge_auth_requested || !viva_dock_badge_is_bundled()) {
        return;
    }
    viva_dock_badge_auth_requested = YES;

    UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        BOOL needsRequest =
            settings.authorizationStatus == UNAuthorizationStatusNotDetermined ||
            ((settings.authorizationStatus == UNAuthorizationStatusAuthorized ||
              settings.authorizationStatus == UNAuthorizationStatusProvisional) &&
             settings.badgeSetting == UNNotificationSettingNotSupported);
        if (!needsRequest) {
            return;
        }
        [center requestAuthorizationWithOptions:viva_dock_badge_authorization_options()
                              completionHandler:^(BOOL granted, NSError *error) {
            (void)error;
            if (!granted) {
                return;
            }
            dispatch_async(dispatch_get_main_queue(), ^{
                @autoreleasepool {
                    if (viva_dock_badge_latest != nil) {
                        viva_dock_badge_refresh_tile(viva_dock_badge_latest, YES);
                    }
                }
            });
        }];
    }];
}

void viva_application_set_badge_label(const char *label) {
    @autoreleasepool {
        /* A NULL label, and an empty one, both take the badge away: AppKit
         * draws a badge for an empty string otherwise. */
        NSString *text = (label == NULL || label[0] == '\0') ? nil : [NSString stringWithUTF8String:label];
        if ([NSThread isMainThread]) {
            viva_dock_badge_apply(text);
            if (text != nil) {
                viva_dock_badge_ensure_authorization();
            }
            return;
        }
        NSString *retained = [text copy];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                viva_dock_badge_apply(retained);
                if (retained != nil) {
                    viva_dock_badge_ensure_authorization();
                }
                [retained release];
            }
        });
    }
}
