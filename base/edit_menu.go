package base

import (
	"errors"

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

// EditMenuLabels are the words of the page's edit menus, PageConfig.EditMenu with
// the English ones for what it leaves out, for a control that opens a menu of its
// own on text the user can copy.
func (p *Page) EditMenuLabels() EditMenuLabels {
	var labels EditMenuLabels
	if p != nil && p.config.EditMenu != nil {
		labels = *p.config.EditMenu
	}
	return labels.WithDefaults()
}

// declareEditMenus declares the edit menus of the fields of the paint.
func (p *Page) declareEditMenus() {
	labels := p.EditMenuLabels()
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
		entry.menuActive = true
		p.editorMenuRows(menu, labels, id, field.ensure(), true, EditorMenuOptions{
			Resolve: func() *text.Editor {
				if live := p.liveField(id); live == entry && live.field == field &&
					live.editMenu && live.readOnly == readOnly && live.secure == secure && !live.disabled {
					return field.editor
				}
				return nil
			},
			ReadOnly: readOnly, Secure: secure, SingleLine: !entry.area,
			Paste: func(value string) bool {
				paste := p.fieldPaste(id)
				return paste != nil && paste(value)
			},
		})
	})
}

// EditorMenuOptions connects the standard menu to a caller-drawn text surface.
// Resolve must return the editor that currently owns the target, or nil when
// the target is inactive. Changed reports an accepted edit or selection.
type EditorMenuOptions struct {
	Resolve                      func() *text.Editor
	Changed                      func()
	Paste                        func(string) bool
	ReadOnly, Secure, SingleLine bool
}

// EditorMenu attaches the standard edit menu to a caller-drawn text surface.
// A host with a native editing menu keeps that menu for writable surfaces.
func EditorMenu(target Box, options EditorMenuOptions) {
	c := current()
	page, canvas := c.page, c.f.Surface
	if options.Resolve == nil || page.clipboard == nil || canvas == nil ||
		(canvas.NativeTextMenu() && !options.ReadOnly) {
		return
	}
	id := target.N().ID
	labels := page.EditMenuLabels()
	ContextMenu(target, func(menu *MenuItems) {
		if editor := options.Resolve(); editor != nil {
			page.editorMenuRows(menu, labels, id, editor, false, options)
		}
	})
}

// EditorMenuItems adds the standard clipboard and selection rows to a richer
// editor context menu. The caller supplies the same target it used for the menu.
func EditorMenuItems(menu *MenuItems, id gfx.ID, options EditorMenuOptions) {
	page := current().page
	if options.Resolve == nil {
		return
	}
	if editor := options.Resolve(); editor != nil {
		page.editorMenuRows(menu, page.EditMenuLabels(), id, editor, false, options)
	}
}

func (p *Page) editorMenuRows(menu *MenuItems, labels EditMenuLabels, id gfx.ID, editor *text.Editor, multiPaste bool, options EditorMenuOptions) {
	selection := editor.Selection()
	_, composing := editor.Composition()
	single := editor.SelectionCount() == 1 && !composing
	selected := selection.Start != selection.End && single && p.clipboard != nil
	if !options.Secure {
		if menu.Item(labels.Cut).Keys(Primary, "x").Disabled(!selected || options.ReadOnly).Clicked() {
			p.editFocus = id
			p.editMenuCut(id, editor, options, selectedText(editor, selection))
		}
		if menu.Item(labels.Copy).Keys(Primary, "c").Disabled(!selected).Clicked() {
			p.editFocus = id
			p.WriteClipboardText(selectedText(editor, selection))
		}
	}
	if menu.Item(labels.Paste).Keys(Primary, "v").Disabled(composing || !single && !multiPaste || options.ReadOnly || p.clipboard == nil).Clicked() {
		p.editFocus = id
		p.editMenuPaste(id, editor, options)
	}
	menu.Separator()
	if menu.Item(labels.SelectAll).Keys(Primary, "a").Disabled(editor.RuneCount() == 0 || composing).Clicked() {
		p.editFocus = id
		editor.SetSelection(text.Range{End: editor.RuneCount()})
		if options.Changed != nil {
			options.Changed()
		}
	}
}

func (p *Page) editMenuCut(id gfx.ID, editor *text.Editor, options EditorMenuOptions, value string) {
	apply := func() {
		editor.Paste("")
		if options.Changed != nil {
			options.Changed()
		}
	}
	if clipboard, ok := p.clipboard.(window.AsyncClipboard); ok {
		edit := p.beginClipboardEdit(id, editor)
		if err := clipboard.SetClipboardTextAsync(value, func(err error) {
			if p.finishClipboardEdit(err, edit, options.Resolve) {
				apply()
				p.wakeClipboardEdit()
			}
		}); err != nil {
			p.finishClipboardEdit(err, edit, options.Resolve)
		}
	} else if err := p.clipboard.SetClipboardText(value); err != nil {
		p.clipboardFailed(err)
	} else {
		apply()
	}
}

func (p *Page) editMenuPaste(id gfx.ID, editor *text.Editor, options EditorMenuOptions) {
	apply := func(value string) {
		folded := value
		if options.SingleLine {
			folded = text.SingleLine(value)
		}
		if value != "" && folded == "" {
			return
		}
		if options.Paste != nil && options.Paste(folded) {
			return
		}
		if folded != "" {
			editor.Paste(folded)
			if options.Changed != nil {
				options.Changed()
			}
		}
	}
	if clipboard, ok := p.clipboard.(window.AsyncClipboard); ok {
		edit := p.beginClipboardEdit(id, editor)
		if err := clipboard.ClipboardTextAsync(func(value string, err error) {
			if p.finishClipboardEdit(err, edit, options.Resolve) {
				apply(value)
				p.wakeClipboardEdit()
			}
		}); err != nil {
			p.finishClipboardEdit(err, edit, options.Resolve)
		}
	} else if value, err := p.clipboard.ClipboardText(); err != nil {
		p.clipboardFailed(err)
	} else {
		apply(value)
	}
}

type pendingClipboardEdit struct {
	id   gfx.ID
	edit text.DeferredEdit
}

func (p *Page) beginClipboardEdit(id gfx.ID, editor *text.Editor) *pendingClipboardEdit {
	next := &pendingClipboardEdit{id: id, edit: editor.BeginDeferredEdit()}
	p.clipboardEdit = next
	return next
}

func (p *Page) finishClipboardEdit(err error, pending *pendingClipboardEdit, resolve func() *text.Editor) bool {
	if p.closed || p.clipboardEdit != pending {
		return false
	}
	p.clipboardEdit = nil
	if err != nil {
		p.clipboardFailed(err)
		return false
	}
	if p.View.Frame == nil || p.View.Frame.Surface == nil ||
		p.View.Frame.Surface.Focused() != pending.id && p.editFocus != pending.id {
		return false
	}
	return pending.edit.Take(resolve())
}

func (p *Page) wakeClipboardEdit() {
	if p.invalidator != nil {
		p.invalidator.Invalidate()
	}
}

func (p *Page) clipboardFailed(err error) {
	if !p.closed && p.config.OnClipboardError != nil {
		p.config.OnClipboardError(err)
	}
}

// ErrNoClipboard is returned for a page without a text clipboard.
var ErrNoClipboard = errors.New("ui: the page's host offers no clipboard")

// WriteClipboardText starts writing text from the current user gesture.
// A delayed failure is delivered through PageConfig.OnClipboardError.
func (p *Page) WriteClipboardText(value string) error {
	if p.clipboard == nil {
		return ErrNoClipboard
	}
	var err error
	if clipboard, ok := p.clipboard.(window.AsyncClipboard); ok {
		err = clipboard.SetClipboardTextAsync(value, func(err error) {
			if err != nil {
				p.clipboardFailed(err)
			}
		})
	} else {
		err = p.clipboard.SetClipboardText(value)
	}
	if err != nil {
		p.clipboardFailed(err)
	}
	return err
}

// ReadClipboardText gives done the clipboard's text, from the current user
// gesture: at once, or later on the page thread where the host reads it
// asynchronously, and the page then paints again. A failure is returned or
// delivered through PageConfig.OnClipboardError, and done is not called.
func (p *Page) ReadClipboardText(done func(string)) error {
	if p.clipboard == nil {
		return ErrNoClipboard
	}
	if clipboard, ok := p.clipboard.(window.AsyncClipboard); ok {
		err := clipboard.ClipboardTextAsync(func(value string, err error) {
			if p.closed {
				return
			}
			if err != nil {
				p.clipboardFailed(err)
				return
			}
			done(value)
			p.rootScope.dirty = true
			p.wakeClipboardEdit()
		})
		if err != nil {
			p.clipboardFailed(err)
		}
		return err
	}
	value, err := p.clipboard.ClipboardText()
	if err != nil {
		p.clipboardFailed(err)
		return err
	}
	done(value)
	return nil
}

// selectedText is the text of selection, a range of runes of editor.
func selectedText(editor *text.Editor, selection text.Range) string {
	return editor.String()[editor.ByteOffset(selection.Start):editor.ByteOffset(selection.End)]
}
