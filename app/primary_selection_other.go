//go:build !viva_host && (!linux || android)

package app

func defaultNativeSetPrimarySelection(string) error  { return ErrUnsupported }
func defaultNativePrimarySelection() (string, error) { return "", ErrUnsupported }
