//go:build linux && !android && vivagtk

package linux

func OnClipboardChange(notify func()) error { return onGTKClipboardChange(notify) }

// The direct XCB application has no watch to stop in a GTK-only build.
func stopClipboardWatch() {}
