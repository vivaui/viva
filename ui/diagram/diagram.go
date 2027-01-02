// Package diagram is the opt-in page control for boxes joined by lines, such as a
// query plan, a pipeline or a chart of an organization. The caller places the boxes
// and declares what is in them; the control scrolls, zooms, moves the surface with a
// drag, draws the lines and keeps the box that is chosen:
//
//	m.plan.View(diagram.Spec{
//		Label: "Plan", Nodes: m.nodes, Edges: m.edges,
//		Content: func(node int, zoom float32) { ui.Text(m.names[node]).FontSize(12 * zoom) },
//	}).Fill()
//
// A line leaves the middle of a box's right side and turns once on its way to the
// left side of the next. Lengths in Nodes and Edges are at a zoom of one.
//
// Spec.Free is for boxes that the user arranges, such as the tables of a database: Move
// takes a drag of a box, the lines leave the sides that face each other and can be chosen
// too, and the wheel zooms. Layout places such boxes at first. Spec.Straight makes it a graph
// of round boxes with arrows between them, which Spread places.
//
// It is a separate package so an application that does not import it pays nothing for
// it. Keep a Diagram in the model and do not copy it after it has been declared.
package diagram

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The least and the most a diagram is zoomed.
const (
	MinZoom = 0.5
	MaxZoom = 1.6
)

// Node is a box of the diagram.
type Node struct {
	Bounds gfx.Rect
	// Label names the box for assistive technology.
	Label string
}

// Edge is a line from one box to another, which are places in Spec.Nodes.
type Edge struct {
	From, To int
	Width    float32
	// Label is written over the end of the line, or in its middle with Spec.Straight. It may be
	// empty.
	Label string

	// FromAt and ToAt are how far below the top of its box the line starts and ends, such
	// as at a row of a table; the middle of the side when zero.
	FromAt, ToAt float32
	// Color is that of the line instead of Spec.EdgeColor, and Dashed breaks it.
	Color  gfx.Color
	Dashed bool
	// Start and End are written on the line near its ends, on Spec.BadgeFill.
	Start, End string
}

// Spec declares a diagram.
type Spec struct {
	Label string
	Nodes []Node
	Edges []Edge
	// Margin is the room around the boxes.
	Margin float32
	// Content declares what is in a box, in lengths multiplied by zoom.
	Content func(node int, zoom float32)
	// Grid is the distance of the lines behind the diagram, which stay where they are
	// when it scrolls; none when zero.
	Grid float32
	// Colors of the grid, the lines and their labels; the theme's when they are zero.
	GridColor, EdgeColor, LabelColor gfx.Color
	// Node, when set, gives a box its look. It has the size and place already.
	Node func(node int, zoom float32, box ui.Box)

	// Free is a diagram whose boxes the user places. A press beside them drops the choice,
	// and only what is in view is declared.
	Free bool
	// Straight is for a Free diagram of round boxes, such as a graph: the lines run straight
	// from rim to rim and end in an arrow, and Edge.Label is in their middle. Spread places
	// such boxes at first.
	Straight bool
	// TurnLabels writes the labels of a Straight diagram along their lines, upright side
	// up, instead of level.
	TurnLabels bool
	// MinZoom and MaxZoom are other limits than the constants of the package.
	MinZoom, MaxZoom float32
	// Move takes a box to where it is dragged, and Moved is the end of the drag. The boxes
	// stay in their places without Move.
	Move  func(node int, to gfx.Point)
	Moved func(node int)
	// Back declares what is behind the lines and the boxes, such as frames around some of
	// them, in lengths multiplied by zoom. It takes no presses.
	Back func(zoom float32)
	// Grips are places behind the boxes that are dragged as well, such as the heads of the
	// frames in Back. MoveGrip takes one to where it is dragged, and MovedGrip is the end.
	Grips     []Node
	MoveGrip  func(grip int, to gfx.Point)
	MovedGrip func(grip int)
	// Open is a double click on a box.
	Open func(node int)
	// ChosenColor is that of a line under the pointer and of the chosen one, and BadgeFill
	// is behind the texts on lines.
	ChosenColor, BadgeFill gfx.Color
}

// Diagram is the zoom, the place and the choice of a diagram.
type Diagram struct {
	zoom    float32
	chosen  int // counted from one
	fit     bool
	scroll  *ui.ScrollState
	surface ui.Handlers
	held    gfx.Point // where the pointer was in the last event of a drag
	holding bool
	spec    *Spec
	draw    func(*ui.DrawContext)

	// The rest is for Spec.Free: a line that is chosen or under the pointer, counted from
	// one, the boxes that take the pointer, and a drag of one of them.
	id           gfx.ID // of the surface
	edge, over   int
	boxes, grips []*box
	grabbed      *box
	moving       bool
	grab, placed gfx.Point
	pressed      gfx.Point // where a press on the surface was
	origin       gfx.Point // of the surface, in the window
	// routes are the ways of the lines between the boxes as they were in routed.
	routes [][]gfx.Point
	routed Spec
	chart  overview
}

// box takes the pointer for one of the boxes.
type box struct {
	ui.Handlers
	node int
	grip bool // it is one of Spec.Grips
}

// Reset forgets the choice and shows the whole diagram, as for a new one.
func (d *Diagram) Reset() { d.chosen, d.edge, d.fit = 0, 0, true }

// Fit zooms so that the whole diagram is in view, but no closer than most.
func (d *Diagram) Fit() { d.fit = true }

// mostFit is the closest that fitting zooms in.
const mostFit = 1.3

// Zoom is the zoom in effect.
func (d *Diagram) Zoom() float32 {
	if d.zoom == 0 {
		return 1
	}
	return d.zoom
}

// ZoomBy zooms in by step, or out when it is negative.
func (d *Diagram) ZoomBy(step float32) { d.zoom = d.limited(d.Zoom() + step) }

// ZoomTo changes the zoom and keeps the middle of the view where it is.
func (d *Diagram) ZoomTo(zoom float32) {
	if d.scroll == nil {
		d.zoom = d.limited(zoom)
		return
	}
	d.zoomAt(zoom, gfx.Point{X: d.origin.X + d.scroll.OffsetX + d.scroll.ViewportWidth/2, Y: d.origin.Y + d.scroll.Offset + d.scroll.Viewport/2})
}

// zoomAt zooms around a point of the window.
func (d *Diagram) zoomAt(zoom float32, at gfx.Point) {
	before := d.Zoom()
	d.zoom = d.limited(zoom)
	if d.scroll == nil {
		return
	}
	x, y := at.X-d.origin.X, at.Y-d.origin.Y
	d.scroll.ScrollToX(max(d.scroll.OffsetX+x*(d.zoom/before-1), 0))
	d.scroll.ScrollTo(max(d.scroll.Offset+y*(d.zoom/before-1), 0))
}

func (d *Diagram) limits() (least, most float32) {
	least, most = MinZoom, MaxZoom
	if d.spec != nil && d.spec.MinZoom > 0 {
		least = d.spec.MinZoom
	}
	if d.spec != nil && d.spec.MaxZoom > 0 {
		most = d.spec.MaxZoom
	}
	return least, most
}

func (d *Diagram) limited(zoom float32) float32 {
	least, most := d.limits()
	return min(max(zoom, least), most)
}

// Chosen is the box the user chose, and false when none is.
func (d *Diagram) Chosen() (node int, ok bool) { return d.chosen - 1, d.chosen > 0 }

// Choose chooses a box.
func (d *Diagram) Choose(node int) { d.chosen, d.edge = node+1, 0 }

// ChosenEdge is the line the user chose, and false when none is.
func (d *Diagram) ChosenEdge() (edge int, ok bool) { return d.edge - 1, d.edge > 0 }

// ChooseEdge chooses a line.
func (d *Diagram) ChooseEdge(edge int) { d.chosen, d.edge = 0, edge+1 }

// Unchoose drops the choice of a box or a line.
func (d *Diagram) Unchoose() { d.chosen, d.edge = 0, 0 }

// Reveal scrolls a box to the middle of the view.
func (d *Diagram) Reveal(node int) {
	if d.spec == nil || d.scroll == nil || node >= len(d.spec.Nodes) {
		return
	}
	r, zoom := d.spec.Nodes[node].Bounds, d.Zoom()
	d.scroll.ScrollToX(max((r.X+r.Width/2)*zoom-d.scroll.ViewportWidth/2, 0))
	d.scroll.ScrollTo(max((r.Y+r.Height/2)*zoom-d.scroll.Viewport/2, 0))
}

// size is how much room the boxes and the margin take at a zoom of one.
func (s *Spec) size() gfx.Size {
	var size gfx.Size
	for _, node := range s.Nodes {
		size.Width = max(size.Width, node.Bounds.X+node.Bounds.Width)
		size.Height = max(size.Height, node.Bounds.Y+node.Bounds.Height)
	}
	return gfx.Size{Width: size.Width + s.Margin, Height: size.Height + s.Margin}
}

// View declares the diagram. Give it a size.
func (d *Diagram) View(spec Spec) ui.Box {
	theme := ui.PageTheme()
	or := func(color, fallback gfx.Color) gfx.Color {
		if color == (gfx.Color{}) {
			return fallback
		}
		return color
	}
	spec.GridColor = or(spec.GridColor, theme.Border)
	spec.EdgeColor, spec.LabelColor = or(spec.EdgeColor, theme.MutedForeground), or(spec.LabelColor, theme.MutedForeground)
	spec.ChosenColor, spec.BadgeFill = or(spec.ChosenColor, theme.Primary), or(spec.BadgeFill, theme.Background)
	d.spec = &spec
	if d.draw == nil {
		d.draw = d.drawEdges
		d.surface = ui.Handlers{Pointer: d.drag, Scroll: d.wheel, Cursor: gfx.PointerCursorGrab}
	}
	if d.edge > len(spec.Edges) || d.over > len(spec.Edges) {
		d.edge, d.over = 0, 0
	}
	size := spec.size()
	d.takeFit(size)
	zoom := d.Zoom()
	return ui.Stack().Draw(spec.drawGrid).Children(func() {
		area := ui.Scroll().Sideways().Scrollbars().Fill()
		d.scroll = area.ScrollState()
		area.Children(func() {
			surface := ui.Stack().Size(size.Width*zoom, size.Height*zoom).Shrink(0)
			surface.MinWidth(d.scroll.ViewportWidth).MinHeight(d.scroll.Viewport)
			surface.Children(func() {
				if spec.Back != nil {
					ui.Stack().Absolute().Inset(0).Children(func() { spec.Back(zoom) })
				}
				cursor := gfx.PointerCursorGrab
				if d.holding {
					cursor = gfx.PointerCursorGrabbing
				} else if d.over > 0 {
					cursor = gfx.PointerCursorHand
				}
				d.surface.Cursor = cursor
				ui.Part("surface")
				d.id = ui.ID()
				ui.Part("surface")
				ui.Control(spec.Label, &d.surface).Absolute().Inset(0).TabStop(false).Draw(d.draw)
				if spec.Free {
					d.declareBoxes()
					return
				}
				for i, node := range spec.Nodes {
					ui.KeyInt(i)
					r := node.Bounds
					box := ui.ButtonBase(node.Label).Absolute().Left(r.X*zoom).Top(r.Y*zoom).Size(r.Width*zoom, r.Height*zoom)
					if spec.Node != nil {
						spec.Node(i, zoom, box)
					}
					if box.Children(func() { spec.Content(i, zoom) }).Clicked() {
						d.Choose(i)
					}
				}
			})
		})
	})
}

// takeFit zooms as Fit asked, once the size of the view is known.
func (d *Diagram) takeFit(size gfx.Size) {
	if !d.fit || size.Width <= 0 || size.Height <= 0 {
		return
	}
	if d.scroll == nil || d.scroll.Viewport <= 0 || d.scroll.ViewportWidth <= 0 {
		ui.Canvas().RequestFrame()
		return
	}
	d.fit = false
	d.zoom = d.limited(min(d.scroll.ViewportWidth/size.Width, d.scroll.Viewport/size.Height, mostFit))
	d.scroll.ScrollTo(0)
	d.scroll.ScrollToX(0)
}

// drag moves the surface with the pointer.
func (d *Diagram) drag(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch {
	case event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary:
		d.holding, d.held, d.pressed = true, at, at
	case event.Kind == gfx.PointerMove && d.holding:
		d.scroll.ScrollTo(min(d.scroll.Offset+d.held.Y-at.Y, d.scroll.Max()))
		d.scroll.ScrollToX(min(d.scroll.OffsetX+d.held.X-at.X, d.scroll.MaxX()))
		d.held = at
	case event.Kind == gfx.PointerUp && d.holding:
		if d.holding = false; d.spec.Free && far(at, d.pressed) < 4 {
			d.chosen, d.edge = 0, d.edgeAt(at)
		}
	case event.Kind == gfx.PointerMove && d.spec.Free:
		before := d.over
		d.over = d.edgeAt(at)
		return gfx.EventResult{Repaint: d.over != before}
	case event.Kind == gfx.PointerExit:
		changed := d.holding || d.over > 0
		d.holding, d.over = false, 0
		return gfx.EventResult{Repaint: changed}
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (s *Spec) drawGrid(d *ui.DrawContext) {
	if s.Grid <= 0 {
		return
	}
	r := d.Rect
	for x := r.X; x < r.X+r.Width; x += s.Grid {
		d.Canvas.Fill(gfx.Rect{X: x, Y: r.Y, Width: 1, Height: r.Height}, s.GridColor)
	}
	for y := r.Y; y < r.Y+r.Height; y += s.Grid {
		d.Canvas.Fill(gfx.Rect{X: r.X, Y: y, Width: r.Width, Height: 1}, s.GridColor)
	}
}

const labelSize = 10

func (d *Diagram) drawEdges(context *ui.DrawContext) {
	spec, zoom, origin := d.spec, d.Zoom(), context.Rect
	d.origin = gfx.Point{X: origin.X, Y: origin.Y}
	if spec.Free {
		d.drawFree(context)
		return
	}
	for _, edge := range spec.Edges {
		from, to := spec.Nodes[edge.From].Bounds, spec.Nodes[edge.To].Bounds
		start := gfx.Point{X: (from.X + from.Width) * zoom, Y: (from.Y + from.Height/2) * zoom}
		end := gfx.Point{X: to.X * zoom, Y: (to.Y + to.Height/2) * zoom}
		turn := (start.X + end.X) / 2
		points := []gfx.PathCommand{gfx.MoveTo(start.X, start.Y), gfx.LineTo(turn, start.Y), gfx.LineTo(turn, end.Y), gfx.LineTo(end.X, end.Y)}
		if start.Y == end.Y {
			points = append(points[:1], points[3]) // straight: a turn of no length would break the line
		}
		path := gfx.NewPath(origin.Width, origin.Height, points...)
		context.Canvas.DrawPath(path, origin, gfx.PathStyle{Stroke: spec.EdgeColor, StrokeWidth: edge.Width * zoom, Join: gfx.JoinRound, Cap: gfx.CapRound})
		if edge.Label != "" {
			style := gfx.TextStyle{Size: labelSize * zoom, Color: spec.LabelColor, Mono: true}
			line := gfx.Rect{X: origin.X + turn, Y: origin.Y + end.Y - 20*zoom, Width: end.X - turn - 8*zoom, Height: 14 * zoom}
			context.Canvas.LabelAligned(edge.Label, line, style, gfx.AlignEnd)
		}
	}
}
