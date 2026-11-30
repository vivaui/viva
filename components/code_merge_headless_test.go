//go:build darwin || windows || linux

package components_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
)

func TestCodeMergeHeadlessAcceptButtonAndNativeResultInput(t *testing.T) {
	var tree gfx.Tree
	scope := tree.Feature("merge")
	resultID := tree.ID(scope, "result")
	actionID := tree.ID(scope, "accept-incoming")
	var editor text.Editor
	editor.Insert("head\nchoice\ntail")
	var merge components.CodeMerge
	var selected bool
	config := app.Config{
		Title: "Merge comparison", Width: 840, Height: 220,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.SetTree(&tree)
			value := editor.String()
			merge.Paint(canvas, gfx.DarkTheme(), gfx.Rect{Width: size.Width, Height: size.Height}, components.CodeMergeSnapshot{
				Current: strings.Split("head\nlocal\ntail", "\n"), Incoming: strings.Split("head\nremote\ntail", "\n"),
				Rows: []components.CodeMergeRow{
					{CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
					{CurrentLine: 1, ResultLine: 1, IncomingLine: 1, CurrentChanged: true, IncomingChanged: true},
					{CurrentLine: 2, ResultLine: 2, IncomingLine: 2},
				},
				Editor: components.CodeDiffSnapshot{ID: resultID, Label: "Result", Value: value,
					Caret: editor.ByteOffset(editor.Caret()), Focused: canvas.Focused() == resultID, ShowCaret: true},
				Actions: []components.CodeMergeAction{{Row: 1, Incoming: true, ID: actionID, Label: "Accept"}},
			})
			if canvas.Clicked(actionID) {
				selected = true
			}
		},
		TextInput: func(context app.TextInputContext) *app.TextInput {
			if context.ID != resultID {
				return nil
			}
			return &app.TextInput{Editor: &editor}
		},
	}
	session, err := headless.Open(config, nil, headless.Options{Scale: 1.25})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	var result, action gfx.Rect
	for _, hit := range session.Snapshot().Hits {
		switch hit.ID {
		case resultID:
			result = hit.Bounds
		case actionID:
			action = hit.Bounds
		}
	}
	if result.Width <= 0 || action.Width <= 0 {
		t.Fatalf("missing result or action: result=%+v action=%+v", result, action)
	}
	if err := session.Click(result.X+12, result.Y+result.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("x"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(editor.String(), "x") {
		t.Fatal("native input did not edit the center result")
	}
	if err := session.Click(action.X+action.Width/2, action.Y+action.Height/2); err != nil {
		t.Fatal(err)
	}
	if !selected {
		t.Fatal("incoming row action did not receive a click")
	}
	if dir := os.Getenv("VIVA_MERGE_SCREENSHOT_DIR"); dir != "" {
		if err := session.Screenshot(filepath.Join(dir, "merge.png")); err != nil {
			t.Fatal(err)
		}
	}
}

// A caller resolves two conflicts through the merge's public API: accepting a
// side, navigating from the native caret to the next unresolved conflict, and
// editing it by typing. The remaining count closes at zero.
func TestCodeMergeHeadlessResolvesConflictsByAcceptingNavigatingAndTyping(t *testing.T) {
	var tree gfx.Tree
	scope := tree.Feature("merge-conflicts")
	resultID := tree.ID(scope, "result")
	acceptID := tree.ID(scope, "accept-incoming")
	current := strings.Split("head\nlocal one\nmiddle\nlocal two\ntail", "\n")
	incoming := strings.Split("head\nremote one\nmiddle\nremote two\ntail", "\n")
	var editor text.Editor
	editor.Insert(strings.Join(current, "\n"))
	editor.MoveTo(0, false)
	var merge components.CodeMerge
	conflicts := []components.CodeMergeConflict{{Start: 1, End: 2}, {Start: 3, End: 4}}
	accepted := [2]bool{}
	rows := make([]components.CodeMergeRow, len(current))
	for line := range rows {
		changed := line == 1 || line == 3
		rows[line] = components.CodeMergeRow{CurrentLine: line, ResultLine: line, IncomingLine: line, CurrentChanged: changed, IncomingChanged: changed}
	}
	var snapshot components.CodeMergeSnapshot
	remaining := -1
	navigate := false
	config := app.Config{
		Title: "Merge conflicts", Width: 900, Height: 260,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.SetTree(&tree)
			value := editor.String()
			lines := strings.Split(value, "\n")
			// The caller's policy: a conflict is resolved once a side is accepted
			// or its result line no longer matches what the merge started with.
			for index := range conflicts {
				line := conflicts[index].Start
				conflicts[index].Resolved = accepted[index] || line >= len(lines) || lines[line] != current[line]
			}
			var actions []components.CodeMergeAction
			if !conflicts[0].Resolved {
				actions = append(actions, components.CodeMergeAction{Row: conflicts[0].Start, Incoming: true, ID: acceptID, Label: "Accept"})
			}
			snapshot = components.CodeMergeSnapshot{
				Current: current, Incoming: incoming, Rows: rows, Conflicts: conflicts,
				Editor: components.CodeDiffSnapshot{ID: resultID, Label: "Result", Value: value,
					Caret: editor.ByteOffset(editor.Caret()), Focused: canvas.Focused() == resultID, ShowCaret: true},
				Actions: actions,
			}
			remaining = snapshot.Unresolved()
			merge.Paint(canvas, gfx.DarkTheme(), gfx.Rect{Width: size.Width, Height: size.Height - 30}, snapshot)
			if canvas.Clicked(acceptID) {
				line := conflicts[0].Start
				start := editor.RuneIndex(strings.Index(value, current[line]))
				editor.ReplaceRange(text.Range{Start: start, End: start + len([]rune(current[line]))}, incoming[line])
				accepted[0] = true
			}
			if navigate {
				navigate = false
				from := -1
				if row, ok := merge.RowOfOffset(editor.ByteOffset(editor.Caret())); ok {
					from = row
				}
				if index, ok := snapshot.NextConflict(from, true); ok {
					merge.RevealRow(conflicts[index].Start)
					if offset, ok := merge.RowOffset(conflicts[index].Start); ok {
						editor.MoveTo(editor.RuneIndex(offset), false)
					}
				}
			}
		},
		// F7 goes to the next conflict, as in mature diff and merge tools.
		OnKey: func(event gfx.KeyEvent) gfx.EventResult {
			if event.Key != gfx.KeyF7 {
				return gfx.EventResult{}
			}
			navigate = true
			return gfx.EventResult{Handled: true, Repaint: true}
		},
		TextInput: func(context app.TextInputContext) *app.TextInput {
			if context.ID != resultID {
				return nil
			}
			return &app.TextInput{Editor: &editor}
		},
	}
	session, err := headless.Open(config, nil, headless.Options{Scale: 1.25})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if remaining != 2 {
		t.Fatalf("a fresh merge reports %d unresolved conflicts, want 2", remaining)
	}
	clickHit := func(id gfx.ID) {
		t.Helper()
		for _, hit := range session.Snapshot().Hits {
			if hit.ID == id {
				if err := session.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("no hit region for %v", id)
	}
	clickHit(acceptID)
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(editor.String(), "remote one") || remaining != 1 {
		t.Fatalf("accepting the incoming side left %q with %d unresolved", editor.String(), remaining)
	}
	clickHit(resultID)
	editor.MoveTo(0, false)
	if err := session.Driver().Key(gfx.KeyF7, 0); err != nil {
		t.Fatal(err)
	}
	if got := editor.ByteOffset(editor.Caret()); got != strings.Index(editor.String(), "local two") {
		t.Fatalf("next conflict put the caret at %d in %q, want the start of the second conflict", got, editor.String())
	}
	if err := session.Type("edited "); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(editor.String(), "edited local two") || remaining != 0 {
		t.Fatalf("typing in the second conflict left %q with %d unresolved", editor.String(), remaining)
	}
	if _, ok := snapshot.NextConflict(-1, true); ok {
		t.Fatal("a resolved merge still offers a conflict to navigate to")
	}
}
