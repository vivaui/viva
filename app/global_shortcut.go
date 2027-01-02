package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
)

// GlobalShortcut is an optional system-wide key binding. It is independent of
// Config.OnShortcut, which handles keys delivered to a focused window.
type GlobalShortcut struct {
	Modifiers gfx.Modifiers
	Key       string
	// AppID is the optional desktop application ID (the basename of the
	// application's .desktop file without the .desktop suffix, for example
	// "dev.example.app"). On Linux/Wayland, when the XDG Desktop Portal rejects
	// an unsandboxed caller with NotAllowed, Viva registers this exact ID via
	// org.freedesktop.host.portal.Registry before retrying CreateSession.
	AppID string
}

// GlobalShortcutStatus describes the registration outcome of a system-wide
// shortcut. Synchronous backends (Windows, macOS, X11, and the test driver)
// report GlobalShortcutBound before registration returns; asynchronous backends
// such as the XDG Desktop Portal report the final status once the desktop
// completes, cancels, or fails the bind request.
type GlobalShortcutStatus uint8

const (
	GlobalShortcutPending GlobalShortcutStatus = iota
	GlobalShortcutBound
	GlobalShortcutCanceled
	GlobalShortcutFailed
)

// GlobalShortcutResult is the statically typed completion outcome of a global
// shortcut registration. When the desktop allows the user to remap the trigger
// (as the XDG Desktop Portal may), Trigger carries the desktop's trigger
// description if reported.
type GlobalShortcutResult struct {
	Status  GlobalShortcutStatus
	Trigger string
	// TriggerUnset reports that an XDG Desktop Portal backend (such as
	// Hyprland) accepted BindShortcuts without assigning a key binding.
	// Synchronous backends (Windows, macOS, X11, including X11 fallback on
	// ambiguous Linux sessions) leave this false even when Trigger is empty.
	TriggerUnset bool
	Err          error
}

func normalizeGlobalShortcut(s GlobalShortcut) (GlobalShortcut, error) {
	s.Key = strings.ToUpper(strings.TrimSpace(s.Key))
	s.AppID = strings.TrimSpace(s.AppID)
	if s.Modifiers == 0 || s.Modifiers & ^(gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierShift|gfx.ModifierMeta) != 0 {
		return s, fmt.Errorf("app: global shortcut requires valid modifiers")
	}
	if len(s.Key) == 1 && (s.Key[0] >= 'A' && s.Key[0] <= 'Z' || s.Key[0] >= '0' && s.Key[0] <= '9') {
		return s, nil
	}
	if strings.HasPrefix(s.Key, "F") {
		if n, e := strconv.Atoi(s.Key[1:]); e == nil && n >= 1 && n <= 24 {
			s.Key = "F" + strconv.Itoa(n)
			return s, nil
		}
	}
	switch s.Key {
	case "SPACE", "ENTER", "ESCAPE", "TAB",
		"`", "-", "=", "[", "]", "\\", ";", "'", ",", ".", "/":
		return s, nil
	}
	return s, fmt.Errorf("app: unsupported global shortcut key %q", s.Key)
}

// RegisterGlobalShortcut registers a binding until the returned stop is called.
// Stop is idempotent and safe to call from inside pressed. An in-flight
// callback may finish after stop. The callback may run off the window thread:
// use a window's thread-safe Show/Hide or an Invalidator to update UI state. No
// registration, worker or native resource exists until this function is used.
// Driver-backed runs keep bindings private and expose
// Driver.PressGlobalShortcut for tests.
// System registration is available on Windows, macOS, Linux/X11, and
// Linux/Wayland via the XDG Desktop Portal GlobalShortcuts interface. Sessions
// without a supported backend return ErrUnsupported; focused-window shortcuts
// still work. On Linux/Wayland, portal session setup is synchronous and bounded
// (up to the D-Bus call timeout plus a 2s session response wait) so missing
// portals are reported immediately, while BindShortcuts completes
// asynchronously; use RegisterGlobalShortcutWithResult to observe the final
// portal bind status and any user-remapped trigger.
// On macOS, register and stop from the main thread or while the main event loop
// is running.
func RegisterGlobalShortcut(s GlobalShortcut, pressed func()) (stop func(), err error) {
	return RegisterGlobalShortcutWithResult(s, pressed, nil)
}

// RegisterGlobalShortcutWithResult is like RegisterGlobalShortcut, and calls
// completed (when non-nil) at most once with the final registration outcome.
// Synchronous backends invoke completed with GlobalShortcutBound before
// returning; asynchronous backends (the XDG Desktop Portal on Wayland) invoke
// completed off the calling thread once the portal finishes or rejects
// BindShortcuts, avoiding blocking the caller on a desktop confirmation dialog.
// Stop is safe to call from inside pressed or completed.
func RegisterGlobalShortcutWithResult(s GlobalShortcut, pressed func(), completed func(GlobalShortcutResult)) (stop func(), err error) {
	s, err = normalizeGlobalShortcut(s)
	if err != nil {
		return nil, err
	}
	if pressed == nil {
		return nil, fmt.Errorf("app: global shortcut callback is nil")
	}
	if stop, err, handled := driverRegisterGlobalShortcut(s, pressed); handled {
		if err == nil && completed != nil {
			completed(GlobalShortcutResult{Status: GlobalShortcutBound})
		}
		return stop, err
	}
	return nativeRegisterGlobalShortcutWithResult(s, pressed, completed)
}
