package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

// EditMenuLabels are the words of the menu a TextField or TextArea opens on a
// secondary press. A label left empty is English.
type EditMenuLabels = gfx.TextMenuLabels

// WithoutEditMenu keeps a TextField or TextArea from the standard edit menu, for
// a field whose application declares a ContextMenu of its own on it.
func WithoutEditMenu() Option { return Option{plain: true} }

func hasEditMenu(opts []Option) bool {
	for _, option := range opts {
		if option.plain {
			return false
		}
	}
	return true
}

// HasEditFocus reports whether the field or its edit menu has the keyboard.
// A compound control that commits on blur can use it after declaring the field
// so opening the menu does not replace the text or discard the selection.
func (field *Field) HasEditFocus() bool {
	return !field.ID.IsZero() && (field.focused || field.mount != nil && field.mount.editMenu && field.mount.menuActive)
}

// The field owns its edit-menu capability. The page declares overlays outside
// cached content, using the field's retained identity and input geometry.
func (p *Page) addEditMenu(b Box, field *Field, area bool) {
	c := current()

	if p.clipboard == nil || PaintMenu == nil {
		return
	}
	if entry := p.fieldRoutes[b.N().ID]; entry != nil {
		p.editMenusFn = (*Page).declareEditMenus
		entry.editMenu, entry.layer = true, WidgetsOf(c.f).layer
	}
}

// declareEditMenus declares the edit menus of the fields of the paint.
func (p *Page) declareEditMenus() {
	var labels EditMenuLabels
	if p.config.EditMenu != nil {
		labels = *p.config.EditMenu
	}
	labels = labels.WithDefaults()
	for _, entry := range p.fields {
		entry.menuActive = false
		if entry.editMenu {
			p.declareEditMenu(entry, labels)
		}
	}
}

func (p *Page) declareEditMenu(entry *fieldEntry, labels EditMenuLabels) {
	c := current()

	readOnly, secure := entry.readOnly, entry.secure
	if entry.disabled {
		return
	}
	if canvas := c.f.Surface; canvas != nil && canvas.NativeTextMenu() && !readOnly {
		// The window shows the system's menu for a secondary press on a text field
		// it has an editor for; a read-only field has none, and keeps this one.
		return
	}
	widgets := WidgetsOf(c.f)
	layer := widgets.layer
	widgets.layer = entry.layer
	defer func() { widgets.layer = layer }()

	field, id := entry.field, entry.ID
	contextMenuTarget(Box{}, entry, 0, nil, func(menu *MenuItems) {
		// Keep the edit session through the paint that returns focus after
		// a menu action. Field declarations run before the menu is built.
		entry.menuActive = true
		editor := field.ensure()
		// The item chosen acts on this field and leaves the keyboard on it, in the
		// paint after the menu has closed: a menu in a Dialog gives the keyboard back
		// to where it was only while the menu's own scope still traps it.
		chosen := func() bool {
			p.editFocus = id
			return true
		}
		selection := editor.Selection()
		_, composing := editor.Composition()
		selected := selection.Start != selection.End && editor.SelectionCount() == 1 && !composing
		editable := !readOnly && !composing
		if !secure {
			if menu.Item(labels.Cut).Keys(Primary, "x").Disabled(!selected || !editable).Clicked() && chosen() {
				value := selectedText(editor, selection)
				rev := editor.Revision()
				applyCut := func() {
					if p.closed || entry.disabled || entry.readOnly || entry.secure {
						return
					}
					current := field.ensure()
					if current != editor || current.Revision() != rev || current.SelectionCount() != 1 {
						return
					}
					if _, composing := current.Composition(); composing {
						return
					}
					current.Paste("")
				}
				if async, ok := p.clipboard.(window.AsyncClipboard); ok {
					_ = async.SetClipboardTextAsync(value, func(err error) {
						if err != nil {
							return
						}
						applyCut()
						p.wake()
					})
				} else if p.clipboard.SetClipboardText(value) == nil {
					applyCut()
				}
			}
			if menu.Item(labels.Copy).Keys(Primary, "c").Disabled(!selected).Clicked() && chosen() {
				writeClipboardText(p.clipboard, selectedText(editor, selection))
			}
		}
		if menu.Item(labels.Paste).Keys(Primary, "v").Disabled(!editable).Clicked() && chosen() {
			rev := editor.Revision()
			applyPaste := func(value string) {
				if p.closed || entry.disabled || entry.readOnly {
					return
				}
				current := field.ensure()
				if current != editor || current.Revision() != rev {
					return
				}
				if _, composing := current.Composition(); composing {
					return
				}
				folded := value
				if !entry.area {
					folded = text.SingleLine(value)
				}
				switch paste := p.fieldPaste(id); {
				case value != "" && folded == "":
					// None of the text is left on one line: there is nothing to paste.
				case paste != nil && paste(folded):
					// Box.OnPaste took it, as it takes a paste from the keyboard.
				case folded != "":
					current.Paste(folded)
				}
			}
			if async, ok := p.clipboard.(window.AsyncClipboard); ok {
				_ = async.ClipboardTextAsync(func(value string, err error) {
					if err != nil {
						return
					}
					applyPaste(value)
					p.wake()
				})
			} else {
				value, err := p.clipboard.ClipboardText()
				if err != nil {
					value = ""
				}
				applyPaste(value)
			}
		}
		menu.Separator()
		if menu.Item(labels.SelectAll).Keys(Primary, "a").Disabled(editor.RuneCount() == 0 || composing).Clicked() && chosen() {
			editor.SetSelection(text.Range{Start: 0, End: editor.RuneCount()})
		}
	})
}

func (p *Page) wake() {
	if p.invalidator != nil {
		p.invalidator.Invalidate()
	}
}

func writeClipboardText(clipboard window.Clipboard, value string) {
	if async, ok := clipboard.(window.AsyncClipboard); ok {
		_ = async.SetClipboardTextAsync(value, func(error) {})
		return
	}
	_ = clipboard.SetClipboardText(value)
}

// selectedText is the text of selection, a range of runes of editor.
func selectedText(editor *text.Editor, selection text.Range) string {
	return editor.String()[editor.ByteOffset(selection.Start):editor.ByteOffset(selection.End)]
}
