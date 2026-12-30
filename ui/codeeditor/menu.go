package codeeditor

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// MenuLabels names the editor actions. Empty labels use English. The clipboard
// and Select All labels come from the page's EditMenu.
type MenuLabels struct {
	Undo, Redo, ToggleComment, Indent, Outdent string
}

// Menu is the context menu of one code editor. Keep it beside the view. The
// editor's existing text model owns the selection, language rules and history.
// FilterPaste, if set, converts clipboard text to the document's representation.
type Menu struct {
	Labels      MenuLabels
	ReadOnly    bool
	FilterPaste func(string) string

	view     *components.CodeEditor
	document *text.Editor
	rows     func(*ui.MenuItems)
}

// Declare attaches the menu to a codeeditor.View or the slot naming a custom
// code canvas with LabelFor. The target's identity must be the editor's.
//
//	box := codeeditor.View("Source", editor).Fill()
//	menu.ReadOnly = editor.Snapshot.ReadOnly
//	menu.Declare(box, &editor.Code, editor.Document)
func (m *Menu) Declare(target ui.Box, view *components.CodeEditor, document *text.Editor) {
	if view == nil || document == nil {
		panic("codeeditor: Menu needs a view and document")
	}
	m.view, m.document = view, document
	if m.rows == nil {
		m.rows = m.declareRows
	}
	if canvas := ui.Canvas(); canvas != nil {
		if e, ok := canvas.PointerOn(target.N().ID); ok && e.Kind == gfx.PointerDown && e.Button == gfx.PointerButtonSecondary {
			m.placeCaret(gfx.Point{X: e.X, Y: e.Y})
		}
	}
	ui.ContextMenu(target, m.rows)
}

func (m *Menu) placeCaret(point gfx.Point) {
	doc := m.document
	if _, composing := doc.Composition(); composing || doc.SelectionCount() != 1 {
		return
	}
	offset, ok := m.view.OffsetAt(point)
	if !ok {
		return
	}
	at := doc.RuneIndex(offset)
	sel := doc.Selection()
	if at < sel.Start || at > sel.End {
		doc.SetSelection(text.Range{Start: at, End: at})
	}
}

func (m *Menu) declareRows(menu *ui.MenuItems) {
	doc, labels := m.document, m.Labels
	page := ui.CurrentPage()
	clipboard := page.Clipboard()
	var edit ui.EditMenuLabels
	if l := page.PageConfig().EditMenu; l != nil {
		edit = *l
	}
	edit = edit.WithDefaults()
	_, composing := doc.Composition()
	single := doc.SelectionCount() == 1 && !composing
	writable := single && !m.ReadOnly
	sel := doc.Selection()
	selected := single && sel.Start != sel.End && clipboard != nil
	opts, _ := doc.Code()
	item := func(label, fallback, key string, modifiers gfx.Modifiers, enabled bool) bool {
		if label == "" {
			label = fallback
		}
		return menu.Item(label).Keys(modifiers, key).Disabled(!enabled).Clicked()
	}
	reveal := func() { m.view.Reveal(doc.ByteOffset(doc.Caret())) }
	if item(labels.Undo, "Undo", "z", ui.Primary, writable && doc.CanUndo()) {
		doc.Undo()
		reveal()
	}
	if item(labels.Redo, "Redo", "z", ui.Primary|gfx.ModifierShift, writable && doc.CanRedo()) {
		doc.Redo()
		reveal()
	}
	menu.Separator()
	cut := item(edit.Cut, "", "x", ui.Primary, selected && writable)
	copyText := item(edit.Copy, "", "c", ui.Primary, selected)
	if cut || copyText {
		value := doc.String()[doc.ByteOffset(sel.Start):doc.ByteOffset(sel.End)]
		if async, ok := clipboard.(window.AsyncClipboard); ok {
			rev := doc.Revision()
			_ = async.SetClipboardTextAsync(value, func(err error) {
				if err != nil || !cut || m.document != doc || m.ReadOnly || doc.Revision() != rev || doc.SelectionCount() != 1 {
					return
				}
				if _, composing := doc.Composition(); composing {
					return
				}
				doc.Paste("")
				reveal()
			})
		} else if clipboard.SetClipboardText(value) == nil && cut {
			doc.Paste("")
			reveal()
		}
	}
	if item(edit.Paste, "", "v", ui.Primary, writable && clipboard != nil) {
		applyPaste := func(value string, rev uint64) {
			if value == "" || m.document != doc || m.ReadOnly || doc.Revision() != rev || doc.SelectionCount() != 1 {
				return
			}
			if _, composing := doc.Composition(); composing {
				return
			}
			if m.FilterPaste != nil {
				value = m.FilterPaste(value)
			}
			if value != "" {
				doc.Paste(value)
				reveal()
			}
		}
		rev := doc.Revision()
		if async, ok := clipboard.(window.AsyncClipboard); ok {
			_ = async.ClipboardTextAsync(func(value string, err error) {
				if err != nil {
					return
				}
				applyPaste(value, rev)
			})
		} else if value, err := clipboard.ClipboardText(); err == nil {
			applyPaste(value, rev)
		}
	}
	if item(edit.SelectAll, "", "a", ui.Primary, !composing && doc.RuneCount() > 0) {
		doc.SetSelection(text.Range{End: doc.RuneCount()})
	}
	menu.Separator()
	if item(labels.ToggleComment, "Toggle Line Comment", "/", ui.Primary, writable && opts.LineComment != "") {
		components.CodeEditorToggleComment.Apply(doc)
		reveal()
	}
	if item(labels.Indent, "Indent", "]", ui.Primary, writable) {
		components.CodeEditorIndent.Apply(doc)
		reveal()
	}
	if item(labels.Outdent, "Outdent", "[", ui.Primary, writable) {
		components.CodeEditorOutdent.Apply(doc)
		reveal()
	}
}
