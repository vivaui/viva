package ui_test

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

var qualityMarks = []ui.SliderMark{{Value: 0, Label: "Low"}, {Value: 50, Label: "Medium"}, {Value: 100, Label: "High"}}

// The words of the marks are painted under the track, in order across it, and the
// slider is taller by the room they take.
func TestSliderMarksPaintTheirWordsAndMakeRoom(t *testing.T) {
	var s ui.SliderState
	var plain, marked ui.Box
	d := openPage(t, func() {
		ui.Column().Pad(8).Gap(8).Children(func() {
			plain = ui.Slider(&s).Width(300)
			marked = ui.Slider(&s).Width(300).Marks(qualityMarks)
		})
	})
	if marked.Rect().Height <= plain.Rect().Height {
		t.Fatalf("a slider with labelled marks is %v high, not above a plain one (%v)", marked.Rect().Height, plain.Rect().Height)
	}
	// The dots sit on the track at the values they mark: the first where the thumb's
	// center rests at the minimum, the last at the maximum, the middle one half way.
	// A dot is a ring 8 across; the thumb's inside is 8 across too, so a center the thumb shares
	// with the first dot counts once, and only the marked slider's own band is read.
	var centers []float32
	r := marked.Rect()
	for _, primitive := range d.driver.Snapshot().Primitives {
		if primitive.Radius == 4 && primitive.Bounds.Width == 8 && primitive.Bounds.Y >= r.Y && primitive.Bounds.Y < r.Y+r.Height {
			if center := primitive.Bounds.X + 4; !slices.Contains(centers, center) {
				centers = append(centers, center)
			}
		}
	}
	half := float32(style.SliderThumbExtent) / 2
	want := []float32{r.X + half, r.X + r.Width/2, r.X + r.Width - half}
	if len(centers) != 3 {
		t.Fatalf("dots = %v, want one for each of the 3 marks", centers)
	}
	for i := range want {
		if centers[i] < want[i]-0.5 || centers[i] > want[i]+0.5 {
			t.Fatalf("dot %d is at %v, want %v", i, centers[i], want[i])
		}
	}
	at := map[string]float32{}
	for _, text := range d.driver.Snapshot().Texts {
		at[text.Value] = text.Bounds.X
	}
	if !(at["Low"] < at["Medium"] && at["Medium"] < at["High"]) {
		t.Fatalf("label origins %v, %v, %v are not in order across the track", at["Low"], at["Medium"], at["High"])
	}
}

// Marks do not move the thumb's travel: a press at the far end still takes the
// maximum.
func TestSliderWithMarksStillTakesThePointer(t *testing.T) {
	var s ui.SliderState
	var box ui.Box
	d := openPage(t, func() {
		ui.Column().Pad(8).Children(func() {
			box = ui.Slider(&s).Width(300).Marks(qualityMarks).Label("Quality")
		})
	})
	r := box.Rect()
	if err := d.driver.Click(r.X+r.Width-2, r.Y+8); err != nil {
		t.Fatal(err)
	}
	if s.Value < 99 {
		t.Fatalf("value = %v after a press at the far end of a marked slider, want 100", s.Value)
	}
}

func TestMarkedSliderRepaintsWithoutAllocating(t *testing.T) {
	var s, styled ui.SliderState
	look := &ui.SliderStyle{ThumbSize: 24, ActiveColor: ui.RGB(45, 80, 135)}
	d := openPage(t, func() {
		ui.Slider(&s).Width(300).Marks(qualityMarks)
		ui.Slider(&styled).Width(300).Marks(qualityMarks).SliderStyle(look).Opacity(0.75)
	})
	d.repaint()
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
	if look.ActiveColor.Alpha != 1 {
		t.Fatal("fading the slider changed the caller's style")
	}
}

func TestStyledSliderDragsFromTheEdgeOfItsThumb(t *testing.T) {
	s := ui.SliderState{Value: 25}
	look := &ui.SliderStyle{ThumbSize: 24}
	d := openPage(t, func() {
		ui.Slider(&s).Width(224).Step(1).Marks(qualityMarks).SliderStyle(look).Label("Quality")
	})
	hit := d.hit("Quality")
	if hit.Bounds.Height < 24 || hit.Role != gfx.RoleSlider || !hit.Focusable || hit.Range.Now != 25 {
		t.Fatalf("styled slider hit = %+v", hit)
	}
	// At 25% the thumb is centered 12 + 50 from the start. Grab it 10 off center.
	x, y := hit.Bounds.X+72, hit.Bounds.Y+12
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if s.Value != 25 {
		t.Fatalf("grabbing the thumb changed the value to %v", s.Value)
	}
	if err := d.driver.Move(x+50, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(x+50, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if s.Value != 50 || s.Dragging() {
		t.Fatalf("dragged a quarter of the track: value=%v dragging=%v", s.Value, s.Dragging())
	}
}

func TestStyledSliderCannotDragWithoutTravel(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, length := range []float32{24, 18} {
			s := ui.SliderState{Value: 75}
			look := &ui.SliderStyle{ThumbSize: 24}
			changed := false
			d := openPage(t, func() {
				box := ui.Slider(&s).SliderStyle(look).Label("Quality")
				if vertical {
					box.Vertical().Height(length).Width(24)
				} else {
					box.Width(length).Height(24)
				}
				if box.Changed() {
					changed = true
				}
			})
			x, y := center(d.hit("Quality").Bounds)
			if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if s.Dragging() || changed || s.Value != 75 {
				t.Errorf("vertical=%v length=%v: press without travel set dragging=%v changed=%v value=%v", vertical, length, s.Dragging(), changed, s.Value)
			}
			if err := d.driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
		}
	}
}
