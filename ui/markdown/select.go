package markdown

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// selecting is the gesture of a Selectable view.
type selecting struct {
	run      ui.TextSelection
	last     gfx.PointerEvent // of the drag
	scroll   ui.SelectionScroll
	id       gfx.ID // of the control, once the pointer was on it
	focused  bool   // it had the keyboard in the last paint
	menuOpen bool
	menuWas  bool // it was open in the last paint: the keyboard is on its way back
	menuAt   gfx.Point
	menuBody func(*ui.MenuItems)

	at   func(gfx.Point) (ui.TextPoint, bool)
	text func(int) string
}

// prepareSelecting makes the functions the events use once, so that they allocate nothing.
func (m *State) prepareSelecting() {
	s := &m.selecting
	s.at = func(point gfx.Point) (ui.TextPoint, bool) {
		offset, ok := m.View.OffsetAt(point)
		return ui.TextPoint{Offset: offset}, ok
	}
	s.text = func(int) string { return m.View.PlainText() }
	s.menuBody = m.selectionMenu
}

// follow declares what a Selectable control does besides the pointer: its keys and its menu.
func (m *State) follow(box ui.Box) {
	s := &m.selecting
	canvas := ui.Canvas()
	if canvas == nil {
		return
	}
	switch focused := canvas.Focused(); {
	case focused.IsZero() || s.menuOpen || s.menuWas:
	case focused == s.id:
		s.focused = true
	case s.focused:
		// Another control has the keyboard now, so a copy is about that one.
		s.focused = false
		m.ClearSelection()
	}
	s.menuWas = s.menuOpen
	if s.run.Dragging() {
		// What the last step scrolled under the pointer is in the last paint.
		s.scroll.Step(s.last.Y, m.lineHeight())
		s.last.Kind = gfx.PointerMove
		m.selectWith(s.last)
	}
	if box.Shortcut(ui.Primary, "c") {
		m.copySelection()
	}
	if box.Shortcut(ui.Primary, "a") {
		m.SelectAll()
	}
	ui.ContextMenuAt(box, &s.menuOpen, s.menuAt, s.menuBody)
}

func (m *State) selectionMenu(menu *ui.MenuItems) {
	labels := ui.CurrentPage().EditMenuLabels()
	if menu.Item(labels.Copy).Keys(ui.Primary, "c").Disabled(m.SelectedText() == "").Clicked() {
		m.copySelection()
	}
	menu.Separator()
	if menu.Item(labels.SelectAll).Keys(ui.Primary, "a").Disabled(m.TextLen() == 0).Clicked() {
		m.SelectAll()
	}
}

func (m *State) copySelection() {
	if text := m.SelectedText(); text != "" {
		_ = ui.SetClipboardText(text)
	}
}

// SelectAll selects the whole rendered text.
func (m *State) SelectAll() {
	m.selecting.run.Select(ui.TextPoint{}, ui.TextPoint{Offset: m.TextLen()})
	m.Selection = Selection{Focus: m.TextLen()}
}

// ClearSelection drops the selection.
func (m *State) ClearSelection() {
	m.selecting.run.Clear()
	m.Selection = Selection{}
}

// selectWith follows a pointer event of a Selectable view.
func (m *State) selectWith(event gfx.PointerEvent) gfx.EventResult {
	s := &m.selecting
	if _, link := m.LinkIndex(event.Target); link && !s.run.Dragging() {
		return gfx.EventResult{} // a press on it is for the link
	}
	if event.Kind == gfx.PointerDown {
		s.id = event.Target
		if event.Button == gfx.PointerButtonSecondary {
			s.menuOpen, s.menuAt = true, gfx.Point{X: event.X, Y: event.Y}
			return gfx.EventResult{Handled: true, Repaint: true, Focus: s.id}
		}
	}
	s.last = event
	done := s.run.PointerWithText(event, s.at, s.text)
	if !done.Handled {
		return gfx.EventResult{}
	}
	m.Selection = Selection{Anchor: s.run.Anchor.Offset, Focus: s.run.Focus.Offset}
	result := gfx.EventResult{Handled: true, Repaint: done.Changed}
	if event.Kind == gfx.PointerDown {
		result.Focus = s.id
	}
	return result
}

// lineHeight is how far a drag past the edge scrolls at a time.
func (m *State) lineHeight() float32 {
	if m.Style.LineHeight > 0 {
		return m.Style.LineHeight
	}
	return 20
}

// selectionKey handles the keys of a Selectable view that are not shortcuts.
func (m *State) selectionKey(event gfx.KeyEvent) gfx.EventResult {
	if event.Release || event.Key != gfx.KeyEscape || m.Selection.Anchor == m.Selection.Focus {
		return gfx.EventResult{}
	}
	m.ClearSelection()
	return gfx.EventResult{Handled: true, Repaint: true}
}
