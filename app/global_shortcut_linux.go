//go:build !android

package app

import (
	"errors"
	"fmt"
	"os"
	"strings"

	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func nativeRegisterGlobalShortcutWithResult(s GlobalShortcut, pressed func(), completed func(GlobalShortcutResult)) (func(), error) {
	symbol, xdgKey, ok := linuxplatform.LookupGlobalShortcutKey(s.Key)
	if !ok {
		return nil, fmt.Errorf("app: unsupported global shortcut key %q", s.Key)
	}

	display := os.Getenv("DISPLAY")
	sessionType := os.Getenv("XDG_SESSION_TYPE")
	waylandDisplay := os.Getenv("WAYLAND_DISPLAY")

	// Session routing:
	// - Explicit Wayland or missing DISPLAY: use XDG GlobalShortcuts portal only
	//   (an XWayland grab does not reach native Wayland clients).
	// - Ambiguous session (XDG_SESSION_TYPE unset, both WAYLAND_DISPLAY and
	//   DISPLAY set): try the portal first and fall back to X11 if unavailable.
	// - Explicit X11 (or any non-Wayland session with DISPLAY): use X11 XCB
	//   directly, even if a leftover WAYLAND_DISPLAY is present in the env.
	portalOnly := display == "" || strings.EqualFold(sessionType, "wayland")
	tryPortalFirst := sessionType == "" && waylandDisplay != ""

	if portalOnly || tryPortalFirst {
		var onPortalResult func(linuxplatform.PortalGlobalShortcutResult)
		if completed != nil {
			onPortalResult = func(res linuxplatform.PortalGlobalShortcutResult) {
				completed(GlobalShortcutResult{
					Status:       mapPortalGlobalShortcutStatus(res.Status),
					Trigger:      res.Trigger,
					TriggerUnset: res.TriggerUnset,
					Err:          mapPortalGlobalShortcutError(res.Err),
				})
			}
		}
		stop, err := linuxplatform.RegisterPortalGlobalShortcut(s.Modifiers, xdgKey, s.AppID, pressed, onPortalResult)
		if err == nil {
			return stop, nil
		}
		if errors.Is(err, linuxplatform.ErrGlobalShortcutUnsupported) {
			if portalOnly {
				return nil, ErrUnsupported
			}
			// Ambiguous session with no portal: fall back to X11 XCB below.
		} else {
			return nil, mapPortalGlobalShortcutError(err)
		}
	}

	stop, err := linuxplatform.RegisterGlobalShortcut(s.Modifiers, symbol, pressed)
	if err == nil && completed != nil {
		completed(GlobalShortcutResult{Status: GlobalShortcutBound})
	}
	return stop, err
}

func mapPortalGlobalShortcutError(err error) error {
	if errors.Is(err, linuxplatform.ErrGlobalShortcutPermissionDenied) {
		return fmt.Errorf("%w: %v", ErrPermissionDenied, err)
	}
	return err
}

func mapPortalGlobalShortcutStatus(status linuxplatform.PortalGlobalShortcutStatus) GlobalShortcutStatus {
	switch status {
	case linuxplatform.PortalGlobalShortcutBound:
		return GlobalShortcutBound
	case linuxplatform.PortalGlobalShortcutCanceled:
		return GlobalShortcutCanceled
	case linuxplatform.PortalGlobalShortcutFailed:
		return GlobalShortcutFailed
	default:
		return GlobalShortcutPending
	}
}
