package ui

import (
	"errors"

	"github.com/vivaui/viva/base"
)

// EditMenuLabels are the words of the Cut, Copy, Paste and Select All menu every
// TextField and TextArea opens on a secondary press; see PageConfig.EditMenu.
type EditMenuLabels = base.EditMenuLabels

// WithoutEditMenu keeps a TextField or TextArea from that menu, for a field the
// application gives a ContextMenu of its own.
func WithoutEditMenu() Option { return base.WithoutEditMenu() }

// useEditMenu installs the menu painter the edit menu of a TextField or TextArea
// needs. The clipboard is the page's host's (Host.Clipboard).
func useEditMenu() { useMenu() }

// ErrNoClipboard is what SetClipboardText reports for a page whose host offers no
// clipboard.
var ErrNoClipboard = errors.New("ui: the page's host offers no clipboard")

// SetClipboardText puts text on the system clipboard, for a button that copies a
// value (a fingerprint, a command): call it where the press is read. It returns the
// platform's error when the clipboard cannot be written, and ErrNoClipboard for a
// page whose host offers none.
//
//	if ui.Button("Copy").Clicked() { _ = ui.SetClipboardText(m.fingerprint) }
func SetClipboardText(text string) error {
	clipboard := CurrentPage().Clipboard()
	if clipboard == nil {
		return ErrNoClipboard
	}
	return clipboard.SetClipboardText(text)
}
