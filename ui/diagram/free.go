package diagram

import (
	"cmp"
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func far(a, b gfx.Point) float32 {
	return float32(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)))
}

// inView reports whether part of a box is on screen, or is not known to be off it.
func (d *Diagram) inView(r gfx.Rect) bool {
	zoom, s := d.Zoom(), d.scroll
	if s == nil || s.Viewport <= 0 {
		return true
	}
	return (r.X+r.Width)*zoom >= s.OffsetX && r.X*zoom <= s.OffsetX+s.ViewportWidth &&
		(r.Y+r.Height)*zoom >= s.Offset && r.Y*zoom <= s.Offset+s.Viewport
}

// declareBoxes declares the grips and the boxes in view, the chosen one over the others.
func (d *Diagram) declareBoxes() {
	d.declareGrips()
	last := -1
	for i, node := range d.spec.Nodes {
		if i+1 == d.chosen {
			last = i
		} else if d.inView(node.Bounds) {
			d.declareFree(i, node.Bounds)
		}
	}
	if last >= 0 { // it may be dragged out of view, and keeps the pointer then
		d.declareFree(last, d.spec.Nodes[last].Bounds)
	}
}

// take is the box at a place in list, which grows to have it.
func (d *Diagram) take(list *[]*box, node int, grip bool) *box {
	for len(*list) <= node {
		b := &box{node: len(*list), grip: grip}
		b.Handlers = ui.Handlers{Scroll: d.wheel}
		b.Pointer = func(event gfx.PointerEvent) gfx.EventResult { return d.dragBox(b, event) }
		if !grip {
			b.Role = gfx.RoleButton
			b.Key = func(event gfx.KeyEvent) gfx.EventResult {
				if event.Release || event.Key != gfx.KeyEnter && event.Key != gfx.KeySpace {
					return gfx.EventResult{}
				}
				d.Choose(b.node)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		*list = append(*list, b)
	}
	b := (*list)[node]
	b.Cursor = gfx.PointerCursorDefault
	if grip && d.spec.MoveGrip != nil || !grip && d.spec.Move != nil {
		if b.Cursor = gfx.PointerCursorGrab; d.moving && d.grabbed == b {
			b.Cursor = gfx.PointerCursorGrabbing
		}
	}
	return b
}

func (d *Diagram) declareGrips() {
	zoom := d.Zoom()
	for i, grip := range d.spec.Grips {
		r, b := grip.Bounds, d.take(&d.grips, i, true)
		if d.inView(r) || d.grabbed == b {
			ui.KeyInt(-1 - i) // the boxes have the numbers from zero on
			ui.Control(grip.Label, &b.Handlers).Absolute().Left(r.X*zoom).Top(r.Y*zoom).Size(r.Width*zoom, r.Height*zoom).TabStop(false)
		}
	}
}

// declareFree declares a box that can be dragged.
func (d *Diagram) declareFree(node int, r gfx.Rect) {
	spec, zoom := d.spec, d.Zoom()
	b := d.take(&d.boxes, node, false)
	ui.KeyInt(node)
	frame := ui.Stack().Absolute().Left(r.X*zoom).Top(r.Y*zoom).Size(r.Width*zoom, r.Height*zoom)
	if spec.Node != nil {
		spec.Node(node, zoom, frame)
	}
	frame.Children(func() {
		ui.Control(spec.Nodes[node].Label, &b.Handlers).Absolute().Inset(0)
		spec.Content(node, zoom)
	})
}

func (d *Diagram) dragBox(b *box, event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	took := gfx.EventResult{Handled: true, Repaint: true}
	nodes, move, moved := d.spec.Nodes, d.spec.Move, d.spec.Moved
	if b.grip {
		nodes, move, moved = d.spec.Grips, d.spec.MoveGrip, d.spec.MovedGrip
	}
	switch {
	case event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary:
		if !b.grip {
			if d.Choose(b.node); event.DoubleClick() && d.spec.Open != nil {
				d.spec.Open(b.node)
				return took
			}
		}
		d.grabbed, d.moving, d.grab = b, false, at
		d.placed = gfx.Point{X: nodes[b.node].Bounds.X, Y: nodes[b.node].Bounds.Y}
	case event.Kind == gfx.PointerMove && d.grabbed == b && move != nil:
		// A click that shook moves nothing.
		if d.moving = d.moving || far(at, d.grab) >= 4; d.moving {
			zoom := d.Zoom()
			move(b.node, gfx.Point{X: max(d.placed.X+(at.X-d.grab.X)/zoom, 0), Y: max(d.placed.Y+(at.Y-d.grab.Y)/zoom, 0)})
		}
	case event.Kind == gfx.PointerUp && d.grabbed == b:
		if d.grabbed = nil; d.moving && moved != nil {
			moved(b.node)
		}
		d.moving = false
	case event.Kind == gfx.PointerExit && d.grabbed != nil:
		d.grabbed, d.moving = nil, false
	case event.Kind == gfx.PointerMove && d.over > 0:
		d.over = 0
		return gfx.EventResult{Repaint: true}
	default:
		return gfx.EventResult{}
	}
	return took
}

// wheel zooms around the pointer. With Shift, and in a diagram that is not free, it scrolls.
func (d *Diagram) wheel(event gfx.ScrollEvent) gfx.EventResult {
	if !d.spec.Free || event.Modifiers&gfx.ModifierShift != 0 || event.DeltaY == 0 {
		return gfx.EventResult{}
	}
	d.zoomAt(d.Zoom()*wheelFactor(event), gfx.Point{X: event.X, Y: event.Y})
	return gfx.EventResult{Handled: true, Repaint: true}
}

// wheelFactor is how much closer a turn of the wheel zooms.
func wheelFactor(event gfx.ScrollEvent) float32 {
	return float32(math.Pow(2, float64(-event.DeltaY)*0.002))
}

// The room between a box and the first turn of a line, when it has to go around, and how
// far apart the turns of lines beside each other are.
const (
	stub = 28
	lane = 7
)

// Route is the way of the line at a place in edges between free boxes, at a zoom of one: it
// leaves and enters at the sides that face each other, or on the right of both boxes when
// they are above each other. It goes around the boxes that are between the two, unless they
// leave it no way.
func Route(nodes []Node, edges []Edge, at int) []gfx.Point {
	edge := edges[at]
	from, to := nodes[edge.From].Bounds, nodes[edge.To].Bounds
	middle := func(r gfx.Rect, below float32) float32 {
		if below <= 0 || below >= r.Height {
			below = r.Height / 2
		}
		return r.Y + below
	}
	start, end := gfx.Point{X: from.X + from.Width, Y: middle(from, edge.FromAt)}, gfx.Point{X: to.X, Y: middle(to, edge.ToAt)}
	// Lines that turn between the same columns of boxes are kept apart.
	shift := float32(at%5-2) * lane
	var turn float32
	switch {
	case to.X >= start.X+stub:
		// The turn is just before the box it goes to, where the others of its column leave
		// room: halfway there may be another box.
		turn = end.X - min((end.X-start.X)/2, stub+2*lane) + min(max(shift, -stub/3), stub/3)
	case to.X+to.Width+stub <= from.X:
		start.X, end.X = from.X, to.X+to.Width
		turn = end.X + min((start.X-end.X)/2, stub+2*lane) + min(max(shift, -stub/3), stub/3)
	default:
		end.X = to.X + to.Width
		turn = max(start.X, end.X) + stub + float32(at%5)*lane
	}
	way := []gfx.Point{start, {X: turn, Y: start.Y}, {X: turn, Y: end.Y}, end}
	if start.Y == end.Y && edge.From != edge.To && (turn-start.X)*(end.X-turn) > 0 {
		way = []gfx.Point{start, end}
	}
	if clear(nodes, way) {
		return way
	}
	// Out of the first column, along a free row and into the last one.
	out, in := start.X+stub, end.X-stub
	if start.X == from.X {
		out = start.X - stub
	}
	if end.X != to.X {
		in = end.X + stub
	}
	out, in = out+shift/2, in+shift/2
	var rows []float32
	for i := range nodes {
		if r := nodes[i].Bounds; r.X < max(out, in) && r.X+r.Width > min(out, in) {
			rows = append(rows, r.Y+r.Height+stub/2+shift/2)
			if above := r.Y - stub/2 + shift/2; above > 0 {
				rows = append(rows, above)
			}
		}
	}
	detour := func(y float32) float32 { return max(y-start.Y, start.Y-y) + max(y-end.Y, end.Y-y) }
	slices.SortFunc(rows, func(a, b float32) int { return cmp.Compare(detour(a), detour(b)) })
	for _, y := range rows {
		around := []gfx.Point{start, {X: out, Y: start.Y}, {X: out, Y: y}, {X: in, Y: y}, {X: in, Y: end.Y}, end}
		if clear(nodes, around) {
			return around
		}
	}
	return way
}

// clear reports whether a line runs through none of the boxes. Along their edges it may.
func clear(nodes []Node, points []gfx.Point) bool {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		left, right, top, bottom := min(a.X, b.X), max(a.X, b.X), min(a.Y, b.Y), max(a.Y, b.Y)
		for j := range nodes {
			if r := &nodes[j].Bounds; right > r.X+1 && left < r.X+r.Width-1 && bottom > r.Y+1 && top < r.Y+r.Height-1 {
				return false
			}
		}
	}
	return true
}

// route is Route, worked out again only after a box or a line has changed.
func (d *Diagram) route(at int) []gfx.Point {
	same := func(a, b Node) bool { return a.Bounds == b.Bounds }
	if !slices.EqualFunc(d.routed.Nodes, d.spec.Nodes, same) || d.routed.Straight != d.spec.Straight || !slices.Equal(d.routed.Edges, d.spec.Edges) {
		d.routed = Spec{Straight: d.spec.Straight, Nodes: slices.Clone(d.spec.Nodes), Edges: slices.Clone(d.spec.Edges)}
		if d.spec.Straight {
			d.routes = StraightRoutes(d.spec.Nodes, d.spec.Edges)
			return d.routes[at]
		}
		d.routes = make([][]gfx.Point, len(d.spec.Edges))
		for i := range d.routes {
			d.routes[i] = Route(d.spec.Nodes, d.spec.Edges, i)
		}
	}
	return d.routes[at]
}

// Along is the point at a share of a line's length, from 0 at its start to 1.
func Along(points []gfx.Point, share float32) gfx.Point {
	length := float32(0)
	for i := 1; i < len(points); i++ {
		length += far(points[i], points[i-1])
	}
	left := length * share
	for i := 1; i < len(points); i++ {
		step := far(points[i], points[i-1])
		if left <= step && step > 0 {
			part := left / step
			return gfx.Point{X: points[i-1].X + (points[i].X-points[i-1].X)*part, Y: points[i-1].Y + (points[i].Y-points[i-1].Y)*part}
		}
		left -= step
	}
	return points[len(points)-1]
}

// near is how far from the pointer a line is taken for the one under it, in pixels.
const near = 8

// edgeAt is the line under a point of the window, counted from one, or zero.
func (d *Diagram) edgeAt(at gfx.Point) int {
	zoom := d.Zoom()
	x, y := (at.X-d.origin.X)/zoom, (at.Y-d.origin.Y)/zoom
	found, least := 0, near/zoom
	for i := range d.spec.Edges {
		points := d.route(i)
		for j := 1; j < len(points); j++ { // each part runs along an axis
			a, b := points[j-1], points[j]
			if d.spec.Straight {
				if distance := beside(gfx.Point{X: x, Y: y}, a, b); distance < least {
					found, least = i+1, distance
				}
				continue
			}
			dx := max(min(a.X, b.X)-x, x-max(a.X, b.X), 0)
			dy := max(min(a.Y, b.Y)-y, y-max(a.Y, b.Y), 0)
			if distance := max(dx, dy); distance < least {
				found, least = i+1, distance
			}
		}
	}
	return found
}

// The shares of a line at which Start and End are written.
const startShare, endShare = 0.18, 0.82

func (d *Diagram) drawFree(context *ui.DrawContext) {
	spec, zoom, origin := d.spec, d.Zoom(), context.Rect
	if context.Canvas.Hovered() != d.id { // it went on to something over the surface
		d.over = 0
	}
	draw := func(i int) {
		edge := spec.Edges[i]
		points := d.route(i)
		color, width := edge.Color, edge.Width
		if color == (gfx.Color{}) {
			color = spec.EdgeColor
		}
		marked := i+1 == d.edge || i+1 == d.over
		if marked {
			color, width = spec.ChosenColor, width*2
		}
		if spec.Straight {
			if d.seen(points) {
				d.drawStraight(context, points, edge, color, width, marked)
			}
			return
		}
		commands := make([]gfx.PathCommand, len(points))
		for j, point := range points {
			if commands[j] = gfx.LineTo(point.X*zoom, point.Y*zoom); j == 0 {
				commands[j] = gfx.MoveTo(point.X*zoom, point.Y*zoom)
			}
		}
		context.Canvas.DrawPath(gfx.NewPath(origin.Width, origin.Height, commands...), origin,
			gfx.PathStyle{Stroke: color, StrokeWidth: max(width*zoom, 1), Dashed: edge.Dashed, Join: gfx.JoinRound})
		if zoom < 0.4 {
			return // the texts could not be read
		}
		style := gfx.TextStyle{Size: labelSize * zoom, Color: spec.LabelColor, Mono: true, Weight: gfx.WeightSemibold}
		if marked {
			style.Color = spec.ChosenColor
		}
		for _, badge := range []struct {
			text  string
			share float32
		}{{edge.Start, startShare}, {edge.End, endShare}} {
			if badge.text == "" {
				continue
			}
			at := Along(points, badge.share)
			width, height := float32(6+7*len([]rune(badge.text)))*zoom+4*zoom, 15*zoom
			box := gfx.Rect{X: origin.X + at.X*zoom - width/2, Y: origin.Y + at.Y*zoom - height/2, Width: width, Height: height}
			context.Canvas.Rounded(box, 4*zoom, spec.BadgeFill)
			context.Canvas.RoundedOutline(box, 4*zoom, 1, style.Color.WithAlpha(style.Color.Alpha*0.4))
			context.Canvas.LabelCenter(badge.text, box, style)
		}
	}
	last := []int{}
	for i := range spec.Edges {
		if i+1 == d.edge || i+1 == d.over {
			last = append(last, i)
			continue
		}
		draw(i)
	}
	for _, i := range last { // over the others
		draw(i)
	}
}
