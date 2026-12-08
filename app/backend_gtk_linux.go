//go:build linux && !viva_host && vivagtk

package app

import (
	"github.com/vivaui/viva/internal/platform"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func defaultRunNative(config platform.Config) error { return linuxplatform.RunGTK(config) }
func defaultRunNativeApplication(start platform.ApplicationStart) error {
	return linuxplatform.RunGTKApplication(start)
}
