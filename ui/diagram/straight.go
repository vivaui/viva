package diagram

import (
	"math"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// How far lines between the same two boxes are bent apart, and the size of an arrow.
const (
	bow   = 50
	arrow = 9
)

// StraightRoutes are the ways of the lines of a diagram with Spec.Straight, at a zoom of one:
// from the rim of one round box to that of the other, past each other where several join the
// same two. A line from a box to itself is a loop over it.
func StraightRoutes(nodes []Node, edges []Edge) [][]gfx.Point {
	pair := func(edge Edge) [2]int { return [2]int{min(edge.From, edge.To), max(edge.From, edge.To)} }
	count, taken := map[[2]int]int{}, map[[2]int]int{}
	for _, edge := range edges {
		count[pair(edge)]++
	}
	routes := make([][]gfx.Point, len(edges))
	for i, edge := range edges {
		both := pair(edge)
		place := taken[both]
		taken[both]++
		from, to := nodes[edge.From].Bounds, nodes[edge.To].Bounds
		if edge.From == edge.To {
			routes[i] = loop(from, place)
			continue
		}
		bend := (float32(place) - float32(count[both]-1)/2) * bow
		if edge.From > edge.To {
			bend = -bend // the same side for lines both ways
		}
		routes[i] = straight(from, to, bend)
	}
	return routes
}

func center(r gfx.Rect) gfx.Point { return gfx.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2} }

// toward is the point that is far from a on the way to b.
func toward(a, b gfx.Point, distance float32) gfx.Point {
	length := max(far(a, b), 0.001)
	return gfx.Point{X: a.X + (b.X-a.X)/length*distance, Y: a.Y + (b.Y-a.Y)/length*distance}
}

func straight(from, to gfx.Rect, bend float32) []gfx.Point {
	a, b := center(from), center(to)
	if far(a, b) < 1 {
		return []gfx.Point{a, b}
	}
	across := toward(gfx.Point{}, gfx.Point{X: -(b.Y - a.Y), Y: b.X - a.X}, bend)
	middle := gfx.Point{X: (a.X+b.X)/2 + across.X, Y: (a.Y+b.Y)/2 + across.Y}
	start, end := toward(a, middle, from.Width/2), toward(b, middle, to.Width/2+1)
	if bend == 0 {
		return []gfx.Point{start, end}
	}
	return curve(start, gfx.Point{X: 2*middle.X - (start.X+end.X)/2, Y: 2*middle.Y - (start.Y+end.Y)/2}, end)
}

func loop(box gfx.Rect, place int) []gfx.Point {
	at, out := center(box), box.Width/2
	size := out*2 + float32(place)*bow/2
	left, right := gfx.Point{X: at.X - size, Y: at.Y - size*1.6}, gfx.Point{X: at.X + size, Y: at.Y - size*1.6}
	start, end := toward(at, left, out), toward(at, right, out+1)
	points := make([]gfx.Point, 17)
	for i := range points {
		t := float32(i) / float32(len(points)-1)
		u := 1 - t
		point := func(a, b, c, d float32) float32 { return u*u*u*a + 3*u*u*t*b + 3*u*t*t*c + t*t*t*d }
		points[i] = gfx.Point{X: point(start.X, left.X, right.X, end.X), Y: point(start.Y, left.Y, right.Y, end.Y)}
	}
	return points
}

func curve(a, over, b gfx.Point) []gfx.Point {
	points := make([]gfx.Point, 13)
	for i := range points {
		t := float32(i) / float32(len(points)-1)
		u := 1 - t
		points[i] = gfx.Point{X: u*u*a.X + 2*u*t*over.X + t*t*b.X, Y: u*u*a.Y + 2*u*t*over.Y + t*t*b.Y}
	}
	return points
}

// beside is how far a point is from a piece of a line.
func beside(at, a, b gfx.Point) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	if length := dx*dx + dy*dy; length > 0 {
		share := min(max(((at.X-a.X)*dx+(at.Y-a.Y)*dy)/length, 0), 1)
		a = gfx.Point{X: a.X + dx*share, Y: a.Y + dy*share}
	}
	return far(at, a)
}

// ArrowHead is the tip, and the two corners behind it, of the arrow at the end of a line.
func ArrowHead(points []gfx.Point, size float32) [3]gfx.Point {
	tip := points[len(points)-1]
	from := points[0]
	for i := len(points) - 2; i >= 0; i-- { // a short piece of a curve points the wrong way
		if from = points[i]; far(from, tip) >= size {
			break
		}
	}
	back := toward(tip, from, size)
	side := toward(gfx.Point{}, gfx.Point{X: -(tip.Y - back.Y), Y: tip.X - back.X}, size*0.45)
	return [3]gfx.Point{tip, {X: back.X + side.X, Y: back.Y + side.Y}, {X: back.X - side.X, Y: back.Y - side.Y}}
}

// seen reports whether part of a line is in view.
func (d *Diagram) seen(points []gfx.Point) bool {
	low, high := points[0], points[0]
	for _, p := range points {
		low, high = gfx.Point{X: min(low.X, p.X), Y: min(low.Y, p.Y)}, gfx.Point{X: max(high.X, p.X), Y: max(high.Y, p.Y)}
	}
	return d.inView(gfx.Rect{X: low.X, Y: low.Y, Width: high.X - low.X, Height: high.Y - low.Y})
}

func (d *Diagram) drawStraight(context *ui.DrawContext, points []gfx.Point, edge Edge, color gfx.Color, width float32, marked bool) {
	zoom, origin := d.Zoom(), context.Rect
	head := ArrowHead(points, arrow+width)
	line := append([]gfx.Point(nil), points...)
	line[len(line)-1] = gfx.Point{X: (head[1].X + head[2].X) / 2, Y: (head[1].Y + head[2].Y) / 2} // no blunt end over the tip
	commands := func(points []gfx.Point) []gfx.PathCommand {
		commands := make([]gfx.PathCommand, len(points))
		for i, point := range points {
			if commands[i] = gfx.LineTo(point.X*zoom, point.Y*zoom); i == 0 {
				commands[i] = gfx.MoveTo(point.X*zoom, point.Y*zoom)
			}
		}
		return commands
	}
	context.Canvas.DrawPath(gfx.NewPath(origin.Width, origin.Height, commands(line)...), origin,
		gfx.PathStyle{Stroke: color, StrokeWidth: max(width*zoom, 1), Dashed: edge.Dashed, Join: gfx.JoinRound})
	context.Canvas.DrawPath(gfx.NewPath(origin.Width, origin.Height, append(commands(head[:]), gfx.ClosePath())...), origin, gfx.PathStyle{Fill: color})
	if edge.Label == "" || zoom < 0.4 {
		return
	}
	style := gfx.TextStyle{Size: labelSize * zoom, Color: d.spec.LabelColor}
	if marked {
		style.Color = d.spec.ChosenColor
	}
	at := Along(points, 0.5)
	half, height := context.Canvas.TextWidthStyle(edge.Label, style)/2+2*zoom, 14*zoom
	box := gfx.Rect{X: origin.X + at.X*zoom - half, Y: origin.Y + at.Y*zoom - height/2, Width: 2 * half, Height: height}
	if d.spec.TurnLabels {
		middle := gfx.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
		context.Canvas.BeginPose(gfx.ID{}, 0, gfx.Pose{Rotate: Slope(points)}, gfx.Motion{}, middle)
		defer context.Canvas.EndPose()
	}
	context.Canvas.Rounded(box, 2*zoom, d.spec.BadgeFill.WithAlpha(d.spec.BadgeFill.Alpha*0.88))
	context.Canvas.LabelCenter(edge.Label, box, style)
}

// Slope is the angle of a line in its middle, clockwise in radians, turned over where a
// text along it would stand on its head: that of a label with Spec.TurnLabels.
func Slope(points []gfx.Point) float32 {
	a, b := Along(points, 0.45), Along(points, 0.55)
	angle := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X))
	switch {
	case angle > math.Pi/2:
		angle -= math.Pi
	case angle < -math.Pi/2:
		angle += math.Pi
	}
	return float32(angle)
}

// Spread places round boxes as if they pushed each other away and lines pulled them together,
// which shows how they hang together when the lines have no common direction. Length is about
// that of a line. At has where boxes are before, and may be nil; those in fixed stay there.
// The same boxes and lines always have the same places, which can be left and above of zero
// when some are fixed.
func Spread(at []gfx.Point, sizes []gfx.Size, edges [][2]int, fixed []bool, length float32) []gfx.Point {
	count := len(sizes)
	x, y := make([]float64, count), make([]float64, count)
	isFixed := func(i int) bool { return i < len(fixed) && fixed[i] }
	for i := range count {
		if i < len(at) {
			x[i], y[i] = float64(at[i].X+sizes[i].Width/2), float64(at[i].Y+sizes[i].Height/2)
			continue
		}
		// Around the middle, each a little farther than the last.
		distance, angle := float64(length)*0.6*math.Sqrt(float64(i)), float64(i)*2.399963
		x[i], y[i] = distance*math.Cos(angle), distance*math.Sin(angle)
	}
	k := float64(length)
	reach, rounds := 3*k, 400
	if count > 300 {
		rounds = 160
	}
	dx, dy := make([]float64, count), make([]float64, count)
	var cells map[[2]int][]int
	for round := range rounds {
		cells = make(map[[2]int][]int, len(cells))
		cell := func(i int) [2]int { return [2]int{int(math.Floor(x[i] / reach)), int(math.Floor(y[i] / reach))} }
		middleX, middleY := 0.0, 0.0
		for i := range count {
			dx[i], dy[i] = 0, 0
			middleX, middleY = middleX+x[i]/float64(count), middleY+y[i]/float64(count)
			cells[cell(i)] = append(cells[cell(i)], i)
		}
		for i := range count {
			home := cell(i)
			for column := home[0] - 1; column <= home[0]+1; column++ {
				for row := home[1] - 1; row <= home[1]+1; row++ {
					for _, j := range cells[[2]int{column, row}] {
						if i == j {
							continue
						}
						awayX, awayY := x[i]-x[j], y[i]-y[j]
						distance := math.Hypot(awayX, awayY)
						if distance < 0.01 { // in the same place: apart by their number
							awayX, awayY, distance = float64(i-j), 1, 1
						}
						if distance < reach {
							push := k * k / (distance * distance)
							dx[i], dy[i] = dx[i]+awayX*push, dy[i]+awayY*push
						}
					}
				}
			}
			// A little toward the middle, or what is not joined would drift off.
			dx[i], dy[i] = dx[i]+(middleX-x[i])*0.06, dy[i]+(middleY-y[i])*0.06
		}
		for _, edge := range edges {
			a, b := edge[0], edge[1]
			if a == b {
				continue
			}
			pull := math.Hypot(x[a]-x[b], y[a]-y[b]) / k
			byX, byY := (x[b]-x[a])*pull, (y[b]-y[a])*pull
			dx[a], dy[a], dx[b], dy[b] = dx[a]+byX, dy[a]+byY, dx[b]-byX, dy[b]-byY
		}
		// The steps become smaller until all have found their place.
		most := k * 0.9 * math.Pow(1-float64(round)/float64(rounds), 1.5)
		for i := range count {
			if step := math.Hypot(dx[i], dy[i]); step > 0 && !isFixed(i) {
				share := min(step*0.2, most) / step
				x[i], y[i] = x[i]+dx[i]*share, y[i]+dy[i]*share
			}
		}
	}
	places := make([]gfx.Point, count)
	for i := range places {
		places[i] = gfx.Point{X: float32(x[i]) - sizes[i].Width/2, Y: float32(y[i]) - sizes[i].Height/2}
	}
	return places
}
