package base

import "github.com/vivaui/viva/gfx"

// While only the pointer moves over a window, a page whose declaration did not
// read the hover or the time declares what it declared before: nothing reached
// the application, and nothing it read changed. Such a paint lays nothing out
// and declares nothing; it paints the last declaration's elements again, which
// resolves their looks for the pointer as it is now (a Look sets colors, rings,
// shadows and opacity, never a size, so a hover never moves anything).
//
// What makes a paint one of those:
//
//   - the runtime says the paint was asked for by the pointer's hover, a
//     transition or a timer alone, outside an event pass (gfx.Canvas.HoverOnly);
//   - the page's handlers took no event since it declared (Page.inputs): a key,
//     the wheel, a drop, a press, or a move a route or the application took;
//   - the declaration read neither the hover nor the time, had no animated value
//     in flight and asked for no frame (gfx.Canvas.EndDeclaration);
//   - an unhandled primary press on the already focused and hovered control
//     may also repaint the same declaration if it never read the press;
//   - the focus, the size, the theme, the display's scale
//     and the fonts are what they were;
//   - no part a Memo copies holds the control now under the pointer: the copy
//     shows it as it looked when it was painted;
//   - no List glides its rows, which a paint holds in place as they arrive.
//
// A change the application makes outside a page handler (background work, a
// menu command) reaches the page through Post or Invalidate, whose paint is not
// a hover's, so it is declared.

// declareEveryPaint turns the reuse off, for the tests that compare a page that
// reuses its declarations with one that declares every paint.
var declareEveryPaint bool

// keptDeclaration is what the last declaration of a window's page leaves for
// the paints that do not declare.
type keptDeclaration struct {
	ok             bool // the paints after it may reuse it
	volatile       bool // the declaration read the hover or the time
	overlay        bool // the declaration opened an overlay
	glides         bool // a List of it glides its rows
	bounds         Rect
	theme          uint32
	scale          float32
	fonts          uint32
	inputs         uint64
	hovered        gfx.ID
	pressed        gfx.ID
	focused        gfx.ID
	focusVisible   bool
	listensClicks  bool
	listensPointer bool
	visualPress    bool // the only new input may be a press that no handler took
	readsPress     bool // Page.PointerDown was read by the declaration
	// focusRequest is the persistent request the declaration made (AutoFocus):
	// the runtime honors one once while it is made every paint, and takes a paint
	// without it for the element having gone, so a paint that does not declare
	// makes it again. A once request (RequestFocusOnce) is not kept.
	focusRequest gfx.ID
	// delivering says the remembered paint was an event pass's: its output is
	// discarded, so it is neither replayed nor compared with.
	delivering bool
	// reused counts the paints that painted a kept declaration, for tests.
	reused int
}

// keep records the declaration Draw just made, for the paints after it.
func (p *Page) keep(Surface *gfx.Canvas, bounds Rect) {
	k := &p.kept
	if Surface == nil || Surface.Delivering() {
		k.ok = false
		return
	}
	k.visualPress = false
	k.ok = !declareEveryPaint && !k.volatile && !k.glides && p.View.Frame != nil && p.View.Frame.done
	k.bounds, k.theme, k.inputs = bounds, p.themeEpoch, p.inputs
	k.scale, k.fonts = Surface.PixelScale(), Surface.FontGeneration()
	k.hovered, k.pressed, k.focused, k.focusVisible = Surface.Interaction()
	k.overlay = p.overlay
	k.delivering = Surface.Delivering()
	k.listensClicks, k.listensPointer = Surface.ListensForClicks(), Surface.ListensForPointer()
}

// paintKept paints the last declaration again when nothing it depends on
// changed, and reports whether it did. A Memo copy that no longer fits takes the
// paint back, and the page declares as usual.
func (p *Page) paintKept(Surface *gfx.Canvas, bounds Rect) bool {
	if !p.reusable(Surface, bounds) {
		return false
	}
	p.resetShortcutWork()
	p.identityWork = identityWork{}
	f := p.View.Frame
	// What the paint itself adds to the page's routes, it adds again.
	p.tables = p.tables[:0]
	if scope := p.identities.tableScope(); scope != nil {
		scope.next = 0
	}
	p.groups, p.groupIDs = p.groups[:0], p.groupIDs[:0]
	p.prepareKeptDrags()
	p.beginRootPaint() // the root's scroll areas and tables register as they paint
	if len(p.memoChecks) != 0 {
		for i := range p.memoBoxes {
			p.memoBoxes[i].check = 0 // a MemoCheck compares a declared part, and none is declared
		}
	}
	// What the declaration asked of the canvas, which the canvas forgot at Reset.
	if p.kept.listensClicks {
		Surface.Clicked(gfx.ID{})
	}
	if p.kept.listensPointer {
		Surface.PointerOn(gfx.ID{})
	}
	if !p.kept.focusRequest.IsZero() {
		Surface.RequestFocus(p.kept.focusRequest)
	}
	Surface.KeepDeclaredMotion()
	start := Surface.Mark()
	p.retry = false
	f.Surface = Surface
	f.reusing = true
	clear(p.copied)
	p.copied = p.copied[:0]
	// A painter reads the page's bounds, theme and canvas as it paints, so the
	// page is the one being painted on this thread: nothing is declared here.
	outerPage, outerPainting := currentPage, paintingCtx
	currentPage, paintingCtx = p, &p.ctx
	defer func() { currentPage, paintingCtx = outerPage, outerPainting }()
	f.paint()
	f.reusing = false
	p.finishDragPaint()
	if p.retry {
		p.retry = false
		if Surface.Rewind(start) {
			return false
		}
	}
	p.keepReplayRetention(Surface)
	// Repainting a quiet declaration still shows the same working set.
	// Count it toward the current window, but only move backing arrays
	// after a full declaration, when no retained paint is using them.
	if p.quiet && p.quietPaints < shrinkWindow-1 && !Surface.Delivering() && !Surface.Animating() {
		if _, pending := Surface.NextFrame(); !pending {
			p.quietPaints++
		}
	}
	p.kept.reused++
	return true
}

// reusable reports whether this paint may paint the last declaration again.
func (p *Page) reusable(Surface *gfx.Canvas, bounds Rect) bool {
	k := &p.kept
	f := p.View.Frame
	// A tracked value changed, or the root read one that did: what the last
	// declaration shows of it is over, whatever the paint was asked for.
	if !k.ok || k.delivering || declareEveryPaint || f == nil || !f.done || f.Surface != Surface || !Surface.HoverOnly() ||
		p.rootScope.dirty || p.rootScope.readChanged || len(p.staleDeriveds) != 0 {
		return false
	}
	p.currentTheme()
	if bounds != k.bounds || p.themeEpoch != k.theme ||
		Surface.PixelScale() != k.scale || Surface.FontGeneration() != k.fonts {
		return false
	}
	for _, slot := range f.Scrolls.slots {
		if slot.state.pull != 0 && !slot.state.touching {
			return false // the spring changes row positions until the content is home
		}
	}
	hovered, pressed, focused, focusVisible := Surface.Interaction()
	if p.inputs != k.inputs || pressed != k.pressed {
		// The focus and press must cover exactly the same retained nodes.
		// A delivery, drag, new focus, coalesced input or release redeclares.
		if !k.visualPress || k.readsPress || p.inputs != k.inputs+1 || !k.pressed.IsZero() ||
			pressed.IsZero() || pressed != k.focused || hovered != pressed {
			return false
		}
	}
	if focused != k.focused || focusVisible != k.focusVisible {
		return false
	}
	if !hovered.IsZero() {
		// The parts the last paint copied: the ones it painted, which are near
		// the clip, not every part the page keeps.
		for _, entry := range p.copied {
			hits := Surface.PreviousHits(*entry.previousSpan())
			for j := range hits {
				if hits[j].ID == hovered {
					// A copied part has no elements to paint its hover with:
					// the page is declared, and the parts near the view that
					// take the pointer with it, so the hovers after it find
					// their elements and paint again from the declaration.
					p.declareShown = true
					return false
				}
			}
		}
	}
	return true
}

// glidingLists reports whether a List the page declared glides its rows.
func (p *Page) glidingLists() bool {
	for _, state := range p.listStates {
		if state.Glide.Duration > 0 {
			return true
		}
	}
	for _, list := range p.lists {
		if list.state.Glide.Duration > 0 {
			return true
		}
	}
	return false
}

// A page whose root declares nothing that keeps state is itself a scope: when
// nothing it shows can have changed, the paint copies what its last declaration
// painted instead of declaring, laying out and painting it again. Nothing can
// have changed when
//
//   - no scope read a tracked value that changed, and every scope still holds
//     what it declared (its routes, its inputs, its transitions);
//   - no event reached the page since it declared (Page.inputs), and the
//     pointer, the pressed control and the focus are what they were;
//   - the window is the size, theme, display scale and fonts it was, and no
//     overlay root or toast is live, which declare on every paint;
//   - the last paint asked for no other frame.
//
// The root's own routes are checked as a scope's are. An overlay declared at
// the root itself keeps the page out: it declares on every paint.
func (p *Page) rootSkippable(Surface *gfx.Canvas, bounds Rect) bool {
	k := &p.kept
	f := p.View.Frame
	if !p.quiet || p.rootStateful || p.rootScope.dirty || len(p.staleDeriveds) != 0 || declareEveryPaint || !k.ok || k.delivering ||
		f == nil || !f.done || f.Surface != Surface || Surface.Delivering() || p.replayRetention == nil {
		return false
	}
	// The tooltip of shortened text under the pointer is painted by the frame's
	// painters, which a replay does not run: the paint goes to them.
	if p.hoverText.Text != "" {
		return false
	}
	p.currentTheme()
	if bounds != k.bounds || p.themeEpoch != k.theme || p.inputs != k.inputs ||
		Surface.PixelScale() != k.scale || Surface.FontGeneration() != k.fonts {
		return false
	}
	hovered, pressed, focused, focusVisible := Surface.Interaction()
	if hovered != k.hovered || pressed != k.pressed || focused != k.focused || focusVisible != k.focusVisible {
		return false
	}
	return p.scopesUnchanged()
}

// scopesUnchanged reports whether every scope of the page still holds what it
// declared: no tracked value it read has changed, and its routes, inputs and
// transitions are what they were.
func (p *Page) scopesUnchanged() bool {
	if !p.memoRoutesUnchanged(&p.rootScope) {
		return false
	}
	for entry := p.memoRoots.first; entry != nil; entry = entry.next {
		if !p.scopeUnchanged(entry) {
			return false
		}
	}
	return true
}

func (p *Page) scopeUnchanged(entry *memoEntry) bool {
	if entry.dirty || entry.invalid || entry.stale || entry.temporal || !p.memoRoutesUnchanged(entry) {
		return false
	}
	// Settled leaves have no routes or children to query. Writes to a
	// tracked leaf mark the Each and its ancestors dirty before this walk.
	if entry.kind == scopeEach && entry.cell != nil {
		if rows, live, indexed := entry.cell.(eachIndex).replayRows(); indexed {
			for _, k := range live {
				if !p.scopeUnchanged(rows[k]) {
					return false
				}
			}
			return true
		}
	}
	for child := entry.children.first; child != nil; child = child.next {
		if !p.scopeUnchanged(child) {
			return false
		}
	}
	return true
}

// replayRoot copies what the page's last declaration painted, and reports
// whether it did. The canvas forgets at Reset what the declaration asked of it,
// so it is asked again.
func (p *Page) replayRoot(Surface *gfx.Canvas) bool {
	k := &p.kept
	if k.listensClicks {
		Surface.Clicked(gfx.ID{})
	}
	if k.listensPointer {
		Surface.PointerOn(gfx.ID{})
	}
	if !k.focusRequest.IsZero() {
		Surface.RequestFocus(k.focusRequest)
	}
	span, ok := Surface.ReplayAt(p.rootSpan, 0, 0)
	if !ok {
		return false
	}
	// No painter runs: what the last paint's painters read and declared is
	// kept, once the replay is known to stand.
	Surface.KeepMotion()
	Surface.KeepHitMotions(span.FirstHit() - p.rootSpan.FirstHit())
	Surface.KeepFocusRouting()
	p.rootSpan = span
	p.rootReplays++
	return true
}
