package plot

import (
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// slice is a part of a pie. Angles are in radians from the top, clockwise.
type slice struct {
	index    int
	from, to float64
	value    float64
}

func (s slice) middle() float64 { return (s.from + s.to) / 2 }

// slices shares the circle between the values above zero.
func (p *Plot) slices() []slice {
	if len(p.spec.Series) == 0 {
		return nil
	}
	sum := 0.0
	var parts []slice
	for _, point := range p.spec.Series[0].Points {
		if i := int(point.X); i < len(p.hidden) && !p.hidden[i] && !math.IsNaN(point.Y) {
			parts = append(parts, slice{index: i, value: point.Y})
			sum += max(point.Y, 0)
		}
	}
	at := 0.0
	for i := range parts {
		share := 1 / float64(len(parts)) // all alike when there is nothing to share
		if sum > 0 {
			share = max(parts[i].value, 0) / sum
		}
		parts[i].from, parts[i].to = at, at+share*2*math.Pi
		at = parts[i].to
	}
	return parts
}

const (
	pieOuter, pieInner = 0.6, 0.3 // of half the shorter side
	pieLift            = 5        // how much further a hovered slice reaches
	lineOut, lineAlong = 15, 30   // of the line from a slice to its name
)

func pieShape(bounds gfx.Rect) (center gfx.Point, outer, inner float64) {
	half := float64(min(bounds.Width, bounds.Height)) / 2
	return gfx.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}, half * pieOuter, half * pieInner
}

func onCircle(center gfx.Point, radius, angle float64) gfx.Point {
	return gfx.Point{X: center.X + float32(radius*math.Sin(angle)), Y: center.Y - float32(radius*math.Cos(angle))}
}

func (p *Plot) paintPie(canvas *gfx.Canvas, bounds gfx.Rect) {
	center, outer, inner := pieShape(bounds)
	parts := p.slices()
	if p.over {
		p.slice = 0
		x, y := float64(p.pointer.X-center.X), float64(center.Y-p.pointer.Y)
		angle := math.Mod(math.Atan2(x, y)+2*math.Pi, 2*math.Pi)
		if r := math.Hypot(x, y); r >= inner && r <= outer {
			for i, part := range parts {
				if part.from <= angle && angle < part.to {
					p.slice = i + 1
				}
			}
		}
	}
	for i, part := range parts {
		if part.to <= part.from {
			continue
		}
		color, reach := p.spec.color(part.index), outer
		if p.slice == i+1 {
			color, reach = color.Mix(gfx.RGB(255, 255, 255), 0.12), outer+pieLift
		}
		canvas.DrawPath(sector(center, bounds, reach, inner, part.from, part.to), bounds, gfx.PathStyle{Fill: color})
	}
	p.paintNames(canvas, bounds, parts, center, outer)
}

// sector is the shape of a slice within bounds.
func sector(center gfx.Point, bounds gfx.Rect, outer, inner, from, to float64) gfx.Path {
	center.X, center.Y = center.X-bounds.X, center.Y-bounds.Y
	start := onCircle(center, outer, from)
	commands := []gfx.PathCommand{gfx.MoveTo(start.X, start.Y)}
	arc := func(radius, from, to float64) {
		steps := math.Ceil(math.Abs(to-from) / (math.Pi / 2))
		turn := (to - from) / steps
		// The control points of the cubic curve that is closest to an arc.
		reach := radius * 4 / 3 * math.Tan(turn/4)
		for range int(steps) {
			a, b := onCircle(center, radius, from), onCircle(center, radius, from+turn)
			sa, ca := math.Sincos(from)
			sb, cb := math.Sincos(from + turn)
			commands = append(commands, gfx.CubicTo(
				a.X+float32(reach*ca), a.Y+float32(reach*sa), b.X-float32(reach*cb), b.Y-float32(reach*sb), b.X, b.Y))
			from += turn
		}
	}
	arc(outer, from, to)
	back := onCircle(center, inner, to)
	commands = append(commands, gfx.LineTo(back.X, back.Y))
	arc(inner, to, from)
	return gfx.NewPath(bounds.Width, bounds.Height, append(commands, gfx.ClosePath())...)
}

// paintNames writes the names beside the slices, moved apart where slices are thin.
func (p *Plot) paintNames(canvas *gfx.Canvas, bounds gfx.Rect, parts []slice, center gfx.Point, outer float64) {
	const height = 14
	for _, right := range []bool{true, false} {
		var side []slice
		for _, part := range parts {
			if (part.middle() < math.Pi) == right {
				side = append(side, part)
			}
		}
		if !right {
			slices.Reverse(side) // from the top down
		}
		rows := make([]float32, len(side))
		for i, part := range side {
			rows[i] = onCircle(center, outer+lineOut, part.middle()).Y
			if i > 0 {
				rows[i] = max(rows[i], rows[i-1]+height)
			}
		}
		floor := p.below - height
		for i := len(rows) - 1; i >= 0; i-- {
			rows[i] = min(rows[i], floor)
			floor = rows[i] - height
		}
		for i, part := range side {
			if rows[i] < bounds.Y {
				continue // there is no room for all of them
			}
			color := p.spec.color(part.index)
			edge, bend := onCircle(center, outer, part.middle()), onCircle(center, outer+lineOut, part.middle())
			bend.Y = rows[i]
			end, text := bend.X+lineAlong, p.names[part.index]
			if p.spec.Values {
				text += ": " + FormatValue(part.value)
			}
			line, align := gfx.Rect{X: end + 5, Y: rows[i] - 8, Width: bounds.X + bounds.Width - end - 5, Height: 16}, gfx.AlignStart
			if !right {
				end = bend.X - lineAlong
				line, align = gfx.Rect{X: bounds.X, Y: rows[i] - 8, Width: end - 5 - bounds.X, Height: 16}, gfx.AlignEnd
			}
			local := func(at gfx.Point) (x, y float32) { return at.X - bounds.X, at.Y - bounds.Y }
			ex, ey := local(edge)
			bx, by := local(bend)
			canvas.DrawPath(gfx.NewPath(bounds.Width, bounds.Height, gfx.MoveTo(ex, ey), gfx.LineTo(bx, by), gfx.LineTo(end-bounds.X, by)), bounds, gfx.PathStyle{Stroke: color, StrokeWidth: 1, Join: gfx.JoinRound})
			canvas.LabelAligned(text, line, gfx.TextStyle{Size: valueSize, Color: p.spec.Text}, align)
		}
	}
}

func (p *Plot) paintSliceTip(d *ui.DrawContext, bounds gfx.Rect) {
	if parts := p.slices(); p.slice > 0 && p.slice <= len(parts) {
		part := parts[p.slice-1]
		p.paintRows(d, bounds, p.pointer, "", []tipRow{{p.spec.color(part.index), p.names[part.index], FormatValue(part.value)}})
	}
}
