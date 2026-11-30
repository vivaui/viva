//go:build linux && !android

package app

import linuxplatform "github.com/vivaui/viva/internal/platform/linux"

func nativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	clearFn, err := linuxplatform.SetSensitiveClipboardText(value)
	if err != nil {
		return nil, linuxSystemError(err)
	}
	return func() (bool, error) {
		cleared, clearErr := clearFn()
		return cleared, linuxSystemError(clearErr)
	}, nil
}
