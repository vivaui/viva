package base

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
)

// ScrollState is a scroll position: one ScrollArea's, or a Table's. It lives in the view, keyed
// by the area's identity, so the application keeps nothing: declare the area with an
// identity and give the wheel to the view.
//
//	config.OnScroll = m.view.Wheel                       // the area under the pointer takes the wheel
//	f.ScrollArea(listID).Grow(1).Children(func() { ... })
//
// The area reports how tall its content and how tall it itself is each time the page
// is laid out; Wheel moves Offset by a scroll event and keeps it in range. view.ScrollState
// returns the state of an area for the calls that move it by program (ScrollTo,
// ScrollToEnd) or read it (Offset, AtEnd): ask for it when you need it and do not keep
// the pointer, because the state of an area whose declaration scope is removed is dropped
// (its offset starts again at the top when the area comes back, as for a closed
// dialog or another tab) and its memory is reused for another area.
//
// A log or a chat that grows at the bottom is declared with Follow: the area then stays
// at the end as content is added, until the user scrolls up, and sticks to the end
// again when the user scrolls back down to it.
//
// An area declared Sideways also scrolls left and right: OffsetX, ContentWidth and
// ViewportWidth are its horizontal Offset, Content and Viewport, MaxX and ScrollToX its
// Max and ScrollTo. In any other area OffsetX is 0 and ContentWidth is ViewportWidth.
type ScrollState struct {
	// scope is the focus scope the area was last painted in. While a focus trap
	// is up, a wheel reaches only the areas in that scope, as a press does.
	scope    gfx.ID
	Offset   float32
	Content  float32 // the height of everything inside, as of the last layout
	Viewport float32 // the height of the area itself, less its padding

	OffsetX       float32 // how far a Sideways area is scrolled left
	ContentWidth  float32 // the width of everything inside, as of the last layout
	ViewportWidth float32 // the width of the area itself, less its padding

	// pull is how far a finger (or a fling that ran into an end) has carried the content
	// past an end, in pixels a finger moved: negative past the start, positive past the
	// end. The content is drawn overscroll(pull) away from its end, giving like rubber.
	// touching says a finger holds the content, so pull stays; otherwise it springs back
	// to zero, from pullAt on.
	pull        float32
	touching    bool
	pullAt      time.Duration
	wheel       wheelGlide
	smoothWheel bool

	ID   gfx.ID  // the area's identity, which its scrollbars are named under
	grab float32 // where along the thumb being dragged the pointer holds it
	// track is the direction a held press on the bar's track pages: -1 towards the
	// start, +1 towards the end, and zero when no track press is held. trackAt is
	// when the last page was taken, trackPages how many this press has taken, and
	// trackSeen the pointer's place along the track, which a frame that delivers no
	// pointer event still reads.
	track           int8
	trackBar        gfx.ID // the bar whose track the press holds, so the other bar leaves it alone
	trackAt         time.Duration
	trackPages      int
	trackSeen       float32
	lazy            bool           // Box.Lazy: an Each directly inside declares only the rows near the view
	contentDragY    float32        // the last pointer Y while the content is held
	contentTop      float32        // where the top of the content was at the last layout, in canvas coordinates
	follow          bool           // Box.Follow: keep the area at its end while the user has not left it
	detached        bool           // follow is set and the user scrolled up
	toEnd           bool           // ScrollToEnd was called and no layout has honored it yet
	sideways        bool           // Box.Sideways: the area scrolls left and right too
	bars            bool           // Box.Scrollbars: the area draws its own scrollbars
	barsAlways      bool           // AlwaysScrollbars: they stay drawn at rest
	dragging        bool           // a press on one of the area's scrollbars has the pointer
	contentDragging bool           // a press on the viewport has the pointer
	barSize         float32        // ScrollbarSize: the bars' thickness; zero is the hover default
	barStyle        ScrollBarStyle // Bars: per-area bar geometry overrides
	contentInset    gfx.Insets     // ContentInset: unobscured viewport padding for floating overlays
	minContentWidth float32        // MinContentWidth: minimum width of a sideways area's content
	// The bars' reveal: the offsets as of the last paint (a change lights the
	// bars), and when they were last lit, so they linger for scrollbarLinger
	// after the view moves or the pointer leaves.
	barOffset, barOffsetX float32
	barSince              time.Duration
	barLit                bool
	barSeen               bool // the bars' baseline offset was taken: a first paint is no movement
	// The names and accessible names of the bars, as ScrollbarIDs and
	// ScrollbarLabels gave them; zero and empty keep the area's own.
	verticalID, horizontalID       gfx.ID
	verticalLabel, horizontalLabel string
	verticalValue, horizontalValue string
}

// A Page's declaration scopes own their scroll slots. A bare View keeps the
// original frame lifetime; only those unowned slots need a frame sweep.
type scrollStore struct {
	slots   map[gfx.ID]*scrollSlot
	free    []*scrollSlot
	first   *scrollSlot
	epoch   uint32 // the frame being declared; a slot is live if it was asked for in it
	scanned int
	peak    int
}

type scrollSlot struct {
	state, painted ScrollState
	owner          *identityOwner
	page           *Page
	prev, next     *scrollSlot
	id             gfx.ID
	seen, declared uint32
}

func (s *scrollStore) slot(ID gfx.ID) *scrollSlot {
	slot := s.slots[ID]
	if slot == nil {
		if last := len(s.free) - 1; last >= 0 {
			slot, s.free = s.free[last], s.free[:last]
		} else {
			slot = new(scrollSlot)
		}
		if s.slots == nil {
			s.slots = make(map[gfx.ID]*scrollSlot)
		}
		s.slots[ID] = slot
		s.peak = max(s.peak, len(s.slots))
		slot.id = ID
		s.link(slot)
	}
	return slot
}

func (s *scrollStore) link(slot *scrollSlot) {
	slot.next = s.first
	if s.first != nil {
		s.first.prev = slot
	}
	s.first = slot
}

func (s *scrollStore) get(ID gfx.ID) *ScrollState {
	slot := s.slot(ID)
	slot.seen = s.epoch
	return &slot.state
}

func (s *scrollStore) unlink(slot *scrollSlot) {
	if slot.prev != nil {
		slot.prev.next = slot.next
	} else {
		s.first = slot.next
	}
	if slot.next != nil {
		slot.next.prev = slot.prev
	}
	slot.prev, slot.next = nil, nil
}

func (s *scrollStore) release(slot *scrollSlot) {
	delete(s.slots, slot.id)
	if slot.owner == nil {
		s.unlink(slot)
	}
	*slot = scrollSlot{}
	s.free = append(s.free, slot)
}

func (s *scrollStore) declare(p *Page, ID gfx.ID) *ScrollState {
	slot := s.slot(ID)
	if p == nil {
		if slot.owner != nil {
			invalidateIdentityOwner(slot.owner)
			slot.page.kept.ok = false
			slot.page.queueIdentityOwner(slot.owner)
			slot.owner, slot.page, slot.declared = nil, nil, 0
			s.link(slot)
		}
		slot.seen = s.epoch
		return &slot.state
	}
	p.retainScrollAncestors()
	owner := p.identityOwner()
	moved := slot.owner != owner
	if moved {
		if slot.owner == nil {
			s.unlink(slot)
		} else {
			invalidateIdentityOwner(slot.owner)
			slot.page.queueIdentityOwner(slot.owner)
		}
		if owner.routes == nil {
			owner.routes = &routeScope{}
		}
		if owner.routes.scrolls == nil {
			owner.routes.scrolls = &scrollScope{}
		}
		owner.routes.scrolls.ids = append(owner.routes.scrolls.ids, ID)
		slot.owner, slot.page = owner, p
	}
	if moved || slot.declared != p.epoch {
		owner.touched++
	}
	slot.declared = p.epoch
	return &slot.state
}

// sweep drops the areas the frame that just ended did not declare.
func (s *scrollStore) sweep() {
	s.scanned = 0
	for slot := s.first; slot != nil; {
		next := slot.next
		s.scanned++
		if slot.seen != s.epoch {
			s.release(slot)
		}
		slot = next
	}
	s.trim()
}

func (s *scrollStore) trim() {
	keep := max(64, len(s.slots))
	if len(s.free) > keep {
		clear(s.free[keep:])
		s.free = s.free[:keep]
	}
	s.free = trimFlexCapacity(s.free)
	if len(s.slots) == 0 {
		s.slots, s.peak = nil, 0
	} else if s.peak > 128 && len(s.slots) <= s.peak/4 {
		next := make(map[gfx.ID]*scrollSlot, len(s.slots))
		for id, slot := range s.slots {
			next[id] = slot
		}
		s.slots, s.peak = next, len(next)
	}
}

func (s *scrollStore) close() {
	for _, slot := range s.slots {
		*slot = scrollSlot{}
	}
	s.slots, s.free, s.first, s.peak = nil, nil, nil, 0
}

// ScrollState returns the state of the ScrollArea with this identity, for ScrollTo,
// ScrollToEnd, Offset and AtEnd. The state is the view's: ask again each time instead
// of keeping the pointer, and ask only for areas the page declares. An area that was
// removed from its scope loses its state at the end of that declaration paint.
func (View *View) ScrollState(ID gfx.ID) *ScrollState {
	if View.Frame == nil {
		View.Frame = new(Frame) // a state may be set before the first paint
	}
	return View.Frame.Scrolls.get(ID)
}

// Max is how far the area can scroll.
func (s *ScrollState) Max() float32 { return max(s.Content-s.Viewport, 0) }

// MaxX is how far a Sideways area can scroll left; zero for any other area.
func (s *ScrollState) MaxX() float32 { return max(s.ContentWidth-s.ViewportWidth, 0) }

// Dragging reports whether the pointer is holding the content or a scrollbar.
func (s *ScrollState) Dragging() bool { return s.contentDragging || s.dragging || s.track != 0 }

// ContentDragging reports whether a mouse press is holding the viewport.
func (s *ScrollState) ContentDragging() bool { return s.contentDragging }

// DragContent pans vertically when a primary mouse press lands on viewport.
// Declare a stable hit behind the content, so text and controls can take their
// own presses. Pass pointer events through while it is held, including release
// and exit. Viva's window delivers captured moves to the original hit.
func (s *ScrollState) DragContent(viewport gfx.ID, event gfx.PointerEvent) gfx.EventResult {
	if event.Device != gfx.PointerMouse || viewport.IsZero() {
		return gfx.EventResult{}
	}
	if s.contentDragging {
		switch {
		case event.Kind == gfx.PointerExit, event.Kind == gfx.PointerMove && !event.Captured:
			s.contentDragging = false
			return gfx.EventResult{Repaint: true}
		case event.Target != viewport:
			return gfx.EventResult{}
		case event.Kind == gfx.PointerUp && event.Button == gfx.PointerButtonPrimary:
			s.contentDragging = false
			return gfx.EventResult{Handled: true, Repaint: true}
		case event.Kind == gfx.PointerMove:
			before := s.Offset
			s.ScrollTo(min(max(before+(s.contentDragY-event.Y), 0), s.Max()))
			s.contentDragY = event.Y
			return gfx.EventResult{Handled: true, Repaint: before != s.Offset}
		}
	}
	if event.Kind != gfx.PointerDown || event.Button != gfx.PointerButtonPrimary ||
		event.Modifiers != 0 || event.Target != viewport || s.Max() <= 0 || s.dragging || s.track != 0 {
		return gfx.EventResult{}
	}
	s.ScrollTo(s.Offset)
	s.contentDragging, s.contentDragY = true, event.Y
	return gfx.EventResult{Handled: true, Repaint: true, Focus: viewport}
}

// endTrack lets a held press on a bar's track go.
func (s *ScrollState) endTrack() {
	s.track, s.trackBar, s.trackAt, s.trackPages, s.trackSeen = 0, gfx.ID{}, 0, 0, 0
}

// AtEnd reports whether the area shows its last row, as of the last layout.
func (s *ScrollState) AtEnd() bool { return s.Offset >= s.Max()-0.5 }

// Pinned reports whether the next layout puts the area at its end, as ScrollToEnd or
// Follow asked, even though Offset has not caught up yet. Read it before the frame is
// laid out; AtEnd answers the same question after it, for a page that decides what to
// draw from where the area will be rather than from where it is.
func (s *ScrollState) Pinned() bool { return s.pinned() }

// ScrollToEnd scrolls to the end of the content in the next layout, even if that grows
// in the same frame (add the message, then call it). With Follow set it also makes the
// area follow the end again.
func (s *ScrollState) ScrollToEnd() { s.wheel = wheelGlide{}; s.toEnd, s.detached = true, false }

// ScrollTo scrolls to offset pixels from the top, kept in range by the next layout.
func (s *ScrollState) ScrollTo(offset float32) {
	s.wheel = wheelGlide{}
	s.toEnd = false
	s.Offset = max(offset, 0)
	s.settle()
}

// ScrollToX scrolls a Sideways area to offset pixels from its left edge, kept in range
// by the next layout. It has no effect on any other area.
func (s *ScrollState) ScrollToX(offset float32) { s.OffsetX = max(offset, 0) }

// Following reports whether the area is in follow mode and has not been
// detached by the user scrolling up: new content then stays in view. It is
// false for an area that does not follow, and for one the user left.
func (s *ScrollState) Following() bool { return s.follow && !s.detached }

// Prepend adjusts the offset for content added above (positive delta) or
// removed above (negative) between paints, so the rows the reader is looking
// at stay in place. The next layout clamps the result. Follow is unchanged: an
// area at its end stays at its end.
func (s *ScrollState) Prepend(delta float32) {
	if delta == 0 {
		return
	}
	s.wheel = wheelGlide{}
	s.Offset = max(s.Offset+delta, 0)
}

// Follow makes the area keep to its end as content is added, or stop: the
// imperative form of Box.Follow, for a gesture between paints. A List reads
// whether it follows when it is declared, before the Box it returns can say
// Follow(false), so an application that stops following as the user grabs a
// scrollbar thumb must say so on the state: otherwise the rows that stream in
// before the next declaration's Follow(false) reach it are pinned to the end.
func (s *ScrollState) Follow(on bool) {
	s.follow = on
	if !on {
		s.detached = false
	}
}

// settle records whether a following area was left before its end.
func (s *ScrollState) settle() {
	if s.follow {
		s.detached = !s.AtEnd()
	}
}

// pinned says the next layout puts the area at its end.
func (s *ScrollState) pinned() bool { return s.toEnd || s.follow && !s.detached }

// canScroll says whether a wheel that moves the area by dx and dy would move it.
func (s *ScrollState) canScroll(dx, dy float32) bool {
	return s.wheel.active && dy != 0 || dy > 0 && s.Offset < s.Max()-0.01 || dy < 0 && s.Offset > 0.01 ||
		dx > 0 && s.OffsetX < s.MaxX()-0.01 || dx < 0 && s.OffsetX > 0.01
}

// wheelSteps is how far a scroll event moves the area, right and down. A Sideways area
// takes the wheel with Shift held, and no horizontal delta, as a horizontal wheel.
func (s *ScrollState) wheelSteps(event gfx.ScrollEvent) (dx, dy float32) {
	if event.Pages != 0 {
		// The system asks for whole screens: the area moves one of its own, not
		// one of the window's, which the event's delta is measured in.
		if s.sideways && event.DeltaX == 0 && event.Modifiers&gfx.ModifierShift != 0 {
			return event.StepYIn(1, s.ViewportWidth), 0
		}
		return event.StepXIn(1, s.ViewportWidth), event.StepYIn(1, s.Viewport)
	}
	dx, dy = event.DeltaX, event.DeltaY
	if s.sideways && dx == 0 && event.Modifiers&gfx.ModifierShift != 0 {
		dx, dy = dy, 0
	}
	return wheelStep(dx, event.Precise), wheelStep(dy, event.Precise)
}

// wheelStep is how far a wheel delta scrolls: a mouse wheel notch moves at least a
// line, a trackpad exactly what it reports.
func wheelStep(delta float32, precise bool) float32 {
	if !precise {
		if delta > 0 && delta < 24 {
			return 24
		} else if delta < 0 && delta > -24 {
			return -24
		}
	}
	return delta
}

// Wheel applies a scroll event: a positive delta reveals content below, a mouse wheel
// notch moves at least a line and a trackpad exactly what it reports. A Sideways area
// also moves left and right, by the horizontal wheel or by the wheel with Shift held.
// It is the function to give as Config.OnScroll when one area owns the wheel; a page
// with several areas gives view.Wheel instead, which finds the one under the pointer.
func (s *ScrollState) Wheel(event gfx.ScrollEvent) gfx.EventResult {
	if event.Phase != gfx.ScrollPhaseWheel {
		s.wheel = wheelGlide{}
		return s.touchScroll(event)
	}
	s.pull, s.touching = 0, false
	dx, dy := s.wheelSteps(event)
	before, beforeX := s.Offset, s.OffsetX
	if s.smoothWheel && !event.Precise && dy != 0 && dx == 0 && !s.Dragging() {
		target := before
		if s.wheel.active && s.Offset == s.wheel.offset && (s.wheel.to-before)*dy > 0 {
			target = s.wheel.to
		}
		target = min(max(target+dy, 0), s.Max())
		s.toEnd = false
		if s.follow {
			s.detached = target != before || !s.AtEnd()
		}
		prev := s.wheel
		s.wheel = wheelGlide{active: target != before, from: before, offset: before, to: target}
		// A burst may retarget every frame. Continue from the last sample
		// instead of continually deferring the start to the following frame.
		if prev.active && prev.running && prev.offset == before {
			s.wheel.running, s.wheel.started, s.wheel.last = true, prev.last, prev.last
		}
		return gfx.EventResult{Handled: true, Repaint: s.wheel.active}
	}
	s.wheel = wheelGlide{}
	s.Offset = min(max(before+dy, 0), s.Max())
	s.OffsetX = min(max(beforeX+dx, 0), s.MaxX())
	s.toEnd = false
	s.settle()
	return gfx.EventResult{Handled: true, Repaint: s.Offset != before || s.OffsetX != beforeX}
}

type wheelGlide struct {
	from, to, offset float32
	started, last    time.Duration
	active, running  bool
}

const wheelDuration = 120 * time.Millisecond

// SmoothWheel eases vertical mouse-wheel steps on this scroll area, list
// or tree. Precise input and programmatic positioning remain direct.
func (b Box) SmoothWheel() Box {
	s := b.ScrollState()
	c := b.f.Surface
	s.smoothWheel = c != nil && c.HasClock() && !c.ReduceMotion() && c.WindowActive() && c.Pressed().IsZero()
	return b
}

func (s *ScrollState) advanceWheel(c *gfx.Canvas) {
	w := &s.wheel
	if !s.smoothWheel || w.offset != s.Offset || s.Dragging() || (w.running && c != nil && !c.Pressed().IsZero()) {
		*w = wheelGlide{}
		return
	}
	w.to = min(w.to, s.Max())
	if c == nil || !c.HasClock() || c.ReduceMotion() || !c.WindowActive() || !c.Pressed().IsZero() || s.Offset == w.to {
		s.ScrollTo(w.to)
		return
	}
	now := c.Now()
	if !w.running {
		w.started, w.running = now, true
	}
	w.last = now
	elapsed := now - w.started
	if elapsed >= wheelDuration {
		s.ScrollTo(w.to)
		return
	}
	progress := gfx.EaseOut.At(float32(max(0, elapsed)) / float32(wheelDuration))
	w.offset = w.from + (w.to-w.from)*progress
	s.Offset = w.offset
	c.RequestFrame()
}

// overscrollGive is how much of a finger's motion past an end the content follows at
// first; it follows less the further it is, up to a fraction of the area's own height:
// the curve UIScrollView draws, so the edge feels like rubber on every platform.
const overscrollGive = 0.55

// overscroll is how far the content is drawn past its end: the pull, through the
// rubber curve. It is zero for content at rest, at an end or inside it.
func (s *ScrollState) overscroll() float32 {
	if s.pull == 0 || s.Viewport <= 0 {
		return 0
	}
	distance := s.pull
	if distance < 0 {
		distance = -distance
	}
	shown := s.Viewport * (1 - 1/(distance*overscrollGive/s.Viewport+1))
	if s.pull < 0 {
		return -shown
	}
	return shown
}

// touchScroll applies the scroll of a finger on a touch screen: it moves the content
// as a wheel does and, where the content ends, carries it past the end by the pull.
// A fling that reaches an end gives by what one step of it had left, and springs
// back at once, not carrying its whole speed past the end.
func (s *ScrollState) touchScroll(event gfx.ScrollEvent) gfx.EventResult {
	switch event.Phase {
	case gfx.ScrollPhaseEnd:
		s.touching = false
		return gfx.EventResult{Handled: true, Repaint: s.pull != 0}
	case gfx.ScrollPhaseMomentum:
		s.touching = false
		if s.pull != 0 {
			return gfx.EventResult{Handled: true} // already springing back
		}
	default:
		s.touching = true
	}
	_, dy := s.wheelSteps(event)
	before, beforePull := s.Offset, s.pull
	s.toEnd = false
	if s.pull != 0 {
		// Past an end: the finger moves the pull first, and what is left once it is
		// back at the end scrolls the content.
		pulled := s.pull + dy
		if (pulled > 0) != (s.pull > 0) || pulled == 0 {
			s.pull, dy = 0, pulled
		} else {
			s.pull, dy = pulled, 0
		}
	}
	if dy != 0 {
		target := s.Offset + dy
		s.Offset = min(max(target, 0), s.Max())
		if left := target - s.Offset; left != 0 && s.Max() > 0 {
			limit := s.Viewport * 3
			if event.Phase == gfx.ScrollPhaseMomentum {
				limit = s.Viewport / 4
			}
			s.pull = min(max(left, -limit), limit)
			if event.Phase == gfx.ScrollPhaseMomentum {
				s.pullAt = 0
			}
		}
	}
	s.settle()
	return gfx.EventResult{Handled: true, Repaint: s.Offset != before || s.pull != beforePull}
}

// relax lets the content held past an end go: it springs back, a fraction of the way
// each frame, and asks for the frames until it is home. With nobody to run the frames
// (no clock) it is home at once.
func (s *ScrollState) relax(canvas *gfx.Canvas) {
	if s.pull == 0 {
		return
	}
	if canvas == nil || !canvas.HasClock() {
		if !s.touching {
			s.pull = 0
		}
		return
	}
	now := canvas.Now()
	if s.touching {
		s.pullAt = now
		return
	}
	step := 16 * time.Millisecond
	if s.pullAt != 0 && now > s.pullAt {
		step = min(now-s.pullAt, 50*time.Millisecond)
	}
	s.pullAt = now
	// The time constant of 1/14 s settles a pull of a screen's height in under half
	// a second, as the system's bounce does.
	s.pull *= float32(math.Exp(-14 * step.Seconds()))
	if s.pull > -0.5 && s.pull < 0.5 {
		s.pull, s.pullAt = 0, 0
		return
	}
	canvas.RequestFrame()
}

// Key applies the keyboard's scrolling to the area, from the content and viewport
// of its last layout: Left and Right move a Sideways area by step, Up and Down
// vertically by step, PageUp and PageDown by gfx.ScrollPage of the viewport, and
// Home and End to the start and the end. A step of zero or less is 32 pixels,
// one line. It reports a recognized key as handled even when the area was
// already at that end, so the caller stops there rather than looking for another
// area, and Repaint only when the offsets moved.
//
// It is for a page that gives the keyboard to the area itself, as one does to a
// terminal or a log beside a control: a List and a Table scroll with the arrow
// keys themselves when they have the focus. Wheel is the pointer's counterpart.
func (s *ScrollState) Key(event gfx.KeyEvent, step float32) gfx.EventResult {
	if event.Release {
		return gfx.EventResult{}
	}
	if step <= 0 {
		step = 32
	}
	page := max(gfx.ScrollPage(s.Viewport), step)
	before, beforeX := s.Offset, s.OffsetX
	switch event.Key {
	case gfx.KeyLeft:
		s.OffsetX -= step
	case gfx.KeyRight:
		s.OffsetX += step
	case gfx.KeyUp:
		s.Offset -= step
	case gfx.KeyDown:
		s.Offset += step
	case gfx.KeyPageUp:
		s.Offset -= page
	case gfx.KeyPageDown:
		s.Offset += page
	case gfx.KeyHome:
		s.Offset = 0
	case gfx.KeyEnd:
		s.Offset = s.Max()
	default:
		return gfx.EventResult{}
	}
	s.wheel = wheelGlide{}
	s.Offset = min(max(s.Offset, 0), s.Max())
	s.OffsetX = min(max(s.OffsetX, 0), s.MaxX())
	s.toEnd = false
	s.settle()
	return gfx.EventResult{Handled: true, Repaint: s.Offset != before || s.OffsetX != beforeX}
}

// BarGeometry is the layout of the area's scrollbars over bounds, for an
// application that paints its own bar or reads its thumb: the content and
// viewport are the ones of the last layout, the offsets are the current ones,
// and barSize is the bars' thickness (ScrollAreaBarSize when zero or less).
// It paints nothing and allocates nothing; the page's own Scrollbars paint and
// drag the bars without the application asking for this.
func (s *ScrollState) BarGeometry(bounds Rect, barSize float32) ScrollAreaGeometry {
	if barSize <= 0 {
		barSize = ScrollAreaBarSize
	}
	content := gfx.Size{
		// The last viewport already excludes padding, border and content insets.
		Width:  bounds.Width + s.MaxX(),
		Height: bounds.Height + s.Max(),
	}
	return LayoutScrollArea(bounds, content, ScrollAreaLayout{
		OffsetX: s.OffsetX, OffsetY: s.Offset, BarSize: barSize,
		TrackInset: s.contentInset,
	})
}

// Wheel gives a scroll event to the ScrollArea of the page last drawn that the pointer
// (event.X, event.Y) is over: the innermost one when areas nest, and the next one out
// when that is already at the end the wheel points to, as a browser does. Areas side
// by side each scroll alone. A sideways wheel goes the same way, to the innermost
// Sideways area that can move along it. A wheel over a ScrollAt area goes to the
// application's own Config.OnScroll instead: ScrollAt declares the area, and the
// event is handed back unhandled rather than bubbled to an outer ScrollArea. Over a
// panel painted on the page that the pointer cannot reach through (an open Popover's
// panel, a Dialog, an AlertDialog or a Drawer) only the areas inside the panel are
// offered the wheel, wherever in the page the panel was declared, and an event none
// of them can use stops at the panel, handled, rather than scrolling what is under it.
// It is the function to give as Config.OnScroll for a page whose areas are all ScrollAreas;
// handle a Select's open list and a self-scrolling Table first, as they own the
// wheel while they are open or under the pointer. It reports an event that no area
// under the pointer can use, beside every such panel, as not handled.
func (View *View) Wheel(event gfx.ScrollEvent) gfx.EventResult {
	f := View.Frame
	if f == nil {
		return gfx.EventResult{}
	}
	panel := f.wheelPanel(event.X, event.Y)
	result, manual := f.wheelArea(panel, event)
	if panel < 0 || manual || result.Handled || result.Repaint {
		return result
	}
	return gfx.EventResult{Handled: true}
}

// wheelArea is Wheel's search for the area under the pointer, among the areas inside
// panel when it is a panel's root (wheelPanel's) and among all of them when it is -1.
// manual reports that the pointer is over a ScrollAt area, whose wheel is the
// application's: the event comes back unhandled.
func (f *Frame) wheelArea(panel int32, event gfx.ScrollEvent) (result gfx.EventResult, manual bool) {
	if event.Phase == gfx.ScrollPhaseEnd {
		// The finger lifted wherever it is now: whatever it held lets go.
		result := gfx.EventResult{}
		for _, route := range f.scrollRoutes {
			if s := route.state; s.touching || s.pull != 0 {
				if r := s.Wheel(event); r.Repaint {
					result = r
				}
			}
		}
		return result, false
	}
	finger := event.Phase != gfx.ScrollPhaseWheel
	for i := len(f.scrollRoutes) - 1; i >= 0; i-- {
		route := &f.scrollRoutes[i]
		if !f.rootAvailable(route.root) {
			continue
		}
		if !pointInRect(event.X, event.Y, route.visible) || panel >= 0 && route.root != panel {
			continue
		}
		if route.manual {
			return gfx.EventResult{}, true
		}
		s := route.state
		if !s.canScroll(s.wheelSteps(event)) && !(finger && s.pull != 0) {
			continue
		}
		return s.Wheel(event), false
	}
	if finger {
		// Nothing under the finger can scroll further, so the innermost area that has
		// anywhere to scroll gives at its end. A panel keeps the search inside it, as
		// it does above: a finger over a Popover or a modal Dialog never carries the
		// page beneath it.
		for i := len(f.scrollRoutes) - 1; i >= 0; i-- {
			route := &f.scrollRoutes[i]
			if route.manual || panel >= 0 && route.root != panel || !f.rootAvailable(route.root) {
				continue
			}
			if s := route.state; s.Max() > 0 && pointInRect(event.X, event.Y, route.visible) {
				return s.Wheel(event), false
			}
		}
	}
	return gfx.EventResult{}, false
}

// wheelPanel is the root of the panel under the pointer (x, y) that keeps the wheel
// from the page painted beneath it, the highest-layered of them (breaking ties by
// reverse declaration order, last declared first) when several are: an open
// Popover's panel, a Dialog, an AlertDialog or a Drawer. Dialogs and modal drawers
// include their scrim; a non-modal drawer leaves the page beside its content within
// reach. It is -1 when the pointer is over none. An application's Overlay leaves
// the wheel to the application.
func (f *Frame) wheelPanel(x, y float32) int32 {
	panel, _ := f.wheelPanelInfo(x, y)
	return panel
}

func (f *Frame) wheelPanelInfo(x, y float32) (panel int32, layer uint16) {
	best := int32(-1)
	var bestLayer uint16
	for k := len(f.Floats) - 1; k >= 0; k-- {
		i := f.Floats[k]
		n := &f.Nodes[i]
		if n.Flags&(flagPopover|flagDialog|flagAlertDialog|flagDrawer) == 0 {
			continue
		}
		if !f.rootAvailable(i) {
			continue
		}
		r := n.Rect
		var l uint16
		switch {
		case n.Flags&flagDrawer != 0:
			d := &WidgetsOf(f).drawers[n.Aux]
			r = d.viewport
			if d.spec.NonModal {
				r = d.content
			}
			l = d.layer
		case n.Flags&flagPopover != 0:
			l = WidgetsOf(f).popovers[n.Aux].layer
		case n.Flags&flagDialog != 0:
			l = WidgetsOf(f).dialogs[n.Aux].layer
		case n.Flags&flagAlertDialog != 0:
			l = WidgetsOf(f).alertDialogs[n.Aux].layer
		}
		if pointInRect(x, y, r) && (best < 0 || l > bestLayer) {
			best = i
			bestLayer = l
		}
	}
	return best, bestLayer
}

// rootScope returns the focus scope owned by a floating root element, or zero
// when root is the page or carries no focus scope.
func (f *Frame) rootScope(root int32) gfx.ID {
	if root < 0 || int(root) >= len(f.Nodes) {
		return gfx.ID{}
	}
	n := &f.Nodes[root]
	if !n.FocusScope.IsZero() {
		return n.FocusScope
	}
	w, _ := f.controls.(*Widgets)
	if w == nil {
		return gfx.ID{}
	}
	switch {
	case n.Flags&flagDrawer != 0:
		return w.drawers[n.Aux].spec.scope
	case n.Flags&flagPopover != 0:
		return w.popovers[n.Aux].spec.Scope
	case n.Flags&flagDialog != 0:
		return w.dialogs[n.Aux].spec.Scope
	case n.Flags&flagAlertDialog != 0:
		return w.alertDialogs[n.Aux].spec.Scope
	}
	for i := range w.selects {
		if w.selects[i].popup == root && w.selects[i].state != nil {
			return w.selects[i].state.focusScope()
		}
	}
	return gfx.ID{}
}

func (f *Frame) rootLayer(root int32) uint16 {
	if root < 0 || int(root) >= len(f.Nodes) {
		return 0
	}
	n := &f.Nodes[root]
	if w, _ := f.controls.(*Widgets); w != nil {
		switch {
		case n.Flags&flagDrawer != 0:
			return w.drawers[n.Aux].layer
		case n.Flags&flagPopover != 0:
			return w.popovers[n.Aux].layer
		case n.Flags&flagDialog != 0:
			return w.dialogs[n.Aux].layer
		case n.Flags&flagAlertDialog != 0:
			return w.alertDialogs[n.Aux].layer
		}
		for i := range w.selects {
			if w.selects[i].popup == root {
				return w.selects[i].layer
			}
		}
	}
	return n.Band
}

// rootAvailable reports whether floating root (or the page root) is reachable
// under the surface's active modal focus trap: either no trap is active, root
// owns the trapped scope, root composites on a layer strictly above the trap,
// or root composites on the same overlay layer after the trapped overlay.
func (f *Frame) rootAvailable(root int32) bool {
	if f == nil || f.Surface == nil {
		return true
	}
	trap := f.Surface.TrappedFocusScope()
	if trap.IsZero() {
		return true
	}
	if f.rootScope(root) == trap {
		return true
	}
	rl, tl := f.rootLayer(root), f.Surface.TrappedFocusLayer()
	if rl != tl {
		return rl > tl
	}
	return tl > 0 && f.panelCoversScope(root, trap)
}

func (f *Frame) floatContentRect(root int32) Rect {
	if root < 0 || int(root) >= len(f.Nodes) {
		return Rect{}
	}
	n := &f.Nodes[root]
	if w, _ := f.controls.(*Widgets); w != nil && n.Flags&flagDrawer != 0 {
		d := &w.drawers[n.Aux]
		if d.spec.NonModal {
			return d.content
		}
		return d.viewport
	}
	return n.Rect
}

// within says whether element i is declared inside panel, a root wheelPanel gave;
// every element is when panel is -1.
func (f *Frame) within(i, panel int32) bool {
	return panel < 0 || f.rootOf(i) == panel
}

// rootOf is the root of the tree element i is in: the page's, or a Popup's for what is
// declared inside one. It is -1 for -1.
func (f *Frame) rootOf(i int32) int32 {
	for i >= 0 && f.Nodes[i].Parent >= 0 {
		i = f.Nodes[i].Parent
	}
	return i
}

// containsPoint says whether a point is inside element i and inside every clip around
// it, which is to say, whether it is where the element can be seen.
func (f *Frame) ContainsPoint(i int, x, y float32) bool {
	for p := int32(i); p >= 0; p = f.Nodes[p].Parent {
		n := &f.Nodes[p]
		if p != int32(i) && n.Flags&flagClip == 0 {
			continue
		}
		r := n.Rect
		if x < r.X || x >= r.X+r.Width || y < r.Y || y >= r.Y+r.Height {
			return false
		}
	}
	return true
}

// ScrollArea is Scroll whose offset the view keeps under id, with the height of the
// content and of the area up to date after each layout, and the offset clamped to them
// after a window resize or a change of content. The id is the area's identity (a
// tree.ID or one item of a Scope, as for a control); declare one area for each id.
// Sideways makes it scroll left and right too, and Scrollbars draws its scrollbars.
//
//	f.ScrollArea(listID).Grow(1).Gap(4).Children(func() { ... })
//	f.ScrollArea(logID).Grow(1).Follow(true).Children(func() { ... }) // a log that stays at its end
//	f.ScrollArea(codeID).Grow(1).Sideways().Scrollbars().Children(func() { ... }) // both ways, with bars
func (f *Frame) ScrollArea(ID gfx.ID) Box {
	if ID.IsZero() {
		panic("ui: ScrollArea needs an identity, for example f.ScrollArea(listID) with listID = tree.ID(page, \"list\")")
	}
	state := f.Scrolls.declare(f.page, ID)
	// Resolve before a virtual list chooses its rows. Layout, hits and
	// scrollbars must all see the same offset during a transition.
	if state.wheel.active {
		state.advanceWheel(f.Surface)
	}
	state.smoothWheel = false
	state.ID, state.follow, state.sideways, state.bars, state.barSize = ID, false, false, false, 0
	state.barStyle = ScrollBarStyle{}
	state.contentInset = gfx.Insets{}
	state.lazy = false
	state.minContentWidth = 0
	state.verticalID, state.horizontalID, state.verticalLabel, state.horizontalLabel = gfx.ID{}, gfx.ID{}, "", ""
	state.verticalValue, state.horizontalValue = "", ""
	b := f.Scroll(state.Offset)
	f.Extra(b.i).scrollState = state
	return b
}

// Follow(true) keeps a ScrollArea at its end as content is added, until the user
// scrolls up, and again once they scroll back down to it: a log, a chat. It starts at
// the end. Follow(false), the default, leaves the offset to the user and to ScrollTo.
func (b Box) Follow(on bool) Box {
	b.N().markAttr(attrScroll)
	if n := b.N(); n.Ext != 0 {
		if s := b.f.Exts[n.Ext].scrollState; s != nil {
			s.Follow(on)
		}
	}
	return b
}

// Sideways makes a ScrollArea scroll left and right as well as up and down. Its
// children are laid out as wide as they ask to be, the widest of them setting how
// wide the content is, and as wide as that content, or as the area when that is
// wider: a row of tabs keeps the width of its tabs, and the rows of a list are all as
// wide as the longest, so a highlight runs across all of it. A Paragraph does not
// wrap in it, as there is no width to wrap to. Like its height, the area's width is
// what it is given (a Column stretches it, a Row needs Grow), not its content's,
// unless it has a MaxWidth. view.Wheel moves it by the horizontal wheel or by the
// wheel with Shift held; ScrollState().OffsetX says how far it is scrolled. It has no
// effect on a box that is not a ScrollArea.
// Lazy declares only the rows near the view of an Each declared directly in the
// area: a list of ten thousand rows costs, in each paint, what the rows on screen
// and a screen above and below them cost, plus going over the items' keys. The
// rows it does not declare keep their identities and state, and their room, by
// the heights they had when they were last laid out (the others' average for a
// row never laid out), so the content's height and the scrollbar follow the
// whole list. A row that holds the focus, the pointer or a press is declared
// wherever it is. What a row not declared would show is not in the window's
// accessibility tree, as in any lazy list; a List is the control for a list the
// keyboard and assistive technology move through as a whole.
//
//	ui.Scroll().Lazy().Fill().Children(func() {
//		ui.Each(m.hosts, Host.ID, func(h Host) { m.row(h) })
//	})
func (b Box) Lazy() Box {
	b.N().markAttr(attrScroll)
	s := b.areaState()
	if s == nil {
		panic("ui: Lazy is for a scroll area: ui.Scroll().Lazy()")
	}
	s.lazy = true
	return b
}

func (b Box) Sideways() Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.sideways = true
	}
	return b
}

// MinContentWidth gives a Sideways area's content a minimum width, even when it
// has no children. Wider children still determine the content width. This is
// useful for a List whose separate column header remains visible when it has no
// rows. The width is inside the area's padding and does not widen the viewport.
// It has no effect on a box that is not a Sideways scroll area.
func (b Box) MinContentWidth(width float32) Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.minContentWidth = max(width, 0)
	}
	return b
}

// Scrollbars draws a ScrollArea's scrollbars: thin bars over its right and bottom
// edges, along whichever way its content overflows, which the pointer drags. A press
// on a bar beside its thumb brings the middle of the thumb there and drags it on.
// Without it, scrollbars are the application's, as they were. It has no effect on a
// box that is not a ScrollArea. The bars are revealed while the pointer is over the
// area or a bar is dragged, and after the view moves; they stay for a moment after
// the pointer leaves and then fade. A view drawn without a Page has no pointer, and
// keeps them revealed.
func (b Box) Scrollbars() Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.bars = true
		b.f.paintBarsFn = (*Frame).paintScrollbars
	}
	return b
}

// AlwaysScrollbars draws a ScrollArea's bars whether or not the pointer is over the
// area, as a gutter a list keeps while its content overflows, instead of revealing
// them on hover. It implies Scrollbars; give ScrollbarSize to set their thickness.
func (b Box) AlwaysScrollbars() Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.bars, s.barsAlways = true, true
		b.f.paintBarsFn = (*Frame).paintScrollbars
	}
	return b
}

// ScrollbarIDs names a ScrollArea's bars with the application's own identities, so a
// handler or a test watches the bar it means rather than the one the area derives
// under its name. Zero keeps the derived name. Like Scrollbars, it has no effect on
// a box that is not a ScrollArea.
func (b Box) ScrollbarIDs(vertical, horizontal gfx.ID) Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.verticalID, s.horizontalID = vertical, horizontal
	}
	return b
}

// ScrollbarLabels names a ScrollArea's bars to assistive technology: a vertical
// bar is "Vertical scrollbar" and a horizontal one "Horizontal scrollbar" unless
// given another name. Like Scrollbars, it has no effect on a box that is not a
// ScrollArea.
func (b Box) ScrollbarLabels(vertical, horizontal string) Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.verticalLabel, s.horizontalLabel = vertical, horizontal
	}
	return b
}

// ScrollbarSize sets the thickness of the scrollbars Scrollbars draws: a vertical
// bar's width or a horizontal bar's height. Zero keeps the thin hover default.
// Like Scrollbars, it has no effect on a box that is not a ScrollArea.
func (b Box) ScrollbarSize(Size float32) Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.barSize = Size
	}
	return b
}

// Bars sets the scrollbar geometry for this ScrollArea. Zero fields keep the
// page's BarStyle or Viva's defaults.
func (b Box) Bars(style ScrollBarStyle) Box {
	if s := b.areaState(); s != nil {
		s.barStyle = style
	}
	return b
}

// ContentInset reserves insets inside a ScrollArea for floating overlays such
// as top or bottom bars while keeping the scroll clip at the full container.
// Initial content placement, scroll range, scrollbar tracks, Sticky headers,
// and focus reveal respect the unobscured viewport, composing on top of any
// Pad on the scroll container. Negative and non-finite edges clamp to 0.
// It panics on a box that is not a ScrollArea.
func (b Box) ContentInset(insets gfx.Insets) Box {
	b.N().markAttr(attrScroll)
	s := b.areaState()
	if s == nil {
		panic("ui: ContentInset is for a scroll area: ui.Scroll().ContentInset(...)")
	}
	s.contentInset = sanitizeInsets(insets)
	return b
}

// ScrollbarValues gives the values assistive technology reports for a ScrollArea's
// bars, as components.ScrollArea's VerticalScrollbar and HorizontalScrollbar do: a
// percentage, a row's name, or what the bar means. Empty keeps the default, which
// has no value. Like Scrollbars, it has no effect on a box that is not a ScrollArea.
func (b Box) ScrollbarValues(vertical, horizontal string) Box {
	b.N().markAttr(attrScroll)
	if s := b.areaState(); s != nil {
		s.verticalValue, s.horizontalValue = vertical, horizontal
	}
	return b
}

// areaState is the state of the ScrollArea b is, or nil for any other box.
func (b Box) areaState() *ScrollState {
	if n := b.N(); n.Ext != 0 {
		return b.f.Exts[n.Ext].scrollState
	}
	return nil
}

// ScrollState returns the scroll position of a scroll area: the one ui.Scroll
// declares, or the area of a List or a Tree. Read Offset, Content and Viewport (as of
// the last layout), or move it by program with ScrollTo and ScrollToEnd, for
// instance to bring the selected row into view:
//
//	area := ui.Scroll().Grow(1)
//	if m.revealSelection {
//		area.ScrollState().ScrollTo(float32(m.selected) * rowHeight)
//	}
//
// Ask again in each paint instead of keeping the pointer: the state of an area that a
// paint does not declare is dropped, and its offset starts at the top when the area
// comes back, as for a closed dialog or another tab.
func (b Box) ScrollState() *ScrollState {
	n := b.N()
	if n.Ext == 0 || b.f.Exts[n.Ext].scrollState == nil {
		panic("ui: ScrollState is for a scroll area: ui.Scroll, or the area of a List or a Tree")
	}
	return b.f.Exts[n.Ext].scrollState
}

// reportScrolls tells each ScrollArea's state how tall its content and itself are, and
// clamps the state to the same range the layout placed its children in. An area at its end, or
// following it, was laid out there: its offset is the new end. The width of a
// Sideways area's content was reported when it was measured, and the layout already
// kept OffsetX in range of it.
func (f *Frame) reportScrolls() {
	for i := range f.Nodes {
		n := &f.Nodes[i]
		if n.Ext == 0 || f.Exts[n.Ext].scrollState == nil {
			continue
		}
		s := f.Exts[n.Ext].scrollState
		is, ie := f.scrollInset(n, AxisY)
		s.Content, s.Viewport = n.Content, max(n.Rect.Height-is-ie, 0)
		s.contentTop = n.Rect.Y + is - n.Scroll
		if s.pinned() {
			s.Offset = s.Max()
			s.toEnd = false
		} else {
			s.Offset = min(max(s.Offset, 0), s.Max())
		}
		xs, xe := f.scrollInset(n, AxisX)
		s.ViewportWidth = max(n.Rect.Width-xs-xe, 0)
		if !s.sideways {
			s.ContentWidth, s.OffsetX = s.ViewportWidth, 0
		}
		s.OffsetX = min(max(s.OffsetX, 0), s.MaxX())
		if slot := f.Scrolls.slots[s.ID]; slot != nil && &slot.state == s {
			slot.painted = *s
			slot.painted.Offset = n.Scroll
		}
		s.relax(f.Surface)
	}
}

// sidewaysState is the state of a scroll area that scrolls left and right too, or nil.
func (f *Frame) sidewaysState(n *Node) *ScrollState {
	if s := f.Exts[n.Ext].scrollState; s != nil && s.sideways {
		return s
	}
	return nil
}

// revealFocus scrolls the control the focus moved to into view, in the scroll
// areas it sits in, from where the last layout put it: the paint that follows
// declares the areas at their new offsets. A focus that has not moved is left
// where the user scrolled it, so a wheel can take the view away from it.
func (p *Page) revealFocus(Surface *gfx.Canvas) {
	f := p.View.Frame
	if f == nil || Surface == nil || !f.done {
		return
	}
	_, _, focused, focusVisible := Surface.Interaction()
	if focused == p.revealed {
		return
	}
	p.revealed = focused
	// The keyboard's focus is brought into view, as on every desktop; a control
	// the pointer focused is where the pointer is, and the view the user then
	// scrolls to stays (a wheel during a drag that pressed a handle).
	if focused.IsZero() || !focusVisible {
		return
	}
	item := int32(-1)
	for i := range f.Nodes {
		if f.Nodes[i].ID == focused {
			item = int32(i)
			break
		}
	}
	if item < 0 {
		// The control is inside a part the last paint copied, which declared
		// none of its elements: the innermost such part stands for it.
		for i := range f.Nodes {
			memo := f.Nodes[i].memo
			if memo == 0 || int(memo) > len(p.memoBoxes) {
				continue
			}
			id := p.memoBoxes[memo-1].entry.id // what the part's elements are named under
			if p.tree.Within(focused.Scope(), p.tree.Sub(id.Scope(), id.Name())) {
				item = int32(i)
			}
		}
	}
	if item < 0 {
		return
	}
	target := f.Nodes[item].Rect
	for at := f.Nodes[item].Parent; at >= 0; at = f.Nodes[at].Parent {
		n := &f.Nodes[at]
		s := f.Exts[n.Ext].scrollState
		if n.Ext == 0 || s == nil || s.Viewport <= 0 {
			continue
		}
		top := target.Y - s.contentTop // where the control is in the area's content
		switch {
		case top < s.Offset:
			s.ScrollTo(top)
		case top+target.Height > s.Offset+s.Viewport:
			s.ScrollTo(min(top, top+target.Height-s.Viewport))
		default:
			continue
		}
		return // the innermost area that holds it; it is then in view in the others' content
	}
}
