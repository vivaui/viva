package components

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
)

func TestTextareaCapturesMultilineDisplayAndSemantics(t *testing.T) {
	var canvas gfx.Canvas
	bounds := PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{X: 8, Y: 9, Width: 220, Height: 20}, TextareaSnapshot{
		ID: gfx.Item(3), Label: "Biography", Value: "Go\n桌面", Hint: "Short bio", ReadOnly: true,
		Focused: true, ShowCaret: true, Caret: 2, SelectionStart: 0, SelectionEnd: 2,
		CompositionStart: 3, CompositionEnd: len("Go\n桌面"),
	})
	if bounds.Height != 64 {
		t.Fatalf("height = %v", bounds.Height)
	}
	if len(canvas.Texts()) != 3 || canvas.Texts()[0].Value != "Go" || canvas.Texts()[2].Value != "桌面" {
		t.Fatalf("texts = %+v", canvas.Texts())
	}
	hit := canvas.Hits()[0]
	if hit.Role != gfx.RoleTextField || !hit.Multiline || !hit.ReadOnly || hit.Value != "Go\n桌面" {
		t.Fatalf("hit = %+v", hit)
	}
}

func TestTextareaDisabledPlaceholder(t *testing.T) {
	var canvas gfx.Canvas
	PaintTextarea(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 160}, TextareaSnapshot{
		ID: gfx.Item(1), Label: "Notes", Placeholder: "Add notes", Disabled: true,
	})
	if text := canvas.Texts()[0]; text.Value != "Add notes" || text.Style.Color.Alpha >= gfx.DarkTheme().MutedForeground.Alpha {
		t.Fatalf("placeholder = %+v", text)
	}
	if hit := canvas.Hits()[0]; !hit.Disabled || hit.Focusable || !hit.Multiline {
		t.Fatalf("hit = %+v", hit)
	}
}

func TestTextareaTypedSemanticsAndCommandBoundary(t *testing.T) {
	snapshot := TextareaSnapshot{
		ID: gfx.Item(7), Label: "Notes", Value: "A中B", DisplayValue: "A中B", Hint: "Details",
		Focused: true, Invalid: true, SelectionStart: 2, SelectionEnd: 4,
		CompositionStart: 5, CompositionEnd: 1,
	}
	want := TextareaSemantics{
		ID: gfx.Item(7), Label: "Notes", Value: "A中B", Hint: "Details", Focused: true, Invalid: true,
		SelectionStart: 1, SelectionEnd: 4, CompositionStart: 1, CompositionEnd: 5,
	}
	if got := snapshot.Semantics(); got != want {
		t.Fatalf("semantics = %+v, want %+v", got, want)
	}
	if command, handled := TextareaCommandForKey(snapshot, input.KeyEnter); command != TextareaCommandInsertNewline || !handled {
		t.Fatalf("enter = (%v, %v)", command, handled)
	}
	for _, inert := range []TextareaSnapshot{{Disabled: true}, {ReadOnly: true}} {
		if command, handled := TextareaCommandForKey(inert, input.KeyEnter); command != TextareaCommandNone || handled {
			t.Fatalf("inert enter = (%v, %v)", command, handled)
		}
	}
	if command, handled := TextareaCommandForKey(snapshot, input.KeyTab); command != TextareaCommandNone || handled {
		t.Fatalf("tab = (%v, %v)", command, handled)
	}
	if allocations := testing.AllocsPerRun(100, func() {
		_ = snapshot.Semantics()
		TextareaCommandForKey(snapshot, input.KeyEnter)
	}); allocations != 0 {
		t.Fatalf("textarea helpers allocations = %v", allocations)
	}
}

func TestTextareaNativeEditingLeavesGlyphsToPlatform(t *testing.T) {
	for _, mono := range []bool{false, true} {
		var canvas gfx.Canvas
		PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{Width: 180, Height: 80}, TextareaSnapshot{
			ID: gfx.Item(9), Label: "Notes", Value: "native\ntext", NativeEditing: true, Focused: true, Mono: mono,
		})
		if len(canvas.Texts()) != 0 {
			t.Fatalf("mono=%v: native editing painted duplicate text: %+v", mono, canvas.Texts())
		}
		hits := canvas.Hits()
		if len(hits) != 1 || hits[0].Value != "native\ntext" || !hits[0].Multiline || hits[0].HideNativeOverlays {
			t.Fatalf("mono=%v: native editing semantics = %+v", mono, hits)
		}
		text, ok := canvas.HitText(&hits[0])
		if !ok || text.Color.Alpha == 0 {
			t.Fatalf("mono=%v: native editor text hidden: %+v", mono, text)
		}
	}
}

func TestMonoTextareaSelfPaintsCallerSelection(t *testing.T) {
	var canvas gfx.Canvas
	var layout TextareaLayout
	theme := gfx.LightTheme()
	PaintTextarea(&canvas, theme, gfx.Rect{Width: 180, Height: 80}, TextareaSnapshot{
		ID: gfx.Item(9), Value: "native", Focused: true, Mono: true,
		HideEditorText: true, ShowCaret: true, Layout: &layout,
		Caret: 4, SelectionStart: 1, SelectionEnd: 4,
	})
	hits := canvas.Hits()
	if len(hits) != 1 || !hits[0].HideNativeOverlays {
		t.Fatal("self-painted textarea did not hide native overlays")
	}
	caret, ok := layout.CaretBounds()
	if !ok || caret.X <= layout.Content.X {
		t.Fatalf("caller caret was not placed within the text: %+v, %v", caret, ok)
	}
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Color == theme.Selection && rectangle.Bounds.Width > 0 {
			return
		}
	}
	t.Fatal("caller selection was not painted")
}

type textareaBidiEngine struct{ gfx.TextEngine }

func (textareaBidiEngine) FittedMonoCarets(dst []gfx.FittedMonoCaret, value string, _ gfx.TextStyle, span float32) ([]gfx.FittedMonoCaret, bool) {
	switch value {
	case "aאבz":
		return append(dst,
			gfx.FittedMonoCaret{Offset: 0, Leading: 0, Trailing: 0},
			gfx.FittedMonoCaret{Offset: 1, Leading: span * .75, Trailing: span * .25},
			gfx.FittedMonoCaret{Offset: 3, Leading: span * .5, Trailing: span * .5},
			gfx.FittedMonoCaret{Offset: 5, Leading: span * .75, Trailing: span * .25},
			gfx.FittedMonoCaret{Offset: 6, Leading: span, Trailing: span},
		), true
	case "אב":
		return append(dst,
			gfx.FittedMonoCaret{Offset: 0, Leading: span, Trailing: span},
			gfx.FittedMonoCaret{Offset: 2, Leading: span * .5, Trailing: span * .5},
			gfx.FittedMonoCaret{Offset: 4, Leading: 0, Trailing: 0},
		), true
	}
	return dst, false
}

func TestMonoTextareaBidiGeometryFollowsFittedLabel(t *testing.T) {
	for _, tc := range []struct {
		name, value                         string
		caret, selectionStart, selectionEnd int
		caretColumn, selectionColumn        float32
		hits                                []struct {
			column, caretColumn float32
			offset              int
		}
	}{
		{"mixed", "aאבz", 3, 1, 3, 2, 2, []struct {
			column, caretColumn float32
			offset              int
		}{{.9, 1, 1}, {2.9, 3, 1}}},
		{"rtl", "אב", 2, 0, 2, 1, 1, []struct {
			column, caretColumn float32
			offset              int
		}{{1.1, 1, 2}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvas gfx.Canvas
			canvas.SetTextEngine(textareaBidiEngine{gfx.ReferenceTextEngine()})
			var layout TextareaLayout
			theme := gfx.LightTheme()
			snapshot := TextareaSnapshot{ID: gfx.Item(1), Value: tc.value, Mono: true, Focused: true,
				HideEditorText: true, ShowCaret: true, Layout: &layout, Caret: tc.caret,
				SelectionStart: tc.selectionStart, SelectionEnd: tc.selectionEnd}
			paint := func() {
				canvas.Reset()
				PaintTextarea(&canvas, theme, gfx.Rect{Width: 240, Height: 80}, snapshot)
			}
			paint()
			text := canvas.Texts()[0]
			runs := canvas.TextRuns(text)
			if len(runs) != 1 || !runs[0].Ligatures || text.Value != tc.value {
				t.Fatalf("bidi line was not painted as one fitted run: %+v", text)
			}
			cell := text.CellWidth
			caret, ok := layout.CaretBounds()
			if !ok || !near(caret.X, text.Bounds.X+tc.caretColumn*cell) {
				t.Fatalf("caret = %+v, %v; line = %+v", caret, ok, text)
			}
			found := false
			for _, rectangle := range canvas.Rectangles() {
				if rectangle.Color == theme.Selection && near(rectangle.Bounds.X, text.Bounds.X+tc.selectionColumn*cell) && near(rectangle.Bounds.Width, cell) {
					found = true
				}
			}
			if !found {
				t.Fatal("selection did not cover the visually selected glyph")
			}
			if tc.name == "mixed" {
				snapshot.SelectionStart, snapshot.SelectionEnd = 0, 3
				paint()
				var left, right bool
				for _, rectangle := range canvas.Rectangles() {
					if rectangle.Color != theme.Selection || !near(rectangle.Bounds.Width, cell) {
						continue
					}
					left = left || near(rectangle.Bounds.X, text.Bounds.X)
					right = right || near(rectangle.Bounds.X, text.Bounds.X+2*cell)
				}
				if !left || !right {
					t.Fatal("mixed-direction selection did not paint both visual spans")
				}
			}
			for _, hit := range tc.hits {
				at, ok := layout.OffsetAt(gfx.Point{X: text.Bounds.X + hit.column*cell, Y: text.Bounds.Y + 1})
				if !ok || at != hit.offset {
					t.Fatalf("hit at column %v = %d, %v; want %d", hit.column, at, ok, hit.offset)
				}
				snapshot.Caret = at
				paint()
				caret, ok = layout.CaretBounds()
				if !ok || !near(caret.X, text.Bounds.X+hit.caretColumn*cell) {
					t.Fatalf("caret after hit at %v = %+v, %v", hit.column, caret, ok)
				}
			}
		})
	}
}

func TestMonoTextareaBidiFallsBackWhenShapingUnavailable(t *testing.T) {
	var canvas gfx.Canvas
	var layout TextareaLayout
	PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{Width: 240, Height: 80}, TextareaSnapshot{
		ID: gfx.Item(1), Value: "aאבz", Mono: true, Layout: &layout, Caret: 3,
	})
	if text := canvas.Texts()[0]; text.RunCount != 0 {
		t.Fatalf("unshaped fallback changed its native label: %+v", text)
	}
	if _, ok := layout.CaretBounds(); !ok {
		t.Fatal("fallback lost the caret")
	}
}

func TestMonoTextareaBidiPaintAndHitAllocations(t *testing.T) {
	var canvas gfx.Canvas
	canvas.SetTextEngine(textareaBidiEngine{gfx.ReferenceTextEngine()})
	var layout TextareaLayout
	theme := gfx.LightTheme()
	snapshot := TextareaSnapshot{
		ID: gfx.Item(1), Value: "aאבz", Mono: true, Focused: true,
		HideEditorText: true, ShowCaret: true, Layout: &layout,
		Caret: 3, SelectionStart: 0, SelectionEnd: 3,
	}
	paint := func() {
		canvas.Reset()
		PaintTextarea(&canvas, theme, gfx.Rect{Width: 240, Height: 80}, snapshot)
	}
	paint()
	label := canvas.Texts()[0]
	point := gfx.Point{X: label.Bounds.X + 2.9*label.CellWidth, Y: label.Bounds.Y + 1}
	hit := func() {
		if offset, ok := layout.OffsetAt(point); !ok || offset != 1 {
			t.Fatalf("bidi hit = %d, %v; want byte 1", offset, ok)
		}
	}
	hit()
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Errorf("warmed bidi textarea paint allocated %v times per run", allocations)
	} else {
		t.Logf("warmed bidi textarea paint: %v allocations per run", allocations)
	}
	if allocations := testing.AllocsPerRun(100, hit); allocations != 0 {
		t.Errorf("warmed bidi textarea hit allocated %v times per run", allocations)
	} else {
		t.Logf("warmed bidi textarea hit: %v allocations per run", allocations)
	}
}

func BenchmarkMonoTextareaBidiPaint(b *testing.B) {
	var canvas gfx.Canvas
	canvas.SetTextEngine(textareaBidiEngine{gfx.ReferenceTextEngine()})
	var layout TextareaLayout
	theme := gfx.LightTheme()
	snapshot := TextareaSnapshot{
		ID: gfx.Item(1), Value: "aאבz", Mono: true, Focused: true,
		HideEditorText: true, ShowCaret: true, Layout: &layout,
		Caret: 3, SelectionStart: 0, SelectionEnd: 3,
	}
	bounds := gfx.Rect{Width: 240, Height: 80}
	PaintTextarea(&canvas, theme, bounds, snapshot)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		canvas.Reset()
		PaintTextarea(&canvas, theme, bounds, snapshot)
	}
}

func TestTextareaPaintIsDeterministicAndAllocationFreeAfterWarmup(t *testing.T) {
	var canvas gfx.Canvas
	paint := func() {
		canvas.Reset()
		PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{X: 1, Y: 2, Width: 180, Height: 80}, TextareaSnapshot{
			ID: gfx.Item(4), Label: "Message", Value: "first\nsecond", Focused: true,
			ShowCaret: true, Caret: 8, SelectionStart: 1, SelectionEnd: 4,
			CompositionStart: 6, CompositionEnd: 12,
		})
	}
	paint()
	rectangles := slices.Clone(canvas.Rectangles())
	texts := slices.Clone(canvas.Texts())
	hits := slices.Clone(canvas.Hits())
	paint()
	if !slices.Equal(rectangles, canvas.Rectangles()) || !slices.Equal(texts, canvas.Texts()) || !slices.Equal(hits, canvas.Hits()) {
		t.Fatal("identical textarea snapshots produced different streams")
	}
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("textarea paint allocations = %v", allocations)
	}
}

func TestTextareaCanHideThePlatformEditorAndPaintItsOwnCaret(t *testing.T) {
	theme := gfx.DarkTheme()
	paint := func(snapshot TextareaSnapshot) (*gfx.Canvas, gfx.Hit) {
		canvas := &gfx.Canvas{}
		snapshot.ID = gfx.Item(1)
		snapshot.Focused = true
		PaintTextarea(canvas, theme, gfx.Rect{Width: 300, Height: 120}, snapshot)
		hits := canvas.Hits()
		if len(hits) != 1 {
			t.Fatalf("%d hits", len(hits))
		}
		return canvas, hits[0]
	}
	shownCanvas, shown := paint(TextareaSnapshot{Value: "hi"})
	shownText, _ := shownCanvas.HitText(&shown)
	if shownText.Color.Alpha == 0 {
		t.Fatal("the editor's text is invisible by default")
	}
	canvas, hidden := paint(TextareaSnapshot{Value: "hi", HideEditorText: true, ShowCaret: true, Caret: 2})
	hiddenText, _ := canvas.HitText(&hidden)
	if hiddenText.Color.Alpha != 0 {
		t.Errorf("HideEditorText left the editor's text visible: %+v", hiddenText.Color)
	}
	if !hidden.HideNativeOverlays {
		t.Error("HideEditorText did not hide the platform caret and selection")
	}
	if len(canvas.Texts()) == 0 {
		t.Error("the component did not paint the text it hid from the platform")
	}

	// An empty box shows its caret in front of the hint.
	empty, _ := paint(TextareaSnapshot{Placeholder: "Ask", ShowCaret: true})
	plain, _ := paint(TextareaSnapshot{Placeholder: "Ask"})
	if len(empty.Rectangles()) != len(plain.Rectangles())+1 {
		t.Errorf("caret on an empty box: %d rectangles against %d without it", len(empty.Rectangles()), len(plain.Rectangles()))
	}
}

func TestSelectedTextIsDrawnOnAnOpaqueSelection(t *testing.T) {
	// The selected text uses the semantic selection pair rather than the button
	// accent: a product can use a neutral action colour and still need a
	// readable editor selection.
	theme := gfx.DarkTheme()
	for name, paint := range map[string]func(*gfx.Canvas){
		"textarea": func(canvas *gfx.Canvas) {
			PaintTextarea(canvas, theme, gfx.Rect{Width: 200, Height: 80}, TextareaSnapshot{Value: "select me", SelectionStart: 0, SelectionEnd: 6})
		},
		"input": func(canvas *gfx.Canvas) {
			PaintInput(canvas, theme, gfx.Rect{Width: 200, Height: 32}, InputSnapshot{Value: "select me", SelectionStart: 0, SelectionEnd: 6})
		},
	} {
		var canvas gfx.Canvas
		paint(&canvas)
		foundBackground, foundForeground := false, false
		for _, rectangle := range canvas.Rectangles() {
			if rectangle.Color == theme.Selection {
				foundBackground = true
			}
		}
		for _, text := range canvas.Texts() {
			if text.Style.Color == theme.SelectionForeground {
				foundForeground = true
			}
		}
		if !foundBackground {
			t.Errorf("%s: no selection filled with the semantic Selection color", name)
		}
		if !foundForeground {
			t.Errorf("%s: selected text did not use SelectionForeground", name)
		}
	}
}

// A textarea that asked for Enter routing carries the flag into its hit, so the
// platform sends Return to the application (a completion popup takes it) while
// the field stays multi-line.
func TestTextareaEnterRoutingReachesTheHit(t *testing.T) {
	for _, routing := range []bool{false, true} {
		var canvas gfx.Canvas
		PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{Width: 200}, TextareaSnapshot{
			ID: gfx.Item(4), Label: "Query", Value: "SELECT 1", EnterRouting: routing,
		})
		hit := canvas.Hits()[0]
		if hit.EnterRouting != routing {
			t.Errorf("EnterRouting = %v, want %v", hit.EnterRouting, routing)
		}
		if !hit.Multiline {
			t.Errorf("EnterRouting flipped the field out of multi-line")
		}
	}
}
