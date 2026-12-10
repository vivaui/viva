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
//   - the focus, the pressed control, the size, the theme, the display's scale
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
	glides         bool // a List of it glides its rows
	bounds         Rect
	theme          uint32
	scale          float32
	fonts          uint32
	inputs         uint64
	pressed        gfx.ID
	focused        gfx.ID
	focusVisible   bool
	listensClicks  bool
	listensPointer bool
	// focusRequest is the persistent request the declaration made (AutoFocus):
	// the runtime honors one once while it is made every paint, and takes a paint
	// without it for the element having gone, so a paint that does not declare
	// makes it again. A once request (RequestFocusOnce) is not kept.
	focusRequest gfx.ID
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
	k.ok = !declareEveryPaint && !k.volatile && !k.glides && p.View.Frame != nil && p.View.Frame.done
	k.bounds, k.theme, k.inputs = bounds, p.themeEpoch, p.inputs
	k.scale, k.fonts = Surface.PixelScale(), Surface.FontGeneration()
	_, k.pressed, k.focused, k.focusVisible = Surface.Interaction()
	k.listensClicks, k.listensPointer = Surface.ListensForClicks(), Surface.ListensForPointer()
}

// paintKept paints the last declaration again when nothing it depends on
// changed, and reports whether it did. A Memo copy that no longer fits takes the
// paint back, and the page declares as usual.
func (p *Page) paintKept(Surface *gfx.Canvas, bounds Rect) bool {
	if !p.reusable(Surface, bounds) {
		return false
	}
	f := p.View.Frame
	// What the paint itself adds to the page's routes, it adds again.
	p.tables = p.tables[:0]
	p.groups, p.groupIDs = p.groups[:0], p.groupIDs[:0]
	for i := range p.memoBoxes {
		p.memoBoxes[i].check = 0 // a MemoCheck compares a declared part, and none is declared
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
	f.paint()
	f.reusing = false
	if p.retry {
		p.retry = false
		if Surface.Rewind(start) {
			return false
		}
	}
	if len(p.memos) > 0 {
		Surface.KeepPrevious(true)
	}
	p.kept.reused++
	return true
}

// reusable reports whether this paint may paint the last declaration again.
func (p *Page) reusable(Surface *gfx.Canvas, bounds Rect) bool {
	k := &p.kept
	f := p.View.Frame
	if !k.ok || declareEveryPaint || f == nil || !f.done || !Surface.HoverOnly() {
		return false
	}
	p.currentTheme()
	if bounds != k.bounds || p.themeEpoch != k.theme || p.inputs != k.inputs ||
		Surface.PixelScale() != k.scale || Surface.FontGeneration() != k.fonts {
		return false
	}
	for _, slot := range f.Scrolls.slots {
		if slot.state.pull != 0 && !slot.state.touching {
			return false // the spring changes row positions until the content is home
		}
	}
	hovered, pressed, focused, focusVisible := Surface.Interaction()
	if pressed != k.pressed || focused != k.focused || focusVisible != k.focusVisible {
		return false
	}
	if !hovered.IsZero() {
		for i := range p.memoBoxes {
			box := &p.memoBoxes[i]
			if !box.copy {
				continue
			}
			for _, hit := range Surface.PreviousHits(box.entry.Span) {
				if hit.ID == hovered {
					return false
				}
			}
		}
	}
	return true
}

// glidingLists reports whether a List the page declared glides its rows.
func (p *Page) glidingLists() bool {
	for _, list := range p.lists {
		if list.state.Glide.Duration > 0 {
			return true
		}
	}
	return false
}
