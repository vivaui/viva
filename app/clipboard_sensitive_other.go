//go:build !viva_host && (!darwin || ios) && !windows && (!linux || android)

package app

func defaultNativeSetSensitiveClipboardText(string) (func() (bool, error), error) {
	return nil, ErrUnsupported
}
