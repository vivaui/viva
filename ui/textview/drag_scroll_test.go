package textview_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

const dragWidth, dragHeight, dragPad = 560, 180, 24

const narrowOutputWidth = 180

type dragOutput struct {
	output
	paints int
}

func openDragOutput(t *testing.T, line string, textWidth, areaWidth float32) *dragOutput {
	t.Helper()
	o := &dragOutput{output: output{t: t, lines: textview.Strings{line}}}
	var scrollArea ui.Box
	page := ui.NewPage(ui.PageConfig{View: func(c ui.C) {
		o.paints++
		ui.Column(c).Fill().Pad(dragPad).Children(func() {
			declareArea := func() {
				area := ui.Scroll(c).Fill().Sideways().AlwaysScrollbars().Follow(true)
				scrollArea = area
				if areaWidth > 0 {
					area.Width(areaWidth).MinWidth(areaWidth)
				}
				state := area.ScrollState()
				spec := textview.Spec{
					Label: "Output", Source: o.lines, PadX: 8,
					Font:      gfx.TextStyle{Size: 13, Color: gfx.RGB(0x20, 0x20, 0x20)},
					Selection: gfx.RGBA(0x40, 0x80, 0xff, 0.4),
				}
				area.Children(func() {
					if textWidth > 0 {
						ui.Column(c).Width(1800).MinHeight(state.Viewport).Children(func() {
							ui.Column(c).Width(textWidth).Clip().Children(func() {
								o.view.Declare(c, spec)
							})
						})
						return
					}
					cell, _ := c.Canvas().MonoCellSize(spec.Font.Size, spec.Font.MonoFace)
					o.view.Declare(c, spec).Width(float32(len(line))*cell + 24).MinHeight(state.Viewport)
				})
			}
			if areaWidth > 0 {
				ui.Column(c).Fill().Clip().Children(declareArea)
				return
			}
			declareArea()
		})
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: dragWidth, Height: dragHeight}), nil)
	o.must(err)
	t.Cleanup(driver.Close)
	o.driver = driver
	o.must(driver.Paint())
	if areaWidth > 0 {
		bounds := scrollArea.Rect()
		if bounds.X+bounds.Width <= dragWidth-dragPad {
			t.Fatalf("the scroll area is within its clip: %v", bounds)
		}
	}
	return o
}

func dragOutputLine() string {
	return "HEAD " + strings.Repeat("0123456789 ", 74) + " TAIL"
}

// A console that does not wrap puts the text in a sideways area of its own.
func TestDragScrollsLongLine(t *testing.T) {
	line := dragOutputLine()
	for _, test := range []struct {
		name      string
		fromEnd   bool
		stopEarly bool
		cancel    bool
	}{
		{name: "right"},
		{name: "left", fromEnd: true},
		{name: "release while moving", stopEarly: true},
		{name: "cancel while moving", stopEarly: true, cancel: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := openDragOutput(t, line, 0, 0)
			driver := o.driver

			start, edge := 0, float32(dragWidth-dragPad-1)
			if test.fromEnd {
				o.must(driver.Scroll(gfx.ScrollEvent{X: dragWidth / 2, Y: dragHeight / 2, DeltaX: 10000, Precise: true}))
				start, edge = len(line), dragPad+1
			}
			x, y := o.at(0, start)
			if x < dragPad || x >= dragWidth-dragPad {
				t.Fatalf("the drag starts outside the viewport at x=%v", x)
			}
			o.must(driver.Press(x, y, gfx.PointerButtonPrimary))
			o.must(driver.Move(edge, y))
			beforeX, _ := o.at(0, 0)
			before := len(o.view.Text())
			o.must(driver.Advance(500 * time.Millisecond))
			afterX, _ := o.at(0, 0)
			after := len(o.view.Text())
			if (test.fromEnd && afterX <= beforeX) || (!test.fromEnd && afterX >= beforeX) || after <= before {
				t.Fatalf("holding at the edge moved line start %v → %v and selected %d → %d bytes", beforeX, afterX, before, after)
			}

			switch {
			case test.cancel:
				o.must(driver.Cancel())
			case test.stopEarly:
				o.must(driver.Release(edge, y, gfx.PointerButtonPrimary))
			default:
				o.must(driver.Advance(20 * time.Second))
				if got := o.view.Text(); got != line {
					t.Fatalf("the held drag selected %d of %d bytes", len(got), len(line))
				}
			}
			lastX, _ := o.at(0, 0)
			lastPaint, selected := o.paints, o.view.Text()
			pending := 0
			if test.stopEarly {
				pending = 1 // a frame requested before the drag ended can still arrive
			}
			o.must(driver.Advance(time.Second))
			if x, _ := o.at(0, 0); x != lastX || o.view.Text() != selected || o.paints > lastPaint+pending {
				t.Fatalf("settled drag moved %v → %v, painted %d more times, and selected %d → %d bytes",
					lastX, x, o.paints-lastPaint, len(selected), len(o.view.Text()))
			}
			if !test.stopEarly {
				o.must(driver.Release(edge, y, gfx.PointerButtonPrimary))
			}
			if got := o.copyShortcut(); got != selected {
				t.Fatalf("Primary+C copied %d bytes, want the selected %d", len(got), len(selected))
			}
		})
	}
}

// Shift extends the selection at press time. The scroll area waits for a drag,
// even when the press or a small pointer move is right on its trigger band.
func TestShiftPressScrollsOnlyAfterDrag(t *testing.T) {
	o := openDragOutput(t, dragOutputLine(), 0, 0)
	x, y := o.at(0, 0)
	edge := float32(dragWidth - dragPad - 1)
	o.must(o.driver.Click(x, y))
	o.must(o.driver.KeyDown(gfx.KeyShiftLeft, ""))
	o.must(o.driver.Press(edge, y, gfx.PointerButtonPrimary))
	selected := o.view.Text()
	if selected == "" {
		t.Fatal("Shift with a press did not extend the selection")
	}
	for _, movement := range []float32{0, 1} {
		if movement > 0 {
			o.must(o.driver.Move(edge, y+movement))
		}
		paints := o.paints
		o.must(o.driver.Advance(500 * time.Millisecond))
		if left, _ := o.at(0, 0); left != x || o.view.Text() != selected || o.paints != paints {
			t.Fatalf("after moving %v pt, line start %v → %v, selection %d → %d bytes, extra paints %d",
				movement, x, left, len(selected), len(o.view.Text()), o.paints-paints)
		}
	}

	o.must(o.driver.Move(edge, y+4))
	o.must(o.driver.Move(edge, y)) // returning to the press point leaves the drag active
	before, _ := o.at(0, 0)
	selected = o.view.Text()
	o.must(o.driver.Advance(500 * time.Millisecond))
	if left, _ := o.at(0, 0); left >= before || len(o.view.Text()) <= len(selected) {
		t.Fatalf("after a drag, line start %v → %v and selection %d → %d bytes",
			before, left, len(selected), len(o.view.Text()))
	}
	o.must(o.driver.Release(edge, y, gfx.PointerButtonPrimary))
	o.must(o.driver.KeyUp(gfx.KeyShiftLeft, ""))
}

// An edge of the text or of its own clip can be far inside the scrollable viewport.
func TestDragInsideScrollViewport(t *testing.T) {
	const line = "Short line text"
	o := openDragOutput(t, line, narrowOutputWidth, 0)
	x, y := o.at(0, 0)
	at := float32(dragPad + narrowOutputWidth - 1)
	o.must(o.driver.Press(x, y, gfx.PointerButtonPrimary))
	o.must(o.driver.Move(at, y))
	paints := o.paints
	o.must(o.driver.Advance(time.Second))
	if left, _ := o.at(0, 0); left != x || o.paints != paints {
		t.Fatalf("dragging at x=%v inside the viewport moved the line from %v to %v and painted %d more times",
			at, x, left, o.paints-paints)
	}
	o.must(o.driver.Release(at, y, gfx.PointerButtonPrimary))
	if got := o.copyShortcut(); got != line {
		t.Fatalf("the ordinary drag copied %q, want %q", got, line)
	}
}

// An ancestor can cut the scroll area's box short. Holding at the visible edge
// still scrolls, even though the scroll area itself extends past the pointer.
func TestDragAtClippedScrollViewport(t *testing.T) {
	o := openDragOutput(t, dragOutputLine(), 0, dragWidth+100)
	x, y := o.at(0, 0)
	edge := float32(dragWidth - dragPad - 1)
	o.must(o.driver.Press(x, y, gfx.PointerButtonPrimary))
	o.must(o.driver.Move(edge, y))
	before, _ := o.at(0, 0)
	selected := len(o.view.Text())
	o.must(o.driver.Advance(500 * time.Millisecond))
	if left, _ := o.at(0, 0); left >= before || len(o.view.Text()) <= selected {
		t.Fatalf("holding at the visible edge moved the line from %v to %v and selected %d → %d bytes",
			before, left, selected, len(o.view.Text()))
	}
	o.must(o.driver.Release(edge, y, gfx.PointerButtonPrimary))
}
