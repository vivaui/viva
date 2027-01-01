package plot

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestAxesHaveRoundMarks(t *testing.T) {
	for _, test := range []struct {
		low, high float64
		log       bool
		labels    []string
	}{
		{10, 69.8, false, []string{"0", "10", "20", "30", "40", "50", "60", "70"}},
		{-4, 1500, false, []string{"-300", "0", "300", "600", "900", "1,200", "1,500"}},
		{0, 0.3, false, []string{"0.00", "0.05", "0.10", "0.15", "0.20", "0.25", "0.30"}},
		{math.Inf(1), math.Inf(-1), false, []string{"0.0", "0.2", "0.4", "0.6", "0.8", "1.0"}},
		{12, 157, true, []string{"10", "100", "1,000"}},
		{math.Inf(1), math.Inf(-1), true, []string{"1", "10"}},
	} {
		if s := valueScale(test.low, test.high, test.log); !slices.Equal(s.labels, test.labels) {
			t.Errorf("%v to %v has %q, want %q", test.low, test.high, s.labels, test.labels)
		}
	}
	if s := valueScale(1, 1000, true); s.place(10) < 0.33 || s.place(10) > 0.34 {
		t.Errorf("10 is at %v between 1 and 1000", s.place(10))
	}
}

func TestATimeAxisIsMarkedAtWhatIsNew(t *testing.T) {
	at := func(text string) float64 {
		moment, err := time.ParseInLocation("2006-01-02 15:04", text, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return float64(moment.UnixMilli())
	}
	for _, test := range []struct {
		from, to string
		labels   []string
	}{
		{"2026-02-27 07:00", "2026-03-02 09:00", []string{"28", "Mar", "2"}},
		{"2026-03-01 22:30", "2026-03-02 02:10", []string{"23:00", "2", "01:00", "02:00"}},
		{"2025-11-20 00:00", "2026-02-10 00:00", []string{"Dec", "2026", "Feb"}},
		{"2019-05-01 00:00", "2026-05-01 00:00", []string{"2020", "2022", "2024", "2026"}},
	} {
		if s := timeScale(at(test.from), at(test.to), 4); !slices.Equal(s.labels, test.labels) {
			t.Errorf("%s to %s has %q, want %q", test.from, test.to, s.labels, test.labels)
		}
	}
	if s := timeScale(5, 5, 4); !(s.low < 5 && s.high > 5) {
		t.Errorf("one moment is between %v and %v", s.low, s.high)
	}
}

func TestASmoothLineStaysBetweenItsPoints(t *testing.T) {
	points := []gfx.Point{{X: 0, Y: 50}, {X: 10, Y: 0}, {X: 11, Y: 0}, {X: 40, Y: 80}}
	for i, command := range smooth(nil, points) {
		low, high := min(points[i].Y, points[i+1].Y)-0.01, max(points[i].Y, points[i+1].Y)+0.01
		for _, y := range []float32{command.Control1.Y, command.Control2.Y} {
			if y < low || y > high {
				t.Errorf("part %d goes to %v, outside of %v to %v", i, y, low, high)
			}
		}
	}
}

func TestALongLineIsThinnedOut(t *testing.T) {
	var points []gfx.Point
	for i := range 10_000 {
		points = append(points, gfx.Point{X: float32(i) / 100, Y: float32(i % 7)})
	}
	points[5005].Y = 99
	kept := thin(points, 100)
	if len(kept) > 400 || !slices.Contains(kept, points[5005]) || kept[0] != points[0] || kept[len(kept)-1] != points[9999] {
		t.Errorf("%d points are left, or one that counts is not among them", len(kept))
	}
}

// open shows a plot of 400 by 300.
func open(t *testing.T, p *Plot, spec *Spec) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: func() { p.View(*spec).Fill() }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 400, Height: 300}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	must(t, driver.Paint())
	return driver
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestHoveringFindsTheNearestPlace(t *testing.T) {
	var p Plot
	spec := Spec{Label: "p", Kind: Lines, Categories: []string{"a", "b", "c", "d"}, Series: []Series{
		{Name: "one", Points: []Point{{0, 1}, {1, 2}, {3, 4}}}, {Name: "two", Points: []Point{{0, 5}, {2, math.NaN()}}},
	}}
	driver := open(t, &p, &spec)
	must(t, driver.Move(60+320*0.6, 100)) // over c, which has no value
	if p.at != 3 && p.at != 1 {
		t.Errorf("%v is hovered", p.at)
	}
	must(t, driver.Move(70, 100))
	if p.at != 0 {
		t.Errorf("%v is hovered, want the first", p.at)
	}
	must(t, driver.Move(10, 290))
	if !math.IsNaN(p.at) {
		t.Errorf("%v is hovered from beside the plot", p.at)
	}
}

func TestAPressOnANameHidesItsSeries(t *testing.T) {
	var p Plot
	spec := Spec{Label: "p", Categories: []string{"a"}, Series: []Series{{Name: "small", Points: []Point{{0, 5}}}, {Name: "large", Points: []Point{{0, 5000}}}}}
	driver := open(t, &p, &spec)
	high := p.frame.up.high
	at := p.legend[1]
	must(t, driver.Click(at.X+5, at.Y+5))
	must(t, driver.Paint())
	if !p.Hidden(1) || p.Hidden(0) || p.frame.up.high >= high {
		t.Errorf("the axis goes to %v with the large series hidden", p.frame.up.high)
	}
	spec.Series[1].Name = "other"
	must(t, driver.Paint())
	if p.Hidden(1) {
		t.Error("another series is hidden from the start")
	}
}

func TestAPieIsSharedByWhatIsShown(t *testing.T) {
	var p Plot
	spec := Spec{Label: "p", Kind: Pie, Categories: []string{"a", "b", "c"}, Series: []Series{{Points: []Point{{0, 1}, {1, 3}, {2, -2}}}}}
	driver := open(t, &p, &spec)
	parts := p.slices()
	if len(parts) != 3 || math.Abs(parts[0].to-math.Pi/2) > 1e-9 || parts[2].to != parts[2].from {
		t.Errorf("the slices are %+v", parts)
	}
	must(t, driver.Move(200, 150+60)) // straight down, in b
	if p.slice != 2 {
		t.Errorf("slice %d is hovered", p.slice)
	}
	p.hidden[1] = true
	if parts = p.slices(); len(parts) != 2 || math.Abs(parts[0].to-2*math.Pi) > 1e-9 {
		t.Errorf("without b the slices are %+v", parts)
	}
}

func TestEveryKindOfPlotIsPainted(t *testing.T) {
	names := make([]string, 60)
	var points []Point
	for i := range names {
		names[i] = fmt.Sprint("name ", i)
		points = append(points, Point{float64(i), float64(i*i) - 20})
	}
	for kind := Bars; kind <= Pie; kind++ {
		for flags := range 16 {
			var p Plot
			spec := Spec{Label: "p", Kind: kind, Categories: names, Series: []Series{{Name: "one", Points: points}, {Name: "none"}},
				Time: flags&1 != 0, Log: flags&2 != 0, Values: flags&4 != 0, Step: flags&8 != 0, Smooth: true, Markers: true}
			must(t, open(t, &p, &spec).Move(200, 100))
		}
	}
}

func TestValuesAreWrittenAsTheCallerWants(t *testing.T) {
	var asked []float64
	format := func(value float64) string { asked = append(asked, value); return "much" }
	spec := Spec{Label: "p", Kind: Lines, Categories: []string{"a"}, Format: format, Series: []Series{{Name: "one", Points: []Point{{0, 0.6091368}}}}}
	var p Plot
	driver := open(t, &p, &spec)
	if !slices.Contains(asked, 0) || p.frame.up.labels[0] != "much" {
		t.Errorf("the axis has %q", p.frame.up.labels)
	}
	must(t, driver.Move(200, 100))
	must(t, driver.Paint())
	if !slices.Contains(asked, 0.6091368) {
		t.Error("what the pointer shows is written in another way")
	}
}

func TestACompactPlotGivesTheRoomToTheValues(t *testing.T) {
	spec := Spec{Label: "Load", Kind: Lines, Categories: []string{"a", "b"}, Series: []Series{{Name: "north", Points: []Point{{0, 1}, {1, 3}}}}}
	bounds := gfx.Rect{Width: 400, Height: 160}
	var canvas gfx.Canvas
	var usual, compact frame
	usual.fit(&canvas, &spec, []bool{false}, bounds)
	spec.Compact = true
	compact.fit(&canvas, &spec, []bool{false}, bounds)
	if compact.plot.X >= usual.plot.X || compact.plot.Width <= usual.plot.Width || compact.plot.Height <= usual.plot.Height {
		t.Errorf("compact is %v, usual %v", compact.plot, usual.plot)
	}
	if compact.plot.Y < bounds.Y+keyHeight {
		t.Errorf("the plot at %v is under the legend", compact.plot.Y)
	}
	for name, f := range map[string]*frame{"compact": &compact, "usual": &usual} {
		one := f.plot
		spec.Compact, f.legend = name == "compact", 3*legendLine
		f.fit(&canvas, &spec, []bool{false}, bounds)
		if f.plot.Height != one.Height-2*legendLine {
			t.Errorf("a legend of three lines leaves a %s plot %v of %v", name, f.plot.Height, one.Height)
		}
	}
}
