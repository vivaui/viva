// Package hovercard is the opt-in page hover card: a non-modal preview
// that appears beside the anchor the pointer rests on, stays open while the
// pointer moves into it, and closes after the pointer leaves.
//
// The anchor is an element the caller already declared. A page popup paints
// the surface and holds the title, description and body as page children.
// The view keeps its hover timing in page-owned state, so the declaration
// can be a fresh value on every paint:
//
//	anchor := ui.Button("@viva-framework").Outline().Width(180)
//	hovercard.View("@viva-framework", &hovercard.Card{
//		Anchor:      anchor,
//		Title:       "Viva Framework",
//		Description: "Go-first, GPU-native desktop UI.",
//		Body: func() {
//			ui.Text("Native, retained and allocation-aware").Muted()
//		},
//	})
//
// The zero value opens after DefaultOpenDelay and closes after
// DefaultCloseDelay; Delays selects another timing, including zero. The view
// asks the canvas for a frame only while a delay is running, so an open idle
// card schedules no work.
//
// It is a separate package so an application that does not import it pays
// nothing for it.
package hovercard

import (
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Side is the edge of the anchor the card opens on. It aliases the component's
// vocabulary so a page that declares a card reads through this package alone.
type Side = components.HoverCardSide

// The anchor edges a card opens on.
const (
	Bottom = components.HoverCardBottom
	Top    = components.HoverCardTop
	Right  = components.HoverCardRight
	Left   = components.HoverCardLeft
)

// Align positions the card along the anchor's cross axis.
type Align = components.HoverCardAlign

// The alignments along the anchor's cross axis.
const (
	Center = components.HoverCardAlignCenter
	Start  = components.HoverCardAlignStart
	End    = components.HoverCardAlignEnd
)

// The default timing and size of a card.
const (
	// DefaultOpenDelay is how long the pointer rests on the anchor before the
	// card opens.
	DefaultOpenDelay = 700 * time.Millisecond
	// DefaultCloseDelay is how long the card waits after the pointer leaves the
	// anchor and the card before it closes, so moving from one to the other
	// keeps it open.
	DefaultCloseDelay = 300 * time.Millisecond
	// DefaultWidth is the card's width when Width is not set.
	DefaultWidth = float32(256)
	// DefaultSideOffset is the gap between the anchor and the card.
	DefaultSideOffset = float32(4)
	// surfaceMargin is the space the card keeps from the viewport's edges.
	surfaceMargin = float32(8)
)

// Card is one page hover card. Declare it where the anchor is declared;
// the view keeps the hover state in the page, so a fresh value each paint is
// the normal call site. Keep Open in the application's model when the
// application needs to read or set the open state itself.
type Card struct {
	// Anchor is the element the card describes, declared before View in the
	// same paint. The card uses that element's laid-out geometry.
	Anchor ui.Box
	// Title and Description are the card's heading text. They are page children
	// and stay visible in the declaration.
	Title, Description string
	// Body declares the card's content, as any container's children. It is nil
	// for a card with only a heading.
	Body func()
	// Offset is the gap to the anchor, DefaultSideOffset when zero.
	// AlignOffset shifts the card along the anchor from where Align put it,
	// positive toward the end.
	Offset, AlignOffset float32
	// Fill, Border, Radius and Shadow override the card's surface. Each zero
	// value keeps the corresponding default from components.PopupRecipe.
	Fill, Border gfx.Color
	Radius       float32
	Shadow       gfx.ShadowLevel
	// Open, when non-nil, is the caller's copy of the card's open state. View
	// writes it when hover opens and closes the card, so an application that
	// wants to read the state holds only this value. The hover timing stays in
	// the view; the value is not a second source of truth.
	Open *bool
	// OnOpenChange is called when the view opens or closes the card because of
	// the pointer. It is not called for a caller's own write to Open. It runs
	// during the paint, so it must not declare elements.
	OnOpenChange func(open bool)

	side      Side
	align     Align
	width     float32
	openDelay time.Duration
	closeWait time.Duration
	delays    bool
	disabled  bool
}

// Side selects the anchor edge the card opens on.
func (card *Card) Side(side Side) *Card { card.side = side; return card }

// Align lines the card up with the anchor along its cross axis.
func (card *Card) Align(align Align) *Card { card.align = align; return card }

// Width fixes the card's width; zero keeps DefaultWidth.
func (card *Card) Width(width float32) *Card { card.width = width; return card }

// Delays selects how long the pointer rests before the card opens, and how long
// it waits after leaving before the card closes. Either may be zero.
func (card *Card) Delays(open, close time.Duration) *Card {
	card.openDelay, card.closeWait, card.delays = open, close, true
	return card
}

// Disabled suppresses the card for a disabled anchor. Disabled() is Disabled(true).
func (card *Card) Disabled(disabled ...bool) *Card {
	card.disabled = len(disabled) == 0 || disabled[0]
	return card
}

// hoverState is the page-owned state of one declaration. It holds the timing,
// the last card rectangle and the stable declaimers, so a warm paint allocates
// nothing for the package.
type hoverState struct {
	open         bool
	pendingOpen  bool
	pendingClose bool
	since        time.Duration
	contentRect  gfx.Rect

	title       string
	description string
	body        func()
	children    func()
	saveBounds  func(*ui.DrawContext)
	callerOpen  *bool
	onChange    func(bool)
	closeFn     func()
}

// View declares the hover card and returns the anchor element. label names the
// anchor for assistive technology; the card announces Title when it has one.
// The anchor must be declared in the same paint and is left as declared unless
// it has no identity, in which case View gives it one for hover detection.
func View(label string, card *Card) ui.Box {
	if card == nil {
		panic("hovercard: View needs a Card")
	}
	anchor := card.Anchor
	if !anchor.Valid() {
		panic("hovercard: Card.Anchor must be declared before View")
	}
	canvas := ui.Canvas()
	state := ui.State[hoverState]("hovercard")
	if state.children == nil {
		// One declaimer for the life of this declaration: a warm paint reuses
		// the same functions, as the other page views do.
		state.children = func() { state.declareChildren() }
		state.saveBounds = func(d *ui.DrawContext) { state.contentRect = d.Rect }
		state.closeFn = state.closeForSight
	}
	// The anchor watcher only needs these two bindings. Keeping the whole
	// declaration here would allocate a fresh Card on every paint.
	state.callerOpen, state.onChange = card.Open, card.OnOpenChange

	anchorID := anchor.N().ID
	contentID := ui.ID()
	if anchorID.IsZero() {
		anchorID = ui.ID()
		anchor = anchor.Hit(anchorID, label)
	}

	if card.disabled {
		state.pendingOpen, state.pendingClose = false, false
		return anchor
	}

	page := ui.CurrentPage()
	pointerIn, pointer := page.GetPointerIn(), page.GetPointer()
	onAnchor := canvas.Hovered() == anchorID || pointerIn && hoveredWithin(canvas, anchorID, pointer)
	open := state.isOpen()
	onContent := open && (canvas.Hovered() == contentID || pointerIn && contains(state.contentRect, pointer))
	state.settle(canvas, card, canvas.Now(), onAnchor, onContent)

	if !state.isOpen() {
		return anchor
	}
	ui.WatchAnchor(anchor, state.closeFn)
	state.declare(card, label, contentID, anchor)
	return anchor
}

// closeForSight closes the card when its anchor is scrolled wholly out of sight,
// as the pointer leaving it closes it, reporting the change to the caller.
func (state *hoverState) closeForSight() {
	state.pendingOpen, state.pendingClose = false, false
	state.setOpen(false)
	state.contentRect = gfx.Rect{}
}

// isOpen is the card's open state: the caller's when it owns one, else the
// view's own.
func (state *hoverState) isOpen() bool {
	if state.callerOpen != nil {
		return *state.callerOpen
	}
	return state.open
}

// setOpen changes the open state and reports it to the caller.
func (state *hoverState) setOpen(open bool) {
	if state.isOpen() == open {
		return
	}
	state.open = open
	if state.callerOpen != nil {
		*state.callerOpen = open
	}
	if state.onChange != nil {
		state.onChange(open)
	}
}

// settle advances the hover timing. A remaining wait asks the canvas for one
// frame at the deadline and for nothing while idle.
func (state *hoverState) settle(canvas *gfx.Canvas, card *Card, now time.Duration, onAnchor, onContent bool) {
	open := state.isOpen()
	if onAnchor || open && onContent {
		state.pendingClose = false
		if open {
			state.pendingOpen = false
			return
		}
		if !state.pendingOpen {
			state.pendingOpen, state.since = true, now
		}
		if wait := card.openWait() - (now - state.since); wait > 0 {
			canvas.RequestFrameIn(wait)
			return
		}
		state.pendingOpen = false
		state.setOpen(true)
		return
	}
	state.pendingOpen = false
	if !open {
		state.pendingClose = false
		return
	}
	if !state.pendingClose {
		state.pendingClose, state.since = true, now
	}
	if wait := card.closeDelay() - (now - state.since); wait > 0 {
		canvas.RequestFrameIn(wait)
		return
	}
	state.pendingClose = false
	state.setOpen(false)
	state.contentRect = gfx.Rect{}
}

func (card *Card) openWait() time.Duration {
	if !card.delays {
		return DefaultOpenDelay
	}
	return max(card.openDelay, 0)
}

func (card *Card) closeDelay() time.Duration {
	if !card.delays {
		return DefaultCloseDelay
	}
	return max(card.closeWait, 0)
}

// declare opens the page popup that places and paints the card.
func (state *hoverState) declare(card *Card, label string, contentID gfx.ID, anchor ui.Box) {
	frame := ui.CurrentFrame()
	metrics := frame.Palette.Metrics
	popup := frame.Popup()
	align := ui.Center
	switch card.align {
	case Start:
		align = ui.Start
	case End:
		align = ui.End
	}
	offset := card.Offset
	if offset == 0 {
		offset = DefaultSideOffset
	}
	switch card.side {
	case Top:
		popup.AboveBox(anchor, offset, align)
	case Right:
		popup.BesideBox(anchor, offset, align)
	case Left:
		popup.BesideLeftBox(anchor, offset, align)
	default:
		popup.BelowBox(anchor, offset, align)
	}
	popup.N().PlaceShift = card.AlignOffset
	width := card.width
	if width <= 0 {
		width = DefaultWidth
	}
	look := components.PopupRecipe(frame.Palette)
	if card.Fill != (gfx.Color{}) {
		look.Fill = card.Fill
	}
	if card.Border != (gfx.Color{}) {
		look.Border = card.Border
	}
	if card.Radius > 0 {
		look.Radius = card.Radius
	}
	if card.Shadow != gfx.ShadowNone {
		look.Shadow = card.Shadow
	}
	// Stroke keeps the line inside the existing padding without changing the layout.
	popup.Width(width).Pad(metrics.PadSurface).Gap(metrics.GapItem).
		Background(look.Fill).Stroke(1, look.Border).Radius(look.Radius).Shadow(look.Shadow)
	popup.Within(ui.PageBounds().Inset(gfx.All(surfaceMargin)))
	name := label
	if card.Title != "" {
		name = card.Title
	}
	popup.HitWith(contentID, name, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	state.title, state.description, state.body = card.Title, card.Description, card.Body
	popup.Draw(state.saveBounds)
	popup.Children(state.children)
}

// declareChildren declares the card's content as page children, in the popup
// the view opened.
func (state *hoverState) declareChildren() {
	if state.title != "" {
		ui.Text(state.title).Weight(gfx.WeightMedium).Color(ui.PageTheme().PopoverForeground)
	}
	if state.description != "" {
		ui.Wrap(state.description).Muted()
	}
	if state.body != nil {
		state.body()
	}
}

func contains(r gfx.Rect, p gfx.Point) bool {
	return r.Width > 0 && r.Height > 0 && p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.Width && p.Y < r.Y+r.Height
}

// hoveredWithin reports whether point is inside the region the current paint
// declared for id. It covers an anchor whose own hits were split among its
// children, where Canvas.Hovered names a child rather than the anchor.
func hoveredWithin(canvas *gfx.Canvas, id gfx.ID, point gfx.Point) bool {
	bounds, ok := canvas.HitBounds(id)
	return ok && contains(bounds, point)
}
