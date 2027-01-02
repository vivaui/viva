// Package plot is the opt-in page control for charts of measured values: lines, bars and
// slices of a whole. Each series has points of its own, over categories or over time, so
// readings that were not taken together can share a chart:
//
//	m.load.View(plot.Spec{
//		Label: "Load", Kind: plot.Lines, Time: true,
//		Series: []plot.Series{{Name: "north", Points: m.north}, {Name: "south", Points: m.south}},
//	}).Fill()
//
// Hovering shows the values at a place, and a press on a name in the legend hides its
// series. ui/chart has the area and bar charts of the design system for values that
// share their categories; this package is for data whose shape is not known beforehand.
//
// It is a separate package so an application that does not import it pays nothing for
// it. Keep a Plot in the model and do not copy it after it has been declared.
package plot

import (
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Kind is how the values are drawn.
type Kind uint8

const (
	Bars Kind = iota
	Lines
	// Pie shows the first series as shares of its sum, one slice for each category.
	Pie
)

// Point is a value at a place: the index of a category, or milliseconds since 1970 in
// UTC when Spec.Time is set. A NaN is not drawn and breaks a line.
type Point struct{ X, Y float64 }

// Series is a row of values. The points of a line are in the order of X.
type Series struct {
	Name   string
	Points []Point
}

// Spec declares a plot.
type Spec struct {
	Label      string
	Kind       Kind
	Categories []string
	Time       bool // X is a time and not a category
	Log        bool // the values are shown by their magnitude; those below zero are not
	Series     []Series
	// Smooth rounds lines and Step draws them as stairs, which wins over Smooth.
	Smooth, Step bool
	// Markers marks each point of a line. A point on its own is always marked.
	Markers bool
	// Compact is for a small chart: the legend is above it, the text is smaller, and the
	// axes take only the room their labels need.
	Compact bool
	// Values writes the values at the points, where there is room.
	Values bool
	// Format writes the values along the axis and beside the pointer, such as sizes with
	// their unit. They are FormatValue when nil.
	Format func(value float64) string
	// Colors are for the series, or for the slices, in turn; Palette when empty.
	Colors []gfx.Color
	// Text and Axis are the colors of the legend and the axes; the theme's when zero.
	Text, Axis, Line gfx.Color
}

// Palette is the default for Spec.Colors.
var Palette = []gfx.Color{
	gfx.RGB(80, 112, 221), gfx.RGB(182, 214, 52), gfx.RGB(80, 83, 114), gfx.RGB(255, 153, 77), gfx.RGB(12, 168, 223),
	gfx.RGB(255, 209, 10), gfx.RGB(251, 98, 139), gfx.RGB(120, 93, 176), gfx.RGB(63, 190, 149),
}

func (s *Spec) color(i int) gfx.Color { return s.Colors[i%len(s.Colors)] }

// names are what the legend lists: the series, or the slices of a pie.
func (s *Spec) names() []string {
	if s.Kind == Pie {
		return s.Categories
	}
	names := make([]string, len(s.Series))
	for i := range s.Series {
		names[i] = s.Series[i].Name
	}
	return names
}

// Plot is what the user hovers and has hidden.
type Plot struct {
	hidden   []bool // of the names of the legend
	pointer  gfx.Point
	over     bool
	at       float64 // the X that is hovered, NaN for none
	slice    int     // of a pie, counted from one
	spec     Spec
	names    []string
	legend   []gfx.Rect // where the names were painted
	below    float32    // where the legend starts
	frame    frame
	handlers ui.Handlers
	draw     func(*ui.DrawContext)
}

// View declares the plot. Give it a size.
func (p *Plot) View(spec Spec) ui.Box {
	theme := ui.PageTheme()
	if len(spec.Colors) == 0 {
		spec.Colors = Palette
	}
	if spec.Text == (gfx.Color{}) {
		spec.Text = theme.Foreground
	}
	if spec.Axis == (gfx.Color{}) {
		spec.Axis = theme.MutedForeground
	}
	if spec.Line == (gfx.Color{}) {
		spec.Line = theme.Border
	}
	p.spec = spec
	if names := spec.names(); !slices.Equal(names, p.names) {
		p.names, p.hidden, p.at, p.slice = slices.Clone(names), make([]bool, len(names)), math.NaN(), 0
	}
	if p.draw == nil {
		p.draw = p.paint
		p.handlers = ui.Handlers{Pointer: p.move, Key: p.key}
	}
	return ui.Control(spec.Label, &p.handlers).Draw(p.draw)
}

func (p *Plot) move(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerDown:
		for i, r := range p.legend {
			if contains(r, at) {
				p.hidden[i] = !p.hidden[i]
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		return gfx.EventResult{}
	case gfx.PointerMove:
		p.pointer, p.over = at, true
	case gfx.PointerExit:
		p.over, p.at, p.slice = false, math.NaN(), 0
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Repaint: true}
}

func contains(r gfx.Rect, at gfx.Point) bool {
	return at.X >= r.X && at.X < r.X+r.Width && at.Y >= r.Y && at.Y < r.Y+r.Height
}

// key moves what is hovered to the next value.
func (p *Plot) key(event gfx.KeyEvent) gfx.EventResult {
	step := map[gfx.Key]int{gfx.KeyLeft: -1, gfx.KeyRight: 1}[event.Key]
	if event.Release || step == 0 || p.spec.Kind == Pie || len(p.frame.places) == 0 {
		return gfx.EventResult{}
	}
	i, _ := slices.BinarySearch(p.frame.places, p.at)
	if math.IsNaN(p.at) {
		i = -step
	}
	p.over, p.at = false, p.frame.places[min(max(i+step, 0), len(p.frame.places)-1)]
	return gfx.EventResult{Handled: true, Repaint: true}
}

// Hidden reports whether the user hid the series or the slice i.
func (p *Plot) Hidden(i int) bool { return i < len(p.hidden) && p.hidden[i] }

const (
	axisSize  = 12 // of the text along the axes and in the legend
	valueSize = 11
	keyWidth  = 25 // of the sign before a name in the legend
	keyHeight = 14
)

// legendSizes are the text of the legend, the width of a sign, the radius of its ring and
// the gap between names.
func (s *Spec) legendSizes() (text, key, ring, gap float32) {
	if s.Compact {
		return 11, 13, 3.8, 10
	}
	return axisSize, keyWidth, 5.5, 8
}

func (p *Plot) paint(d *ui.DrawContext) {
	bounds := d.Rect
	// A pointer that leaves the window gives no event.
	if p.over && !d.State.Hovered && !d.State.Pressed {
		p.over, p.at, p.slice = false, math.NaN(), 0
	}
	if p.spec.Kind == Pie {
		p.paintLegend(d.Canvas, bounds)
		p.paintPie(d.Canvas, bounds)
		p.paintSliceTip(d, bounds)
		return
	}
	lines, _ := p.legendLines(d.Canvas, bounds)
	p.frame.legend = float32(len(lines)) * legendLine
	p.frame.fit(d.Canvas, &p.spec, p.hidden, bounds)
	if p.over {
		p.at = p.frame.nearest(p.pointer)
	}
	p.frame.paintAxes(d.Canvas, &p.spec)
	d.Canvas.Clip(p.frame.clip())
	if p.spec.Kind == Bars {
		p.paintBars(d.Canvas)
	} else {
		p.paintLines(d.Canvas)
	}
	d.Canvas.Unclip()
	if p.spec.Values {
		p.paintValues(d.Canvas)
	}
	p.paintLegend(d.Canvas, bounds)
	p.paintTip(d, bounds)
}

const (
	legendLine = keyHeight + 8 // the height of a line of the legend
	legendLead = 5             // between a sign and its name
)

// legendItem is a name in a line of the legend. Its place is that from the start of the line.
type legendItem struct {
	at    gfx.Rect
	index int
}

// legendLines are the names in as many lines as they take, and the widths of these. What
// would take more than a third of the plot is left out.
func (p *Plot) legendLines(canvas *gfx.Canvas, bounds gfx.Rect) (lines [][]legendItem, widths []float32) {
	textSize, keyWidth, _, gap := p.spec.legendSizes()
	for i, name := range p.names {
		width := keyWidth + legendLead + canvas.TextWidth(name, textSize)
		last := len(lines) - 1
		if last < 0 || widths[last]+gap+width > bounds.Width-10 {
			lines, widths = append(lines, nil), append(widths, -gap)
			last++
		}
		lines[last] = append(lines[last], legendItem{gfx.Rect{X: widths[last] + gap, Width: width, Height: keyHeight}, i})
		widths[last] += gap + width
	}
	most := max(int(bounds.Height/3)/legendLine, 1)
	return lines[:min(len(lines), most)], widths
}

// paintLegend lists the names under the plot, or over a compact one.
func (p *Plot) paintLegend(canvas *gfx.Canvas, bounds gfx.Rect) {
	textSize, keyWidth, ring, _ := p.spec.legendSizes()
	lines, widths := p.legendLines(canvas, bounds)
	p.legend = append(p.legend[:0], make([]gfx.Rect, len(p.names))...)
	top := bounds.Y + bounds.Height - 5 - float32(len(lines))*legendLine + 8
	if p.spec.Compact && p.spec.Kind != Pie {
		top = bounds.Y + 1
	}
	p.below = top
	for n, line := range lines {
		left := bounds.X + (bounds.Width-widths[n])/2
		for _, item := range line {
			r := item.at
			r.X, r.Y = r.X+left, top+float32(n)*legendLine
			p.legend[item.index] = r
			color, text := p.spec.color(item.index), p.spec.Text
			if p.hidden[item.index] {
				color, text = p.spec.Line, p.spec.Axis.WithAlpha(p.spec.Axis.Alpha*0.5)
			}
			key := gfx.Rect{X: r.X, Y: r.Y, Width: keyWidth, Height: keyHeight}
			if p.spec.Kind == Lines {
				canvas.Fill(gfx.Rect{X: key.X, Y: key.Y + keyHeight/2 - 1, Width: keyWidth, Height: 2}, color)
				p.paintRing(canvas, gfx.Point{X: key.X + keyWidth/2, Y: key.Y + keyHeight/2}, ring, color)
			} else {
				canvas.Rounded(key, 4, color)
			}
			canvas.Label(p.names[item.index], gfx.Rect{X: r.X + keyWidth + legendLead, Y: r.Y - 1, Width: r.Width, Height: keyHeight + 2}, gfx.TextStyle{Size: textSize, Color: text})
		}
	}
}

// paintRing marks a point of a line.
func (p *Plot) paintRing(canvas *gfx.Canvas, at gfx.Point, radius float32, color gfx.Color) {
	disc := func(r float32, color gfx.Color) {
		canvas.Rounded(gfx.Rect{X: at.X - r, Y: at.Y - r, Width: 2 * r, Height: 2 * r}, r, color)
	}
	disc(radius, color)
	disc(radius-1.8, gfx.RGB(255, 255, 255))
}

// tipRow is a line of what hovering shows.
type tipRow struct {
	color       gfx.Color
	name, value string
}

const (
	tipSize = 14
	tipPad  = 10
	tipLine = 24
)

// paintRows shows rows beside the pointer, or beside a place that the keys chose.
func (p *Plot) paintRows(d *ui.DrawContext, bounds gfx.Rect, at gfx.Point, title string, rows []tipRow) {
	canvas, theme := d.Canvas, d.Theme
	width, height := float32(0), float32(len(rows)*tipLine)-5
	if title != "" {
		width, height = canvas.TextWidth(title, tipSize), height+tipLine
	}
	for _, row := range rows {
		width = max(width, 16+canvas.TextWidth(row.name, tipSize)+20+canvas.TextWidthWeight(row.value, tipSize, gfx.WeightSemibold))
	}
	width, height = width+2*tipPad+2, height+2*tipPad
	r := gfx.Rect{X: at.X + 20, Y: at.Y + 20, Width: width, Height: height}
	if r.X+width > bounds.X+bounds.Width {
		r.X = at.X - 20 - width
	}
	r.X = max(r.X, bounds.X)
	r.Y = max(min(r.Y, bounds.Y+bounds.Height-height), bounds.Y)
	canvas.Elevate(r, 4, gfx.ShadowMD)
	canvas.RoundedBorder(r, 4, 1, theme.Border, theme.Popover)
	line := gfx.Rect{X: r.X + tipPad + 1, Y: r.Y + tipPad, Width: width - 2*tipPad - 2, Height: tipLine - 5}
	quiet := gfx.TextStyle{Size: tipSize, Color: theme.MutedForeground}
	if title != "" {
		canvas.Label(title, line, quiet)
		line.Y += tipLine
	}
	for _, row := range rows {
		canvas.Rounded(gfx.Rect{X: line.X, Y: line.Y + line.Height/2 - 5, Width: 10, Height: 10}, 5, row.color)
		name := line
		name.X, name.Width = name.X+16, name.Width-16
		canvas.Label(row.name, name, quiet)
		canvas.LabelAligned(row.value, line, gfx.TextStyle{Size: tipSize, Weight: gfx.WeightSemibold, Color: theme.PopoverForeground}, gfx.AlignEnd)
		line.Y += tipLine
	}
}
