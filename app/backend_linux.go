//go:build linux && !android && !vivagtk

package app

import (
	"github.com/vivaui/viva/internal/platform"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func runNative(config platform.Config) error {
	return runNativeApplication(func(application platform.Application) error {
		_, err := application.OpenWindow(config)
		return err
	})
}

func runNativeApplication(start platform.ApplicationStart) error {
	return linuxplatform.RunDesktop(start)
}

func windowShellCapabilities() Capability {
	if linuxplatform.UsingWayland() {
		// The GTK Wayland shell takes files out through GDK's drag source; the
		// other window-shell capabilities remain with the X11 shell.
		return capabilityFileDrag
	}
	return capabilityFileDrag | capabilityTransparentWindow | capabilityWindowBlur | capabilityWindowBlurRadius
}
