//go:build !viva_host && darwin && !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

func defaultNativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	return darwinplatform.SetSensitiveClipboardText(value)
}
