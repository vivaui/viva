//go:build !(js && wasm) || viva_host

package app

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
	done(NotificationPermissionGranted, nil)
	return nil
}
