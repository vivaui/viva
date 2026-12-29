package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// Handlers is how a control of the application's own takes the window's input: a
// terminal, an editor, a canvas the user draws on. The page gives each event whose
// target is the control to it while it is declared; a nil function leaves that
// kind of event to the page as for any element. Keep one in the model, next to the
// control's state: the page holds the pointer while its scope is mounted, and functions made in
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
	// Pinch receives two-finger pinch gestures that begin over the control (or a
	// part of it, see Parts), keeping delivery to that control through PinchEnd,
	// with Scale relative to the gesture start and Delta since the previous
	// event. Returning Handled at PinchBegin claims the gesture so later phases
	// do not reach the host's OnPinch; if the control unmounts mid-gesture,
	// remaining phases of that gesture are dropped.
	Pinch func(gfx.PinchEvent) gfx.EventResult
	// Text gives the platform's text service the control's editor while it has the
	// focus: typing, input methods composing at the caret (TextInput.Bounds places
	// their window) and the clipboard. It is asked only for a control whose Role is
	// RoleTextField or RoleTerminal. What it leaves unset is the control's: its
	// rectangle, and the page's body text size and color.
	Text func(window.TextInputContext) *window.TextInput

	// Claims, when set, reports whether an identity is a part of the control
	// that the control painted under a name of the caller's own, outside Parts:
	// the day of a calendar, which the caller names. The page gives such a
	// part's keys, pointer events and wheel to the control, as it gives them to
	// a part. Keep the function in the model: it runs for each event whose
	// target no control or part names, and it must not allocate.
	Claims func(ID gfx.ID) bool

	parts gfx.Scope // the identities inside the control, made by Control
}

// Parts is the scope of the identities inside the control: Parts().At(i) names its
// part i, a region the control declares in its Draw with Canvas.Hit or HitWithOptions
// (a star of a rating, a close button on a tab, a node of a graph) and can ask about
// with Canvas.Clicked. A key, a pointer event, the wheel or a pinch aimed at a
// part goes to the control's Key, Pointer, Scroll or Pinch, with the part as
// the event's Target, which ID.In(Parts()) turns back into i. It is empty until
// the control has been declared.
//
//	if i, ok := event.Target.In(m.stars.Parts()); ok { m.rating = i + 1 }
func (h *Handlers) Parts() gfx.Scope { return h.parts }

// controlEntry is a Control retained by its declaration scope.
type controlEntry struct {
	ID       gfx.ID
	handlers *Handlers
	owner    *identityOwner
	parts    gfx.Scope
	epoch    uint32
	// claimed says the control is in Page.claims, the Controls that claim parts.
	claimed bool
}

// Route capabilities share one optional entry point on an identity owner.
// Ordinary scopes allocate no route records.
type routeScope struct {
	controls         []gfx.ID
	scrolls          *scrollScope
	lists            *listScope
	fields           *fieldScope
	numeric          *numericScope
	roving           *rovingScope
	groups           *focusScope
	drops            *fileDropScope
	drags            *dragScope
	trees            *treeScope
	tables           *tableRouteScope
	forms            *formScope
	modals           *modalScope
	drawers          *drawerScope
	alerts           *alertScope
	focusBindings    *focusBindingScope
	effects          *effectScope
	dialogs          *dialogScope
	menuDeclarations *menuDeclarationScope
	anchor           *memoAnchorLocation
	popovers         *popoverScope
	combos           *comboScope
	textSelections   *textSelectionScope
	declarations     []declarationRoute
	pickers          *pickerScope
	toasts           *toastScope
	selects          *selectScope
	deriveds         []*derivedCore // the derived values the scope declared, in declaration order
	// popups are the elements this scope opened as Popups, by node index, for
	// the paint that declared them: what tells whether one is placed at page
	// coordinates, and so does not move with the scope (see finishScopePopups).
	popups []int32
}

func (owner *identityOwner) popupCount() int {
	if owner.routes == nil {
		return 0
	}
	return len(owner.routes.popups)
}

// notePopup records that the current scope opened a Popup.
func (p *Page) notePopup(node int32) {
	owner := p.identityOwner()
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	owner.routes.popups = append(owner.routes.popups, node)
	owner.touched++
}

// finishScopePopups ends the declaration of a scope: a popup placed at page
// coordinates does not move with the scope that holds it, so a scope that holds
// one is declared again when it moves, as one that holds a Scroll is. The
// parent of a scope that holds one is declared again with it.
func (p *Page) finishScopePopups(entry *memoEntry) {
	if entry.childAbsolute {
		entry.absolute = true
	}
	if !entry.absolute && entry.routes != nil {
		f := p.View.Frame
		for _, node := range entry.routes.popups {
			if n := &f.Nodes[node]; n.AnchorRef == 0 {
				entry.absolute = true
				break
			}
		}
	}
	p.passAbsolute(entry)
}

// passAbsolute tells the scope being declared that a scope it holds does not
// move with it.
func (p *Page) passAbsolute(entry *memoEntry) {
	if !entry.absolute {
		return
	}
	if n := len(p.recording); n != 0 && p.recording[n-1] != entry {
		p.recording[n-1].childAbsolute = true
	}
}

func (owner *identityOwner) controlCount() int {
	if owner.routes == nil {
		return 0
	}
	return len(owner.routes.controls)
}

// Control declares an element that takes its input through h: a control of the
// application's own, named by its place (or the Key or Part before it) like any
// element, and focusable. It is an empty box: give it a size or let it grow, and
// paint it with Draw, where DrawContext.State says whether it has the focus.
//
//	ui.Control("Terminal", &m.term.input).Grow(1).FillWidth().Draw(m.term.draw)
//
// A Memo retains the control's input routes when its declaration is skipped.
func Control(Label string, h *Handlers) Box {
	c := current()

	p := c.page
	if h == nil {
		panic("ui: Control needs its Handlers")
	}
	id := p.ControlID(pkControl)
	role := h.Role
	if role == 0 {
		role = gfx.RoleGroup
	}
	h.parts = p.tree.Sub(id.Scope(), id.Name())
	p.keepControl(id, h)
	if p.pointerRoute == nil {
		p.keyRoute, p.pointerRoute = (*Page).RouteKey, (*Page).routePointer
	}
	theme := &c.f.Palette
	// What the text service is given when Text leaves it unset: the page's body text.
	return c.f.Slot().HitWith(id, Label, gfx.HitOptions{Role: role, Cursor: h.Cursor, TextSelection: h.TextSelection,
		TextSize: theme.Metrics.FontSizeM, TextColor: theme.Foreground})
}

func (p *Page) keepControl(id gfx.ID, h *Handlers) {
	p.keepControlInOwner(id, h, p.identityOwner())
}

func (p *Page) keepControlInOwner(id gfx.ID, h *Handlers, owner *identityOwner) {
	entry, exists := p.controls[id]
	// A repeated identity has always routed to its first declaration.
	if exists && entry.epoch == p.epoch {
		return
	}
	if !exists || entry.owner != owner {
		if entry.owner != nil {
			invalidateIdentityOwner(entry.owner)
			p.queueIdentityOwner(entry.owner)
		}
		if owner.routes == nil {
			owner.routes = &routeScope{}
		}
		owner.routes.controls = append(owner.routes.controls, id)
	}
	owner.touched++
	if p.controls == nil {
		p.controls = make(map[gfx.ID]controlEntry)
	}
	if p.pinchRoute == pinchRouteControl && p.pinchControl == id && p.pinchHandlers != h {
		p.dropPinch()
	}
	p.controls[id] = controlEntry{ID: id, handlers: h, parts: h.parts, owner: owner, epoch: p.epoch, claimed: h.Claims != nil}
	if h.Claims != nil && !entry.claimed {
		p.claims = append(p.claims, id)
	}
	p.controlPeak = max(p.controlPeak, len(p.controls))
}

func (p *Page) trimControlRoutes() {
	if p.controls == nil {
		return
	}
	if len(p.controls) == 0 {
		p.controls, p.controlPeak = nil, 0
		return
	}
	if p.controlPeak <= 128 || len(p.controls) > p.controlPeak/4 {
		return
	}
	next := make(map[gfx.ID]controlEntry, len(p.controls))
	for id, entry := range p.controls {
		next[id] = entry
	}
	p.controls, p.controlPeak = next, len(next)
}

// control returns the Handlers of the control named id in the last paint, or nil.
func (p *Page) control(ID gfx.ID) *Handlers {
	if ID.IsZero() {
		return nil
	}
	if entry, ok := p.controls[ID]; ok && entry.owner.current(p.epoch) {
		return entry.handlers
	}
	return nil
}

// controlOf is control for the control that owns id: the one named id, the one
// id is a part of (see Handlers.Parts), or the one whose Handlers claim it.
func (p *Page) controlOf(ID gfx.ID) *Handlers {
	_, h := p.controlEntryOf(ID)
	return h
}

// controlEntryOf returns the owning control identity and Handlers for id.
func (p *Page) controlEntryOf(ID gfx.ID) (gfx.ID, *Handlers) {
	if ID.IsZero() {
		return gfx.ID{}, nil
	}
	if entry, ok := p.controls[ID]; ok && entry.owner.current(p.epoch) {
		return entry.ID, entry.handlers
	}
	if ID.Scope() == 0 || p.tree == nil {
		return gfx.ID{}, nil
	}
	// Parts is the direct child scope named by the control's own identity.
	scope := ID.Scope()
	id := p.tree.Parent(scope).ID(p.tree.ScopeName(scope))
	if entry, ok := p.controls[id]; ok && entry.parts == scope && entry.owner.current(p.epoch) {
		return entry.ID, entry.handlers
	}
	// A control that paints parts under the caller's own names claims them, in
	// declaration order.
	for _, claimed := range p.claims {
		if entry, ok := p.controls[claimed]; ok && entry.owner.current(p.epoch) && entry.handlers.Claims(ID) {
			return entry.ID, entry.handlers
		}
	}
	return gfx.ID{}, nil
}
