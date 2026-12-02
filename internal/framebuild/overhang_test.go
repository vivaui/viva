package framebuild

import (
	"fmt"
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

var overhangStyle = gfx.TextStyle{Size: 12, Mono: true, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}

func overhangRuns() []gfx.TextRun {
	return []gfx.TextRun{
		{Column: 0, Bytes: 2, Cells: 2, Color: overhangStyle.Color},
		{Column: 3, Bytes: 1, Cells: 1, Color: overhangStyle.Color},
	}
}

func buildLabels(t *testing.T, paint func(*gfx.Canvas)) []platform.TextLabel {
	t.Helper()
	var canvas gfx.Canvas
	paint(&canvas)
	builder := New(&canvas)
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	return append([]platform.TextLabel(nil), builder.Labels()...)
}

// A glyph wider than its cell reaches past the line's first and last column.
// The line's picture must therefore extend past the bounds the application gave
// it, and every glyph must still land where the line put it, whatever
// sub-pixel position and cell width the line has.
func TestGridLineMakesRoomForGlyphsOverhangingItsEnds(t *testing.T) {
	for _, bounds := range []gfx.Rect{
		{X: 20, Y: 10, Width: 70, Height: 14},
		{X: 20.4, Y: 10.3, Width: 69.7, Height: 14},
		{X: 19.6, Y: 10, Width: 65.5, Height: 14},
	} {
		for _, cell := range []float32{7, 8.5, 6.66} {
			t.Run(fmt.Sprintf("x=%v cell=%v", bounds.X, cell), func(t *testing.T) {
				runs := overhangRuns()
				labels := buildLabels(t, func(canvas *gfx.Canvas) {
					canvas.LabelRuns("abcd", bounds, overhangStyle, cell, runs)
				})
				if len(labels) != 1 {
					t.Fatalf("labels = %d, want 1", len(labels))
				}
				got := labels[0]
				// The picture covers the line's bounds with a cell to spare at both
				// ends, less the rounding of the edges to whole logical pixels.
				if got.X > bounds.X-cell+1 || got.X+got.Width < bounds.X+bounds.Width+cell-1 {
					t.Errorf("label spans [%v, %v], line [%v, %v] with a cell of %v", got.X, got.X+got.Width, bounds.X, bounds.X+bounds.Width, cell)
				}
				// Each run's glyphs sit where the line put them.
				if len(got.Runs) != len(runs) {
					t.Fatalf("runs = %d, want %d", len(got.Runs), len(runs))
				}
				for index, run := range got.Runs {
					want := bounds.X + float32(runs[index].Column)*cell
					at := got.X + got.OriginX + float32(run.Column)*cell
					if math.Abs(float64(at-want)) > 1e-3 {
						t.Errorf("run %d starts at %v, want %v", index, at, want)
					}
					if run.Bytes != runs[index].Bytes || run.Cells != runs[index].Cells || run.Color != runs[index].Color {
						t.Errorf("run %d changed beyond its column: %+v from %+v", index, run, runs[index])
					}
				}
				if got.Y != float32(RoundPosition(bounds.Y)) || got.Height != float32(RoundPixel(bounds.Height)) {
					t.Errorf("label moved vertically: y=%v height=%v for %+v", got.Y, got.Height, bounds)
				}
				// The application's runs are its own.
				if runs[0].Column != 0 || runs[1].Column != 3 {
					t.Errorf("the caller's runs were changed: %+v", runs)
				}
			})
		}
	}
}

// What the canvas clip leaves of the line is all that shows: a picture that
// reaches past the clip is cut to it, one that stays inside is not.
func TestGridLineOverhangIsCutByTheCanvasClip(t *testing.T) {
	bounds := gfx.Rect{X: 40, Y: 10, Width: 70, Height: 14}
	const cell = 7
	for _, test := range []struct {
		name string
		clip gfx.Rect
		cut  bool
	}{
		{"clip is the line", bounds, true},
		{"clip leaves a cell each side", gfx.Rect{X: bounds.X - cell - 1, Y: 0, Width: bounds.Width + 2*cell + 2, Height: 40}, false},
		{"clip leaves a cell on one side", gfx.Rect{X: bounds.X - cell - 1, Y: 0, Width: bounds.Width + cell, Height: 40}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			labels := buildLabels(t, func(canvas *gfx.Canvas) {
				canvas.Clip(test.clip)
				canvas.LabelRuns("abcd", bounds, overhangStyle, cell, overhangRuns())
				canvas.Unclip()
			})
			if len(labels) != 1 {
				t.Fatalf("labels = %d, want 1", len(labels))
			}
			if labels[0].Clipped != test.cut || (test.cut && labels[0].Clip != test.clip) {
				t.Errorf("clipped = %v clip = %+v, want clipped = %v to %+v", labels[0].Clipped, labels[0].Clip, test.cut, test.clip)
			}
		})
	}
}

// Only a grid line made of cells has glyphs that overhang a cell: other text
// and a warped line keep the box they were given.
func TestOnlyAGridLineIsWidened(t *testing.T) {
	bounds := gfx.Rect{X: 20.4, Y: 10, Width: 70, Height: 14}
	quad := gfx.Quad{Points: [4]gfx.Point{{X: 20, Y: 10}, {X: 90, Y: 12}, {X: 20, Y: 24}, {X: 90, Y: 26}}, Tint: [4]gfx.Color{overhangStyle.Color, overhangStyle.Color, overhangStyle.Color, overhangStyle.Color}}
	labels := buildLabels(t, func(canvas *gfx.Canvas) {
		canvas.Label("proportional", bounds, gfx.TextStyle{Size: 12, Color: overhangStyle.Color})
		canvas.LabelQuad("warped", bounds, quad, overhangStyle)
	})
	if len(labels) != 2 {
		t.Fatalf("labels = %d, want 2", len(labels))
	}
	for _, label := range labels {
		if label.X != 20 || label.Width != 70 || label.OriginX != RoundingRemainder(bounds.X) {
			t.Errorf("%q was widened: x=%v width=%v origin=%v", label.Value, label.X, label.Width, label.OriginX)
		}
	}
}

func terminalFrame(canvas *gfx.Canvas, rows int, runs []gfx.TextRun) {
	canvas.Reset()
	canvas.Clip(gfx.Rect{X: 0, Y: 0, Width: 800, Height: 800})
	for row := 0; row < rows; row++ {
		canvas.LabelRunsWithIdentity(gfx.TextIdentity{Owner: 1, Item: uint64(row + 1)}, "abcd", gfx.Rect{X: 10, Y: float32(row * 16), Width: 700, Height: 16}, overhangStyle, 7, runs)
	}
	canvas.Unclip()
}

// A terminal repaints every row each frame; widening the rows must not cost an
// allocation once the frame's scratch has grown to it.
func TestWideningGridLinesDoesNotAllocateInSteadyState(t *testing.T) {
	var canvas gfx.Canvas
	runs := overhangRuns()
	builder := New(&canvas)
	build := func() {
		terminalFrame(&canvas, 40, runs)
		if _, err := builder.Build(); err != nil {
			t.Fatal(err)
		}
	}
	build()
	build()
	if allocs := testing.AllocsPerRun(20, build); allocs > 0 {
		t.Errorf("building 40 grid rows allocated %v times, want none", allocs)
	}
}

func BenchmarkGridRows(b *testing.B) {
	var canvas gfx.Canvas
	runs := overhangRuns()
	builder := New(&canvas)
	terminalFrame(&canvas, 40, runs)
	if _, err := builder.Build(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		terminalFrame(&canvas, 40, runs)
		if _, err := builder.Build(); err != nil {
			b.Fatal(err)
		}
	}
}
