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
			owned := builder.Labels()[0].Value
			if owned != value || unsafe.StringData(owned) == unsafe.StringData(value) {
				t.Fatal("initial renderer label borrowed its source")
			}
			next := strings.Clone(value)
			draw(next)
			frame, err := builder.Build()
			if err != nil || frame.TextLabels != nil {
				t.Fatalf("equal label republished, err=%v", err)
			}
			if unsafe.StringData(builder.Labels()[0].Value) != unsafe.StringData(owned) {
				t.Fatal("equal text replaced the renderer's independent copy")
			}
			for where, got := range map[string]string{"source": builder.lastTexts[0].Value, "clip": builder.clippedTexts[0].Value} {
				if got != value || unsafe.StringData(got) == unsafe.StringData(value) {
					t.Errorf("%s retained a slice of the previous snapshot", where)
				}
			}
			changed := strings.Clone("wxyz")
			draw(changed)
			frame, err = builder.Build()
			if err != nil || len(frame.TextLabels) != 1 {
				t.Fatalf("changed text was not sent, err=%v", err)
			}
			if got := frame.TextLabels[0].Value; got != changed || unsafe.StringData(got) == unsafe.StringData(changed) {
				t.Fatal("changed renderer label borrowed its source")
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

// A string that has moved to another slot is still the same immutable
// renderer input. A page of new labels must not grow a history of old pages.
func TestLabelTextReuseAndEviction(t *testing.T) {
	var memo labelTextMemo
	source := strings.Repeat("x", 1<<20)
	a := memo.own(source[:4])
	memo.own("another row")
	if got := memo.own(strings.Clone(a)); unsafe.StringData(got) != unsafe.StringData(a) || unsafe.StringData(got) == unsafe.StringData(source) {
		t.Fatal("reused label is not the original detached text")
	}
	for i := range 2 * labelTextEntries {
		value := source[:i+1]
		if got := memo.own(value); got != value || unsafe.StringData(got) == unsafe.StringData(source) {
			t.Fatalf("row %d borrowed its source or changed", i)
		}
		if len(memo.rows)+1 > labelTextEntries || memo.bytes > labelTextBytes {
			t.Fatal("label text exceeded its retention budget")
		}
	}
	if got := memo.own(source); got != source || unsafe.StringData(got) == unsafe.StringData(source) {
		t.Fatal("long label borrowed its source or changed")
	}
	bytes := len(memo.last)
	for key, value := range memo.rows {
		if unsafe.StringData(key) != unsafe.StringData(value) || unsafe.StringData(key) == unsafe.StringData(source) {
			t.Fatal("memo key did not share the detached text")
		}
		bytes += len(value)
	}
	if bytes != memo.bytes || bytes > labelTextBytes {
		t.Fatalf("retained %d bytes, accounted for %d", bytes, memo.bytes)
	}
}

// The renderer can still be showing a row after other rows have changed
// enough times to turn over the text memo.
func TestPublishedRowsSurviveLabelTurnover(t *testing.T) {
	var memo labelTextMemo
	var values [2 * labelTextEntries]string
	for i := range values {
		values[i] = strings.Repeat(string(rune('a'+i)), 24)
	}
	memo.own("heading")
	first := memo.own("original text")
	allocs := testing.AllocsPerRun(5, func() {
		for _, value := range values {
			if memo.own(value) != value {
				t.Fatal("changed a row while copying it")
			}
		}
	})
	if first != "original text" {
		t.Fatal("overwrote text still held by the renderer")
	}
	if allocs >= float64(len(values)) {
		t.Fatalf("copying %d short rows allocated once per row: %g allocations", len(values), allocs)
	}
}
