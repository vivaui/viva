package base

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// texts stand for painted surfaces laid out one under another, ten pixels each.
var selectionTexts = []string{"alpha beta", "gamma", "", "delta epsilon"}

func selectionAt(point gfx.Point) (TextPoint, bool) {
	surface := int(point.Y / 10)
	if point.Y < 0 || surface >= len(selectionTexts) {
		return TextPoint{}, false
	}
	return TextPoint{Surface: surface, Offset: min(int(point.X), len(selectionTexts[surface]))}, true
}

func selectionText(surface int, part TextRange) string {
	text := []byte(selectionTexts[surface])
	start, end := part.Range(text)
	return string(text[start:end])
}

func selectionLength(surface int) int { return len(selectionTexts[surface]) }

func selectPress(x, y float32) gfx.PointerEvent {
	return gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: x, Y: y}
}

func selectDrag(x, y float32) gfx.PointerEvent {
	return gfx.PointerEvent{Kind: gfx.PointerMove, Button: gfx.PointerButtonPrimary, X: x, Y: y, Captured: true}
}

func selectRelease(x, y float32) gfx.PointerEvent {
	return gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: x, Y: y, Captured: true}
}

func TestTextSelectionDragsFromOneSurfaceIntoAnother(t *testing.T) {
	var selection TextSelection
	if result := selection.Pointer(selectPress(6, 1), selectionAt); !result.Handled || !result.Changed || !selection.Dragging() {
		t.Fatalf("press = %+v dragging=%v", result, selection.Dragging())
	}
	selection.Pointer(selectDrag(3, 31), selectionAt)
	result := selection.Pointer(selectRelease(5, 31), selectionAt)
	if !result.Handled || selection.Dragging() {
		t.Fatalf("release = %+v dragging=%v", result, selection.Dragging())
	}
	want := "beta\ngamma\ndelta"
	if got := selection.Text(len(selectionTexts), "\n", selectionText); got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

func TestTextSelectionDraggedBackwardCopiesTheSameText(t *testing.T) {
	var forward, backward TextSelection
	forward.Select(TextPoint{Surface: 0, Offset: 6}, TextPoint{Surface: 3, Offset: 5})
	backward.Select(TextPoint{Surface: 3, Offset: 5}, TextPoint{Surface: 0, Offset: 6})
	a := forward.Text(len(selectionTexts), "|", selectionText)
	b := backward.Text(len(selectionTexts), "|", selectionText)
	if a != b || a != "beta|gamma|delta" {
		t.Fatalf("forward %q, backward %q", a, b)
	}
}

func TestTextSelectionInKeepsTheDragOrderWithinOneSurface(t *testing.T) {
	var selection TextSelection
	selection.Select(TextPoint{Surface: 1, Offset: 4}, TextPoint{Surface: 1, Offset: 1})
	if got := selection.In(1); got != (TextRange{Anchor: 4, Focus: 1}) {
		t.Fatalf("In = %+v: a drag upward was turned round", got)
	}
	if got := selection.In(0); got != (TextRange{}) {
		t.Fatalf("a surface outside the selection covers %+v", got)
	}
}

func TestTextSelectionCoversWholeSurfacesBetweenItsEnds(t *testing.T) {
	var selection TextSelection
	selection.Select(TextPoint{Surface: 0, Offset: 6}, TextPoint{Surface: 3, Offset: 5})
	for _, test := range []struct {
		surface int
		want    string
	}{{0, "beta"}, {1, "gamma"}, {2, ""}, {3, "delta"}} {
		if got := selectionText(test.surface, selection.In(test.surface)); got != test.want {
			t.Errorf("surface %d covers %q, want %q", test.surface, got, test.want)
		}
	}
}

func TestTextSelectionPressOnNothingIsLeftToTheCaller(t *testing.T) {
	var selection TextSelection
	selection.Select(TextPoint{Surface: 0, Offset: 1}, TextPoint{Surface: 0, Offset: 4})
	if result := selection.Pointer(selectPress(0, 500), selectionAt); result.Handled || result.Changed {
		t.Fatalf("press off every surface = %+v", result)
	}
	if selection.Empty() {
		t.Fatal("a press the selection did not take cleared it")
	}
	secondary := selectPress(1, 1)
	secondary.Button = gfx.PointerButtonSecondary
	if result := selection.Pointer(secondary, selectionAt); result.Handled {
		t.Fatalf("a secondary press = %+v", result)
	}
}

func TestTextSelectionClickWithoutDragSelectsNothing(t *testing.T) {
	var selection TextSelection
	selection.Pointer(selectPress(2, 1), selectionAt)
	selection.Pointer(selectRelease(2, 1), selectionAt)
	if !selection.Empty() || selection.Dragging() || selection != (TextSelection{}) {
		t.Fatalf("a click left %+v", selection)
	}
}

func TestTextSelectionMovesWithoutAHeldButtonDoNothing(t *testing.T) {
	var selection TextSelection
	selection.Pointer(selectPress(2, 1), selectionAt)
	hover := selectDrag(8, 1)
	hover.Captured = false
	if result := selection.Pointer(hover, selectionAt); result.Handled || selection.Focus.Offset != 2 {
		t.Fatalf("a hovering move = %+v focus=%+v", result, selection.Focus)
	}
	var idle TextSelection
	if result := idle.Pointer(selectDrag(8, 1), selectionAt); result.Handled {
		t.Fatalf("a move with no drag = %+v", result)
	}
}

func TestTextSelectionKeepsWhatWasSelectedWhenThePointerLeavesTheWindow(t *testing.T) {
	var selection TextSelection
	selection.Pointer(selectPress(2, 1), selectionAt)
	selection.Pointer(selectDrag(7, 1), selectionAt)
	exit := gfx.PointerEvent{Kind: gfx.PointerExit}
	if result := selection.Pointer(exit, selectionAt); !result.Handled || selection.Dragging() || selection.Empty() {
		t.Fatalf("exit = %+v selection=%+v", result, selection)
	}
}

func TestTextSelectionSelectAllSkipsEmptySurfacesAtTheEnds(t *testing.T) {
	var selection TextSelection
	selection.SelectAll(len(selectionTexts), selectionLength)
	if got := selection.Text(len(selectionTexts), "|", selectionText); got != "alpha beta|gamma|delta epsilon" {
		t.Fatalf("select all copied %q", got)
	}
	selection.SelectAll(0, selectionLength)
	if !selection.Empty() {
		t.Fatal("select all of nothing left a selection")
	}
}

func TestTextSelectionClampFollowsTextThatChanged(t *testing.T) {
	var selection TextSelection
	selection.Select(TextPoint{Surface: 0, Offset: 6}, TextPoint{Surface: 9, Offset: 40})
	selection.Clamp(len(selectionTexts), selectionLength)
	if selection.Focus != (TextPoint{Surface: 3, Offset: len("delta epsilon")}) || selection.Anchor != (TextPoint{Surface: 0, Offset: 6}) {
		t.Fatalf("clamped to %+v", selection)
	}
	selection.Clamp(0, selectionLength)
	if !selection.Empty() {
		t.Fatal("a selection of texts that are gone stayed")
	}
}

func TestTextSelectionPointerPathDoesNotAllocate(t *testing.T) {
	var selection TextSelection
	allocs := testing.AllocsPerRun(100, func() {
		selection.Pointer(selectPress(2, 1), selectionAt)
		selection.Pointer(selectDrag(7, 31), selectionAt)
		selection.Pointer(selectRelease(7, 31), selectionAt)
		_ = selection.In(1)
	})
	if allocs != 0 {
		t.Fatalf("the pointer path allocates %v times", allocs)
	}
}

func BenchmarkTextSelectionDrag(b *testing.B) {
	var selection TextSelection
	selection.Pointer(selectPress(2, 1), selectionAt)
	b.ReportAllocs()
	for b.Loop() {
		selection.Pointer(selectDrag(7, 31), selectionAt)
		selection.Pointer(selectDrag(3, 11), selectionAt)
	}
}

func BenchmarkTextSelectionIn(b *testing.B) {
	var selection TextSelection
	selection.Select(TextPoint{Surface: 0, Offset: 6}, TextPoint{Surface: 3, Offset: 5})
	b.ReportAllocs()
	for b.Loop() {
		for surface := range 4 {
			_ = selection.In(surface)
		}
	}
}

func TestTextSelectionEndDragKeepsTheSelection(t *testing.T) {
	var selection TextSelection
	selection.Pointer(selectPress(2, 1), selectionAt)
	selection.Pointer(selectDrag(7, 1), selectionAt)
	selection.EndDrag()
	if selection.Dragging() || selection.Empty() {
		t.Fatalf("EndDrag left %+v", selection)
	}
	if result := selection.Pointer(selectDrag(1, 1), selectionAt); result.Handled || selection.Focus.Offset != 7 {
		t.Fatalf("a move after EndDrag = %+v focus=%+v", result, selection.Focus)
	}
}

var unitSelectionTexts = []string{
	"alpha beta_two 中文测试\ngamma delta",
	"second surface line\nthird line",
	"",
	"omega",
}

func unitSelectionAt(point gfx.Point) (TextPoint, bool) {
	surface := int(point.Y / 10)
	if point.Y < 0 || surface >= len(unitSelectionTexts) {
		return TextPoint{}, false
	}
	return TextPoint{Surface: surface, Offset: min(max(int(point.X), 0), len(unitSelectionTexts[surface]))}, true
}

func unitSurfaceText(surface int) string {
	if surface < 0 || surface >= len(unitSelectionTexts) {
		return ""
	}
	return unitSelectionTexts[surface]
}

func unitSelectedText(surface int, part TextRange) string {
	text := unitSurfaceText(surface)
	start, end := part.rangeIn(text)
	return text[start:end]
}

func unitPress(x, y float32, clicks int, mods gfx.Modifiers) gfx.PointerEvent {
	return gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		ClickCount: clicks,
		Modifiers:  mods,
		X:          x,
		Y:          y,
	}
}

func TestTextSelectionPointerWithTextWordSelectionAndDrag(t *testing.T) {
	var selection TextSelection
	betaOffset := strings.Index(unitSelectionTexts[0], "beta_two") + 3
	if result := selection.PointerWithText(unitPress(float32(betaOffset), 1, 2, 0), unitSelectionAt, unitSurfaceText); !result.Handled || !result.Changed || !selection.Dragging() {
		t.Fatalf("double press = %+v dragging=%v", result, selection.Dragging())
	}
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "beta_two" {
		t.Fatalf("double press copied %q, want %q", got, "beta_two")
	}

	// Dragging backward keeps the original word included.
	selection.PointerWithText(selectDrag(2, 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "alpha beta_two" {
		t.Fatalf("backward word drag copied %q, want %q", got, "alpha beta_two")
	}

	// Dragging forward across CJK and into the next surface extends whole words.
	secondWord := strings.Index(unitSelectionTexts[1], "surface") + 2
	selection.PointerWithText(selectDrag(float32(secondWord), 11), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(float32(secondWord), 11), unitSelectionAt, unitSurfaceText)
	if selection.Dragging() {
		t.Fatal("release left drag active")
	}
	want := "beta_two 中文测试\ngamma delta\nsecond surface"
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != want {
		t.Fatalf("forward cross-surface word drag copied %q, want %q", got, want)
	}

	// Double-clicking on a line-ending newline selects the trailing word of that line,
	// whereas double-clicking an empty line stays on the newline.
	newlineAt := strings.IndexByte(unitSelectionTexts[0], '\n')
	selection.PointerWithText(unitPress(float32(newlineAt), 1, 2, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(float32(newlineAt), 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "中文测试" {
		t.Fatalf("line-end double-click copied %q, want %q", got, "中文测试")
	}
}

func TestTextSelectionPointerWithTextLineSelectionAndDrag(t *testing.T) {
	var selection TextSelection
	secondLine := strings.Index(unitSelectionTexts[0], "gamma") + 2
	selection.PointerWithText(unitPress(float32(secondLine), 1, 3, 0), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "gamma delta" {
		t.Fatalf("triple press copied %q, want %q", got, "gamma delta")
	}

	// Extending backward to the first line keeps the second line selected.
	selection.PointerWithText(selectDrag(2, 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "alpha beta_two 中文测试\ngamma delta" {
		t.Fatalf("backward line drag copied %q", got)
	}

	// Quadruple-click also selects at line granularity and extends across an empty surface.
	selection.PointerWithText(unitPress(2, 1, 4, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectDrag(0, 21), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectDrag(2, 31), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(2, 31), unitSelectionAt, unitSurfaceText)
	want := "alpha beta_two 中文测试\ngamma delta\nsecond surface line\nthird line\nomega"
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != want {
		t.Fatalf("cross-surface line drag copied %q, want %q", got, want)
	}
}

func TestTextSelectionPointerWithTextShiftClickExtendsFromClickOrSelection(t *testing.T) {
	var selection TextSelection
	// A plain click selects nothing, but leaves its anchor for Shift+click.
	selection.PointerWithText(unitPress(6, 1, 1, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(6, 1), unitSelectionAt, unitSurfaceText)
	if !selection.Empty() || selection.Dragging() {
		t.Fatalf("click left %+v", selection)
	}

	selection.PointerWithText(unitPress(14, 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(14, 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "beta_two" {
		t.Fatalf("first shift-click copied %q, want %q", got, "beta_two")
	}

	// Shift+click before the original anchor extends backward from offset 6.
	selection.PointerWithText(unitPress(0, 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(0, 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "alpha " {
		t.Fatalf("backward shift-click copied %q, want %q", got, "alpha ")
	}

	// Clamp preserves an active Shift anchor when surfaces remain, while Clear drops it.
	selection.PointerWithText(unitPress(2, 1, 1, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(2, 1), unitSelectionAt, unitSurfaceText)
	selection.Clamp(len(unitSelectionTexts), func(surface int) int { return len(unitSelectionTexts[surface]) })
	selection.PointerWithText(unitPress(5, 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(5, 1), unitSelectionAt, unitSurfaceText)
	if got := selection.Text(len(unitSelectionTexts), "\n", unitSelectedText); got != "pha" {
		t.Fatalf("shift-click after Clamp copied %q, want %q", got, "pha")
	}

	selection.Clear()
	selection.PointerWithText(unitPress(5, 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(5, 1), unitSelectionAt, unitSurfaceText)
	if !selection.Empty() {
		t.Fatalf("shift-click after Clear left %+v", selection)
	}
}

var longSelectionSurface = strings.Repeat("alpha beta_two gamma delta\n", 256)

func longSelectionAt(point gfx.Point) (TextPoint, bool) {
	if point.Y < 0 || point.Y >= 10 {
		return TextPoint{}, false
	}
	return TextPoint{Surface: 0, Offset: min(max(int(point.X), 0), len(longSelectionSurface))}, true
}

func longSelectionText(int) string { return longSelectionSurface }

func TestTextSelectionPointerWithTextDoesNotAllocate(t *testing.T) {
	var selection TextSelection
	allocs := testing.AllocsPerRun(100, func() {
		selection.PointerWithText(unitPress(6, 1, 1, 0), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectRelease(6, 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(unitPress(28, 1, 1, gfx.ModifierShift), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectRelease(28, 1), longSelectionAt, longSelectionText)

		selection.PointerWithText(unitPress(8, 1, 2, 0), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectDrag(400, 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectDrag(2, 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectRelease(2, 1), longSelectionAt, longSelectionText)

		selection.PointerWithText(unitPress(8, 1, 3, 0), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectDrag(120, 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectRelease(120, 1), longSelectionAt, longSelectionText)
		_ = selection.In(0)
	})
	if allocs != 0 {
		t.Fatalf("PointerWithText allocates %v times", allocs)
	}
}

func BenchmarkTextSelectionPointerWithTextWordDrag(b *testing.B) {
	var selection TextSelection
	selection.PointerWithText(unitPress(64, 1, 2, 0), longSelectionAt, longSelectionText)
	b.ReportAllocs()
	for b.Loop() {
		selection.PointerWithText(selectDrag(float32(len(longSelectionSurface)-8), 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectDrag(8, 1), longSelectionAt, longSelectionText)
	}
}

func BenchmarkTextSelectionPointerWithTextLineDrag(b *testing.B) {
	var selection TextSelection
	selection.PointerWithText(unitPress(64, 1, 3, 0), longSelectionAt, longSelectionText)
	b.ReportAllocs()
	for b.Loop() {
		selection.PointerWithText(selectDrag(float32(len(longSelectionSurface)-8), 1), longSelectionAt, longSelectionText)
		selection.PointerWithText(selectDrag(8, 1), longSelectionAt, longSelectionText)
	}
}

// Pointer selects by character whatever the press says: a double press or one
// with Shift is for PointerWithText, so existing callers keep their behavior.
func TestTextSelectionPointerStaysByCharacter(t *testing.T) {
	var selection TextSelection
	selection.Pointer(unitPress(2, 1, 2, 0), unitSelectionAt)
	selection.Pointer(selectRelease(2, 1), unitSelectionAt)
	if selection != (TextSelection{}) {
		t.Fatalf("a double press selected %+v", selection)
	}
	selection.Pointer(unitPress(2, 1, 1, 0), unitSelectionAt)
	selection.Pointer(selectRelease(2, 1), unitSelectionAt)
	selection.Pointer(unitPress(9, 1, 1, gfx.ModifierShift), unitSelectionAt)
	selection.Pointer(selectRelease(9, 1), unitSelectionAt)
	if selection != (TextSelection{}) {
		t.Fatalf("a Shift press extended %+v", selection)
	}
}

// Shift with a press after a double or triple press extends by words or lines and
// keeps the picked one whole, on either side of it.
func TestTextSelectionPointerWithTextShiftPressExtendsByTheUnitPicked(t *testing.T) {
	var selection TextSelection
	copied := func() string { return selection.Text(len(unitSelectionTexts), "\n", unitSelectedText) }
	beta := strings.Index(unitSelectionTexts[0], "beta_two") + 3
	selection.PointerWithText(unitPress(float32(beta), 1, 2, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(float32(beta), 1), unitSelectionAt, unitSurfaceText)

	gamma := strings.Index(unitSelectionTexts[0], "gamma") + 2
	selection.PointerWithText(unitPress(float32(gamma), 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(float32(gamma), 1), unitSelectionAt, unitSurfaceText)
	if got := copied(); got != "beta_two 中文测试\ngamma" {
		t.Fatalf("shift press after the word copied %q", got)
	}

	selection.PointerWithText(unitPress(2, 1, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(2, 1), unitSelectionAt, unitSurfaceText)
	if got := copied(); got != "alpha beta_two" {
		t.Fatalf("shift press before the word copied %q", got)
	}

	selection.PointerWithText(unitPress(float32(gamma), 1, 3, 0), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(float32(gamma), 1), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(unitPress(3, 11, 1, gfx.ModifierShift), unitSelectionAt, unitSurfaceText)
	selection.PointerWithText(selectRelease(3, 11), unitSelectionAt, unitSurfaceText)
	if got := copied(); got != "gamma delta\nsecond surface line\n" {
		t.Fatalf("shift press after the line copied %q", got)
	}
}
