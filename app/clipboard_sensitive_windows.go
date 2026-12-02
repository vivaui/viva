//go:build !viva_host && windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func defaultNativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	return windowsplatform.SetSensitiveClipboardText(value)
}
