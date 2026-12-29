package base

import "github.com/vivaui/viva/gfx"

// Sticky positioning keeps an element in its container's flow, where it takes its
// room as usual, but once the nearest enclosing Scroll has scrolled that place above
// the top of its viewport, holds the element at the top instead, the way CSS
// position: sticky with top: 0 does:
//
//	f.Scroll(offset).Children(func() {
//		for _, group := range groups {
//			f.Column().Children(func() {
//				f.Row().Sticky().Background(theme.Card).Children(header)
//				rows(group)
//			})
//		}
//	})
//
// The element goes no further than the end of its container, so the next group's
// header pushes the one before it away. Its whole subtree moves with it: what it
// paints, its hits and focus ring, and the popups that hang off it. It is painted in
// its place in the tree, so Tab, reading order and accessibility are unchanged; while
// it is held, what its container paints after it is clipped below it, so nothing of
// the group shows or takes a press behind it. Give it a background of its own.
//
// An element with no Scroll around it stays where the flow put it. A Popup, the root
// and an Absolute element cannot be sticky.

// Bits of node.OutOfFlow, after the absolute ones.
const (
	stickySelf     uint8 = 1 << 6 // the element is sticky
	stickyChildren uint8 = 1 << 7 // the container has sticky children
)

// Sticky holds the element at the top of the nearest enclosing Scroll's viewport
// while its place in the flow is scrolled above it, no further than the end of its
// container. See the package's notes on sticky positioning above.
func (b Box) Sticky() Box {
	f, n := b.f, b.N()
	if n.OutOfFlow&(stickySelf|absSelf) != 0 || n.Parent < 0 {
		return b
	}
	n.OutOfFlow |= stickySelf
	f.Nodes[n.Parent].OutOfFlow |= stickyChildren
	f.scratch.sticky = append(f.scratch.sticky, b.i)
	return b
}

// placeSticky moves the sticky elements of the page, or of its popups, from where
// the flow put them to where they are held, once both axes are laid out. Elements
// are taken in the order of the tree, so a sticky element inside another moves with
// it first and is then held against its own Scroll.
func (f *Frame) placeSticky(popups bool) {
	list := f.scratch.sticky
	for k := 1; k < len(list); k++ {
		for j := k; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
	for _, i := range list {
		if (f.rootOf(i) != 0) != popups {
			continue
		}
		n := &f.Nodes[i]
		if n.OutOfFlow&absSelf != 0 {
			continue
		}
		scroll := n.Parent
		for scroll >= 0 && f.Nodes[scroll].Flags&flagScroll == 0 {
			scroll = f.Nodes[scroll].Parent
		}
		if scroll < 0 {
			continue
		}
		area := &f.Nodes[scroll]
		held := area.Rect.Y
		if area.Flags&flagOutline == 0 {
			held += area.BorderWidth
		}
		if area.Ext != 0 {
			if s := f.Exts[area.Ext].scrollState; s != nil {
				held += s.contentInset.Top
			}
		}
		if n.Parent != scroll {
			// The container's content ends above its bottom padding and border, and
			// the element keeps its own bottom margin inside it.
			parent := &f.Nodes[n.Parent]
			_, end := parent.Inset(AxisY)
			held = min(held, parent.Rect.Y+parent.Rect.Height-end-n.Margin[2]-n.Rect.Height)
		}
		if delta := snapScroll(held - n.Rect.Y); delta > 0 {
			n.Rect.Y += delta
			f.shiftSubtree(i, AxisY, delta)
			f.scratch.stuck = append(f.scratch.stuck, i)
		}
	}
}

// stuckBelow is the clip for what container n paints after its sticky child c: the
// container below c's bottom edge, while c is held away from its place in the flow.
func (f *Frame) stuckBelow(n *Node, c int32) (gfx.Rect, bool) {
	for _, i := range f.scratch.stuck {
		if i != c {
			continue
		}
		child := &f.Nodes[c]
		bottom := child.Rect.Y + child.Rect.Height + child.Margin[2]
		return gfx.Rect{X: n.Rect.X, Y: bottom, Width: n.Rect.Width, Height: max(n.Rect.Y+n.Rect.Height-bottom, 0)}, true
	}
	return gfx.Rect{}, false
}
