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

// AsyncClipboard is optionally implemented by a Clipboard whose platform
// delivers reads and writes asynchronously (such as a browser, where
// Clipboard.readText and Clipboard.writeText return Promises). When a host
// provides an AsyncClipboard, shared edit menus use these methods instead of
// the synchronous ones and guard completions against intervening editor changes
// via text.Editor.Revision. Callbacks run on the page's thread, exactly once
// after a nil error return.
type AsyncClipboard interface {
	ClipboardTextAsync(done func(string, error)) error
	SetClipboardTextAsync(text string, done func(error)) error
}
