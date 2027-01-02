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

// prepareNativeGraphics prepares nothing here: the window makes its graphics
// device when it opens.
func prepareNativeGraphics(mode platform.Renderer) (release func()) { return func() {} }

func runNativeApplication(start platform.ApplicationStart) error {
	return linuxplatform.RunDesktop(start)
}

func windowShellCapabilities() Capability {
	if linuxplatform.UsingWayland() {
		// Wayland composites per-pixel alpha but has no standard blur protocol.
		return capabilityFileDrag | capabilityTransparentWindow
	}
	return capabilityFileDrag | capabilityTransparentWindow | capabilityWindowBlur | capabilityWindowBlurRadius
}
