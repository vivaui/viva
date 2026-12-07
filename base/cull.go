package base

// An element whose paint cannot show is not painted: a row of a Scroll that is
// scrolled away costs its layout, not its looks, recipes and drawing. What it
// would have painted is outside every clip, so the canvas would have kept none
// of its hits and drawn none of its pixels.
//
// Painting does more than draw for a few elements, and those are always painted,
// with everything around them: a Memo records or copies what its part paints, a
// pose, glide or presence moves what is painted inside it after the fact, a
// native view is shown by being declared, a TextSelectionArea collects its texts
// as they are painted, and a focus group, a Table, a ScrollArea and an overlay
// register what the page routes input to between paints.

// cullReach is how far an element's paint may reach beyond its rectangle: its
// focus ring and the largest shadow of the elevation scale (gfx.ShadowLG, offset
// 10 and blur 15). A Draw callback that paints farther out than this paints what
// may not show while the element is scrolled out of view.
const cullReach = 32

// paintAll turns culling off, for the tests that compare a culled paint with a
// whole one.
var paintAll bool

// cullBox is what painting one element can touch.
type cullBox struct {
	ink  Rect // where the element and what is inside it may paint
	keep bool // the element or something inside it must be painted to keep its state
}

// prepareCull finds, for every element, where its subtree may paint and whether
// it holds something that must be painted. Elements come after their container,
// so one pass from the last up gathers each subtree into its container.
func (f *Frame) prepareCull() {
	count := len(f.Nodes)
	if cap(f.cull) < count {
		f.cull = make([]cullBox, count, max(count, 2*cap(f.cull)))
	}
	f.cull = f.cull[:count]
	for i := range f.Nodes {
		n := &f.Nodes[i]
		extra := &f.Exts[n.Ext]
		reach := cullReach + max(extra.hitOut[0], extra.hitOut[1], extra.hitOut[2], extra.hitOut[3])
		f.cull[i] = cullBox{ink: inflated(n.Rect, reach), keep: paintKeeps(n, extra)}
	}
	for _, index := range f.Floats {
		f.cull[index].keep = true
	}
	for i := count - 1; i > 0; i-- {
		parent := f.Nodes[i].Parent
		if parent < 0 {
			continue
		}
		child, into := &f.cull[i], &f.cull[parent]
		into.keep = into.keep || child.keep
		ink := child.ink
		if f.Nodes[parent].Flags&flagClip != 0 {
			// What a clipping element holds paints inside it.
			ink = intersect(ink, f.Nodes[parent].Rect)
		}
		if ink.Width > 0 && ink.Height > 0 {
			into.ink = unionRect(into.ink, ink)
		}
	}
}

// paintKeeps reports whether painting element n does something besides drawing
// that the page or the canvas reads after the paint.
func paintKeeps(n *Node, extra *Extra) bool {
	return extra.memo != 0 || extra.nativeView != 0 || extra.presenced || extra.posed || extra.glided ||
		extra.textArea != 0 || extra.focusGroup != 0 || extra.scrollState != nil ||
		n.Kind == KindTable || n.Flags&(flagDialog|flagAlertDialog|flagDrawer|flagPopover) != 0 ||
		!n.FocusScope.IsZero() || n.Band != 0
}

// culled reports whether element i paints nothing that can show, and nothing
// that must be painted, so its paint is skipped with its subtree's.
func (f *Frame) culled(i int32) bool {
	if paintAll || f.noCull > 0 || f.area != nil || int(i) >= len(f.cull) || f.Surface == nil {
		return false
	}
	box := &f.cull[i]
	if box.keep {
		return false
	}
	clip, clipped := f.Surface.ClipBounds()
	if !clipped || f.Surface.Posing() {
		return false
	}
	return !overlapping(box.ink, clip)
}

func inflated(r Rect, by float32) Rect {
	return Rect{X: r.X - by, Y: r.Y - by, Width: r.Width + 2*by, Height: r.Height + 2*by}
}

func overlapping(a, b Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func unionRect(a, b Rect) Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.Width, b.X+b.Width), max(a.Y+a.Height, b.Y+b.Height)
	return Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}
