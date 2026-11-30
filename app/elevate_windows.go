//go:build windows

package app

import (
	"errors"
	"fmt"

	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func nativeElevated() bool { return windowsplatform.Elevated() }

func nativeStartElevated(executable string, args []string) error {
	err := windowsplatform.StartElevated(executable, args)
	if errors.Is(err, windowsplatform.ErrElevationDeclined) {
		return fmt.Errorf("%w", ErrElevationDeclined)
	}
	return err
}
