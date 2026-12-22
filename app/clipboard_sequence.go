//go:build (darwin && !ios) || windows || (linux && !android) || (js && wasm)

package app

// ClipboardSequence identifies the current clipboard without reading its contents.
// Compare nonzero values for equality only. A new copy of the same content also
// changes the sequence. Unlike OnClipboardChange this can detect a change while
// the application is inactive or a notification is still pending. Returns zero
// when unavailable. Supported by macOS, Windows and the private driver clipboard.
func ClipboardSequence() uint32 {
	if system := activeDriverSystem.Load(); system != nil {
		return uint32(system.driver.clipboardGeneration) + 1
	}
	return nativeClipboardSequence()
}
