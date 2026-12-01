package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// Handlers is how a control of the application's own takes the window's input: a
// terminal, an editor, a canvas the user draws on. The page gives each event whose
// target is the control to it while it is declared; a nil function leaves that
// kind of event to the page as for any element. Keep one in the model, next to the
// control's state: the page holds the pointer for a paint, and functions made in
// each paint would allocate.
//
// A press on the control focuses it, as on any element, so its keys follow. Return Handled for
// what the control acted on; a key it leaves unhandled goes on to the page (Tab
// moves the focus on, Escape closes the overlay it is in).
type Handlers struct {
	// Role is what assistive technology and the platform's text service take the
	// control for. Zero is a group. RoleTextField or RoleTerminal make it a target
	// of typing, given to Text.
	Role gfx.Role
	// TextSelection is the selected output of a RoleTerminal control.
	TextSelection *gfx.TextSelection
	// Cursor is the pointer shown over the control while the pointer is over
	// it, and while a press it took is still held. Zero is the platform's
	// arrow; a control of text the user selects, such as an editor or a
	// terminal, gives PointerCursorText. A part declared in Draw with
	// HitWithOptions keeps the cursor of its own options.
	Cursor gfx.PointerCursor
	// Key receives the keys pressed while the control has the focus, or a part of it
	// does (see Parts): named keys with their Key, and a printable key, typed with
	// no modifier but Shift, with its Text (and Key zero), which a window offers as a
	// shortcut when nothing edits text. A control of Role RoleTextField or
	// RoleTerminal takes typed text through Text instead.
	Key func(gfx.KeyEvent) gfx.EventResult
	// Pointer receives the presses, moves and releases over the control, and the
	// moves and release of a press it took while the pointer is held.
	Pointer func(gfx.PointerEvent) gfx.EventResult
	// Scroll receives the wheel over the control; what it leaves unhandled scrolls
	// what the control is in.
	Scroll func(gfx.ScrollEvent) gfx.EventResult
	// Text gives the platform's text service the control's editor while it has the
	// focus: typing, input methods composing at the caret (TextInput.Bounds places
	// their window) and the clipboard. It is asked only for a control whose Role is
	// RoleTextField or RoleTerminal. What it leaves unset is the control's: its
	// rectangle, and the page's body text size and color.
	Text func(window.TextInputContext) *window.TextInput

	parts gfx.Scope // the identities inside the control, made by Control
}

// Parts is the scope of the identities inside the control: Parts().At(i) names its
// part i, a region the control declares in its Draw with Canvas.Hit or HitWithOptions
// (a star of a rating, a close button on a tab, a node of a graph) and can ask about
// with Canvas.Clicked. A key, a pointer event or the wheel aimed at a part goes to
// the control's Key, Pointer or Scroll, with the part as the event's Target, which
// ID.In(Parts()) turns back into i. It is empty until the control has been declared.
//
//	if i, ok := event.Target.In(m.stars.Parts()); ok { m.rating = i + 1 }
func (h *Handlers) Parts() gfx.Scope { return h.parts }

// controlEntry is a Control declared in the last paint.
type controlEntry struct {
	ID       gfx.ID
	handlers *Handlers
}

// Control declares an element that takes its input through h: a control of the
// application's own, named by its place (or the Key or Part before it) like any
// element, and focusable. It is an empty box: give it a size or let it grow, and
// paint it with Draw, where DrawContext.State says whether it has the focus.
//
//	ui.Control(c, "Terminal", &m.term.input).Grow(1).FillWidth().Draw(m.term.draw)
//
// Not inside a Memo: a copied part is not declared, and its control would take no input.
func Control(c C, Label string, h *Handlers) Box {
	p := c.page
	p.ForbidInMemo("Control")
	if h == nil {
		panic("ui: Control needs its Handlers")
	}
	id := p.ControlID(pkControl)
	role := h.Role
	if role == 0 {
		role = gfx.RoleGroup
	}
	h.parts = p.tree.Sub(id.Scope(), id.Name())
	p.controls = append(p.controls, controlEntry{ID: id, handlers: h})
	if p.pointerRoute == nil {
		p.keyRoute, p.pointerRoute = (*Page).RouteKey, (*Page).routePointer
	}
	theme := &c.f.Palette
	// What the text service is given when Text leaves it unset: the page's body text.
	return c.f.Slot().HitWith(id, Label, gfx.HitOptions{Role: role, Cursor: h.Cursor, TextSelection: h.TextSelection,
		TextSize: theme.Metrics.FontSizeM, TextColor: theme.Foreground})
}

// control returns the Handlers of the control named id in the last paint, or nil.
func (p *Page) control(ID gfx.ID) *Handlers {
	if ID.IsZero() {
		return nil
	}
	for i := range p.controls {
		if p.controls[i].ID == ID {
			return p.controls[i].handlers
		}
	}
	return nil
}

// controlOf is control for the control that owns id: the one named id, or the one
// id is a part of (see Handlers.Parts).
func (p *Page) controlOf(ID gfx.ID) *Handlers {
	if h := p.control(ID); h != nil {
		return h
	}
	if ID.IsZero() || ID.Scope() == 0 {
		return nil
	}
	for i := range p.controls {
		if h := p.controls[i].handlers; h.parts == ID.Scope() {
			return h
		}
	}
	return nil
}
