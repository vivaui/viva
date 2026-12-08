//go:build !viva_host && windows

package app

import (
	"errors"
	"fmt"

	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func defaultNativeElevated() bool { return windowsplatform.Elevated() }

func defaultNativeStartElevated(executable string, args []string) error {
	err := windowsplatform.StartElevated(executable, args)
	if errors.Is(err, windowsplatform.ErrElevationDeclined) {
		return fmt.Errorf("%w", ErrElevationDeclined)
	}
	return err
}
