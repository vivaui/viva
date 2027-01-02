//go:build !ios

package app

import (
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/darwin"
)

func runNative(config platform.Config) error { return darwin.Run(config) }

// prepareNativeGraphics prepares nothing here: the window makes its graphics
// device when it opens.
func prepareNativeGraphics(mode platform.Renderer) (release func()) { return func() {} }

func runNativeApplication(start platform.ApplicationStart) error {
	return darwin.RunApplication(start)
}

func checkNativeApplicationThread() error { return darwin.CheckApplicationThread() }
