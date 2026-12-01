//go:build windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func nativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	return windowsplatform.SetSensitiveClipboardText(value)
}
