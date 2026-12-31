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
	// Label is written over the end of the line. It may be empty.
	Label string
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
}

// Reset forgets the choice and shows the whole diagram, as for a new one.
func (d *Diagram) Reset() { d.chosen, d.fit = 0, true }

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
func (d *Diagram) ZoomBy(step float32) { d.zoom = min(max(d.Zoom()+step, MinZoom), MaxZoom) }

// Chosen is the box the user chose, and false when none is.
func (d *Diagram) Chosen() (node int, ok bool) { return d.chosen - 1, d.chosen > 0 }

// Choose chooses a box.
func (d *Diagram) Choose(node int) { d.chosen = node + 1 }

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
	d.spec = &spec
	if d.draw == nil {
		d.draw = d.drawEdges
		d.surface = ui.Handlers{Pointer: d.drag, Cursor: gfx.PointerCursorGrab}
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
				cursor := gfx.PointerCursorGrab
				if d.holding {
					cursor = gfx.PointerCursorGrabbing
				}
				d.surface.Cursor = cursor
				ui.Control(spec.Label, &d.surface).Absolute().Inset(0).TabStop(false).Draw(d.draw)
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
	d.zoom = min(max(min(d.scroll.ViewportWidth/size.Width, d.scroll.Viewport/size.Height, mostFit), MinZoom), MaxZoom)
	d.scroll.ScrollTo(0)
	d.scroll.ScrollToX(0)
}

// drag moves the surface with the pointer.
func (d *Diagram) drag(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch {
	case event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary:
		d.holding, d.held = true, at
	case event.Kind == gfx.PointerMove && d.holding:
		d.scroll.ScrollTo(min(d.scroll.Offset+d.held.Y-at.Y, d.scroll.Max()))
		d.scroll.ScrollToX(min(d.scroll.OffsetX+d.held.X-at.X, d.scroll.MaxX()))
		d.held = at
	case event.Kind == gfx.PointerUp && d.holding:
		d.holding = false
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
