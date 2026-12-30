package codeeditor

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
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

	target   gfx.ID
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
	m.target, m.view, m.document = target.N().ID, view, document
	if m.rows == nil {
		m.rows = m.declareRows
	}
	if canvas := ui.Canvas(); canvas != nil {
		if e, ok := canvas.PointerOn(target.N().ID); ok && e.Kind == gfx.PointerDown && e.Button == gfx.PointerButtonSecondary {
			PlaceMenuCaret(view, document, gfx.Point{X: e.X, Y: e.Y})
		}
	}
	ui.ContextMenu(target, m.rows)
}

// PlaceMenuCaret places the caret at the menu press while preserving a selection
// the press is inside. It reports a change to the editor's selection.
func PlaceMenuCaret(view *components.CodeEditor, doc *text.Editor, point gfx.Point) bool {
	if _, composing := doc.Composition(); composing || doc.SelectionCount() != 1 {
		return false
	}
	offset, ok := view.OffsetAt(point)
	if !ok {
		return false
	}
	at := doc.RuneIndex(offset)
	sel := doc.Selection()
	if at < sel.Start || at > sel.End {
		doc.SetSelection(text.Range{Start: at, End: at})
		return true
	}
	return false
}

func (m *Menu) declareRows(menu *ui.MenuItems) {
	doc, labels := m.document, m.Labels
	_, composing := doc.Composition()
	writable := doc.SelectionCount() == 1 && !composing && !m.ReadOnly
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
	target, before, readOnly := m.target, doc.String(), m.ReadOnly
	ui.EditorMenuItems(menu, target, ui.EditorMenuOptions{
		ReadOnly: m.ReadOnly,
		Resolve: func() *text.Editor {
			if m.target != target || m.document != doc || m.ReadOnly != readOnly {
				return nil
			}
			return m.document
		},
		Changed: func() {
			if doc.String() != before {
				reveal()
			}
		},
		Paste: func(value string) bool {
			if m.FilterPaste != nil && value != "" {
				value = m.FilterPaste(value)
			}
			if value != "" {
				doc.Paste(value)
				reveal()
			}
			return true
		},
	})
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
