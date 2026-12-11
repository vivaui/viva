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
