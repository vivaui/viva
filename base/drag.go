package base

import "github.com/vivaui/viva/gfx"

// DragState is one drag-and-drop gesture of a page: which element a press takes
// hold of, which declared target the pointer is over, and what the application
// does when it is let go. Keep one in the model, next to the state the callbacks
// read.
//
// Declare a source and its targets every paint, after their Hit:
//
//	ui.Row().Hit(ui.ID(), "Group").DragSource(&m.drag)
//	ui.Row().Hit(ui.ID(), "Folder").DropTarget(&m.drag, m.canDrop, m.dropOn)
//
// A control that draws its own parts (a Control's Draw, a host card in a grid)
// declares them on its DrawContext with the part's identity and rectangle:
//
//	d.Canvas.Hit(part, r)
//	d.DragSource(&m.drag, part, r)
//	d.DropTarget(&m.drag, part, r, m.canDrop, m.dropOn)
//
// The engine owns the press, the distance that turns it into a drag, the target
// under the pointer and the release; the application only says which targets
// take a source and what a drop does. A press that does not move is left to the
// page as a click, and while a drag is over a target Target names it, so the
// page can paint the highlight.
//
// A drag starts when the press's target is a declared source: the source itself
// for a box, the part's identity for a part. A press on a control inside the
// box is not the box's; declare the control as a source too if pressing it should
// drag. The Page routes the sources and targets declared in its view. A tree's
// rows have their own before/inside/after drop in TreeState. Memo retains each
// source and target independently and moves its geometry with the cached part.
//
// A state belongs to one frame: declare all of its sources and targets there.
// A page's own view is one frame; a surface the engine paints for a page is
// another, and is internal to the engine.
type DragState struct {
	lifetime *dragLifetime
	host     *dragHost
	Frame    *Frame
	// OnMove receives every pointer move the state consumes once the press has
	// become a drag, after the state's own position and target change. It is how
	// a gesture continues past the page: a drag of files out of a window starts
	// the operating system's drag when the pointer leaves the window. Keep it in
	// the model and leave it nil when nothing needs it; it runs on the
	// event-loop thread.
	OnMove func(event gfx.PointerEvent)
	gen    uint32
	epoch  uint32 // the page paint this state was registered for

	sources []dragSource
	targets []dragTarget

	pressed   bool
	active    bool
	cancelled bool   // a cancelled press still owns the pointer until it is released
	candidate gfx.ID // the pressed source, while it is not yet a drag
	source    gfx.ID
	target    gfx.ID
	start     gfx.Point
	at        gfx.Point
}

type dragSource struct {
	ID     gfx.ID
	region dragRegion
}

type dragTarget struct {
	ID     gfx.ID
	region dragRegion
	accept func(source, target gfx.ID) bool
	drop   func(source, target gfx.ID)
}

// dragRegion is where a source or target was declared: a page element's node,
// whose rectangle the frame lays out, or a rectangle drawn for a part.
type dragRegion struct {
	Node  int32 // a page element of the frame
	Rect  Rect  // or where the part was drawn
	part  bool  // rect, not node
	route *dragRoute
}

// DragSource makes the element a draggable source for state. It needs a Hit
// identity, and the press must land on the element itself.
func (b Box) DragSource(state *DragState) Box {
	n := b.N()
	if n.ID.IsZero() {
		panic("ui: DragSource needs a Hit identity")
	}
	if state == nil {
		panic("ui: DragSource needs its DragState")
	}
	if route := b.retainedDialogRoot(); route != nil {
		previous := route.enterInput()
		defer route.leaveInput(previous)
	}
	state.begin(b.f)
	source := dragSource{ID: n.ID, region: dragRegion{Node: b.i}}
	if p := b.f.page; p != nil {
		source.region.route = p.keepDragRoute(state, n.ID, source.region, false, nil, nil)
	}
	state.sources = append(state.sources, source)
	return b
}

// DropTarget makes the element a target for state. accept says whether it takes
// the current source; nil accepts every source. drop runs when the pointer is
// released over a target accept took. Both are asked with the source's and the
// target's identities, so one pair of callbacks can serve every target of the
// state. Keep them in the model: a method value made in each paint allocates.
// The target needs a Hit identity. To accept drops from several independent
// gestures on one element, call DropTarget once per DragState.
func (b Box) DropTarget(state *DragState, accept func(source, target gfx.ID) bool, drop func(source, target gfx.ID)) Box {
	n := b.N()
	if n.ID.IsZero() {
		panic("ui: DropTarget needs a Hit identity")
	}
	if state == nil {
		panic("ui: DropTarget needs its DragState")
	}
	if drop == nil {
		panic("ui: DropTarget needs its drop callback")
	}
	if route := b.retainedDialogRoot(); route != nil {
		previous := route.enterInput()
		defer route.leaveInput(previous)
	}
	state.begin(b.f)
	target := dragTarget{ID: n.ID, region: dragRegion{Node: b.i}, accept: accept, drop: drop}
	if p := b.f.page; p != nil {
		target.region.route = p.keepDragRoute(state, n.ID, target.region, true, accept, drop)
	}
	state.targets = append(state.targets, target)
	return b
}

// DragSource makes a part drawn for the page a source for state: an identity
// declared with Canvas.Hit inside a Control's Draw or another page Draw,
// together with the rectangle it was drawn in. It is for what is not a page
// element of its own, such as the cards of a custom grid painted by one Control.
//
//	d.Canvas.Hit(part, r)
//	d.DragSource(&m.drag, part, r)
//
// Call it every paint, in the same callback that declares the part's hit: the
// press reaches the state with the part as its identity, so the part must be a
// hit or nothing can press it, and the rectangle it was drawn in is kept with it.
// A DrawContext not owned by a Page panics: this is a page-only API.
func (d *DrawContext) DragSource(state *DragState, ID gfx.ID, Rect Rect) {
	d.partDrag("DragSource")
	if state == nil {
		panic("ui: DrawContext.DragSource needs its DragState")
	}
	if ID.IsZero() {
		panic("ui: DrawContext.DragSource needs the part's identity")
	}
	state.begin(d.Frame)
	region := dragRegion{Rect: Rect, part: true}
	region.route = d.Frame.page.keepDragRoute(state, ID, region, false, nil, nil)
	state.sources = append(state.sources, dragSource{ID: ID, region: region})
}

// DropTarget makes a part drawn for the page a target for state. accept and drop
// are Box.DropTarget's, asked with the part's identity as the target. The part
// needs no Canvas.Hit: the rectangle is what the pointer is tested against, so a
// part the application only draws, or one whose region is larger than its hit,
// still takes a drop.
//
//	d.DropTarget(&m.drag, part, r, m.canDrop, m.dropOn)
func (d *DrawContext) DropTarget(state *DragState, ID gfx.ID, Rect Rect, accept func(source, target gfx.ID) bool, drop func(source, target gfx.ID)) {
	d.partDrag("DropTarget")
	if state == nil {
		panic("ui: DrawContext.DropTarget needs its DragState")
	}
	if ID.IsZero() {
		panic("ui: DrawContext.DropTarget needs the part's identity")
	}
	if drop == nil {
		panic("ui: DrawContext.DropTarget needs its drop callback")
	}
	state.begin(d.Frame)
	region := dragRegion{Rect: Rect, part: true}
	region.route = d.Frame.page.keepDragRoute(state, ID, region, true, accept, drop)
	state.targets = append(state.targets, dragTarget{ID: ID, region: region, accept: accept, drop: drop})
}

// partDrag checks that a Draw callback is a page's, whose drag records the page
// routes.
func (d *DrawContext) partDrag(what string) {
	if d == nil || d.Frame == nil || d.Frame.page == nil {
		panic("ui: DrawContext." + what + " is for a part of a page's Draw; a view surface declares boxes with Box.DragSource")
	}
}

// drag hands state to the page that routes its pointer. It is for an engine
// surface the page does not declare itself: the grid a view paints into a slot.
// It is called in the page's view, every paint, before the surface that declares
// the state's sources and targets; the page then gives the state the pointer
// before its controls, as it does for a state its own boxes declared. A state
// declared with DragSource in the page's own view needs no drag. Inside a Memo
// the page keeps routing the state while the Memo is not declared.
func drag(state *DragState) {
	c := current()

	if state == nil {
		panic("ui: Drag needs its DragState")
	}
	p := c.page
	if state.Frame != nil && state.Frame.page == p {
		return // the page's own boxes registered it
	}
	if state.epoch == p.epoch {
		return
	}
	p.keepHostedDrag(state)
}

// Dragging reports whether a press on a source has moved far enough to be a
// drag.
func (s *DragState) Dragging() bool { return s.active }

// Source is the identity of the element being dragged, or zero.
func (s *DragState) Source() gfx.ID { return s.source }

// Target is the identity of the target under the pointer that takes the source,
// or zero. It is set while the pointer is over it and until the drop.
func (s *DragState) Target() gfx.ID { return s.target }

// At is where the pointer is while a drag is active, or the zero point. Paint a
// drag ghost, or a line from the source, at it.
func (s *DragState) At() gfx.Point { return s.at }

// pointerEvent is for an engine view surface outside a Page, which no Page
// routes: the host calls it from the window's pointer handler. It reports
// whether the drag handled the event; call it before the host's own pointer
// handling, and give the window's key handler keyEvent too. A state declared in
// a Page is routed by the page, and calling this for it panics.
func (s *DragState) pointerEvent(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if s == nil || s.Frame == nil {
		return gfx.EventResult{}, false
	}
	if s.Frame.page != nil {
		panic("ui: a Page routes its DragState; do not route it by hand")
	}
	if s.stale() {
		if s.active {
			s.Cancel()
		} else {
			s.sources, s.targets = s.sources[:0], s.targets[:0]
		}
	}
	if s.pressed {
		result, _ := s.pointer(event)
		return result, result.Handled
	}
	s.press(event)
	return gfx.EventResult{}, false
}

// keyEvent lets go of an engine view surface's drag when Escape is pressed; the
// host gives it the window's key events with pointerEvent.
func (s *DragState) keyEvent(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if s == nil || event.Key != gfx.KeyEscape || event.Release || !s.active {
		return gfx.EventResult{}, false
	}
	s.Cancel()
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

// Cancel lets go of a drag without dropping it. The page does this when Escape
// is pressed, or when a paint no longer declares the drag's elements. If the
// press behind the drag is still down, its release is taken too, so cancelling a
// drag does not leave a click behind.
func (s *DragState) Cancel() {
	if s == nil {
		return
	}
	if !s.pressed {
		s.reset()
		return
	}
	s.active, s.cancelled = false, true
	s.candidate, s.source, s.target = gfx.ID{}, gfx.ID{}, gfx.ID{}
	s.at = gfx.Point{}
}

// dragStartThreshold is how far a pressed source moves before it is dragged and
// stops being a click.
const dragStartThreshold = 4

// begin records the frame a paint declares the state in, and adds the state to
// the page that routes its pointer. The first declaration of a paint clears the
// ones of the last.
func (s *DragState) begin(f *Frame) {
	if f.page == nil {
		s.lifetime = nil
	} else if s.lifetime == nil || s.lifetime.page != f.page {
		s.lifetime = &dragLifetime{page: f.page}
	}
	if s.Frame == f && s.gen == f.gen {
		return
	}
	s.Frame, s.gen = f, f.gen
	s.sources, s.targets = s.sources[:0], s.targets[:0]
	if p := f.page; p != nil && s.epoch != p.epoch {
		s.epoch = p.epoch
		p.drags = append(p.drags, s)
	}
}

// stale reports whether the frame painted again without declaring the state,
// and marks its declarations current so the caller can drop them.
func (s *DragState) stale() bool {
	if s.Frame == nil || s.gen == s.Frame.gen {
		return false
	}
	s.gen = s.Frame.gen
	return true
}

// press takes the press if it landed on one of the state's sources, and reports
// whether it did. The page routes the rest of the gesture to the state.
func (s *DragState) press(event gfx.PointerEvent) bool {
	if event.Kind != gfx.PointerDown || event.Button != gfx.PointerButtonPrimary {
		return false
	}
	for i := len(s.sources) - 1; i >= 0; i-- {
		if s.sources[i].ID != event.Target {
			continue
		}
		s.pressed, s.candidate = true, event.Target
		s.start, s.at = gfx.Point{X: event.X, Y: event.Y}, gfx.Point{X: event.X, Y: event.Y}
		return true
	}
	return false
}

// pointer follows a claimed press. done reports that the gesture is over and
// the page no longer routes to the state.
func (s *DragState) pointer(event gfx.PointerEvent) (result gfx.EventResult, done bool) {
	if !s.pressed {
		return gfx.EventResult{}, true
	}
	if s.cancelled {
		switch event.Kind {
		case gfx.PointerDown:
			s.reset()
			return gfx.EventResult{}, true
		case gfx.PointerUp, gfx.PointerExit:
			s.reset()
			return gfx.EventResult{Handled: true}, true
		}
		return gfx.EventResult{Handled: true}, false
	}
	point := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerMove:
		if !s.active {
			dx, dy := point.X-s.start.X, point.Y-s.start.Y
			if dx*dx+dy*dy < dragStartThreshold*dragStartThreshold {
				return gfx.EventResult{}, false
			}
			s.active, s.source = true, s.candidate
		}
		s.at = point
		s.target = s.targetAt(point, s.source)
		if s.OnMove != nil {
			s.OnMove(event)
		}
		return gfx.EventResult{Handled: true, Repaint: true}, false
	case gfx.PointerUp:
		if !s.active {
			s.reset()
			return gfx.EventResult{}, true // the press is still a click
		}
		source := s.source
		target := s.targetAt(point, source)
		s.reset()
		if !target.IsZero() {
			if t := s.targetOf(target); t != nil {
				t.drop(source, target)
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case gfx.PointerExit:
		wasDragging := s.active
		s.reset()
		if wasDragging {
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
		return gfx.EventResult{}, true
	}
	return gfx.EventResult{}, false
}

func (s *DragState) reset() {
	s.pressed, s.active, s.cancelled = false, false, false
	s.candidate, s.source, s.target = gfx.ID{}, gfx.ID{}, gfx.ID{}
	s.start, s.at = gfx.Point{}, gfx.Point{}
}

// targetAt is the target under point that takes source, or zero. Targets are
// tested from the last declared, the one painted on top.
func (s *DragState) targetAt(point gfx.Point, source gfx.ID) gfx.ID {
	for i := len(s.targets) - 1; i >= 0; i-- {
		target := &s.targets[i]
		if !pointInRect(point.X, point.Y, s.regionRect(target.region)) {
			continue
		}
		if target.accept != nil && !target.accept(source, target.ID) {
			continue
		}
		return target.ID
	}
	return gfx.ID{}
}

func (s *DragState) targetOf(ID gfx.ID) *dragTarget {
	for i := len(s.targets) - 1; i >= 0; i-- {
		if s.targets[i].ID == ID {
			return &s.targets[i]
		}
	}
	return nil
}

// regionRect is where a source or target can be pointed at: the rectangle of
// its page element, including HitOutset, or the part's drawn rectangle.
func (s *DragState) regionRect(region dragRegion) Rect {
	if region.route != nil {
		return region.route.rect
	}
	if region.part {
		return region.Rect
	}
	return s.hitRect(region.Node)
}

// hitRect is the rectangle the element can be pointed at, including HitOutset.
func (s *DragState) hitRect(Node int32) Rect {
	n := &s.Frame.Nodes[Node]
	r := n.Rect
	if n.Ext == 0 {
		return r
	}
	h := s.Frame.Exts[n.Ext].hitOut
	return Rect{X: r.X - h[3], Y: r.Y - h[0], Width: r.Width + h[1] + h[3], Height: r.Height + h[0] + h[2]}
}

func pointInRect(x, y float32, r Rect) bool {
	return x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

// Drag makes the state take the pointer's drag from the page: declare it where
// the drag begins, and the page routes the pointer events of that gesture to it.
func Drag(state *DragState) { drag(state) }

// Pointer gives a pointer event to the drag while it is held, reporting whether
// the drag owned it and whether it wants a repaint.
func (s *DragState) Pointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	return s.pointerEvent(event)
}

// Key gives a key event to the drag while it is held, reporting whether the
// drag owned it.
func (s *DragState) Key(event gfx.KeyEvent) (gfx.EventResult, bool) {
	return s.keyEvent(event)
}
