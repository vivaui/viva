//go:build !(js && wasm) || viva_host

package app

import "github.com/vivaui/viva/internal/hostbridge"

func nativeClipboardTextAsync(done func(string, error)) error {
	value, err := ClipboardText()
	done(value, err)
	return nil
}

func nativeSetClipboardTextAsync(value string, done func(error)) error {
	done(SetClipboardText(value))
	return nil
}

func nativeSetClipboardHTMLAsync(html, alt string, done func(error)) error {
	done(nativeSetClipboardHTML(html, alt))
	return nil
}

func nativeSetClipboardImageAsync(png []byte, done func(error)) error {
	done(nativeSetClipboardImage(png))
	return nil
}

func nativeRequestNotificationPermission(done func(NotificationPermission, error)) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().RequestNotificationPermission; f != nil {
			return f(func(permission uint8, err error) {
				done(NotificationPermission(permission), err)
			})
		}
	}
	done(NotificationPermissionGranted, nil)
	return nil
}
