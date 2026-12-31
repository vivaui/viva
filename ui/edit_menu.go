package ui

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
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
var ErrNoClipboard = base.ErrNoClipboard

// SetClipboardText puts text on the system clipboard, for a button that copies a
// value (a fingerprint, a command): call it where the press is read. It returns the
// platform's start error, or ErrNoClipboard when the host offers none. A delayed
// failure is delivered through PageConfig.OnClipboardError.
//
//	if ui.Button("Copy").Clicked() { _ = ui.SetClipboardText(m.fingerprint) }
func SetClipboardText(text string) error {
	return CurrentPage().WriteClipboardText(text)
}

// EditorMenuOptions connects the standard edit menu to a custom text surface.
type EditorMenuOptions = base.EditorMenuOptions

// EditorMenu attaches the standard edit menu to a custom text surface.
func EditorMenu(target Box, options EditorMenuOptions) {
	useEditMenu()
	base.EditorMenu(target, options)
}

// EditorMenuItems adds the standard clipboard and selection rows to a richer
// context menu for the specified editor target.
func EditorMenuItems(menu *MenuItems, id gfx.ID, options EditorMenuOptions) {
	base.EditorMenuItems(menu, id, options)
}
