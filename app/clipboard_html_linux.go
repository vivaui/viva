//go:build linux && !android

package app

import linuxplatform "github.com/vivaui/viva/internal/platform/linux"

func nativeSetClipboardHTML(html, alt string) error {
	return linuxSystemError(linuxplatform.SetClipboardHTML(html, alt))
}

func nativeClipboardHTML() (string, error) {
	html, err := linuxplatform.ClipboardHTML()
	return html, linuxSystemError(err)
}
