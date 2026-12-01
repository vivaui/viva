//go:build darwin && !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

func nativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	return darwinplatform.SetSensitiveClipboardText(value)
}
