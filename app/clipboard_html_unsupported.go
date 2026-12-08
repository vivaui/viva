//go:build !viva_host && !darwin && !windows && !linux && !(js && wasm)

package app

func defaultNativeSetClipboardHTML(html, alt string) error { return ErrUnsupported }
