//go:build !windows

package app

import "fmt"

func nativeElevated() bool { return false }

func nativeStartElevated(string, []string) error {
	return fmt.Errorf("%w: elevated start", ErrUnsupported)
}
