package base

import "github.com/vivaui/viva/gfx"

// PopupAnchor is the styled layer's typed bridge to an element anchor.
// Ordinary frames use a current node; retained declarations use scope geometry.
type PopupAnchor struct {
	node     int32
	retained *layoutAnchor
}

func (anchor PopupAnchor) Below(b Box, gap float32, align Align) {
	b.Below(Rect{}, gap, align)
	anchor.attach(b)
}

func (anchor PopupAnchor) Above(b Box, gap float32, align Align) {
	b.Above(Rect{}, gap, align)
	anchor.attach(b)
}

func (anchor PopupAnchor) Beside(b Box, gap float32, align Align) {
	b.Beside(Rect{}, gap, align)
	anchor.attach(b)
}

func (anchor PopupAnchor) BesideLeft(b Box, gap float32, align Align) {
	b.BesideLeft(Rect{}, gap, align)
	anchor.attach(b)
}

func (anchor PopupAnchor) attach(b Box) {
	if anchor.retained == nil {
		b.N().AnchorRef = anchor.node + 1
		return
	}
	p := b.f.page
	if p.popupAnchors == nil {
		p.popupAnchors = make(map[int32]*layoutAnchor)
	}
	b.N().AnchorRef = 0
	p.popupAnchors[b.i] = anchor.retained
	p.popupAnchorPeak = max(p.popupAnchorPeak, len(p.popupAnchors))
}

func (anchor PopupAnchor) bounds(f *Frame) Rect {
	if anchor.retained != nil {
		return anchor.retained.rect
	}
	return f.Nodes[anchor.node].Rect
}

type memoAnchorLocation struct {
	frame *Frame
	node  int32
	gen   uint32
}

func (owner *identityOwner) anchorLocation() *memoAnchorLocation {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.anchor
}

func (owner *identityOwner) makeAnchorLocation() *memoAnchorLocation {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.anchor == nil {
		owner.routes.anchor = &memoAnchorLocation{}
	}
	return owner.routes.anchor
}

// The name chain tracks only elements used as anchors. Anonymous elements
// retain their coordinates relative to their nearest visible Memo ancestor.
type layoutAnchor struct {
	id    gfx.ID
	next  *layoutAnchor
	memo  *memoEntry
	rect  Rect
	frame *Frame
	node  int32
	gen   uint32
	label bool
}

func (anchor *layoutAnchor) bind(p *Page, b Box) {
	n := b.N()
	if anchor.id != n.ID {
		anchor.unlink(p)
		anchor.id = n.ID
		if !anchor.id.IsZero() {
			if p.anchorNames == nil {
				p.anchorNames = make(map[gfx.ID]*layoutAnchor)
			}
			anchor.next = p.anchorNames[anchor.id]
			p.anchorNames[anchor.id] = anchor
			p.anchorNamePeak = max(p.anchorNamePeak, len(p.anchorNames))
		}
	}
	anchor.node, anchor.gen, anchor.frame = b.i, b.gen, b.f
	anchor.label = n.Flags&flagLabelFor != 0
}

func (anchor *layoutAnchor) unlink(p *Page) {
	if !anchor.id.IsZero() {
		head := p.anchorNames[anchor.id]
		if head == anchor {
			if anchor.next == nil {
				delete(p.anchorNames, anchor.id)
			} else {
				p.anchorNames[anchor.id] = anchor.next
			}
		} else {
			for current := head; current != nil; current = current.next {
				if current.next == anchor {
					current.next = anchor.next
					break
				}
			}
		}
	}
	anchor.id, anchor.next, anchor.memo, anchor.gen = gfx.ID{}, nil, nil, 0
	anchor.frame = nil
}

func (p *Page) visitLayoutAnchor(anchor *layoutAnchor) {
	p.layoutAnchors = append(p.layoutAnchors, anchor)
}

func (p *Page) noteAnchorNode(f *Frame, node int32, id gfx.ID) {
	for anchor := p.anchorNames[id]; anchor != nil; anchor = anchor.next {
		if anchor.frame == f && anchor.gen == f.gen || anchor.label != (f.Nodes[node].Flags&flagLabelFor != 0) {
			continue
		}
		if anchor.memo != nil {
			location := anchor.memo.anchorLocation()
			if location != nil && location.frame == f && location.gen == f.gen {
				n := &f.Nodes[location.node]
				if memo := n.memo; memo != 0 && p.memoBoxes[memo-1].copy {
					continue
				}
			}
		}
		anchor.node, anchor.gen, anchor.frame = node, f.gen, f
	}
}

func (p *Page) bindLayoutAnchorScopes(f *Frame) {
	for _, anchor := range p.layoutAnchors {
		if anchor.frame != f || anchor.gen != f.gen {
			continue
		}
		anchor.bind(p, Box{f: f, i: anchor.node, gen: f.gen})
		anchor.memo = nil
		for node := anchor.node; node >= 0; node = f.Nodes[node].Parent {
			n := &f.Nodes[node]
			if n.memo == 0 {
				continue
			}
			box := &p.memoBoxes[n.memo-1]
			entry := box.entry
			if anchor.memo == nil {
				anchor.memo = entry
			}
			location := entry.makeAnchorLocation()
			location.node, location.gen, location.frame = node, f.gen, f
		}
	}
}

func (anchor *layoutAnchor) layoutBounds(f *Frame) Rect {
	if anchor.frame == f && anchor.gen == f.gen {
		return f.Nodes[anchor.node].Rect
	}
	for entry := anchor.memo; entry != nil && !entry.detached; entry = entry.parent {
		if !entry.active {
			break
		}
		location := entry.anchorLocation()
		if location == nil || location.frame != f || location.gen != f.gen {
			continue
		}
		_, previous, valid := f.page.memoSpan(entry)
		if !valid {
			break
		}
		current := f.Nodes[location.node].Rect
		return anchor.rect.Offset(current.X-previous.X, current.Y-previous.Y)
	}
	panic("ui: a retained popup lost its anchor: keep an anonymous anchor in its Memo or give an independently declared anchor an identity")
}

func (p *Page) finishLayoutAnchors(f *Frame) {
	for _, anchor := range p.layoutAnchors {
		anchor.rect = anchor.layoutBounds(f)
	}
	p.layoutAnchors = trimFlexCapacity(p.layoutAnchors)
	if len(p.popupAnchors) == 0 {
		p.popupAnchors, p.popupAnchorPeak = nil, 0
	} else if p.popupAnchorPeak > 128 && len(p.popupAnchors) <= p.popupAnchorPeak/4 {
		next := make(map[int32]*layoutAnchor, len(p.popupAnchors))
		for node, anchor := range p.popupAnchors {
			next[node] = anchor
		}
		p.popupAnchors, p.popupAnchorPeak = next, len(next)
	}
}

func (p *Page) trimAnchorNames() {
	if len(p.anchorNames) == 0 {
		p.anchorNames, p.anchorNamePeak = nil, 0
		return
	}
	if p.anchorNamePeak <= 128 || len(p.anchorNames) > p.anchorNamePeak/4 {
		return
	}
	next := make(map[gfx.ID]*layoutAnchor, len(p.anchorNames))
	for id, anchor := range p.anchorNames {
		next[id] = anchor
	}
	p.anchorNames, p.anchorNamePeak = next, len(next)
}

// anchorWatch is a post-layout check a popup like a HoverCard registers for the
// element it hangs off: close runs once the anchor is wholly out of sight.
type anchorWatch struct {
	node  int32
	close func()
}

// WatchAnchor asks the page to close a popup that hangs off anchor when no part
// of anchor can be seen once the frame is laid out: close runs then, and the
// paint is made again without the popup. Declare it while the popup is open. It
// is the post-layout check for popups whose open state is not a Popover or
// Menu declaration; those close their caller's *open themselves.
func WatchAnchor(anchor Box, close func()) {
	c := current()
	anchor.N()
	if anchor.f != c.f {
		panic("ui: WatchAnchor anchor must be declared in the page being declared")
	}
	if close == nil {
		panic("ui: WatchAnchor needs a close function")
	}
	c.page.anchorWatches = append(c.page.anchorWatches, anchorWatch{node: anchor.i, close: close})
}

func (p *Page) anchorWatchesOutOfSight() bool {
	f := p.ctx.f
	closed := false
	for _, w := range p.anchorWatches {
		if w.node < 0 || int(w.node) >= len(f.Nodes) {
			continue
		}
		n := &f.Nodes[w.node]
		if f.inSightOrPoint(n.Rect, n.Parent) {
			continue
		}
		w.close()
		closed = true
	}
	return closed
}
