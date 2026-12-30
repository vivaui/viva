package windows

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

// Include the window's text merge, which an offscreen renderer bypasses.
func BenchmarkWindowSuffixChange(b *testing.B) {
	const n = 4000
	state := dynamicTextState(n, 0)
	rs := make([]render.Rectangle, n+1)
	rs[n].Radius = 1
	b.ReportAllocs()
	for b.Loop() {
		for _, size := range [...]int{n + 1, n} {
			f := platform.Frame{Rectangles: rs[:size], Update: render.Update{First: n, Count: size - n, Shrink: size == n}}
			merged, dirty, err := state.prepareFrame(f, false)
			if err != nil || !dirty || len(merged.Rectangles) != size {
				b.Fatalf("size %d: %v", size, err)
			}
		}
	}
}

func TestWindowSuffixPreservesNativeOverlay(t *testing.T) {
	for _, active := range []bool{false, true} {
		state := dynamicTextState(3, 0)
		state.textRectangles[0].Radius = 3
		if active {
			editor := testTextInput("sample", 10)
			if _, _, err := state.prepareFrame(platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: &editor}}, false); err != nil {
				t.Fatal(err)
			}
		}
		rs := make([]render.Rectangle, 6)
		rs[0].Radius = 3
		for _, n := range []int{6, 4, 5, 2, 0, 3} {
			old := state.baseRectangleCount
			first := min(n, old)
			for i := first; i < n; i++ {
				rs[i].Radius = float32(i + 3)
			}
			f := platform.Frame{Rectangles: rs[:n], Update: render.Update{First: first, Count: n - first, Shrink: n < old}}
			out, dirty, err := state.prepareFrame(f, false)
			if err != nil || !dirty || out.Update.Rebuild || out.Update.First != first || out.Update.Count != len(out.Rectangles)-first || out.Update.Shrink != (n < old) {
				t.Fatalf("active=%t %d->%d: %+v %v", active, old, n, out.Update, err)
			}
			for i := 0; i < n; i++ {
				if out.Rectangles[i] != rs[i] {
					t.Fatalf("lost rectangle %d", i)
				}
			}
			if active && (len(out.Rectangles) != n+textRectangleCount || len(out.TextLabels) != 1 || out.TextLabels[0].Value != "sample" || int(out.TextLabels[0].ShapesBefore) != len(out.Rectangles)) {
				t.Fatalf("overlay lost at %d", n)
			}
		}
	}
}

func TestWindowRejectsMissingSuffix(t *testing.T) {
	s := dynamicTextState(3, 0)
	for _, u := range []render.Update{{First: 1, Count: 1}, {First: 0, Count: 1, Shrink: true}} {
		if _, _, err := s.prepareFrame(platform.Frame{Rectangles: make([]render.Rectangle, 2), Update: u}, false); err == nil || s.baseRectangleCount != 3 {
			t.Fatalf("accepted %+v", u)
		}
	}
}
