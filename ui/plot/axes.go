package plot

import (
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"
)

// frame is where the values are on screen.
type frame struct {
	plot   gfx.Rect
	across scale // of X; for categories a place is in the middle of its band
	up     scale
	places []float64 // every X there is, in order
	band   float32   // the room of a category, or of the nearest two times
	every  int       // category that is named under the axis
}

// The room for the axes and the legend.
const (
	roomLeft, roomRight = 60, 20
	roomTop, roomBottom = 20, 40
	roomValues          = 8 // more at the top for the values over the highest point
)

func (f *frame) fit(canvas *gfx.Canvas, spec *Spec, hidden []bool, bounds gfx.Rect) {
	top := float32(roomTop)
	if spec.Values {
		top += roomValues
	}
	f.plot = gfx.Rect{X: bounds.X + roomLeft, Y: bounds.Y + top, Width: max(bounds.Width-roomLeft-roomRight, 1), Height: max(bounds.Height-top-roomBottom, 1)}
	f.places = f.places[:0]
	low, high, first, last := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for i := range spec.Series {
		if hidden[i] {
			continue
		}
		for _, point := range spec.Series[i].Points {
			if math.IsNaN(point.X) || math.IsNaN(point.Y) {
				continue
			}
			f.places = append(f.places, point.X)
			first, last = min(first, point.X), max(last, point.X)
			if !spec.Log || point.Y > 0 {
				low, high = min(low, point.Y), max(high, point.Y)
			}
		}
	}
	slices.Sort(f.places)
	f.places = slices.Compact(f.places)
	f.up = valueScale(low, high, spec.Log)
	if !spec.Time {
		count := max(len(spec.Categories), 1)
		f.across = scale{low: -0.5, high: float64(count) - 0.5}
		f.band = f.plot.Width / float32(count)
		widest := float32(0)
		for i := 0; i < len(spec.Categories); i += 1 + len(spec.Categories)/40 {
			widest = max(widest, canvas.TextWidth(spec.Categories[i], axisSize))
		}
		f.every = 1 + int(widest*1.3/f.band)
		return
	}
	f.band = f.plot.Width
	if spec.Kind == Bars && len(f.places) > 1 { // half a bar more at each end
		near := last - first
		for i := 1; i < len(f.places); i++ {
			near = min(near, f.places[i]-f.places[i-1])
		}
		first, last = first-near/2, last+near/2
		f.band = max(float32(near/(last-first))*f.plot.Width, 1)
	}
	f.across = timeScale(first, last, max(int(f.plot.Width/110), 2))
}

func (f *frame) x(v float64) float32 { return f.plot.X + float32(f.across.place(v))*f.plot.Width }

func (f *frame) y(v float64) float32 {
	return f.plot.Y + f.plot.Height - float32(f.up.place(v))*f.plot.Height
}

// clip is the plot with room for a line along its edges.
func (f *frame) clip() gfx.Rect {
	r := f.plot
	r.X, r.Y, r.Width, r.Height = r.X-6, r.Y-6, r.Width+12, r.Height+12
	return r
}

// nearest is the X that is closest to the pointer, or NaN beside the plot.
func (f *frame) nearest(at gfx.Point) float64 {
	if !contains(f.plot, at) || len(f.places) == 0 {
		return math.NaN()
	}
	v := f.across.low + float64((at.X-f.plot.X)/f.plot.Width)*(f.across.high-f.across.low)
	i, _ := slices.BinarySearch(f.places, v)
	if i == len(f.places) || i > 0 && v-f.places[i-1] < f.places[i]-v {
		i--
	}
	return f.places[i]
}

func (f *frame) paintAxes(canvas *gfx.Canvas, spec *Spec) {
	style, r := gfx.TextStyle{Size: axisSize, Color: spec.Axis}, f.plot
	bottom := r.Y + r.Height
	for i, tick := range f.up.ticks {
		y := f.y(tick)
		canvas.Fill(gfx.Rect{X: r.X, Y: y - 0.5, Width: r.Width, Height: 1}, spec.Line)
		canvas.LabelAligned(f.up.labels[i], gfx.Rect{X: r.X - roomLeft, Y: y - 9, Width: roomLeft - 8, Height: 16}, style, gfx.AlignEnd)
	}
	axis := bottom
	if f.up.low < 0 && f.up.high >= 0 { // the axis is where zero is
		axis = f.y(0)
	}
	canvas.Fill(gfx.Rect{X: r.X, Y: axis - 0.5, Width: r.Width, Height: 1}, spec.Axis)
	name := func(x float32, text string) {
		canvas.LabelCenter(text, gfx.Rect{X: x - 100, Y: bottom + 5, Width: 200, Height: 16}, style)
	}
	if !spec.Time {
		for i := 0; i < len(spec.Categories); i += f.every {
			name(f.x(float64(i)), spec.Categories[i])
		}
		return
	}
	for i, tick := range f.across.ticks {
		x := f.x(tick)
		canvas.Fill(gfx.Rect{X: x - 0.5, Y: axis, Width: 1, Height: 5}, spec.Axis)
		name(x, f.across.labels[i])
	}
}
