package plot

import (
	"math"
	"strconv"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (p *Plot) shown(each func(i int, series *Series)) {
	for i := range p.spec.Series {
		if !p.hidden[i] {
			each(i, &p.spec.Series[i])
		}
	}
}

// bars are how wide a bar is and how far apart the bars of a category start.
func (p *Plot) bars() (width, pitch float32, count int) {
	p.shown(func(int, *Series) { count++ })
	const gap = 0.1 // between two bars, of a bar
	room := max(35-4*float32(count), 15) / 100
	width = p.frame.band * (1 - room) / (float32(count) + float32(count-1)*gap)
	return width, width * (1 + gap), count
}

func (p *Plot) paintBars(canvas *gfx.Canvas) {
	f := &p.frame
	width, pitch, count := p.bars()
	base := f.plot.Y + f.plot.Height
	if !f.up.log {
		base = f.y(0)
	}
	n := 0
	p.shown(func(i int, series *Series) {
		offset := pitch*float32(n) - (pitch*float32(count-1)+width)/2
		n++
		// Bars that share a pixel are painted once, as far as the longest of them.
		column, top, bottom := float32(math.NaN()), base, base
		paint := func(lit bool) {
			if top != bottom {
				color := p.spec.color(i)
				if lit {
					color = color.Mix(gfx.RGB(255, 255, 255), 0.12)
				}
				canvas.Fill(gfx.Rect{X: column, Y: top, Width: max(width, 1), Height: bottom - top}, color)
			}
			top, bottom = base, base
		}
		for _, point := range series.Points {
			if math.IsNaN(point.Y) || math.IsNaN(point.X) || f.up.log && point.Y <= 0 {
				continue
			}
			x, y := f.x(point.X)+offset, f.y(point.Y)
			if width < 1 {
				x = float32(math.Floor(float64(x)))
			}
			if x != column {
				paint(false)
				column = x
			}
			top, bottom = min(top, y), max(bottom, y)
			if point.X == p.at {
				paint(true)
			}
		}
		paint(false)
	})
}

func (p *Plot) paintLines(canvas *gfx.Canvas) {
	p.shown(func(i int, series *Series) {
		var run []gfx.Point
		color := p.spec.color(i)
		finish := func() {
			if len(run) > 1 {
				p.paintLine(canvas, thin(run, p.frame.plot.Width), color)
			}
			if p.spec.Markers || len(run) == 1 {
				for _, at := range run {
					p.paintRing(canvas, at, 3.8, color)
				}
			}
			run = run[:0]
		}
		hovered := gfx.Point{X: -1}
		for _, point := range series.Points {
			if math.IsNaN(point.X) || math.IsNaN(point.Y) || p.frame.up.log && point.Y <= 0 {
				finish()
				continue
			}
			at := gfx.Point{X: p.frame.x(point.X), Y: p.frame.y(point.Y)}
			if point.X == p.at {
				hovered = at
			}
			run = append(run, at)
		}
		finish()
		if hovered.X >= 0 {
			p.paintRing(canvas, hovered, 4, color)
		}
	})
}

// thin leaves out points of a long line that the eye could not tell apart: of those in
// a column of pixels it keeps the first, the lowest, the highest and the last.
func thin(points []gfx.Point, width float32) []gfx.Point {
	if float32(len(points)) < 4*width {
		return points
	}
	var kept []gfx.Point
	for start := 0; start < len(points); {
		column := math.Floor(float64(points[start].X))
		end, low, high := start, start, start
		for ; end < len(points) && math.Floor(float64(points[end].X)) == column; end++ {
			if points[end].Y < points[low].Y {
				low = end
			}
			if points[end].Y > points[high].Y {
				high = end
			}
		}
		last := -1
		for _, i := range []int{start, min(low, high), max(low, high), end - 1} {
			if i != last {
				kept = append(kept, points[i])
			}
			last = i
		}
		start = end
	}
	return kept
}

func (p *Plot) paintLine(canvas *gfx.Canvas, points []gfx.Point, color gfx.Color) {
	r := p.frame.plot
	commands := make([]gfx.PathCommand, 0, 2*len(points))
	for i, at := range points {
		at.X, at.Y = at.X-r.X, at.Y-r.Y
		points[i] = at
		switch {
		case i == 0:
			commands = append(commands, gfx.MoveTo(at.X, at.Y))
		case p.spec.Step:
			commands = append(commands, gfx.LineTo(at.X, points[i-1].Y), gfx.LineTo(at.X, at.Y))
		case !p.spec.Smooth:
			commands = append(commands, gfx.LineTo(at.X, at.Y))
		}
	}
	if p.spec.Smooth && !p.spec.Step {
		commands = smooth(commands, points)
	}
	canvas.DrawPath(gfx.NewPath(r.Width, r.Height, commands...), r, gfx.PathStyle{Stroke: color, StrokeWidth: 2, Join: gfx.JoinRound, Cap: gfx.CapRound})
	for i := range points { // they are used once more for the marks
		points[i].X, points[i].Y = points[i].X+r.X, points[i].Y+r.Y
	}
}

// smooth curves through points without going higher or lower than the two it is between.
func smooth(commands []gfx.PathCommand, points []gfx.Point) []gfx.PathCommand {
	const strength = 0.5
	leaving := points[0] // the control point after the last point
	for i := 1; i < len(points); i++ {
		before, at := points[i-1], points[i]
		arriving, next := at, at
		if i+1 < len(points) {
			after := points[i+1]
			back := float32(math.Hypot(float64(at.X-before.X), float64(at.Y-before.Y)))
			ahead := float32(math.Hypot(float64(after.X-at.X), float64(after.Y-at.Y)))
			if back > 0 && ahead > 0 {
				share := ahead / (ahead + back) * strength
				next = within(gfx.Point{X: at.X + (after.X-before.X)*share, Y: at.Y + (after.Y-before.Y)*share}, at, after)
				// Both sides of a point stay on one line, or the curve would have a kink.
				arriving = within(gfx.Point{X: at.X - (next.X-at.X)*back/ahead, Y: at.Y - (next.Y-at.Y)*back/ahead}, before, at)
				next = gfx.Point{X: at.X + (at.X-arriving.X)*ahead/back, Y: at.Y + (at.Y-arriving.Y)*ahead/back}
			}
		}
		commands = append(commands, gfx.CubicTo(leaving.X, leaving.Y, arriving.X, arriving.Y, at.X, at.Y))
		leaving = next
	}
	return commands
}

func within(p, a, b gfx.Point) gfx.Point {
	return gfx.Point{X: min(max(p.X, min(a.X, b.X)), max(a.X, b.X)), Y: min(max(p.Y, min(a.Y, b.Y)), max(a.Y, b.Y))}
}

// paintValues writes the values over their points, leaving out those that would cover
// one that is there.
func (p *Plot) paintValues(canvas *gfx.Canvas) {
	f := &p.frame
	_, pitch, count := p.bars()
	style := gfx.TextStyle{Size: valueSize, Color: p.spec.Text}
	taken := map[[2]int]bool{} // of a raster of 8 by 8 pixels
	n := 0
	p.shown(func(_ int, series *Series) {
		offset := float32(0)
		if p.spec.Kind == Bars {
			offset = pitch*float32(n) - pitch*float32(count-1)/2
		}
		n++
		for _, point := range series.Points {
			if math.IsNaN(point.X) || math.IsNaN(point.Y) || f.up.log && point.Y <= 0 {
				continue
			}
			text := strconv.FormatFloat(point.Y, 'f', -1, 64)
			wide := canvas.TextWidth(text, valueSize)
			r := gfx.Rect{X: f.x(point.X) + offset - wide/2, Y: f.y(point.Y) - 18, Width: wide, Height: 14}
			if p.claim(taken, r) {
				canvas.LabelCenter(text, gfx.Rect{X: r.X - 4, Y: r.Y, Width: wide + 8, Height: 14}, style)
			}
		}
	})
}

// claim takes the room of r, and is false when some of it is taken.
func (p *Plot) claim(taken map[[2]int]bool, r gfx.Rect) bool {
	var cells [][2]int
	for x := int(r.X) / 8; x <= int(r.X+r.Width)/8; x++ {
		for y := int(r.Y+3) / 8; y <= int(r.Y+r.Height-3)/8; y++ {
			if taken[[2]int{x, y}] {
				return false
			}
			cells = append(cells, [2]int{x, y})
		}
	}
	for _, cell := range cells {
		taken[cell] = true
	}
	return true
}

// paintTip shows the values at the place that is hovered.
func (p *Plot) paintTip(d *ui.DrawContext, bounds gfx.Rect) {
	if math.IsNaN(p.at) || len(p.frame.places) == 0 {
		return
	}
	var rows []tipRow
	p.shown(func(i int, series *Series) {
		for _, point := range series.Points {
			if point.X == p.at && !math.IsNaN(point.Y) {
				format := p.spec.Format
				if format == nil {
					format = FormatValue
				}
				rows = append(rows, tipRow{p.spec.color(i), series.Name, format(point.Y)})
			}
		}
	})
	if len(rows) == 0 {
		return
	}
	f := &p.frame
	x := f.x(p.at)
	for y := f.plot.Y; y < f.plot.Y+f.plot.Height; y += 6 {
		d.Canvas.Fill(gfx.Rect{X: x - 0.5, Y: y, Width: 1, Height: min(4, f.plot.Y+f.plot.Height-y)}, p.spec.Axis.WithAlpha(p.spec.Axis.Alpha*0.7))
	}
	title := ""
	if p.spec.Time {
		title = clock(p.at).Format("2006-01-02 15:04:05")
	} else if i := int(p.at); i < len(p.spec.Categories) {
		title = p.spec.Categories[i]
	}
	at := p.pointer
	if !p.over {
		at = gfx.Point{X: x, Y: f.plot.Y + f.plot.Height/3}
	}
	p.paintRows(d, bounds, at, title, rows)
}
