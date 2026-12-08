//go:build !viva_host && !windows && !darwin && !linux

package app

import "fmt"

func defaultNativeOpenWith(_, _ string) error {
	return fmt.Errorf("%w: OpenWith", ErrUnsupported)
}
