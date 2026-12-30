package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

func (p *Page) keepReplayRetention(canvas *gfx.Canvas) {
	// A page that reads tracked values, or whose root owns routes, replays
	// itself when nothing changed, so it keeps the paint before the last one
	// whatever it holds. A root that declares an overlay is not replayed, and
	// keeps nothing for it.
	if p.ctx.f != nil && p.ctx.f.scratch.keepOptions || p.memoRoots.first != nil || p.detachedRoots != 0 || p.tracked || p.rootScope.routes != nil && !p.rootStateful {
		if p.replayRetention == nil {
			p.replayRetention = canvas.RetainPrevious()
		}
	} else if p.replayRetention != nil {
		p.replayRetention.Release()
		p.replayRetention = nil
	}
}

// Memo declares the part of a page fn declares, and in a later paint, when
// nothing the part shows can have changed, does not declare it at all: the page
// keeps its room and the canvas copies what it painted last time
// (gfx.Canvas.Replay). A part of a page that is unchanged costs a lookup.
//
// The part's inputs are the tracked values (Var, Derived) fn reads, recorded
// while it declares: it is declared again when one of them changes. A part that
// also reads plain values passes them to MemoOn instead.
//
//	ui.Memo(func() { ui.Text(m.title.Get()) })
//
// A Memo must read what it shows through tracked values: a plain field, a
// global or a value behind a pointer changes without it noticing. MemoCheck(true)
// declares every reused Memo again and panics where the fresh declaration
// differs, which is where an untracked read is.
//
// Name the part with Key or KeyInt before it, as any element is named; a Memo
// with no name is named by its place, as any element is. A list's rows are
// Each's, which gives every row such a part by itself.
//
// fn runs while the part is declared, and is not kept: a closure made in the
// declaration stays on the stack, so a steady paint of a Memo with an inline
// closure allocates nothing.
//
// The rest is the Memo's business; the part is declared again, as if it had
// no Memo, in a paint that delivers a click or a pointer event to it, while one
// of its controls is hovered, pressed or focused (or was in the last paint),
// while a transition runs anywhere on the canvas, when the window's size
// changed, and when the theme, display scale or font generation changed. A
// part that moved (a row of a list that scrolled, or under a row that was added)
// is copied moved; one that changed size, or moved where its clip would cut it, is
// declared again in the same paint (the page's paint is taken back and done again,
// once).
//
// A Memo keeps its Shortcuts, Scroll state and Control input routes when skipped.
// A changed scroll position declares the part again. Moving a part that holds a
// Scroll also declares it again, so its internal clip is laid out at its new place.
// List, Tree, Table and form input are retained as well. A Modal keeps a separate
// declaration root for its contents and continues its focus and dismissal
// bookkeeping while its parent is skipped. Menu and Popover keep independent
// roots and element anchors. Anonymous anchors must belong to a Memo; an anchor
// rebuilt independently needs an identity.
func Memo(fn func()) Box {
	// Not memo[struct{}]: a generic call through its dictionary from the
	// caller's package makes the caller's closure escape, and a steady paint
	// would allocate it on every Memo.
	c := current()
	p := c.page
	at, _ := p.Name(pkMemo)
	id := p.ID(at)
	entry := p.memos[id]
	if entry == nil {
		entry = &memoEntry{id: id, page: p}
		p.memos[id] = entry
	} else if entry.kind != scopeMemo || entry.cell != nil {
		panic("ui: the same place was declared as a Memo and as a MemoOn or another kind of scope; give one of them a Key of its own")
	}
	p.retainMemo(entry)
	return p.runScope(entry, at, c.f, true, false, fn)
}

// MemoOn is Memo for a part that also reads plain values: value is what fn
// reads that no tracked value covers, compared with == to the last paint's.
//
//	for i := range m.hosts {
//		h := &m.hosts[i]
//		ui.KeyInt(h.ID)
//		ui.MemoOn(*h, func() { m.row(h) })
//	}
//
// Pass the row or a small comparable key, not a counter you must remember to
// bump. A pointer value is compared by identity, so changes behind it are not
// seen; an interface value whose dynamic type is not comparable panics on
// comparison. A value that is expensive to compare may be a precomputed uint64
// revision or hash. The part keeps a copy of value: pass a small key or
// revision for a large row.
func MemoOn[V comparable](value V, fn func()) Box { return memo(value, fn, false) }

func memo[T comparable](Value T, fn func(), horizontal bool) Box {
	c := current()

	p := c.page
	at, _ := p.Name(pkMemo)
	id := p.ID(at)
	entry := p.memos[id]
	if entry == nil {
		entry = &memoEntry{id: id, page: p}
		p.memos[id] = entry
	} else if entry.kind != scopeMemo {
		panic("ui: the same place was declared as a Memo and as another kind of scope; give one of them a Key of its own")
	}
	p.retainMemo(entry)
	cell, ok := entry.cell.(*memoCell[T])
	if !ok {
		if entry.cell != nil {
			panic("ui: Memo: the same Memo was declared with a different value type; give each kind of value a place or a Key of its own")
		}
		cell = &memoCell[T]{}
		entry.cell = cell
	}
	same := cell.set && cell.v == Value
	b := p.runScope(entry, at, c.f, same, horizontal, fn)
	cell.v, cell.set = Value, true
	return b
}

// runScope keeps a scope's part, or declares it again. same says the inputs the
// caller compares are what they were: a Memo's value, an Each row's item.
func (p *Page) runScope(entry *memoEntry, at Place, f *Frame, same, horizontal bool, fn func()) Box {
	previous, previousRect, valid := entry.previousSpan(), entry.Rect, true
	if entry.nestedPaint() {
		span, rect, ok := p.memoSpan(entry)
		previous, previousRect, valid = &span, rect, ok
	}
	canKeep := entry.active && !entry.invalid && !entry.dirty && valid && !p.ctx.freshMemos &&
		(!entry.ownsState || entry.stateInputs == p.inputs) && !entry.holdsCallerOverlay() &&
		(!f.inTextSelectionArea() || p.keepsAreaTexts(entry)) && !p.containsOpenCombo(entry) &&
		(!p.declareShown || !entry.listens || entry.offscreen) && p.memoHit(entry, same, previous)
	if canKeep && !p.checkingMemos() {
		// The element a kept scope has is the kind its declaration made, so the
		// attributes its caller sets on the Box keep their meaning. It holds the
		// part's place; what it holds is what was painted, copied.
		var b Box
		if horizontal {
			b = f.Row().Gap(f.Palette.Metrics.GapItem).Items(Center)
		} else {
			b = f.Column()
		}
		b = b.Size(entry.Rect.Width, entry.Rect.Height).Shrink(0)
		// What it holds is the copy: the element is the container its part was
		// declared in, with the children it keeps.
		b.N().Flags |= flagChildren
		entry.keptNode = b.i
		entry.readChanged = false
		if entry.ownsState {
			p.holdsState() // the scopes around a kept part hold its State too
		}
		b.N().memo = p.memoBox(entry, b.i, true)
		p.keepMemoRegistrations(entry)
		p.keepMemoDeclarations(entry)
		p.passAbsolute(entry)
		entry.epoch = p.epoch
		return b
	}
	var prev gfx.Span
	var prevAt Rect
	var prevDeclarations []declarationRoute
	if p.checkingMemos() && canKeep {
		prev, prevAt = *previous, previousRect
		if entry.routes != nil {
			prevDeclarations = append(prevDeclarations, entry.routes.declarations...)
		}
	}
	p.beginIdentityOwner(&entry.identityOwner)
	entry.reset()
	entry.ownsState, entry.offscreen = false, false
	entry.checkedCopy = p.checkingMemos() && canKeep
	focus := p.beginCheckFocus(entry)
	if entry.shortcuts != nil {
		entry.shortcuts.begin()
	}
	p.recording = append(p.recording, entry)
	f.memoDepth++
	// The part is named by the scope's own place, so what is in it keeps its names
	// whether the parts around it were declared or copied.
	var b Box
	if horizontal {
		b = f.Row().Gap(f.Palette.Metrics.GapItem).Items(Center)
	} else {
		b = f.Column()
	}
	p.SetNode(b.i, at)
	fresh := p.ctx.freshMemos
	p.ctx.freshMemos = fresh || entry.stale
	if f.Surface != nil {
		observation := f.Surface.BeginTimeObservation()
		pointer := f.Surface.PointerRegistrations()
		b.Children(fn)
		observed, transitions := f.Surface.EndTimeObservation(observation)
		entry.temporal = observed
		entry.pointer = pointer != f.Surface.PointerRegistrations()
		// The canvas reuses what it hands back: the list is the scope's own.
		entry.transitions = append(entry.transitions[:0], transitions...)
	} else {
		b.Children(fn)
	}
	p.ctx.freshMemos = fresh
	p.recording = p.recording[:len(p.recording)-1]
	f.memoDepth--
	if entry.checkedCopy && (entry.routes == nil || p.memoRoutesUnchanged(entry)) {
		var declared []declarationRoute
		if entry.routes != nil {
			declared = entry.routes.declarations
		}
		if !sameDeclarations(prevDeclarations, declared) {
			panic("ui: MemoCheck: focus requests or overlay declarations changed with the same value (" + p.tree.Text(entry.id) + ")")
		}
		// A one-shot request is not replayed. One made in an event pass is the
		// event's own; one made or not made by two ordinary paints with the same
		// value is a read the value does not cover.
		if focus != nil && !focus.event && !focus.priorEvent && !slices.Equal(focus.prior, focus.current) {
			panic("ui: MemoCheck: a one-shot focus request changed with the same value (" + p.tree.Text(entry.id) + ")")
		}
	}
	entry.children.finish(p)
	entry.finishDeriveds()
	p.finishMemoShortcuts(entry)
	p.finishScopePopups(entry)
	b.N().memo = p.memoBox(entry, b.i, false)
	if !prev.Empty() {
		scope := entry.scrollScope()
		fixed := scope != nil && len(scope.routes) != 0 || entry.fixedOnMove()
		p.memoChecks = append(p.memoChecks, memoCheckOf{Span: prev, at: prevAt, fixed: fixed})
		p.memoBoxes[len(p.memoBoxes)-1].check = int32(len(p.memoChecks))
	}
	entry.scale, entry.fonts = 0, 0
	if f.Surface != nil {
		entry.scale = f.Surface.PixelScale()
		entry.fonts = f.Surface.FontGeneration()
	}
	entry.stateInputs = p.inputs
	entry.epoch = p.epoch
	return b
}

func (p *Page) keepMemoRegistrations(entry *memoEntry) {
	p.keepMemoShortcuts(entry)
	if entry.routes != nil {
		if entry.listScope() != nil {
			p.keepMemoLists(entry)
		}
		if entry.fieldScope() != nil {
			p.keepMemoFields(entry)
		}
		if entry.numericScope() != nil {
			p.keepMemoNumeric(entry)
		}
		if entry.rovingScope() != nil {
			p.keepMemoRovers(entry)
		}
		if entry.fileDropScope() != nil {
			p.keepMemoFileDrops(entry)
		}
		p.keepMemoDrags(entry, false)
		p.keepMemoHostedDrags(entry)
		p.keepMemoTrees(entry)
		p.keepMemoForms(entry)
		p.keepMemoFocusBindings(entry)
		p.keepMemoEffects(entry)
		p.keepMemoCombos(entry)
		p.keepMemoTextSelections(entry)
		p.keepMemoPickers(entry)
		p.keepMemoSelects(entry)
	}
	if entry.listens && p.ctx.f.Surface != nil {
		p.ctx.f.Surface.Clicked(gfx.ID{})
		if entry.pointer {
			p.ctx.f.Surface.PointerOn(gfx.ID{})
		}
	}
}

// memoCheck declares every Memo's part and compares it with what a copy would
// have been.
var memoCheck bool

// MemoCheck(true) makes every Memo declare its part and panic where a copy of the
// last paint would have differed: a value that does not cover what fn reads. It
// is for tests; it costs what having no Memo costs, and more. PageConfig.MemoCheck
// does the same for one page, without the package-wide switch.
func MemoCheck(on bool) { memoCheck = on }

// checkingMemos reports whether this page's Memos declare every part and compare
// it with the last paint.
func (p *Page) checkingMemos() bool { return p.checkMemos || memoCheck }

// checkFocus is what MemoCheck remembers of a scope's last two declarations:
// the one-shot focus requests each made, and whether an event pass made them.
type checkFocus struct {
	prior, current    []gfx.ID
	priorEvent, event bool
}

// beginCheckFocus starts recording the one-shot focus requests of a scope's
// declaration. It is called for every declaration, so that the record of the
// declaration before it is there to compare with.
func (p *Page) beginCheckFocus(entry *memoEntry) *checkFocus {
	if !p.checkingMemos() {
		return nil
	}
	state := p.checkFocus[entry]
	if state == nil {
		if p.checkFocus == nil {
			p.checkFocus = make(map[*memoEntry]*checkFocus)
		}
		state = &checkFocus{}
		p.checkFocus[entry] = state
	}
	state.prior, state.current = state.current, state.prior[:0]
	state.priorEvent = state.event
	state.event = p.ctx.f.Surface != nil && p.ctx.f.Surface.Delivering()
	return state
}

// noteOnceFocus records a one-shot focus request for MemoCheck.
func (p *Page) noteOnceFocus(id gfx.ID) {
	if !p.checkingMemos() {
		return
	}
	if n := len(p.recording); n != 0 {
		if state := p.checkFocus[p.recording[n-1]]; state != nil {
			state.current = append(state.current, id)
		}
	}
}

// memoCell is one Memo's last value. It is allocated once, on the Memo's first
// paint, and updated in place, so a copied Memo compares without allocating.
type memoCell[T comparable] struct {
	v   T
	set bool
}

// memoEntry is what a page keeps for one Memo between paints.
type memoEntry struct {
	identityOwner
	// Keep the fields read on every settled row together, next to the
	// identity validity flags. The paint payload is cold outside the viewport.
	cell       any     // *memoCell[T], a row's *eachCell[T, K], or the list's *eachState[T, K] for scopeEach
	epoch      uint32  // the declaration paint that last visited this Memo
	themeEpoch uint32  // the page's theme when the part was last painted
	scale      float32 // the canvas's pixel scale then
	fonts      uint32  // the canvas's font generation then
	bounds     Rect    // the page's bounds then
	// area is what the part keeps of the texts of a TextSelectionArea it paints;
	// nil until it paints one.
	area      *memoArea
	shortcuts *shortcutScope
	// ownsState says the scope or one it holds declared a State, and
	// stateInputs is the page's count of events when it was last declared: an
	// event since may have written the state, so the scope is declared again.
	stateInputs uint64
	ownsState   bool
	// offscreen says the part was far from view in its last paint and was not
	// painted: it has nothing to copy, and is declared when it comes into view.
	offscreen bool
	painted   bool
	stale     bool // its copy failed: declare it in the next try
	temporal  bool // declaration or painting read time, requested another frame or advanced a transition
	// absolute says the part holds a popup placed at page coordinates, which
	// does not move with it; childAbsolute, that a scope it holds does.
	absolute, childAbsolute bool
	dirty                   bool

	id         gfx.ID
	retired    uint32
	list       *memoList
	prev, next *memoEntry
	children   memoList
	Opacity    float32       // the inherited opacity then
	tips       ellipsisState // what the tooltips of shortened text did then
	keptNode   int32         // the element that kept its place in the last paint that did not declare it
	hasBox     bool          // the part has an element of its own
	// readChanged says a tracked value the scope itself read has changed since
	// its last declaration. dirty also says that a scope it holds read one.
	readChanged bool
	Rect        Rect           // where it was
	paint       *memoPaintSlot // only parts with paint need two display-list marks
	held        bool           // one of its controls was hovered, pressed or focused
	listens     bool           // it declared hit regions: a click or pointer event may be for it
	pointer     bool           // pointer delivery may be required in this scope
	disabled    bool           // the effective inherited disabled state of the last paint
	detached    bool           // an independently declared overlay root, not a recorded paint span
	kind        uint8          // scopeMemo or scopeEach
	// transitions are the animated scalars, one-shot gestures, poses and
	// presences the part's widgets own: a copy keeps them alive (RetainTransitions).
	transitions []gfx.TransitionRef
	// page is the page the scope belongs to. dirty says a tracked value the part
	// read has changed, or a scope it holds has to declare again. deps are the
	// tracked values it read, and derivedCount how many derived values its
	// declaration has declared so far.
	page         *Page
	deps         []varDep
	derivedCount int32
	checkedCopy  bool // this declaration is only checking a reusable scope

	// Graphics nesting remains owned while the scope is skipped.
	parent *memoEntry
	origin *memoOrigin // the last full paint, needed only by a nested cache
}

const (
	scopeMemo uint8 = iota
	scopeEach
)

// Only rows near the viewport have paint. Transfer a culled row's
// storage to an incoming row, in either scroll direction. Unused slots
// expire at the next declaration after one chance to reuse them.
type memoPaintSlot struct {
	span gfx.Span
	next *memoPaintSlot
}

func (entry *memoEntry) previousSpan() *gfx.Span {
	if entry.paint == nil {
		return &gfx.Span{}
	}
	return &entry.paint.span
}

func (p *Page) releasePaint(entry *memoEntry) {
	if slot := entry.paint; slot != nil {
		slot.next = p.recycledPaint
		p.recycledPaint = slot
		entry.paint = nil
	}
}

func (p *Page) recordPaint(entry *memoEntry, span gfx.Span) {
	if entry.paint == nil {
		switch {
		case p.sparePaint != nil:
			entry.paint = p.sparePaint
			p.sparePaint = entry.paint.next
		case p.recycledPaint != nil:
			entry.paint = p.recycledPaint
			p.recycledPaint = entry.paint.next
		default:
			entry.paint = &memoPaintSlot{}
		}
		entry.paint.next = nil
	}
	entry.paint.span = span
}

type memoOrigin struct {
	span gfx.Span
	rect Rect
}

func (entry *memoEntry) reset() {
	entry.children.begin()
	entry.transitions = entry.transitions[:0]
	entry.painted, entry.held = false, false
	entry.temporal = false
	entry.absolute, entry.childAbsolute = false, false
	entry.dirty = false
	entry.derivedCount = 0
	entry.dropDeps()
	entry.checkedCopy = false
	entry.readChanged = false
	if a := entry.area; a != nil {
		a.clear()
	}
	if scope := entry.listScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.fieldScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.numericScope(); scope != nil {
		clear(scope.sliderRoutes)
		clear(scope.splitRoutes)
		scope.sliderRoutes, scope.splitRoutes = scope.sliderRoutes[:0], scope.splitRoutes[:0]
	}
	if scope := entry.rovingScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.fileDropScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.dragScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
		clear(scope.hosts)
		scope.hosts = scope.hosts[:0]
	}
	if scope := entry.treeScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.formScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.focusBindingScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.effectScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.comboScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.textSelectionScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.pickerScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := entry.selectScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if entry.routes != nil {
		clear(entry.routes.declarations)
		entry.routes.declarations = entry.routes.declarations[:0]
	}
}

// memoArea is what a scope keeps of the texts of a TextSelectionArea it paints:
// where its last paint began and ended, the texts in reading order and their
// lines. It is kept out of the scope, which every scope has, so that only a
// scope in an area pays for it.
type memoArea struct {
	markBefore, markAfter gfx.Mark
	fragments             []textFragment
	fragmentLines         []selectableLine
	// state says a text was painted in another state than the part's box, or in
	// another area: the part is declared. unkept says the last paint could not
	// replay the texts; failures counts the paints that could not, and a part
	// that failed three times is declared from then on.
	state    bool
	unkept   bool
	failures uint8
}

// clear forgets what the last paint recorded, for the paint that begins.
func (a *memoArea) clear() {
	if len(a.fragments) != 0 {
		clear(a.fragments)
		a.fragments = a.fragments[:0]
		clear(a.fragmentLines)
		a.fragmentLines = a.fragmentLines[:0]
	}
	a.state, a.unkept = false, false
}

// memoBox is a Memo's element of this paint.
type memoBox struct {
	entry   *memoEntry
	capture *memoCapture
	copy    bool
	// painted says the part's elements are in the frame, its declaration
	// having declared it: a paint of that declaration again chooses, each
	// time, to copy or paint it (keepsPainted), and the pointer may come over
	// it without a declaration.
	painted bool
	check   int32 // 1 + the index of what MemoCheck compares with in Page.memoChecks, or 0
}

// A declaration needs a box even for a row that never reaches the clip.
// Only painted boxes need marks. Keep those stable for nested paints and
// reuse them by paint order when the next declaration replaces the boxes.
type memoCapture struct {
	before        gfx.Mark
	pointerBefore uint64
	time          gfx.TimeObservation
	parent        *memoEntry
}

func (p *Page) captureMemo(box *memoBox) *memoCapture {
	if box.capture == nil {
		i := len(p.memoCaptures)
		if i < cap(p.memoCaptures) {
			p.memoCaptures = p.memoCaptures[:i+1]
		} else {
			p.memoCaptures = append(p.memoCaptures, nil)
		}
		if p.memoCaptures[i] == nil {
			p.memoCaptures[i] = new(memoCapture)
		}
		box.capture = p.memoCaptures[i]
	}
	return box.capture
}

// memoCheckOf is the last paint's span of a part MemoCheck declared again.
type memoCheckOf struct {
	Span  gfx.Span
	at    Rect
	fixed bool
}

func (p *Page) memoBox(entry *memoEntry, node int32, copy bool) int32 {
	if location := entry.anchorLocation(); location != nil {
		location.node, location.gen, location.frame = node, p.ctx.f.gen, p.ctx.f
	}
	entry.hasBox = true
	box := memoBox{entry: entry, copy: copy}
	p.memoBoxes = append(p.memoBoxes, box)
	if p.ctx.f.memoFn == nil {
		p.ctx.f.memoFn = p.memoPaint // a method value: made once, not per Memo
	}
	return int32(len(p.memoBoxes))
}

// memoHit reports whether the part may be copied rather than declared.
func (p *Page) memoHit(entry *memoEntry, same bool, span *gfx.Span) bool {
	canvas := p.ctx.f.Surface

	if canvas == nil || !entry.painted || entry.stale || entry.temporal || !same ||
		entry.held || entry.bounds != p.ctx.f.bounds || entry.themeEpoch != p.themeEpoch ||
		entry.Opacity != p.ctx.f.Opacity || canvas.PixelScale() != entry.scale ||
		canvas.FontGeneration() != entry.fonts || canvas.Animating() {
		return false
	}
	// A paint that delivers an event declares the parts the event is for, and
	// copies the others: what a part's handlers read is the event's target.
	// PreviousHits validates the span once for both event delivery
	// and interaction. A nil slice also occurs on a paint with no hits.
	hits := canvas.PreviousHits(*span)
	if canvas.Delivering() && p.deliversTo(entry, hits) {
		return false
	}
	if entry.routes != nil && !p.memoRoutesUnchanged(entry) {
		return false
	}
	hovered, pressed, focused, _ := canvas.Interaction() // the engine's own question, not the page's: not a read of the hover
	if !hovered.IsZero() || !pressed.IsZero() || !focused.IsZero() {
		for i := range hits {
			hit := &hits[i]
			if !hit.ID.IsZero() && (hit.ID == hovered || hit.ID == pressed || hit.ID == focused) {
				return false
			}
		}
	}
	// The clips the part paints under are opened as the page paints, after this:
	// whether the copy fits under them is checked as it is made (memoPaint), and
	// one that does not is declared in the paint taken again.
	return hits != nil || canvas.Kept(*span) || span.Empty()
}

// settledAway reports whether a part that was far from view in the last paint,
// and not painted then (memoCulled), may keep its room in this one without an
// element: what it read and holds is unchanged, so it would be kept and culled
// again; it registers nothing the page routes input to; and its size cannot
// have changed, the window, theme, display scale and fonts being as they were.
func (p *Page) settledAway(f *Frame, r *memoEntry) bool {
	canvas := f.Surface
	return canvas != nil && r.painted && r.offscreen && r.active && !r.invalid && !r.dirty && !r.stale && !r.temporal &&
		(!r.ownsState || r.stateInputs == p.inputs) && r.routes == nil && r.area == nil && r.shortcuts == nil &&
		!r.absolute && !r.childAbsolute && !p.ctx.freshMemos && !p.checkingMemos() && !f.inTextSelectionArea() &&
		r.bounds == f.bounds && r.themeEpoch == p.themeEpoch && canvas.PixelScale() == r.scale && canvas.FontGeneration() == r.fonts
}

// memoCullable reports whether the part at element i may go unpainted while
// it is far from view: it registers nothing the page routes input to between
// paints, which a paint that skips it would not renew, and no check compares it.
func (p *Page) memoCullable(f *Frame, i int32) bool {
	if p.checkingMemos() {
		return false
	}
	entry := p.memoBoxes[f.Nodes[i].memo-1].entry
	return entry.routes == nil && entry.area == nil && entry.shortcuts == nil && !p.holdsInteraction(f, i, entry.id)
}

// holdsInteraction reports whether the element at i, named id, is or holds the
// control the pointer is over, the one pressed or the one with the focus: what
// the runtime follows from the hits a paint leaves, so it is painted wherever it
// is.
func (p *Page) holdsInteraction(f *Frame, i int32, id gfx.ID) bool {
	if f.Surface == nil {
		return false
	}
	hovered, pressed, focused, _ := f.Surface.Interaction()
	if hovered.IsZero() && pressed.IsZero() && focused.IsZero() {
		return false
	}
	var scope gfx.Scope
	if int(i) < len(p.Nodes) {
		scope = p.Nodes[i].scope
	}
	for _, held := range [3]gfx.ID{hovered, pressed, focused} {
		if held.IsZero() {
			continue
		}
		if held == id || scope != 0 && p.tree.Within(held.Scope(), scope) {
			return true
		}
	}
	return false
}

// memoCulled records that the part at element i was far from view and not
// painted: it keeps its place and the checks a copy is judged by, and holds
// nothing to copy.
func (p *Page) memoCulled(f *Frame, i int32) {
	entry := p.memoBoxes[f.Nodes[i].memo-1].entry
	entry.offscreen = true
	p.releasePaint(entry)
	entry.origin = nil // what it holds has no span to rebase either
	entry.Rect, entry.bounds, entry.painted, entry.stale = f.Nodes[i].Rect, f.bounds, true, false
	entry.disabled = f.Disabled(&f.Nodes[i])
	entry.themeEpoch, entry.Opacity, entry.tips = p.themeEpoch, f.Opacity, f.ellipsis
	entry.listens, entry.held = false, false
}

// keepsPainted reports whether a part the last declaration declared may, in a
// paint of that declaration again (paintKept), be copied from its last paint
// instead of painted: it was painted then where it is now, it played no motion,
// and nothing it shows depends on what changed, which in such a paint is only
// the pointer's control. A pointer moving over a list paints the rows it leaves
// and enters; the others, and the rows a scroll keeps ready beyond the view,
// are copied.
func (p *Page) keepsPainted(f *Frame, i int32, entry *memoEntry) bool {
	canvas := f.Surface
	if !entry.painted || entry.offscreen || entry.stale || entry.held || entry.temporal || entry.invalid ||
		f.area != nil || canvas.Animating() || p.holdsInteraction(f, i, entry.id) {
		return false
	}
	span, rect, ok := p.memoSpan(entry)
	if !ok || rect != f.Nodes[i].Rect || !canvas.CanReplay(span) {
		return false
	}
	if hovered, _, _, _ := canvas.Interaction(); !hovered.IsZero() {
		hits := canvas.PreviousHits(span)
		for j := range hits {
			if hits[j].ID == hovered {
				return false
			}
		}
	}
	return true
}

// memoPaint is the frame's paint hook for a Memo's element.
func (p *Page) memoPaint(f *Frame, i int32, before bool) bool {
	box := &p.memoBoxes[f.Nodes[i].memo-1]
	entry := box.entry
	canvas := f.Surface
	rect := f.Nodes[i].Rect
	if before && f.reusing && (box.painted || !box.copy) {
		// Declared, its elements are in the frame: each paint of the
		// declaration again chooses whether to copy or paint it.
		box.painted, box.copy = true, p.keepsPainted(f, i, entry)
	}
	if box.copy && entry.offscreen {
		// Kept while it was far from view, it has come into view: there is
		// nothing to copy, so the part is declared in the paint taken again.
		entry.stale = true
		p.retry = true
		return true
	}
	if box.copy {
		if entry.invalid || entry.themeEpoch != p.themeEpoch || entry.Opacity != f.Opacity || entry.tips != f.ellipsis ||
			entry.disabled != f.Disabled(&f.Nodes[i]) ||
			entry.routes != nil && !p.memoRoutesUnchanged(entry) {
			entry.stale = true
			p.retry = true
			return true
		}
		previous, previousRect, valid := entry.previousSpan(), entry.Rect, true
		if entry.nestedPaint() {
			span, rect, ok := p.memoSpan(entry)
			previous, previousRect, valid = &span, rect, ok
		}
		dx, dy := rect.X-previousRect.X, rect.Y-previousRect.Y
		if (dx != 0 || dy != 0) && entry.fixedOnMove() {
			entry.stale = true
			p.retry = true
			return true
		}
		if scope := entry.scrollScope(); scope != nil && len(scope.routes) != 0 && (dx != 0 || dy != 0) {
			entry.stale = true
			p.retry = true
			return true
		}
		sameSize := valid && rect.Width == previousRect.Width && rect.Height == previousRect.Height
		span, ok := gfx.Span{}, previous.Empty() && sameSize
		if sameSize && !previous.Empty() {
			if f.area != nil && entry.area != nil && len(entry.area.fragments) != 0 {
				if span, ok = p.replayAreaTexts(entry, canvas, dx, dy); !ok {
					a := entry.area
					a.unkept = true
					if a.failures < 3 {
						a.failures++
					}
				}
			} else {
				span, ok = canvas.ReplayAt(*previous, dx, dy)
			}
		}
		if !ok {
			entry.stale = true
			p.retry = true
			return true
		}
		p.recordPaint(entry, span)
		entry.Rect = rect
		if !box.painted {
			p.copied = append(p.copied, entry)
		}
		// The widgets of a copied part are not painted, so their transitions
		// neither advance nor end: they stay where they are for the next change.
		if len(entry.transitions) != 0 {
			canvas.RetainTransitions(entry.transitions)
		}
		if entry.routes == nil {
			return true
		}
		if entry.fieldScope() != nil {
			p.replayFieldGeometry(entry, i, dx, dy)
		}
		if entry.numericScope() != nil {
			p.replayNumericGeometry(entry, dx, dy)
		}
		if entry.scrollScope() != nil {
			f.replayScrollRoutes(entry, i, rect)
		}
		p.replayFocusGroups(entry)
		p.replayFileDropGeometry(entry, dx, dy)
		p.keepMemoDrags(entry, true)
		p.replayDragGeometry(entry, dx, dy)
		p.replayTables(entry, i, dx, dy)
		p.replayTextSelectionGeometry(entry, dx, dy)
		return true
	}
	if before {
		// What the part painted of an area's texts is recorded as it paints it,
		// from the box's own start: a paint of the same declaration records it
		// again, and must not add to what the last one left.
		if a := entry.area; a != nil {
			a.clear()
		}
		f.boxStates = append(f.boxStates, f.textBoxState())
		if scope := entry.focusScope(); scope != nil {
			clear(scope.routes)
			scope.routes = scope.routes[:0]
		}
		if scope := entry.dragScope(); scope != nil {
			clear(scope.painted)
			scope.painted = scope.painted[:0]
		}
		if scope := entry.tableScope(); scope != nil {
			clear(scope.routes)
			scope.routes = scope.routes[:0]
			scope.next = 0
		}
		if box.check != 0 {
			check := p.memoChecks[box.check-1]
			dx, dy := rect.X-check.at.X, rect.Y-check.at.Y
			if !canvas.CanReplayAt(check.Span, dx, dy) || check.fixed && (dx != 0 || dy != 0) ||
				entry.disabled != f.Disabled(&f.Nodes[i]) {
				box.check = 0
			}
		}
		capture := p.captureMemo(box)
		capture.before = canvas.Mark()
		capture.pointerBefore = canvas.PointerRegistrations()
		capture.time = canvas.BeginTimeObservation()
		capture.parent = p.paintingMemo
		if scope := entry.scrollScope(); scope != nil {
			scope.from = uint32(len(f.scrollRoutes))
		}
		p.paintingMemo = entry
		return false
	}
	f.boxStates = f.boxStates[:len(f.boxStates)-1]
	capture := box.capture
	observed, transitions := canvas.EndTimeObservation(capture.time)
	entry.temporal = observed || entry.temporal
	entry.transitions = append(entry.transitions, transitions...)
	p.paintingMemo = capture.parent
	capture.parent = nil
	if a := entry.area; a != nil {
		a.markBefore, a.markAfter = capture.before, canvas.Mark()
	}
	p.recordPaint(entry, canvas.SpanSince(capture.before))
	// A click target alone does not require raw down/up passes. This
	// comparison includes nested registrations, but excludes siblings.
	entry.pointer = entry.pointer || capture.pointerBefore != canvas.PointerRegistrations()
	entry.listens = len(canvas.HitsSince(capture.before)) > 0 || entry.shortcuts != nil && entry.shortcuts.count != 0
	entry.Rect, entry.bounds, entry.painted, entry.stale, entry.offscreen = rect, f.bounds, true, false, false
	entry.disabled = f.Disabled(&f.Nodes[i])
	p.keepScrollRoutes(entry, rect)
	if scope := entry.scrollScope(); scope != nil {
		for _, route := range scope.routes {
			if state := route.state; state.bars && (state.Max() > 0 || state.MaxX() > 0) {
				entry.listens = true
				break
			}
		}
	}
	if entry.children.first != nil {
		if entry.origin == nil {
			entry.origin = &memoOrigin{}
		}
		entry.origin.span, entry.origin.rect = *entry.previousSpan(), rect
	} else {
		entry.origin = nil
	}
	entry.themeEpoch, entry.Opacity, entry.tips = p.themeEpoch, f.Opacity, f.ellipsis
	hovered, pressed, focused, _ := canvas.Interaction()
	entry.held = false // what this paint holds: one held before and no longer is copied again
	hits := canvas.HitsSince(capture.before)
	for j := range hits {
		hit := &hits[j]
		if !hit.ID.IsZero() && (hit.ID == hovered || hit.ID == pressed || hit.ID == focused) {
			entry.held = true
		}
	}
	// A part of a TextSelectionArea is not compared: what the area paints for its
	// texts, the hit regions and the selection over them, is not the part's.
	if box.check != 0 && f.area == nil && !entry.held && !canvas.Delivering() && !canvas.Animating() &&
		(entry.routes == nil || p.memoRoutesUnchanged(entry)) && p.memoDiffers(*entry.previousSpan(), p.memoChecks[box.check-1], rect) {
		panic("ui: MemoCheck: the part a Memo declared (" + p.tree.Text(entry.id) + ") differs from what it painted last time " +
			"with the same value: the value does not cover something its function reads")
	}
	return false
}

// keepsAreaTexts reports whether a part declared inside a TextSelectionArea may
// be kept: the texts it painted are added to the area again from what it
// recorded (replayAreaTexts). A text painted in another state than the part's
// box is not: the area's primitives for it would be painted in the box's state.
// Nor is a part whose span lies in another's: its marks are that other's to
// rebase.
func (p *Page) keepsAreaTexts(entry *memoEntry) bool {
	parent, a := entry.parent, entry.area
	return (a == nil || !a.state && !a.unkept && a.failures < 3) && (parent == nil || parent.detached || parent.kind == scopeEach)
}

// replayAreaTexts paints a kept part's texts of the TextSelectionArea it is in.
// Each text is added to the area again as the part painted it, moved by (dx, dy);
// the area's own primitives for it, the hit region and the selection over it, are
// painted as they are now; and what the part painted between them is replayed.
// It reports false when a stretch of the last paint cannot be replayed where the
// part is now.
func (p *Page) replayAreaTexts(entry *memoEntry, canvas *gfx.Canvas, dx, dy float32) (gfx.Span, bool) {
	parent := entry.parent
	if parent != nil && !parent.detached && parent.kind != scopeEach {
		return gfx.Span{}, false
	}
	f, area, a := p.ctx.f, p.ctx.f.area, entry.area
	start := canvas.Mark()
	from := a.markBefore
	for i := range a.fragments {
		frag := &a.fragments[i]
		// The stretch up to the area's primitives for this text, as the last
		// paint left them: its marks, not the ones this paint is about to take.
		if !replayStretch(canvas, from, frag.areaFrom, dx, dy) {
			return gfx.Span{}, false
		}
		if frag.area != area {
			return gfx.Span{}, false
		}
		t := frag.text
		t.first = int32(len(area.lines))
		t.bounds = t.bounds.Offset(dx, dy)
		frag.text.bounds = t.bounds
		area.texts = append(area.texts, t)
		area.parent = -1 // no element of this frame holds the text before the next one
		lines := a.fragmentLines[frag.text.first : frag.text.first+frag.text.count]
		for at := range lines {
			lines[at].bounds = lines[at].bounds.Offset(dx, dy)
			area.lines = append(area.lines, lines[at])
		}
		f.paintSelection()
		from = frag.areaTo
		frag.areaFrom, frag.areaTo = f.textMark, f.textEnd
	}
	if !replayStretch(canvas, from, a.markAfter, dx, dy) {
		return gfx.Span{}, false
	}
	a.markBefore, a.markAfter, a.failures = start, canvas.Mark(), 0
	return canvas.SpanSince(start), true
}

// replayStretch replays what a paint painted from one mark to another of it.
func replayStretch(canvas *gfx.Canvas, from, to gfx.Mark, dx, dy float32) bool {
	span, same := gfx.SpanOf(from, to)
	if !same {
		return false
	}
	if span.Empty() {
		return true
	}
	_, ok := canvas.ReplayAt(span, dx, dy)
	return ok
}

// An Each and a detached root have no enclosing paint to rebase.
func (entry *memoEntry) nestedPaint() bool {
	parent := entry.parent
	return parent != nil && !parent.detached && parent.kind != scopeEach
}

// Resolve a nested span only when that child is visited. A parent replay changes
// neither its last full paint nor its children's spans relative to that paint.
func (p *Page) memoSpan(entry *memoEntry) (gfx.Span, Rect, bool) {
	parent := entry.parent
	// An Each holds no span of its own: its rows keep theirs where they are.
	if !entry.nestedPaint() {
		return *entry.previousSpan(), entry.Rect, true
	}
	if parent.origin == nil {
		return gfx.Span{}, Rect{}, false
	}
	span, rect, ok := p.memoSpan(parent)
	if !ok {
		return gfx.Span{}, Rect{}, false
	}
	// The part's place is where it was in the parent's last full paint, moved by
	// what the parent did since. A part that painted nothing has no span to
	// rebase, but its place is still the one its nested anchors follow.
	moved := entry.Rect.Offset(rect.X-parent.origin.rect.X, rect.Y-parent.origin.rect.Y)
	if entry.previousSpan().Empty() {
		return gfx.Span{}, moved, true
	}
	resolved, ok := p.ctx.f.Surface.RebaseSpan(*entry.previousSpan(), parent.origin.span, span)
	return resolved, moved, ok
}

// deliversTo reports whether the event this paint delivers is for a control of
// the part: the click's target or the pointer's target is one of its hit
// regions, or a shortcut of the part is the one that fired. A part the event is
// not for reads nothing of it: its handlers see a paint with no event.
func (p *Page) deliversTo(entry *memoEntry, hits []gfx.Hit) bool {
	canvas := p.ctx.f.Surface
	holds := func(id gfx.ID) bool {
		if id.IsZero() {
			return false
		}
		for i := range hits {
			hit := &hits[i]
			if hit.ID == id {
				return true
			}
		}
		return false
	}
	if id, ok := canvas.ClickTarget(); ok && (holds(id) || p.shortcutOf(entry, id) || p.holdsOpenCombo(entry, id) || p.holdsOverlayResult(entry, id)) {
		return true
	}
	return holds(canvas.PointerTarget())
}

// shortcutOf reports whether the shortcut id belongs to the part or to a scope
// inside it.
func (p *Page) shortcutOf(entry *memoEntry, id gfx.ID) bool {
	registry := p.shortcuts
	if registry == nil || entry.shortcuts == nil {
		return false
	}
	at, ok := registry.byID[id]
	if !ok {
		return false
	}
	for scope := registry.nodes[at-1].parent; scope != nil; {
		if scope == entry.shortcuts {
			return true
		}
		if scope.node == 0 {
			return false
		}
		scope = registry.nodes[scope.node-1].parent
	}
	return false
}

// fixedOnMove reports whether a part that moved has to be declared again
// instead of copied to where it is now: what it holds does not move with it.
func (entry *memoEntry) fixedOnMove() bool {
	return entry.absolute || entry.fixedFields() || entry.fixedTables()
}

func (p *Page) memoDiffers(Span gfx.Span, prev memoCheckOf, Rect Rect) bool {
	if prev.at.Width != Rect.Width || prev.at.Height != Rect.Height {
		return false // laid out at another size: not a copy's place to compare
	}
	if prev.fixed && (prev.at.X != Rect.X || prev.at.Y != Rect.Y) {
		return false
	}
	return !p.ctx.f.Surface.SameAsPrevious(Span, prev.Span, Rect.X-prev.at.X, Rect.Y-prev.at.Y)
}
