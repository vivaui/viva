package components

import (
	"reflect"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestCodeEditorFoldedRowsKeepSourceOffsetsAndLogicalNumbers(t *testing.T) {
	value := "root {\n  alpha\n  beta\n}\ntail"
	fixture := newCodeFixture(value)
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 2}}
	fixture.snapshot.LineNumbers = true
	fixture.paint()
	if got := fixture.rowTexts(); !reflect.DeepEqual(got, []string{"root {", "}", "tail"}) {
		t.Fatalf("folded rows = %q", got)
	}
	if got := []int32{fixture.editor.rows[0].line, fixture.editor.rows[1].line, fixture.editor.rows[2].line}; !reflect.DeepEqual(got, []int32{0, 3, 4}) {
		t.Fatalf("logical line indexes = %v", got)
	}
	second := fixture.editor.rows[1]
	if got := fixture.editor.Move(value, int(fixture.editor.rows[0].end), TextareaMoveDown); got != int(second.end) {
		t.Fatalf("down across fold = %d, want %d", got, second.end)
	}
	_, _, line := fixture.cell()
	point := gfx.Point{X: fixture.editor.content.X + 1, Y: fixture.editor.content.Y + line + 2}
	if got, ok := fixture.editor.OffsetAt(point); !ok || got != int(second.start) {
		t.Fatalf("folded pointer placement = %d, %v", got, ok)
	}
	if y, ok := fixture.editor.YAtOffset(int(fixture.editor.rows[2].start)); !ok || y != 2*line {
		t.Fatalf("tail offset Y = %v, %v", y, ok)
	}
	if got, ok := fixture.editor.OffsetAtY(2 * line); !ok || got != int(fixture.editor.rows[2].start) {
		t.Fatalf("tail Y offset = %d, %v", got, ok)
	}
	if fixture.snapshot.Value != value {
		t.Fatal("folding changed caller text")
	}
}

func TestCodeEditorFoldedWrapAndScrollbarUseOnlyVisibleRows(t *testing.T) {
	value := "abcdefghijabcdefghij\ninside\ninside too\nafter\nlast"
	fixture := newCodeFixture(value)
	fixture.bounds.Width = fixture.widthFor(10) + codeEditorBarSize
	fixture.bounds.Height = 60
	fixture.snapshot.Wrap = true
	fixture.snapshot.ScrollbarID = gfx.Item(7)
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 2}}
	fixture.paint()
	if got := fixture.rowTexts(); !reflect.DeepEqual(got, []string{"abcdefghij", "abcdefghij", "after", "last"}) {
		t.Fatalf("wrapped fold rows = %q", got)
	}
	if fixture.editor.barV.MaxOffsetY <= 0 || fixture.editor.barV.MaxOffsetY >= 4*fixture.editor.lineHeight {
		t.Fatalf("folded scrollbar extent = %v", fixture.editor.barV.MaxOffsetY)
	}
	fixture.snapshot.FoldedLines = nil
	fixture.paint()
	if len(fixture.editor.rows) != 6 {
		t.Fatalf("expanding fold retained hidden rows: %d", len(fixture.editor.rows))
	}
}

func TestCodeEditorFoldMarkersExposeOnlyVisibleGutterButtons(t *testing.T) {
	fixture := newCodeFixture("head\nhidden\nvisible")
	marker := gfx.RGB(32, 88, 161)
	fixture.snapshot.MarkerGutter = true
	fixture.snapshot.GutterMarkers = []CodeEditorGutterMarker{{Line: 0, Color: marker}}
	fixture.snapshot.FoldGutter = true
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 1}}
	fixture.snapshot.FoldMarkers = []CodeEditorFoldMarker{
		{Line: 0, ID: gfx.Item(20), Collapsed: true},
		{Line: 1, ID: gfx.Item(21)},
		{Line: 2, ID: gfx.Item(22)},
	}
	fixture.paint()
	hits := map[gfx.ID]gfx.Hit{}
	for _, hit := range fixture.canvas.Hits() {
		hits[hit.ID] = hit
	}
	if _, hidden := hits[gfx.Item(21)]; hidden {
		t.Fatal("fold marker for a hidden logical line was hit-testable")
	}
	for _, id := range []gfx.ID{gfx.Item(20), gfx.Item(22)} {
		hit, ok := hits[id]
		if !ok || hit.Role != gfx.RoleButton || hit.Bounds.Width < 12 || hit.Label == "" {
			t.Fatalf("fold marker %v = %+v, %v", id, hit, ok)
		}
	}
	if markers := fixture.fills(marker); len(markers) != 1 || hits[gfx.Item(20)].Bounds.X >= markers[0].X {
		t.Fatalf("fold and bookmark gutter lanes overlap: fold=%+v bookmark=%+v", hits[gfx.Item(20)].Bounds, markers)
	}
}

func TestCodeEditorFoldedSteadyPaintKeepsItsRowCache(t *testing.T) {
	fixture := newCodeFixture("head\ninside\nafter")
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 1}}
	fixture.paint()
	if allocations := testing.AllocsPerRun(100, fixture.paint); allocations != 0 {
		t.Fatalf("steady folded paint allocated %g times", allocations)
	}
}

func TestCodeEditorFoldRangesIgnoreInvalidAndOverlappingEntries(t *testing.T) {
	fixture := newCodeFixture("head\ninside\nafter\nlast")
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{
		{Header: -1, LastLine: 2},
		{Header: 0, LastLine: 1},
		{Header: 0, LastLine: 2},
		{Header: 2, LastLine: 99},
	}
	fixture.paint()
	if got := fixture.rowTexts(); !reflect.DeepEqual(got, []string{"head", "after", "last"}) {
		t.Fatalf("invalid ranges hid the wrong lines: %q", got)
	}
	if allocations := testing.AllocsPerRun(50, fixture.paint); allocations != 0 {
		t.Fatalf("unchanged invalid fold input allocated %g times", allocations)
	}
}

func TestCodeEditorFoldMarkerSteadyPaintDoesNotAllocate(t *testing.T) {
	fixture := newCodeFixture("head\ninside\nafter")
	fixture.snapshot.FoldMarkers = []CodeEditorFoldMarker{{Line: 0, ID: gfx.Item(20), Collapsed: true}}
	fixture.paint()
	if allocations := testing.AllocsPerRun(50, fixture.paint); allocations != 0 {
		t.Fatalf("steady fold-marker paint allocated %g times", allocations)
	}
}

func TestCodeEditorHiddenOffsetTakesTheFoldHeaderRow(t *testing.T) {
	value := "head\naa\nbb\ncc\ntail"
	fixture := newCodeFixture(value)
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 3}}
	fixture.paint()
	// Offset 6 is inside "bb", which the fold hides. It stands for the header row,
	// so it reports that row's top instead of sliding onto the row below it.
	if y, ok := fixture.editor.YAtOffset(6); !ok || y != 0 {
		t.Fatalf("hidden offset y = %v, ok = %v, want the header row top 0", y, ok)
	}
	// A visible offset still reports its own row.
	want := fixture.editor.lineHeight
	if got, ok := fixture.editor.YAtOffset(int(fixture.editor.rows[1].start)); !ok || got != want {
		t.Fatalf("visible offset y = %v, ok = %v, want %v", got, ok, want)
	}
}

func TestCodeEditorFoldedHeaderDrawsEllipsisBadgeAndExposesPlaceholderHit(t *testing.T) {
	value := "abcdefghijabcdefghij\ninside\nafter"
	fixture := newCodeFixture(value)
	fixture.bounds.Width = fixture.widthFor(12) + codeEditorBarSize
	fixture.snapshot.Wrap = true
	fixture.snapshot.FoldGutter = true
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 1}}
	fixture.snapshot.FoldMarkers = []CodeEditorFoldMarker{
		{Line: 0, ID: gfx.Item(30), PlaceholderID: gfx.Item(31), Collapsed: true, Label: "Expand block"},
	}
	fixture.paint()

	ellipsisCount := 0
	for _, item := range fixture.canvas.Texts() {
		if item.Value == "..." {
			ellipsisCount++
		}
	}
	if ellipsisCount != 1 {
		t.Fatalf("ellipsis label count = %d, want 1", ellipsisCount)
	}

	hits := map[gfx.ID]gfx.Hit{}
	for _, hit := range fixture.canvas.Hits() {
		hits[hit.ID] = hit
	}
	badgeHit, ok := hits[gfx.Item(31)]
	if !ok || badgeHit.Role != gfx.RoleButton || badgeHit.Label != "Expand block" {
		t.Fatalf("placeholder hit = %+v, ok=%v", badgeHit, ok)
	}
	if badgeHit.Bounds.X <= fixture.editor.content.X || badgeHit.Bounds.Y < fixture.editor.content.Y+fixture.editor.lineHeight {
		t.Fatalf("placeholder badge expected on second wrapped row of header, got %+v", badgeHit.Bounds)
	}
}

func TestCodeEditorFoldEllipsisSteadyPaintDoesNotAllocate(t *testing.T) {
	fixture := newCodeFixture("head\ninside\nafter")
	fixture.snapshot.FoldGutter = true
	fixture.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 1}}
	fixture.snapshot.FoldMarkers = []CodeEditorFoldMarker{
		{Line: 0, ID: gfx.Item(30), PlaceholderID: gfx.Item(31), Collapsed: true},
	}
	fixture.paint()
	if allocations := testing.AllocsPerRun(50, fixture.paint); allocations != 0 {
		t.Fatalf("steady fold-ellipsis paint allocated %g times", allocations)
	}
}

func TestCodeEditorFoldStateFollowsEditsAboveAndCachesParse(t *testing.T) {
	var state CodeEditorFoldState
	parseCalls := 0
	parse := func(src string) []CodeEditorFoldRange {
		parseCalls++
		lines := []string{}
		start := 0
		for i := 0; i <= len(src); i++ {
			if i == len(src) || src[i] == '\n' {
				lines = append(lines, src[start:i])
				start = i + 1
			}
		}
		var out []CodeEditorFoldRange
		for i, line := range lines {
			if line == "block {" && i+2 < len(lines) && lines[i+2] == "}" {
				out = append(out, CodeEditorFoldRange{Header: i, LastLine: i + 1})
			}
		}
		return out
	}

	v1 := "top = 1\nblock {\n  inside = 2\n}\n"
	if !state.Sync(v1, parse) {
		t.Fatal("first Sync should parse")
	}
	if state.Sync(v1, parse) {
		t.Fatal("unchanged text should not re-parse")
	}
	if parseCalls != 1 {
		t.Fatalf("parseCalls = %d, want 1", parseCalls)
	}

	if !state.Toggle(1) || !state.IsCollapsed(1) {
		t.Fatal("expected line 1 to collapse")
	}

	// Insert two lines above the collapsed block; the fold must shift from line 1 to line 3.
	v2 := "new1 = 0\nnew2 = 0\ntop = 1\nblock {\n  inside = 2\n}\n"
	state.Sync(v2, parse)
	if state.IsCollapsed(1) {
		t.Fatal("stale line 1 remained collapsed after inserting lines above")
	}
	if !state.IsCollapsed(3) {
		t.Fatal("expected fold to follow block header to line 3")
	}

	// Delete one line above; the fold must shift from line 3 to line 2.
	v3 := "new1 = 0\ntop = 1\nblock {\n  inside = 2\n}\n"
	state.Sync(v3, parse)
	if !state.IsCollapsed(2) {
		t.Fatal("expected fold to follow block header to line 2")
	}

	// Prepending lines before a fold at line 0 must shift it too.
	state.Reset()
	v0 := "block {\n  inside = 2\n}\n"
	state.Sync(v0, parse)
	state.Toggle(0)
	state.Sync("header = 0\n"+v0, parse)
	if state.IsCollapsed(0) || !state.IsCollapsed(1) {
		t.Fatal("expected line 0 fold to shift to line 1 after prepending a line")
	}
}

func TestCodeEditorFoldStateMarksWhereBlocksEnd(t *testing.T) {
	var state CodeEditorFoldState
	id := func(line int) gfx.ID { return gfx.ID{} }
	state.EndID = id
	state.Sync("a\nb\nc\nd\ne\nf", func(string) []CodeEditorFoldRange {
		return []CodeEditorFoldRange{{Header: 0, LastLine: 1, EndLine: 2}, {Header: 3, LastLine: 5}, {Header: 4, LastLine: 5}}
	})
	_, markers := state.Snapshot("fold", "unfold", id, id)
	var got []int
	for _, marker := range markers {
		line := marker.Line
		if marker.End {
			line = -line
		}
		got = append(got, line)
	}
	if want := []int{0, -2, 3, 4, -5}; !slices.Equal(got, want) {
		t.Fatalf("markers %v, want %v", got, want)
	}
	if !state.FoldAll() || state.FoldAll() {
		t.Fatal("FoldAll reports whether it changed anything")
	}
	if folded, markers := state.Snapshot("fold", "unfold", id, id); len(folded) != 2 || len(markers) != 3 {
		t.Fatalf("folded %v with %d markers", folded, len(markers))
	}
}
