package window

// Clipboard is the system's text clipboard as the host of a page offers it: the
// edit menus of the page's fields cut, copy and paste through it, and a
// selectable text area copies and publishes its selection. A page drawn by a
// host that offers none has no Cut, Copy or Paste.
type Clipboard interface {
	// ClipboardText returns the text on the clipboard.
	ClipboardText() (string, error)
	// SetClipboardText puts text on the clipboard.
	SetClipboardText(text string) error
	// SetPrimarySelection makes text the primary selection of a desktop that has
	// one (X11, Wayland), which a middle click pastes; elsewhere it does nothing.
	SetPrimarySelection(text string) error
}

// AsyncClipboard is an optional clipboard capability for page hosts.
// Start the operation in the user gesture. A start error means done is not
// called. The host delivers completion on the page thread, outside paint.
type AsyncClipboard interface {
	ClipboardTextAsync(done func(string, error)) error
	SetClipboardTextAsync(value string, done func(error)) error
}
