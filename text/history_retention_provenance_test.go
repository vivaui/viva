package text

import (
	"strings"
	"testing"
)

func TestHistoryConsumerSurvivesUndoPrefixRetirement(t *testing.T) {
	editor := NewEditor("base")
	editor.EnableTentativeComposition()
	cursor, size, ok := editor.TrackHistory()
	if !ok || size != 4 {
		t.Fatal("bootstrap")
	}
	for i := 0; i < 300; i++ {
		editor.MoveTo(editor.RuneCount(), false)
		editor.BreakUndoGroup()
		editor.Insert("x")
		frames, next, ok := editor.HistorySince(cursor)
		if !ok || len(frames) != 1 {
			t.Fatalf("edit %d: %d frames available=%v", i, len(frames), ok)
		}
		cursor = next
	}
	for i := 0; i < 20; i++ {
		if !editor.Undo() {
			t.Fatal("undo")
		}
		frames, next, ok := editor.HistorySince(cursor)
		if !ok || len(frames) != 1 || frames[0].Steps[0].Operation != HistoryUndo {
			t.Fatal("retained Undo delivery")
		}
		cursor = next
	}
}

func TestHistoryConsumerSurvivesOversizedUndoUnit(t *testing.T) {
	editor := NewEditor("base")
	editor.EnableTentativeComposition()
	cursor, _, ok := editor.TrackHistory()
	if !ok {
		t.Fatal("bootstrap")
	}
	editor.MoveTo(editor.RuneCount(), false)
	editor.Paste(strings.Repeat("x", maxSingleEditRunes+1))
	frames, cursor, ok := editor.HistorySince(cursor)
	if !ok || len(frames) != 1 {
		t.Fatalf("oversized paste: %d frames available=%v", len(frames), ok)
	}
	editor.Insert("next")
	frames, _, ok = editor.HistorySince(cursor)
	if !ok || len(frames) != 1 {
		t.Fatal("producer permanently unavailable after oversized paste")
	}
}

func TestRetiringUndoPrefixInvalidatesUnreachableSavedBoundary(t *testing.T) {
	for _, detached := range []bool{false, true} {
		editor := NewEditor("")
		cursor, _, ok := editor.TrackHistory()
		if !ok {
			t.Fatal("bootstrap")
		}
		editor.SetSavePoint()
		editor.Insert("a")
		editor.BreakUndoGroup()
		editor.SetSavePoint()
		editor.Insert("b")
		editor.BreakUndoGroup()
		if detached {
			editor.SetSavePoint()
		}
		editor.Undo()
		editor.Insert("c")
		editor.BreakUndoGroup()
		for range 300 {
			editor.Insert("x")
			editor.BreakUndoGroup()
			frames, next, ok := editor.HistorySince(cursor)
			if !ok {
				t.Fatal("delivery unavailable")
			}
			cursor = next
			for _, frame := range frames {
				for _, step := range frame.Steps {
					if step.Context.Save >= 0 && step.Context.Save < step.Context.RetainedFrom {
						t.Fatalf("unreachable save leaked: %+v", step.Context)
					}
					if step.Context.Detach >= 0 && step.Context.Detach < step.Context.RetainedFrom {
						t.Fatalf("unreachable detach leaked: %+v", step.Context)
					}
				}
			}
		}
	}
}

func TestOversizedDeliveryFrameDoesNotClearRetainableUndo(t *testing.T) {
	editor := NewEditor("a")
	editor.TrackHistory()
	editor.Insert("b")
	history := editor.historyState()
	// Reproduce metadata pressure independently of a large text payload.
	steps := make([]HistoryStep, maxSingleEditRunes/historyStepRunes)
	history.frames = []HistoryFrame{{To: history.cursor(), Steps: steps}}
	history.frameCapacity = 1
	history.cost = historyHeaderRunes + historyFrameRunes + cap(steps)*historyStepRunes
	editor.enforceHistoryBudget()
	editor.trimHistory()
	if !editor.CanUndo() || !editor.Undo() || editor.String() != "a" {
		t.Fatal("oversized delivery metadata erased otherwise retainable Undo")
	}
}

func TestRequireUndoAllowsProvenNativePrefixRetirement(t *testing.T) {
	editor := NewEditor("")
	cursor, _, _ := editor.TrackHistory()
	for range maxHistoryEntries {
		editor.Insert("x")
		editor.BreakUndoGroup()
		_, next, ok := editor.HistorySince(cursor)
		if !ok {
			t.Fatal("delivery lost")
		}
		cursor = next
	}
	after := Range{End: 1}
	if err := editor.ReplaceRangesWith([]Replacement{{Range: Range{End: 1}, Text: "a"}}, ReplaceRangesOptions{AfterSelection: &after, RequireUndo: true}); err != nil {
		t.Fatal(err)
	}
	frames, _, ok := editor.HistorySince(cursor)
	if !ok || len(frames) != 1 {
		t.Fatal("retirement discarded current frame")
	}
	if !editor.Undo() || editor.String() != strings.Repeat("x", maxHistoryEntries) {
		t.Fatal("new action is not retained")
	}
}

func TestLargePasteKeepsUndoAfterRetiringPrefix(t *testing.T) {
	for _, tentative := range []bool{false, true} {
		for _, prefix := range []string{"", strings.Repeat("p", 1024)} {
			editor := NewEditor("")
			if tentative {
				editor.EnableTentativeComposition()
			}
			cursor, _, _ := editor.TrackHistory()
			if prefix != "" {
				editor.Paste(prefix)
				if _, _, ok := editor.HistorySince(cursor); !ok {
					t.Fatal("prefix delivery unavailable")
				}
			}
			editor.Paste(strings.Repeat("x", 4*1024*1024-125))
			if !editor.CanUndo() || !editor.Undo() || editor.String() != prefix {
				t.Fatalf("tentative %v prefix length %d: latest paste lost Undo", tentative, len(prefix))
			}
			if !editor.Redo() || editor.RuneCount() != len(prefix)+4*1024*1024-125 {
				t.Fatalf("tentative %v prefix length %d: latest paste lost Redo", tentative, len(prefix))
			}
		}
	}
}
