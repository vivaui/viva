//go:build !viva_host && !windows

package app

func defaultNativeSetRectangularClipboardText(value string) error {
	return nativeSetClipboardText(value)
}

func defaultNativeClipboardTextWithFormat() (string, bool, error) {
	value, err := nativeClipboardText()
	return value, false, err
}
