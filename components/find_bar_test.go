package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func findBarFixture(replacing bool) FindBarSnapshot {
	return FindBarSnapshot{
		Find:        InputSnapshot{ID: gfx.Item(1), Label: "Find", Value: "needle", Placeholder: "Find"},
		Replacement: InputSnapshot{ID: gfx.Item(2), Label: "Replace", Placeholder: "Replace"},
		Replacing:   replacing,
		PreviousID:  gfx.Item(3), NextID: gfx.Item(4), CloseID: gfx.Item(5),
		MatchCaseID: gfx.Item(6), WholeWordID: gfx.Item(7), RegexpID: gfx.Item(8),
		ToggleReplaceID: gfx.Item(9), ReplaceOneID: gfx.Item(10), ReplaceAllID: gfx.Item(11),
		Status: "3 of 12",
		Labels: FindBarLabels{
			Previous: "Previous match", Next: "Next match", Close: "Close find",
			MatchCase: "Match case", WholeWord: "Whole word", Regexp: "Regular expression",
			ToggleReplace: "Toggle replace", ReplaceOne: "Replace", ReplaceAll: "Replace all",
		},
	}
}

func hitsByID(canvas *gfx.Canvas) map[gfx.ID]gfx.Hit {
	out := map[gfx.ID]gfx.Hit{}
	for _, hit := range canvas.Hits() {
		out[hit.ID] = hit
	}
	return out
}

func TestFindBarDeclaresEveryControlWithinItsBounds(t *testing.T) {
	theme := gfx.LightTheme()
	for _, replacing := range []bool{false, true} {
		for _, width := range []float32{240, 360, 480, 720} {
			var canvas gfx.Canvas
			bounds := gfx.Rect{X: 30, Y: 40, Width: width, Height: 5}
			layout := PaintFindBar(&canvas, theme, bounds, findBarFixture(replacing))
			if want := FindBarHeight(theme, replacing); layout.Bounds.Height != want || layout.Bounds.Y != 40 {
				t.Fatalf("replacing=%v width=%v: bar bounds %+v, want height %v from the top", replacing, width, layout.Bounds, want)
			}
			hits := hitsByID(&canvas)
			wantIDs := []gfx.ID{gfx.Item(1), gfx.Item(3), gfx.Item(4), gfx.Item(5), gfx.Item(6), gfx.Item(7), gfx.Item(8), gfx.Item(9)}
			if replacing {
				wantIDs = append(wantIDs, gfx.Item(2), gfx.Item(10), gfx.Item(11))
			}
			if len(hits) != len(wantIDs) {
				t.Fatalf("replacing=%v width=%v: %d hits, want %d", replacing, width, len(hits), len(wantIDs))
			}
			var rects []gfx.Rect
			for _, id := range wantIDs {
				hit, ok := hits[id]
				if !ok {
					t.Fatalf("replacing=%v width=%v: no hit %v", replacing, width, id)
				}
				b := hit.Bounds
				if b.X < layout.Bounds.X || b.Y < layout.Bounds.Y || b.X+b.Width > layout.Bounds.X+layout.Bounds.Width+0.01 || b.Y+b.Height > layout.Bounds.Y+layout.Bounds.Height+0.01 {
					t.Errorf("replacing=%v width=%v: %v at %+v leaves the bar %+v", replacing, width, id, b, layout.Bounds)
				}
				for _, other := range rects {
					if b.X < other.X+other.Width-0.01 && other.X < b.X+b.Width-0.01 && b.Y < other.Y+other.Height-0.01 && other.Y < b.Y+b.Height-0.01 {
						t.Errorf("replacing=%v width=%v: %v at %+v overlaps %+v", replacing, width, id, b, other)
					}
				}
				rects = append(rects, b)
			}
		}
	}
}

func TestFindBarFieldTakesWhatTheButtonsLeaveAndTheStatusGivesWayFirst(t *testing.T) {
	theme := gfx.LightTheme()
	var wide, narrow gfx.Canvas
	wideLayout := PaintFindBar(&wide, theme, gfx.Rect{Width: 600}, findBarFixture(false))
	minimum := FindBarMinWidth(findBarFixture(false))
	narrowLayout := PaintFindBar(&narrow, theme, gfx.Rect{Width: minimum}, findBarFixture(false))
	if wideLayout.Status.Width <= 0 {
		t.Fatal("a wide bar shows no count")
	}
	if narrowLayout.Status.Width != 0 {
		t.Fatalf("a narrow bar keeps its count (%v wide) and squeezes the field to %v", narrowLayout.Status.Width, narrowLayout.Find.Width)
	}
	if narrowLayout.Find.Width < findBarMinField-0.01 {
		t.Fatalf("at the minimum width the field is %v wide, under its minimum %v", narrowLayout.Find.Width, findBarMinField)
	}
	if wideLayout.Find.Width <= narrowLayout.Find.Width {
		t.Fatal("the field does not grow with the bar")
	}
	found := false
	for _, text := range wide.Texts() {
		found = found || text.Value == "3 of 12"
	}
	if !found {
		t.Fatal("the count is not painted")
	}
}

func TestFindBarDefaultReplacementLayout(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 30, Width: 480}
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, bounds, findBarFixture(true))
	if layout.Replacement.Width <= bounds.Width/2 {
		t.Fatalf("default replacement field is %v wide, want it to keep the existing full row", layout.Replacement.Width)
	}
	hits := hitsByID(&canvas)
	replaceAll := hits[gfx.Item(11)]
	if right, want := replaceAll.Bounds.X+replaceAll.Bounds.Width, bounds.X+bounds.Width-findBarPadding; right != want {
		t.Fatalf("default Replace All right edge %v, want existing bar edge %v", right, want)
	}
}

func TestFindBarCompactReplacementFieldMatchesFindFieldAndKeepsActionsAdjacent(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 30, Width: 480}
	snapshot := findBarFixture(true)
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, bounds, snapshot)
	if width, want := layout.Replacement.Width, layout.Find.Width; width != want {
		t.Fatalf("compact replacement field width = %v, want the Find field width (%v)", width, want)
	}
	hits := hitsByID(&canvas)
	one, all := hits[gfx.Item(10)].Bounds, hits[gfx.Item(11)].Bounds
	if gap := one.X - (layout.Replacement.X + layout.Replacement.Width); gap < findBarGap-0.01 || gap > findBarGap+0.01 {
		t.Fatalf("Replace starts %v after the field, want gap %v", gap, findBarGap)
	}
	if gap := all.X - (one.X + one.Width); gap < findBarGap-0.01 || gap > findBarGap+0.01 {
		t.Fatalf("Replace All starts %v after Replace, want gap %v", gap, findBarGap)
	}
}

func TestFindBarCompactReplacementShrinksForLocalizedActionsAndNarrowBars(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 30, Width: 240}
	snapshot := findBarFixture(true)
	snapshot.ReplaceOneText, snapshot.ReplaceAllText = "替换", "全部替换"
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, bounds, snapshot)
	if layout.Replacement.Width <= 0 || layout.Replacement.Width > layout.Find.Width {
		t.Fatalf("narrow localized replacement field width = %v, want a positive width no wider than Find (%v)", layout.Replacement.Width, layout.Find.Width)
	}
	hits := hitsByID(&canvas)
	one, all := hits[gfx.Item(10)].Bounds, hits[gfx.Item(11)].Bounds
	for id, rect := range map[gfx.ID]gfx.Rect{gfx.Item(2): layout.Replacement, gfx.Item(10): one, gfx.Item(11): all} {
		if rect.X < layout.Bounds.X || rect.X+rect.Width > layout.Bounds.X+layout.Bounds.Width+0.01 {
			t.Errorf("%v at %+v leaves compact bar %+v", id, rect, layout.Bounds)
		}
	}
	if one.X < layout.Replacement.X+layout.Replacement.Width || all.X < one.X+one.Width {
		t.Fatalf("localized compact controls overlap: field %+v, Replace %+v, Replace All %+v", layout.Replacement, one, all)
	}
}

func TestFindBarCompactReplacementKeepsLongActionCaptionsInsideTheBar(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 30, Width: 240}
	snapshot := findBarFixture(true)
	snapshot.ReplaceOneText = "一个非常非常非常非常非常非常非常非常非常非常非常非常长的替换按钮"
	snapshot.ReplaceAllText = "全部"
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, bounds, snapshot)

	hits := hitsByID(&canvas)
	for _, id := range []gfx.ID{gfx.Item(10), gfx.Item(11)} {
		hit, ok := hits[id]
		if !ok {
			t.Fatalf("compact action %v has no hit", id)
		}
		rect := hit.Bounds
		if rect.X < layout.Bounds.X || rect.X+rect.Width > layout.Bounds.X+layout.Bounds.Width+0.01 {
			t.Errorf("%v at %+v leaves compact bar %+v", id, rect, layout.Bounds)
		}
	}
	one, all := hits[gfx.Item(10)].Bounds, hits[gfx.Item(11)].Bounds
	if one.X < layout.Replacement.X+layout.Replacement.Width || all.X < one.X+one.Width {
		t.Fatalf("long-caption compact controls overlap: field %+v, Replace %+v, Replace All %+v", layout.Replacement, one, all)
	}
}

func TestFindBarCompactReplacementLeavesOutMissingActionIDs(t *testing.T) {
	theme := gfx.LightTheme()
	for _, test := range []struct {
		name                   string
		replaceOne, replaceAll bool
	}{
		{name: "one action", replaceOne: true},
		{name: "no actions"},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := findBarFixture(true)
			if !test.replaceOne {
				snapshot.ReplaceOneID = gfx.ID{}
			}
			if !test.replaceAll {
				snapshot.ReplaceAllID = gfx.ID{}
			}
			snapshot.CompactReplacement = true
			var canvas gfx.Canvas
			layout := PaintFindBar(&canvas, theme, gfx.Rect{Width: 480}, snapshot)
			hits := hitsByID(&canvas)
			if _, ok := hits[gfx.Item(10)]; ok != test.replaceOne {
				t.Errorf("Replace hit present = %v, want %v", ok, test.replaceOne)
			}
			if _, ok := hits[gfx.Item(11)]; ok != test.replaceAll {
				t.Errorf("Replace All hit present = %v, want %v", ok, test.replaceAll)
			}
			if layout.Replacement.Width != layout.Find.Width {
				t.Errorf("replacement field width = %v, want Find width %v", layout.Replacement.Width, layout.Find.Width)
			}
		})
	}
}

func TestFindBarCompactReplacementOnlyAppliesWhenReplacing(t *testing.T) {
	snapshot := findBarFixture(false)
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, gfx.LightTheme(), gfx.Rect{Width: 480}, snapshot)
	if layout.Replacement != (gfx.Rect{}) {
		t.Fatalf("non-replacing compact bar has a replacement field: %+v", layout.Replacement)
	}
	if _, ok := hitsByID(&canvas)[gfx.Item(2)]; ok {
		t.Fatal("non-replacing compact bar declares the replacement input")
	}
}

func TestFindBarCompactReplacementKeepsDisabledActionsDisabled(t *testing.T) {
	snapshot := findBarFixture(true)
	snapshot.Disabled = true
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	PaintFindBar(&canvas, gfx.LightTheme(), gfx.Rect{Width: 480}, snapshot)
	hits := hitsByID(&canvas)
	for _, id := range []gfx.ID{gfx.Item(10), gfx.Item(11)} {
		if !hits[id].Disabled {
			t.Errorf("%v accepts a click though there is nothing to replace", id)
		}
	}
}

func TestFindBarCompactReplacementSteadyPaintAllocatesNothing(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(true)
	snapshot.CompactReplacement = true
	var canvas gfx.Canvas
	paint := func() {
		canvas.Reset()
		PaintFindBar(&canvas, theme, gfx.Rect{Width: 480}, snapshot)
	}
	paint()
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("steady compact find bar allocations: %g", allocations)
	}
}

func BenchmarkFindBarPaint(b *testing.B) {
	theme := gfx.LightTheme()
	findOnly := findBarFixture(false)
	defaultReplace := findBarFixture(true)
	compactReplace := defaultReplace
	compactReplace.CompactReplacement = true
	for _, test := range [...]struct {
		name     string
		snapshot FindBarSnapshot
	}{
		{name: "find_only", snapshot: findOnly},
		{name: "find_only_selection", snapshot: func() FindBarSnapshot {
			snapshot := findOnly
			snapshot.FindInSelectionID = gfx.Item(12)
			snapshot.FindInSelection = true
			return snapshot
		}()},
		{name: "replace_default", snapshot: defaultReplace},
		{name: "replace_compact", snapshot: compactReplace},
	} {
		b.Run(test.name, func(b *testing.B) {
			var canvas gfx.Canvas
			bounds := gfx.Rect{Width: 480}
			b.ReportAllocs()
			for range b.N {
				canvas.Reset()
				PaintFindBar(&canvas, theme, bounds, test.snapshot)
			}
		})
	}
}

func TestFindBarOptionsAreCheckedStatesAndNamed(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(false)
	snapshot.MatchCase, snapshot.Regexp = true, true
	var canvas gfx.Canvas
	PaintFindBar(&canvas, theme, gfx.Rect{Width: 480}, snapshot)
	hits := hitsByID(&canvas)
	for id, want := range map[gfx.ID]bool{gfx.Item(6): true, gfx.Item(7): false, gfx.Item(8): true} {
		hit := hits[id]
		if hit.Checked != want || hit.Selected != want || hit.Role != gfx.RoleButton {
			t.Errorf("option %v: checked %v selected %v role %v, want checked %v", id, hit.Checked, hit.Selected, hit.Role, want)
		}
	}
	if hits[gfx.Item(6)].Label != "Match case" || hits[gfx.Item(7)].Label != "Whole word" || hits[gfx.Item(8)].Label != "Regular expression" {
		t.Errorf("option names: %q %q %q", hits[gfx.Item(6)].Label, hits[gfx.Item(7)].Label, hits[gfx.Item(8)].Label)
	}
	if hits[gfx.Item(3)].Label != "Previous match" || hits[gfx.Item(5)].Label != "Close find" {
		t.Errorf("button names: %q %q", hits[gfx.Item(3)].Label, hits[gfx.Item(5)].Label)
	}
	if hits[gfx.Item(1)].Role != gfx.RoleTextField || hits[gfx.Item(1)].Value != "needle" {
		t.Errorf("find field hit = %+v", hits[gfx.Item(1)])
	}
}

func TestFindBarOptionsShowTheirLabelsAsHoverHints(t *testing.T) {
	var canvas gfx.Canvas
	PaintFindBar(&canvas, gfx.LightTheme(), gfx.Rect{Width: 480}, findBarFixture(false))
	hits := hitsByID(&canvas)
	for _, test := range []struct {
		id   gfx.ID
		want string
	}{
		{gfx.Item(6), "Match case"},
		{gfx.Item(7), "Whole word"},
		{gfx.Item(8), "Regular expression"},
	} {
		hit, ok := hits[test.id]
		if !ok {
			t.Fatalf("option %v has no hit", test.id)
		}
		if hit.Label != test.want || hit.Hint != test.want {
			t.Errorf("option %v label=%q hint=%q, want %q for both", test.id, hit.Label, hit.Hint, test.want)
		}
	}
}

func TestFindBarLeavesOutButtonsWithoutAnID(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(true)
	snapshot.WholeWordID, snapshot.RegexpID, snapshot.ToggleReplaceID, snapshot.ReplaceAllID = gfx.ID{}, gfx.ID{}, gfx.ID{}, gfx.ID{}
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, gfx.Rect{Width: 480}, snapshot)
	hits := hitsByID(&canvas)
	for _, id := range []gfx.ID{gfx.Item(7), gfx.Item(8), gfx.Item(9), gfx.Item(11)} {
		if _, ok := hits[id]; ok {
			t.Errorf("%v was left out and still declared", id)
		}
	}
	if layout.ToggleReplace != (gfx.Rect{}) {
		t.Errorf("toggle rect %+v for a bar without the toggle", layout.ToggleReplace)
	}
}

func TestFindBarDisabledDimsSteppingAndReplacing(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(true)
	snapshot.Disabled, snapshot.NoResults, snapshot.Status = true, true, "No results"
	var canvas gfx.Canvas
	PaintFindBar(&canvas, theme, gfx.Rect{Width: 520}, snapshot)
	hits := hitsByID(&canvas)
	for _, id := range []gfx.ID{gfx.Item(3), gfx.Item(4), gfx.Item(10), gfx.Item(11)} {
		if !hits[id].Disabled {
			t.Errorf("%v accepts a click though there is nothing to step to", id)
		}
	}
	if hits[gfx.Item(5)].Disabled || hits[gfx.Item(6)].Disabled {
		t.Error("closing the bar or changing an option must stay possible")
	}
	for _, text := range canvas.Texts() {
		if text.Value == "No results" && text.Style.Color != theme.Danger {
			t.Errorf("the empty result is %+v, want the danger color", text.Style.Color)
		}
	}
}

func TestFindBarSteadyPaintAllocatesNothing(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(true)
	var canvas gfx.Canvas
	paint := func() {
		canvas.Reset()
		PaintFindBar(&canvas, theme, gfx.Rect{Width: 520}, snapshot)
	}
	paint()
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("steady find bar allocations: %g", allocations)
	}
}

func TestFindBarCommandsForKeys(t *testing.T) {
	control, meta := gfx.ModifierControl, gfx.ModifierMeta
	cases := []struct {
		name  string
		event gfx.KeyEvent
		inBar bool
		want  FindBarCommand
		ok    bool
	}{
		{"Ctrl+F", gfx.KeyEvent{Modifiers: control, Text: "f"}, false, FindBarOpen, true},
		{"Cmd+F", gfx.KeyEvent{Modifiers: meta, Text: "f"}, false, FindBarOpen, true},
		{"Cmd+Shift+F is not find", gfx.KeyEvent{Modifiers: meta | gfx.ModifierShift, Text: "F"}, false, 0, false},
		{"Ctrl+H is the application's", gfx.KeyEvent{Modifiers: control, Text: "h"}, false, 0, false},
		{"Cmd+Option+F", gfx.KeyEvent{Modifiers: meta | gfx.ModifierAlt, Text: "ƒ"}, false, FindBarOpenReplace, true},
		{"F3", gfx.KeyEvent{Key: gfx.KeyF3}, false, FindBarNext, true},
		{"Shift+F3", gfx.KeyEvent{Key: gfx.KeyF3, Modifiers: gfx.ModifierShift}, false, FindBarPrevious, true},
		{"Enter in the bar", gfx.KeyEvent{Key: gfx.KeyEnter}, true, FindBarNext, true},
		{"Shift+Enter in the bar", gfx.KeyEvent{Key: gfx.KeyEnter, Modifiers: gfx.ModifierShift}, true, FindBarPrevious, true},
		{"Enter in the editor is a line break", gfx.KeyEvent{Key: gfx.KeyEnter}, false, 0, false},
		{"Escape in the bar", gfx.KeyEvent{Key: gfx.KeyEscape}, true, FindBarCloseCommand, true},
		{"Escape in the editor", gfx.KeyEvent{Key: gfx.KeyEscape}, false, 0, false},
		{"a release", gfx.KeyEvent{Key: gfx.KeyF3, Release: true}, false, 0, false},
	}
	for _, c := range cases {
		got, ok := FindBarCommandForKey(c.event, c.inBar)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%s: %v, %v; want %v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestGoToLineBarIsOneFieldWithinItsBounds(t *testing.T) {
	theme := gfx.LightTheme()
	var canvas gfx.Canvas
	field := PaintGoToLine(&canvas, theme, gfx.Rect{X: 10, Y: 20, Width: 500, Height: 3}, GoToLineSnapshot{
		Input: InputSnapshot{ID: gfx.Item(1), Label: "Go to line", Placeholder: "Line 1–40"}, Invalid: true,
	})
	hits := canvas.Hits()
	if len(hits) != 1 || hits[0].ID != gfx.Item(1) || hits[0].Role != gfx.RoleTextField {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Bounds != field {
		t.Fatalf("the hit %+v is not the field %+v", hits[0].Bounds, field)
	}
	if field.X < 10 || field.Y < 20 || field.X+field.Width > 10+goToLineWidth || field.Y+field.Height > 20+GoToLineHeight(theme) {
		t.Fatalf("field %+v leaves the bar", field)
	}
	var narrow gfx.Canvas
	if field := PaintGoToLine(&narrow, theme, gfx.Rect{Width: 120}, GoToLineSnapshot{Input: InputSnapshot{ID: gfx.Item(1)}}); field.Width > 120 {
		t.Fatalf("a narrow bar's field is %v wide", field.Width)
	}
}

func TestFindBarFindInSelectionToggle(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(false)
	snapshot.FindInSelectionID = gfx.Item(12)
	snapshot.FindInSelection = true
	snapshot.Labels.FindInSelection = "Find in Selection"
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, gfx.Rect{X: 20, Y: 30, Width: 480}, snapshot)
	hits := hitsByID(&canvas)
	selection, ok := hits[gfx.Item(12)]
	if !ok {
		t.Fatal("the Find in Selection toggle was not declared")
	}
	if !selection.Checked || !selection.Selected || selection.Role != gfx.RoleButton {
		t.Fatalf("selection toggle = %+v, want a checked button", selection)
	}
	if selection.Label != "Find in Selection" || selection.Hint != "Find in Selection" {
		t.Fatalf("selection toggle label=%q hint=%q", selection.Label, selection.Hint)
	}
	if selection.Bounds.X < layout.Bounds.X || selection.Bounds.X+selection.Bounds.Width > layout.Bounds.X+layout.Bounds.Width+0.01 {
		t.Fatalf("selection toggle %+v leaves the bar %+v", selection.Bounds, layout.Bounds)
	}
	previous, next, close := hits[gfx.Item(3)].Bounds, hits[gfx.Item(4)].Bounds, hits[gfx.Item(5)].Bounds
	if !(previous.X < next.X && next.X < selection.Bounds.X && selection.Bounds.X < close.X) {
		t.Fatalf("button order previous=%v next=%v selection=%v close=%v", previous, next, selection.Bounds, close)
	}

	var disabledCanvas gfx.Canvas
	snapshot.FindInSelection = false
	snapshot.FindInSelectionDisabled = true
	PaintFindBar(&disabledCanvas, theme, gfx.Rect{X: 20, Y: 30, Width: 480}, snapshot)
	disabled := hitsByID(&disabledCanvas)[gfx.Item(12)]
	if !disabled.Disabled || disabled.Checked || disabled.Selected {
		t.Fatalf("disabled selection toggle = %+v", disabled)
	}
}

func TestFindBarMinWidthIncludesFindInSelection(t *testing.T) {
	snapshot := findBarFixture(false)
	without := FindBarMinWidth(snapshot)
	snapshot.FindInSelectionID = gfx.Item(12)
	with := FindBarMinWidth(snapshot)
	if want := without + findBarButton + findBarGap; with != want {
		t.Fatalf("minimum width with Find in Selection = %v, want %v", with, want)
	}
}

func TestFindBarStatusGrowsForLongLabelsAndGivesWayWhenNarrow(t *testing.T) {
	theme := gfx.LightTheme()
	snapshot := findBarFixture(false)
	snapshot.Status = "Invalid regular expression"
	var canvas gfx.Canvas
	layout := PaintFindBar(&canvas, theme, gfx.Rect{Width: 480}, snapshot)
	if layout.Status.Width <= findBarStatus-findBarGap {
		t.Fatalf("long status width = %v, want it to grow past %v", layout.Status.Width, findBarStatus-findBarGap)
	}
	painted := ""
	for _, entry := range canvas.Texts() {
		if entry.Value == snapshot.Status {
			painted = entry.Value
		}
	}
	if painted != snapshot.Status {
		t.Fatalf("long status was not painted in full at 480px; painted %q", painted)
	}
	if layout.Find.Width < findBarMinField {
		t.Fatalf("long status squeezed the field to %v", layout.Find.Width)
	}

	var narrow gfx.Canvas
	narrowSnapshot := findBarFixture(false)
	narrowSnapshot.Status = "Invalid regular expression"
	narrowLayout := PaintFindBar(&narrow, theme, gfx.Rect{Width: FindBarMinWidth(narrowSnapshot)}, narrowSnapshot)
	if narrowLayout.Status.Width != 0 {
		t.Fatalf("narrow bar kept status width %v", narrowLayout.Status.Width)
	}
	if narrowLayout.Find.Width < findBarMinField-0.01 {
		t.Fatalf("narrow field width = %v, want at least %v", narrowLayout.Find.Width, findBarMinField)
	}
}
