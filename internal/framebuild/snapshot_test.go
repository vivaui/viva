package framebuild

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// A tiny label may be a slice of a document. An identical row in a fresh
// snapshot should release the old snapshot without publishing new pixels.
func TestEqualLabelsReleasePreviousText(t *testing.T) {
	for _, tc := range []struct {
		name              string
		grid, shape, keep bool
	}{
		{"plain", false, false, false},
		{"plain and shapes", false, true, false},
		{"retained", false, true, true},
		{"grid", true, false, false},
		{"grid and shapes", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvas gfx.Canvas
			canvas.KeepPrevious(tc.keep)
			builder := New(&canvas)
			bounds := gfx.Rect{Width: 60, Height: 20}
			draw := func(value string) {
				canvas.Reset()
				if tc.shape {
					canvas.Fill(bounds, gfx.RGB(0, 0, 0))
				}
				if tc.grid {
					canvas.LabelRuns(value, bounds, overhangStyle, 7, overhangRuns())
				} else {
					canvas.Label(value, bounds, gfx.TextStyle{Size: 14, Color: gfx.RGB(1, 2, 3)})
				}
			}
			old := strings.Repeat("a", 1<<20) + "abcd"
			value := old[len(old)-4:]
			draw(value)
			if _, err := builder.Build(); err != nil {
				t.Fatal(err)
			}
			draw(strings.Clone(value))
			frame, err := builder.Build()
			if err != nil || frame.TextLabels != nil {
				t.Fatalf("equal label republished, err=%v", err)
			}
			for where, got := range map[string]string{"source": builder.lastTexts[0].Value, "clip": builder.clippedTexts[0].Value, "label": builder.Labels()[0].Value} {
				if got != value || unsafe.StringData(got) == unsafe.StringData(value) {
					t.Errorf("%s retained a slice of the previous snapshot", where)
				}
			}
		})
	}
}

func TestGridGlyphMemoOwnsTextAcrossPromotion(t *testing.T) {
	var canvas gfx.Canvas
	b := New(&canvas)
	draw := func(value string) string {
		canvas.Reset()
		canvas.LabelRuns(value, gfx.Rect{Width: 60, Height: 20}, overhangStyle, 7, []gfx.TextRun{{Bytes: int32(len(value)), Cells: 3, Color: overhangStyle.Color}})
		if _, err := b.Build(); err != nil {
			t.Fatal(err)
		}
		return b.Labels()[0].Value
	}
	first := strings.Clone("┌─┐")
	if got := draw(first); got != "   " {
		t.Fatalf("cell text %q", got)
	}
	other := strings.Clone(first)
	if got := draw(other); got != "   " {
		t.Fatalf("lost glyph substitution on refresh: %q", got)
	}
	check := func() {
		t.Helper()
		for key := range b.cellReplace.current {
			if unsafe.StringData(key.value) == unsafe.StringData(first) || unsafe.StringData(key.value) == unsafe.StringData(other) {
				t.Fatal("grid memo kept the caller's substring")
			}
		}
	}
	check()
	b.cellReplace.previous, b.cellReplace.current = b.cellReplace.current, nil
	draw("xyz")
	draw(other)
	check()
}
