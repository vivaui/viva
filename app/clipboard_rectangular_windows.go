//go:build !viva_host && windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func defaultNativeSetRectangularClipboardText(value string) error {
	return windowsplatform.SetClipboardRectangularText(value)
}

func defaultNativeClipboardTextWithFormat() (string, bool, error) {
	return windowsplatform.ClipboardTextWithFormat()
}
