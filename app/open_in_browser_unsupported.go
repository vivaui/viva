//go:build !viva_host && !windows && (!darwin || ios) && (!linux || android)

package app

import "fmt"

func defaultNativeOpenInBrowser(string) error {
	return fmt.Errorf("%w: OpenPathInBrowser", ErrUnsupported)
}
