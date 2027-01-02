//go:build linux && !android && vivagtk

package app

import (
	"github.com/vivaui/viva/internal/platform"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func runNative(config platform.Config) error { return linuxplatform.RunGTK(config) }

// prepareNativeGraphics prepares nothing here: the window makes its graphics
// device when it opens.
func prepareNativeGraphics(mode platform.Renderer) (release func()) { return func() {} }

func runNativeApplication(start platform.ApplicationStart) error {
	return linuxplatform.RunGTKApplication(start)
}
