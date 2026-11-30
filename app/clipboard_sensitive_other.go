//go:build (!darwin || ios) && !windows && (!linux || android)

package app

func nativeSetSensitiveClipboardText(string) (func() (bool, error), error) {
	return nil, ErrUnsupported
}
