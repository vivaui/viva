package components

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestCodeMergePaintsThreeAlignedSourcesAndEditsResult(t *testing.T) {
	var canvas gfx.Canvas
	var merge CodeMerge
	result := "header\nchoice\ntail"
	snapshot := CodeMergeSnapshot{
		Current:  strings.Split("header\nlocal\ntail", "\n"),
		Incoming: strings.Split("header\nremote\ntail", "\n"),
		Rows: []CodeMergeRow{
			{CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
			{CurrentLine: 1, ResultLine: 1, IncomingLine: 1, CurrentChanged: true, IncomingChanged: true},
			{CurrentLine: 2, ResultLine: 2, IncomingLine: 2},
		},
		Editor:           CodeDiffSnapshot{ID: gfx.Item(15), Label: "Result", Value: result, Focused: true, ShowCaret: true, Caret: len("header\nchoice")},
		CurrentActionID:  gfx.Item(16),
		IncomingActionID: gfx.Item(17),
		Actions:          []CodeMergeAction{{Row: 1, Incoming: true, ID: gfx.Item(18), Label: "Accept"}},
	}
	merge.Paint(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 900, Height: 190}, snapshot)
	for _, word := range []string{"local", "choice", "remote"} {
		found := false
		for _, label := range canvas.Texts() {
			found = found || strings.Contains(label.Value, word)
		}
		if !found {
			t.Fatalf("source %q was not painted", word)
		}
	}
	if _, shown := merge.CaretBounds(); !shown {
		t.Fatal("result caret was not painted")
	}
	for _, action := range []struct {
		region   gfx.Rect
		incoming bool
	}{
		{merge.currentAction, false}, {merge.incomingAction, true},
	} {
		row, incoming, ok := merge.ActionAt(gfx.Point{X: action.region.X + 1, Y: action.region.Y + merge.rowHeight*1.5})
		if !ok || row != 1 || incoming != action.incoming {
			t.Fatalf("action at %+v: row=%d incoming=%t ok=%t", action.region, row, incoming, ok)
		}
	}
	hits := canvas.Hits()
	for index := range hits {
		hit := &hits[index]
		if hit.ID == gfx.Item(18) && (hit.Role != gfx.RoleButton || hit.Bounds.Height > merge.rowHeight) {
			t.Fatalf("merge action is not row-sized: %+v", hit)
		}
		if hit.ID == snapshot.Editor.ID {
			text := hitText(&canvas, hit)
			if hit.Value != result || text.Placement != &merge || !hit.Multiline {
				t.Fatalf("editable result = %+v", hit)
			}
			return
		}
	}
	t.Fatal("result had no native text input region")
}

func TestCodeMergeFollowsCallerAlignmentAfterResultAddsALine(t *testing.T) {
	var canvas gfx.Canvas
	var merge CodeMerge
	lines := strings.Split("head\ntail", "\n")
	snapshot := CodeMergeSnapshot{
		Current: lines, Incoming: lines,
		Rows:             []CodeMergeRow{{CurrentLine: 0, ResultLine: 0, IncomingLine: 0}, {CurrentLine: 1, ResultLine: 1, IncomingLine: 1}},
		Editor:           CodeDiffSnapshot{ID: gfx.Item(20), Value: "head\ntail", Focused: true, ShowCaret: true},
		IncomingActionID: gfx.Item(21),
	}
	paint := func() {
		canvas.Reset()
		merge.Paint(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 700, Height: 210}, snapshot)
	}
	paint()
	snapshot.Editor.Value = "head\ninserted\ntail"
	snapshot.Rows = []CodeMergeRow{
		{CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
		{CurrentLine: -1, ResultLine: 1, IncomingLine: -1},
		{CurrentLine: 1, ResultLine: 2, IncomingLine: 1},
	}
	snapshot.Editor.Caret = len("head\ninserted")
	paint()
	point := gfx.Point{X: merge.rightCode.X + 1, Y: merge.rightCode.Y + merge.rowHeight*1.5}
	if offset, ok := merge.OffsetAt(point); !ok || offset != len("head\n") {
		t.Fatalf("result input mapped to offset %d, ok=%t", offset, ok)
	}
	point.X = merge.incomingAction.X + 1
	if row, line, incoming, ok := merge.GutterAt(point); !ok || row != 1 || line != -1 || !incoming {
		t.Fatalf("empty incoming row = %d %d %t %t", row, line, incoming, ok)
	}
	if _, shown := merge.CaretBounds(); !shown {
		t.Fatal("new result line lost its caret")
	}
}

func TestCodeMergeKeepsAllThreePanesAlignedWhenScrolled(t *testing.T) {
	var current, result, incoming []string
	var rows []CodeMergeRow
	for index := range 80 {
		current = append(current, "current "+strings.Repeat("x", index+1))
		result = append(result, "result "+strings.Repeat("x", index+1))
		incoming = append(incoming, "incoming "+strings.Repeat("x", index+1))
		rows = append(rows, CodeMergeRow{CurrentLine: index, ResultLine: index, IncomingLine: index})
	}
	snapshot := CodeMergeSnapshot{Current: current, Incoming: incoming, Rows: rows,
		Editor: CodeDiffSnapshot{ID: gfx.Item(20), Value: strings.Join(result, "\n")}}
	var canvas gfx.Canvas
	var merge CodeMerge
	paint := func() {
		canvas.Reset()
		merge.Paint(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 900, Height: 220}, snapshot)
	}
	paint()
	if merge.Geometry.MaxOffsetY <= 0 {
		t.Fatal("the comparison cannot scroll")
	}
	merge.ScrollTo(0, merge.rowHeight*20)
	paint()
	for _, pane := range []struct {
		point gfx.Point
		want  int
	}{
		{gfx.Point{X: merge.currentAction.X + 1, Y: merge.currentAction.Y + merge.rowHeight/2}, 20},
		{gfx.Point{X: merge.incomingAction.X + 1, Y: merge.incomingAction.Y + merge.rowHeight/2}, 20},
	} {
		row, _, _, ok := merge.GutterAt(pane.point)
		if !ok || row != pane.want {
			t.Fatalf("source pane row = %d, ok=%t", row, ok)
		}
	}
	if offset, ok := merge.OffsetAt(gfx.Point{X: merge.rightCode.X + 1, Y: merge.rightCode.Y + merge.rowHeight/2}); !ok || offset != len(strings.Join(result[:20], "\n"))+1 {
		t.Fatalf("scrolled result offset = %d, ok=%t", offset, ok)
	}
}

func BenchmarkCodeMergePaint(b *testing.B) {
	var canvas gfx.Canvas
	var merge CodeMerge
	lines := strings.Split(strings.Repeat("unchanged line\n", 100), "\n")
	rows := make([]CodeMergeRow, len(lines))
	for index := range rows {
		rows[index] = CodeMergeRow{CurrentLine: index, ResultLine: index, IncomingLine: index}
	}
	snapshot := CodeMergeSnapshot{Current: lines, Incoming: lines, Rows: rows,
		Editor: CodeDiffSnapshot{ID: gfx.Item(15), Value: strings.Join(lines, "\n")}}
	theme := gfx.DarkTheme()
	bounds := gfx.Rect{Width: 900, Height: 190}
	merge.Paint(&canvas, theme, bounds, snapshot)
	b.ReportAllocs()
	for range b.N {
		canvas.Reset()
		merge.Paint(&canvas, theme, bounds, snapshot)
	}
}

func TestCodeMergeConflictNavigationSkipsResolvedConflicts(t *testing.T) {
	snapshot := CodeMergeSnapshot{Conflicts: []CodeMergeConflict{
		{Start: 1, End: 2}, {Start: 3, End: 4, Resolved: true}, {Start: 5, End: 7},
	}}
	if got := snapshot.Unresolved(); got != 2 {
		t.Fatalf("Unresolved() = %d, want 2", got)
	}
	for _, step := range []struct {
		row       int
		forward   bool
		want      int
		wantFound bool
	}{
		{row: -1, forward: true, want: 0, wantFound: true},
		{row: 1, forward: true, want: 2, wantFound: true},
		{row: 5, forward: true, wantFound: false},
		{row: 5, forward: false, want: 0, wantFound: true},
		{row: 1, forward: false, wantFound: false},
	} {
		got, found := snapshot.NextConflict(step.row, step.forward)
		if found != step.wantFound || found && got != step.want {
			t.Fatalf("NextConflict(%d, %t) = %d, %t; want %d, %t", step.row, step.forward, got, found, step.want, step.wantFound)
		}
	}
	snapshot.Conflicts[0].Resolved, snapshot.Conflicts[2].Resolved = true, true
	if _, found := snapshot.NextConflict(-1, true); found || snapshot.Unresolved() != 0 {
		t.Fatal("a fully resolved merge still offers a conflict")
	}
}

// The result can gain a line no source has; mapping the caret to its aligned
// row and a row back to the result must agree with the caller's alignment.
func TestCodeMergeMapsResultOffsetsToAlignedRows(t *testing.T) {
	var canvas gfx.Canvas
	var merge CodeMerge
	current := strings.Split("head\nlocal\ntail", "\n")
	result := "head\nlocal\nadded\ntail"
	snapshot := CodeMergeSnapshot{
		Current: current, Incoming: current,
		Rows: []CodeMergeRow{
			{CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
			{CurrentLine: -1, ResultLine: -1, IncomingLine: -1, IncomingChanged: true},
			{CurrentLine: 1, ResultLine: 1, IncomingLine: 1},
			{CurrentLine: -1, ResultLine: 2, IncomingLine: -1, CurrentChanged: true},
			{CurrentLine: 2, ResultLine: 3, IncomingLine: 2},
		},
		Editor: CodeDiffSnapshot{ID: gfx.Item(30), Value: result},
	}
	merge.Paint(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 900, Height: 200}, snapshot)
	lines := strings.Split(result, "\n")
	start := 0
	for line, value := range lines {
		row := -1
		for index, aligned := range snapshot.Rows {
			if aligned.ResultLine == line {
				row = index
			}
		}
		for _, offset := range []int{start, start + len(value)} {
			if got, ok := merge.RowOfOffset(offset); !ok || got != row {
				t.Fatalf("RowOfOffset(%d) = %d, %t; want row %d", offset, got, ok, row)
			}
		}
		if got, ok := merge.RowOffset(row); !ok || got != start {
			t.Fatalf("RowOffset(%d) = %d, %t; want %d", row, got, ok, start)
		}
		start += len(value) + 1
	}
	// A row the result has no line on puts the caret where the next line starts.
	if got, ok := merge.RowOffset(1); !ok || got != len("head\n") {
		t.Fatalf("RowOffset of a row without a result line = %d, %t", got, ok)
	}
	if _, ok := merge.RowOffset(len(snapshot.Rows)); ok {
		t.Fatal("RowOffset accepted a row past the alignment")
	}
}
