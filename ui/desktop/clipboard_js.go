//go:build js && wasm

package desktop

import "github.com/vivaui/viva/app"

func (systemClipboard) ClipboardTextAsync(done func(string, error)) error {
	return app.ClipboardTextAsync(done)
}

func (systemClipboard) SetClipboardTextAsync(value string, done func(error)) error {
	return app.SetClipboardTextAsync(value, done)
}
