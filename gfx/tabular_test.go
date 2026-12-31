package gfx

import "testing"

func TestReferenceTextEngineTabularNums(t *testing.T) {
	for _, tc := range []struct {
		name   string
		engine TextEngine
	}{
		{"reference", ReferenceTextEngine()},
		{"nil", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvas Canvas
			canvas.SetTextEngine(tc.engine)
			prop := TextStyle{Size: 14}
			tab := TextStyle{Size: 14, TabularNums: true}
			wProp1 := canvas.TextWidthStyle("11111", prop)
			wProp4 := canvas.TextWidthStyle("44444", prop)
			if !(wProp1 < wProp4) {
				t.Fatalf("proportional 11111 (%v) should be narrower than 44444 (%v)", wProp1, wProp4)
			}
			wTab1 := canvas.TextWidthStyle("11111", tab)
			wTab4 := canvas.TextWidthStyle("44444", tab)
			if wTab1 != wTab4 {
				t.Fatalf("tabular 11111 (%v) != 44444 (%v)", wTab1, wTab4)
			}
			// Cached width keeps proportional and tabular distinct.
			if again := canvas.TextWidthStyle("11111", prop); again != wProp1 {
				t.Fatalf("cached proportional width = %v, want %v", again, wProp1)
			}
			if again := canvas.TextWidthStyle("11111", tab); again != wTab1 {
				t.Fatalf("cached tabular width = %v, want %v", again, wTab1)
			}
			if got := canvas.TextCaretStyle("11111", tab, 5); got != wTab1 {
				t.Fatalf("TextCaretStyle end = %v, want %v", got, wTab1)
			}
			var spans []TextSpan
			spans = canvas.TextSelectionStyle(spans, "11111", tab, 1, 3)
			if len(spans) != 1 || spans[0].Width != canvas.TextWidthStyle("11", tab) {
				t.Fatalf("TextSelectionStyle = %+v", spans)
			}
			mid := canvas.TextWidthStyle("11", tab)
			if off := canvas.TextOffsetAtStyle("11111", tab, mid); off != 2 {
				t.Fatalf("TextOffsetAtStyle = %d, want 2", off)
			}
			if hit := canvas.TextHitAtStyle("11111", tab, mid); hit.Offset != 2 || hit.X != mid {
				t.Fatalf("TextHitAtStyle = %+v, want {2 %v}", hit, mid)
			}
			// Wrapping uses tabular width when set.
			wrapWidth := (wProp1 + wTab1) / 2
			propLines := canvas.WrapLinesStyle(nil, "11111", prop, wrapWidth, 3, nil)
			tabLines := canvas.WrapLinesStyle(nil, "11111", tab, wrapWidth, 3, nil)
			if len(propLines) != 1 || len(tabLines) < 2 {
				t.Fatalf("wrap at %v: prop=%q tab=%q", wrapWidth, propLines, tabLines)
			}
		})
	}
}

func TestTabularRowEstimateUsesReferenceDigits(t *testing.T) {
	var c Canvas
	const text = "11111"
	style := TextStyle{Size: 14, TabularNums: true}
	width := (c.TextWidthStyle(text, TextStyle{Size: 14}) + c.TextWidthStyle(text, style)) / 2
	estimate, _ := WrapRowEstimateStyle(text, 0, style, width)
	actual, _ := c.WrapRowStyle(text, 0, style, width)
	if estimate != actual {
		t.Fatalf("font size 14, width=%v, estimate=%+v, reference=%+v", width, estimate, actual)
	}
}
