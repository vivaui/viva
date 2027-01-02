package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

// An element whose paint cannot show is not painted: a row of a Scroll that is
// scrolled away costs its layout, not its looks, recipes and drawing. What it
// would have painted is outside every clip, so the canvas would have kept none
// of its hits and drawn none of its pixels.
//
// Painting does more than draw for a few elements, and those are always painted,
// with everything around them: a pose, glide or presence moves what is painted
// inside it after the fact, a
// native view is shown by being declared, a TextSelectionArea collects its texts
// as they are painted, and a focus group, a Table, a ScrollArea and an overlay
// register what the page routes input to between paints. A Memo records or
// copies what its part paints: one far from view is not painted (memoCulled),
// and is declared when it comes into view; one that holds routes is painted.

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
	ink  Rect  // where the element and what is inside it may paint
	keep bool  // the element or something inside it must be painted to keep its state
	run  int32 // 1 + the element's childRun, when its children are found by place
}

// A container with many children laid out one after another along an axis (the
// rows of a long Scroll) has its children found by place: a paint takes the ones
// that reach the clip by a binary search and visits no other. Its children are
// listed once per declaration, with where each may paint in order; a paint that
// shows the same declaration again (a hover's) knows which it painted last and
// tells only those that left the clip that they were not painted.
type childRun struct {
	node     int32
	axis     uint8 // AxisX or AxisY: the axis the children follow each other along
	from, to int32 // their indexes in Frame.runChildren
	memos    bool  // a child is a Memo's part, painted a clip's size ahead
	// painted is the span of children [painted[0], painted[1]) the last paint of
	// this declaration painted; first says no paint of it has run yet.
	painted [2]int32
	first   bool
	// always are the children (indexes into the run) that must be painted
	// wherever they are: the one holding the focus or a press.
	alwaysFrom, alwaysTo int32
}

// runMin is the fewest children a container needs to be found by place: below
// it, visiting each costs less than listing them.
const runMin = 64

// prepareCull finds, for every element, where its subtree may paint and whether
// it holds something that must be painted. Elements come after their container,
// so one pass from the last up gathers each subtree into its container.
func (f *Frame) prepareCull() {
	count := len(f.Nodes)
	if cap(f.cull) < count {
		f.cull = make([]cullBox, count, max(count, 2*cap(f.cull)))
	}
	f.cull = f.cull[:count]
	var pressed, focused gfx.ID
	if f.Surface != nil {
		_, pressed, focused, _ = f.Surface.Interaction()
	}
	held := !pressed.IsZero() || !focused.IsZero()
	for i := range f.Nodes {
		n := &f.Nodes[i]
		extra := &f.Exts[n.Ext]
		reach := float32(cullReach)
		if n.Ext != 0 {
			if extra.shadows != 0 {
				reach = max(reach, f.shadowSets[extra.shadows-1].maxExtent)
			}
			reach += max(extra.hitOut[0], extra.hitOut[1], extra.hitOut[2], extra.hitOut[3])
		}
		keep := paintKeeps(n, extra)
		// Focused and pressed controls keep their hits outside the clip,
		// including a part of a compound control such as a tab.
		if held && !keep {
			keep = !n.ID.IsZero() && (n.ID == focused || n.ID == pressed) ||
				namesParts(n.Kind) && (f.holdsPart(n, focused) || f.holdsPart(n, pressed))
		}
		f.cull[i] = cullBox{ink: inflated(n.Rect, reach), keep: keep}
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
	f.prepareRuns()
}

// prepareRuns lists the containers whose children are found by place: a row or
// a column of at least runMin children in flow, none of which must be painted,
// whose ink follows one after the other along the container's axis.
func (f *Frame) prepareRuns() {
	f.childRuns, f.runChildren, f.runAlways = f.childRuns[:0], f.runChildren[:0], f.runAlways[:0]
	// A parent and its children need at least runMin+1 nodes.
	if paintAll || len(f.Nodes) <= runMin {
		return
	}
	for i := range f.Nodes {
		n := &f.Nodes[i]
		// Children are appended in declaration order. Even counting all
		// descendants and detached nodes in the span cannot undercount them.
		if n.First < 0 || n.Last-n.First+1 < runMin || n.OutOfFlow != 0 || n.Kind != KindContainer || n.Dir != row && n.Dir != column {
			continue
		}
		axis := uint8(AxisY)
		if n.Dir == row {
			axis = AxisX
		}
		from := int32(len(f.runChildren))
		alwaysFrom := int32(len(f.runAlways))
		memos, ordered, children := false, true, 0
		var lastStart, lastEnd float32
		for c := n.First; c >= 0 && ordered; c = f.Nodes[c].Next {
			box := &f.cull[c]
			memo := f.Nodes[c].memo != 0
			if box.keep || memo && (f.page == nil || !f.page.memoCullable(f, c)) {
				if len(f.runAlways)-int(alwaysFrom) >= 4 {
					ordered = false // more than a focus and a press: visit every child
					break
				}
				f.runAlways = append(f.runAlways, int32(children))
			}
			start, end := box.ink.Y, box.ink.Y+box.ink.Height
			if axis == AxisX {
				start, end = box.ink.X, box.ink.X+box.ink.Width
			}
			if children > 0 && (start < lastStart || end < lastEnd) {
				ordered = false
				break
			}
			lastStart, lastEnd = start, end
			memos = memos || memo
			f.runChildren = append(f.runChildren, c)
			children++
		}
		if !ordered || children < runMin {
			f.runChildren, f.runAlways = f.runChildren[:from], f.runAlways[:alwaysFrom]
			continue
		}
		f.childRuns = append(f.childRuns, childRun{node: int32(i), axis: axis, from: from, to: int32(len(f.runChildren)), memos: memos, first: true,
			alwaysFrom: alwaysFrom, alwaysTo: int32(len(f.runAlways))})
		f.cull[i].run = int32(len(f.childRuns))
	}
}

// runOf is the childRun of element i, or nil.
func (f *Frame) runOf(i int32) *childRun {
	if int(i) >= len(f.cull) {
		return nil
	}
	if run := f.cull[i].run; run != 0 {
		return &f.childRuns[run-1]
	}
	return nil
}

// paintRun paints the children of a run's container that can reach the clip,
// and tells the Memos among the ones it does not paint that they were not
// painted. It reports false when the clip is not known, and the caller visits
// every child.
func (f *Frame) paintRun(run *childRun) bool {
	if f.noCull > 0 || f.area != nil || f.Surface == nil || f.Surface.Posing() {
		return false
	}
	clip, clipped := f.Surface.ClipBounds()
	if !clipped {
		return false
	}
	if run.memos {
		// A Memo's part is painted a clip's size ahead, as culled says.
		clip = Rect{X: clip.X - clip.Width, Y: clip.Y - clip.Height, Width: 3 * clip.Width, Height: 3 * clip.Height}
	}
	low, high := clip.Y, clip.Y+clip.Height
	if run.axis == AxisX {
		low, high = clip.X, clip.X+clip.Width
	}
	children := f.runChildren[run.from:run.to]
	end := func(c int32) float32 {
		ink := f.cull[c].ink
		if run.axis == AxisX {
			return ink.X + ink.Width
		}
		return ink.Y + ink.Height
	}
	start := func(c int32) float32 {
		if run.axis == AxisX {
			return f.cull[c].ink.X
		}
		return f.cull[c].ink.Y
	}
	// The first child whose ink ends past the clip's start, and the first after
	// it whose ink starts past the clip's end: ends and starts both follow the
	// axis, so both are found by bisection.
	a := int32(sortSearch(len(children), func(k int) bool { return end(children[k]) > low }))
	b := a + int32(sortSearch(len(children)-int(a), func(k int) bool { return start(children[int(a)+k]) >= high }))
	// The children near the clip, and those that must be painted wherever
	// they are, in the order the container holds them.
	always := f.runAlways[run.alwaysFrom:run.alwaysTo]
	paint := func(c int32) {
		if f.Exts[f.Nodes[c].Ext].ellipsisTip != 0 {
			f.paintWithEllipsisTip(c)
		} else {
			f.paintElement(c)
		}
	}
	for len(always) != 0 && always[0] < a {
		paint(children[always[0]])
		always = always[1:]
	}
	for k := a; k < b; k++ {
		paint(children[k])
	}
	for len(always) != 0 && always[0] < b {
		always = always[1:] // painted with the children near the clip
	}
	for _, k := range always {
		paint(children[k])
	}
	if run.memos && f.page != nil {
		all := f.runAlways[run.alwaysFrom:run.alwaysTo]
		if run.first {
			// The first paint of the declaration: every Memo it does not paint
			// is told so once.
			f.skipped(children, 0, a, all)
			f.skipped(children, b, int32(len(children)), all)
		} else {
			// Only those that left the span painted last.
			was := run.painted
			f.skipped(children, was[0], min(was[1], a), all)
			f.skipped(children, max(was[0], b), was[1], all)
		}
	}
	run.painted, run.first = [2]int32{a, b}, false
	return true
}

// skipped tells the Memos at and under the children it lists that they were not
// painted. A Memo's own parts are not looked into: it holds nothing to copy now,
// so the next declaration declares what it holds.
func (f *Frame) skipped(children []int32, from, to int32, always []int32) {
	for k := from; k < to; k++ {
		if slices.Contains(always, k) {
			continue // painted wherever it is
		}
		f.skipSubtree(children[k])
	}
}

func (f *Frame) skipSubtree(i int32) {
	if f.Nodes[i].memo != 0 {
		f.page.memoCulled(f, i)
		return
	}
	for c := f.Nodes[i].First; c >= 0; c = f.Nodes[c].Next {
		f.skipSubtree(c)
	}
}

// sortSearch is sort.Search, written out so the closures it takes do not
// escape and a paint allocates nothing.
func sortSearch(n int, f func(int) bool) int {
	i, j := 0, n
	for i < j {
		h := int(uint(i+j) >> 1)
		if !f(h) {
			i = h + 1
		} else {
			j = h
		}
	}
	return i
}

// paintKeeps reports whether painting element n does something besides drawing
// that the page or the canvas reads after the paint.
func paintKeeps(n *Node, extra *Extra) bool {
	return n.Ext != 0 && (extra.nativeView != 0 || extra.presenced || extra.posed || extra.glided ||
		extra.textArea != 0 || extra.focusGroup != 0 || extra.scrollState != nil ||
		extra.picker != nil && extra.picker.open) ||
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
	memo := f.Nodes[i].memo != 0
	if memo && (f.page == nil || !f.page.memoCullable(f, i)) {
		return false
	}
	clip, clipped := f.Surface.ClipBounds()
	if !clipped || f.Surface.Posing() {
		return false
	}
	if memo {
		// A part is copied from what it painted last: one that is not painted
		// has nothing to copy when it comes into view, and is declared then. A
		// part within a clip's size of the clip is painted, so a scroll that
		// moves less than that finds every part it brings in ready to copy.
		clip = Rect{X: clip.X - clip.Width, Y: clip.Y - clip.Height, Width: 3 * clip.Width, Height: 3 * clip.Height}
	}
	return !overlapping(box.ink, clip)
}

// namesParts reports whether an element of the kind names its parts apart from
// itself: a segmented control's options, a tab strip's tabs, a pagination's
// pages and a split button's menu half are hits of their own identities.
func namesParts(kind Kind) bool {
	switch kind {
	case kindSegmented, kindTabs, kindPagination, kindSplitButton:
		return true
	}
	return false
}

// holdsPart reports whether id names one of element n's parts (see namesParts).
// The element's own identity does not say the keyboard or a press is on it, and
// a control scrolled out of view must still declare the part that holds them:
// without it the focus is dropped, and Tab starts over from the first control.
func (f *Frame) holdsPart(n *Node, id gfx.ID) bool {
	if id.IsZero() {
		return false
	}
	switch n.Kind {
	case kindSegmented:
		for _, option := range WidgetsOf(f).segmented[n.Aux].options {
			if option.ID == id {
				return true
			}
		}
	case kindTabs:
		t := &WidgetsOf(f).tabs[n.Aux]
		index, ok := id.In(t.scope)
		return ok && index < len(t.labels)
	case kindPagination:
		for _, item := range f.PaginationItems(n) {
			if item.ID == id {
				return true
			}
		}
	case kindSplitButton:
		d := &WidgetsOf(f).splitButtons[n.Aux]
		return d.primary == id || d.menu == id
	}
	return false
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
