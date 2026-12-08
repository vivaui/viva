//go:build !viva_host && !windows

package app

import "fmt"

func defaultNativeElevated() bool { return false }

func defaultNativeStartElevated(string, []string) error {
	return fmt.Errorf("%w: elevated start", ErrUnsupported)
}
