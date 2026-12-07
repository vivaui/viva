package components

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func paintCheckboxFrame(canvas *gfx.Canvas, clock *frameClock, theme gfx.Theme, now time.Duration, checked bool) {
	clock.now = now
	canvas.BeginFrame()
	canvas.Reset()
	BeginCheckbox(canvas, theme, gfx.Item(1), gfx.Rect{X: 20, Y: 20}, checked).Paint()
	canvas.EndFrame()
}

// markExtent is how far the check mark's triangles reach across.
func markExtent(canvas *gfx.Canvas) float32 {
	least, greatest := float32(1e9), float32(-1e9)
	for _, triangle := range canvas.Triangles() {
		for _, point := range triangle.Points {
			least, greatest = min(least, point.X), max(greatest, point.X)
		}
	}
	if greatest < least {
		return 0
	}
	return greatest - least
}

// The check pops in rather than appearing: it grows from nothing, goes a little past its size
// and settles on it, and a resting box asks for no frames.
func TestCheckboxCheckPopsInAndOvershoots(t *testing.T) {
	theme := gfx.LightTheme()
	canvas, clock := newAnimatedCanvas()
	var resting gfx.Canvas
	BeginCheckbox(&resting, theme, gfx.Item(1), gfx.Rect{X: 20, Y: 20}, true).Paint()
	full := markExtent(&resting)

	paintCheckboxFrame(canvas, clock, theme, 0, false)
	if canvas.Animating() || markExtent(canvas) != 0 {
		t.Fatal("an unchecked resting box must show no mark and ask for no frames")
	}
	start := time.Second
	paintCheckboxFrame(canvas, clock, theme, start, true)
	paintCheckboxFrame(canvas, clock, theme, start+checkboxMotion.Duration/10, true)
	early := markExtent(canvas)
	if !canvas.Animating() || early <= 0 || early >= full {
		t.Fatalf("shortly after the click the check is %v across and animating=%v, want between 0 and %v", early, canvas.Animating(), full)
	}
	peak := float32(0)
	for step := 1; step <= 20; step++ {
		paintCheckboxFrame(canvas, clock, theme, start+checkboxMotion.Duration*time.Duration(step)/20, true)
		peak = max(peak, markExtent(canvas))
	}
	if peak <= full {
		t.Fatalf("the check never passed its size (%v of %v)", peak, full)
	}
	if got := markExtent(canvas); got < full-0.01 || got > full+0.01 {
		t.Fatalf("the check settled at %v, want %v", got, full)
	}
}

// The dot of a radio shrinks to a small dot as the option is picked, over time, and a radio
// at rest asks for no frames.
func TestRadioDotShrinksWhenPicked(t *testing.T) {
	theme := gfx.LightTheme()
	canvas, clock := newAnimatedCanvas()
	options := []RadioOption{{ID: gfx.Item(31), Label: "A"}, {ID: gfx.Item(32), Label: "B"}}
	frame := func(now time.Duration, selected gfx.ID) float32 {
		clock.now = now
		canvas.BeginFrame()
		canvas.Reset()
		BeginRadioGroup(canvas, theme, gfx.Rect{Width: 200}, options, selected).Paint()
		canvas.EndFrame()
		// The first option's disc is the third rectangle painted: line, surface, disc.
		return canvas.Rectangles()[2].Bounds.Width
	}
	rest := frame(0, gfx.Item(32))
	if canvas.Animating() {
		t.Fatal("a resting radio group must not request frames")
	}
	start := time.Second
	frame(start, gfx.Item(31))
	mid := frame(start+style300ms/4, gfx.Item(31))
	end := frame(start+2*style300ms, gfx.Item(31))
	if !(end < mid && mid < rest) {
		t.Fatalf("disc widths at rest %v, in flight %v, settled %v: want them to shrink", rest, mid, end)
	}
}

const style300ms = 300 * time.Millisecond
