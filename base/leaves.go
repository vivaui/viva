package base

import (
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// progressHeight and progressWidth are what a Progress is when it is given neither.
const (
	ProgressHeight = 4
	ProgressWidth  = 160
	// ProgressRing is the side of a circular Progress given no size.
	ProgressRing = 64
	// An indeterminate bar's moving segment is this much of the track and takes
	// indeterminatePeriod to cross it.
	IndeterminateShare  = 0.4
	IndeterminatePeriod = 1600 * time.Millisecond
	// A spinner turns one spoke every spinnerStep.
	SpinnerStep = 100 * time.Millisecond
)

// Progress adds a bar filled to fraction (0 to 1; anything else is clamped) in the
// theme's look, painted by components.Progress. It is 6 tall and as wide as its
// container in a Column, 160 wide in a Row, unless given a Width, Height or Grow.
// Indeterminate turns it into a bar whose segment keeps sliding, for work of unknown
// length. A determinate bar never asks for a frame: change the fraction and repaint,
// as for any other state. ID names the bar to assistive technology, which reads it
// as a progress bar and never focuses or presses it; Label names it. A zero ID
// declares no accessible node.
//
//	f.Progress(uploadID, m.done/m.total).Label("Uploading").Height(8)
//	f.Progress(gfx.ID{}, 0).Indeterminate()
func (f *Frame) Progress(ID gfx.ID, fraction float32) Box {
	b := f.Box(kindProgress)
	n := &f.Nodes[b.i]
	n.ID = ID
	n.Natural = max(fraction, 0)
	if fraction != fraction {
		f.Nodes[b.i].Natural = 0
	}
	return b
}

// Indeterminate makes a Progress a sliding segment instead of a fill. It asks for
// the next frame only while it is on screen, and holds still when the system asks
// for reduced motion.
func (b Box) Indeterminate() Box {
	if n := b.N(); n.Kind == kindProgress {
		n.Natural = -1
	}
	return b
}

// Circle draws a Progress as a ring that fills clockwise from twelve o'clock, 64 across
// unless given a Width and Height (it is as large as the smaller of the two), and an
// Indeterminate one as an arc that keeps turning. It keeps the status color and the
// accessible progress bar of the bar.
//
//	ui.Progress(m.done/m.total).Circle().Size(80, 80)
func (b Box) Circle() Box {
	n := b.N()
	if n.Kind != kindProgress {
		panic("ui: Circle is for a Progress")
	}
	n.Circle = true
	return b
}

// Pie draws a Progress as a disc that fills clockwise from twelve o'clock like a pie
// chart, 64 across unless given a Size: a small, quiet mark for a row that has no room
// for a ring. It takes the status color, a success replaces it with a check, and a
// Value is not shown.
//
//	ui.Progress(m.done/m.total).Pie().Size(16, 16)
func (b Box) Pie() Box {
	n := b.N()
	if n.Kind != kindProgress {
		panic("ui: Pie is for a Progress")
	}
	n.Circle, n.Pie = true, true
	return b
}

// Value shows text next to a bar, at its end, or in the middle of a ring: the figure the
// caller formats ("30%", "Waiting..."). A danger status adds an alert icon after the
// text of a bar and shows an exclamation in place of the text in a ring; a success
// shows a check in place of the text in a ring. A bar given a Value takes the height of
// a line of text and keeps its track centered on it.
//
//	ui.Progress(0.3).Value("30%")
//	ui.Progress(1).Circle().Status(ui.StatusSuccess).Value("100%")
func (b Box) Value(text string) Box {
	n := b.N()
	if n.Kind != kindProgress {
		panic("ui: Value is for a Progress")
	}
	n.Text = text
	return b
}

// Segments draws a Progress bar as n separate segments with a gap between them, the first
// ones filled for the fraction (a fraction of a segment fills it from one half), for work
// that comes in steps: "3 of 5 stages". n of one or less is the ordinary bar, and a ring
// keeps being a ring.
//
//	ui.Progress(float32(m.stage)/float32(m.stages)).Segments(m.stages)
func (b Box) Segments(n int) Box {
	node := b.N()
	if node.Kind != kindProgress {
		panic("ui: Segments is for a Progress")
	}
	node.Segments = uint8(min(max(n, 0), 255))
	return b
}

// Status colors the fill of a Progress by the outcome it reports: success, warning or
// danger take the theme's color for it in place of the primary one, and the default
// keeps the primary. It is the same vocabulary as an alert or a tag.
//
//	ui.Progress(m.done/m.total).Status(ui.StatusSuccess)
func (b Box) Status(status style.Status) Box {
	n := b.N()
	if n.Kind != kindProgress {
		panic("ui: Status is for a Progress")
	}
	n.Status = status
	return b
}

// Spinner adds the theme's 16 pixel loading indicator, turning clockwise one step
// every 100 ms. It asks for another frame only while it is on screen (and none when
// the system asks for reduced motion, which leaves it still); a spinner inside a
// collapsed section, a tab that is not shown or a scrolled-away list costs nothing.
// Declare it only while the work runs.
//
//	if m.loading { f.Spinner() }
func (f *Frame) Spinner() Box { return f.Box(kindSpinner) }

// Visible reports whether any of element n is inside the frame and every clip it sits
// in: the elements that animate ask for frames only then.
func (f *Frame) Visible(n *Node) bool {
	return f.inSight(n.Rect, n.Parent)
}

// inSight reports whether any part of r can be seen: inside the frame and every clip
// from element from up to the root, as Visible asks of an element's own rectangle from
// its parent. from is -1 when no element is around r.
func (f *Frame) inSight(r Rect, from int32) bool {
	r = intersect(r, f.bounds)
	for ; from >= 0 && r.Width > 0 && r.Height > 0; from = f.Nodes[from].Parent {
		if f.Nodes[from].Flags&flagClip != 0 {
			r = intersect(r, f.Nodes[from].Rect)
		}
	}
	return r.Width > 0 && r.Height > 0
}

func intersect(a, b Rect) Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return Rect{X: x, Y: y, Width: min(a.X+a.Width, b.X+b.Width) - x, Height: min(a.Y+a.Height, b.Y+b.Height) - y}
}

// inSightOrPoint is inSight for an anchor that may be a degenerate rectangle: a
// point anchor (a caret, a captured pointer position) is in sight while the
// point is.
func (f *Frame) inSightOrPoint(r Rect, from int32) bool {
	if r.Width <= 0 || r.Height <= 0 {
		return f.pointInSight(r.X, r.Y, from)
	}
	return f.inSight(r, from)
}

func (f *Frame) pointInSight(x, y float32, from int32) bool {
	if x < f.bounds.X || y < f.bounds.Y || x >= f.bounds.X+f.bounds.Width || y >= f.bounds.Y+f.bounds.Height {
		return false
	}
	for ; from >= 0; from = f.Nodes[from].Parent {
		if f.Nodes[from].Flags&flagClip == 0 {
			continue
		}
		r := f.Nodes[from].Rect
		if x < r.X || y < r.Y || x >= r.X+r.Width || y >= r.Y+r.Height {
			return false
		}
	}
	return true
}

// anchorInSight reports whether any part of a retained anchor can be seen in
// this frame, following the anchor to the element that kept its caller's place
// when the caller was kept.
func (f *Frame) anchorInSight(anchor *layoutAnchor) bool {
	if anchor == nil {
		return false
	}
	from := int32(-1)
	if anchor.frame == f && anchor.gen == f.gen && anchor.node >= 0 && int(anchor.node) < len(f.Nodes) {
		from = anchor.node
	} else {
		for entry := anchor.memo; entry != nil && !entry.detached; entry = entry.parent {
			if !entry.active {
				break
			}
			location := entry.anchorLocation()
			if location == nil || location.frame != f || location.gen != f.gen {
				continue
			}
			if _, _, valid := f.page.memoSpan(entry); !valid {
				break
			}
			from = location.node
			break
		}
	}
	return f.inSightOrPoint(anchor.rect, from)
}
