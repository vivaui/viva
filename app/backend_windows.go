package app

import (
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/windows"
)

func runNative(config platform.Config) error { return windows.Run(config) }

// prepareNativeGraphics starts making the Direct3D device the window draws with
// (windows.PrepareGraphics).
func prepareNativeGraphics(mode platform.Renderer) (release func()) {
	return windows.PrepareGraphics(mode)
}
func runNativeApplication(start platform.ApplicationStart) error {
	return windows.RunApplication(start)
}
