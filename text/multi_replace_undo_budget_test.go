package text

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func sparseLineEndingBatch(editor *Editor) []Replacement {
	value := editor.String()
	first, last := editor.RuneIndex(strings.IndexByte(value, '\n')), editor.RuneIndex(strings.LastIndexByte(value, '\n'))
	return []Replacement{{Range: Range{Start: first, End: first + 1}, Text: "\r\n"}, {Range: Range{Start: last, End: last + 1}, Text: "\r\n"}}
}

func TestRequireUndoRejectsLargeSparseBatchWithoutMutation(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "producer"}[tracked], func(t *testing.T) {
			editor := NewEditor("a\n" + strings.Repeat("x", 3<<20) + "\n")
			var cursor HistoryCursor
			if tracked {
				cursor = mustTrackHistory(t, editor)
			}
			editor.SetSelection(Range{Start: 7, End: 2})
			before, selection, caret := editor.String(), editor.Selection(), editor.Caret()
			edits := sparseLineEndingBatch(editor)
			for _, check := range []func([]Replacement, ReplaceRangesOptions) error{editor.ValidateReplaceRanges, editor.ReplaceRangesWith} {
				if err := check(edits, ReplaceRangesOptions{RequireUndo: true}); !errors.Is(err, ErrUndoBudget) {
					t.Fatalf("undo preflight=%v", err)
				}
				if editor.String() != before || editor.Selection() != selection || editor.Caret() != caret || editor.CanUndo() || editor.CanRedo() {
					t.Fatal("refusal changed source, selection or history")
				}
				if tracked {
					frames, latest, ok := editor.HistorySince(cursor)
					if !ok || latest != cursor || len(frames) != 0 {
						t.Fatal("refusal invalidated or advanced the producer")
					}
				}
			}
		})
	}
}

func TestRequireUndoRejectsProducerInvalidationFromPrefixEviction(t *testing.T) {
	value := "a\n" + strings.Repeat("x", 1<<20) + "\n"
	editor := NewEditor(value)
	cursor := mustTrackHistory(t, editor)
	editor.MoveTo(0, false)
	editor.Insert("b")
	editor.BreakUndoGroup()
	_, cursor, _ = editor.HistorySince(cursor)
	before := editor.String()
	if err := editor.ReplaceRangesWith(sparseLineEndingBatch(editor), ReplaceRangesOptions{RequireUndo: true}); !errors.Is(err, ErrUndoBudget) {
		t.Fatalf("prefix budget=%v", err)
	}
	if editor.String() != before || !editor.CanUndo() {
		t.Fatal("rejection changed the retained input")
	}
	if frames, _, ok := editor.HistorySince(cursor); !ok || len(frames) != 0 {
		t.Fatal("prefix refusal changed producer")
	}
	if !editor.Undo() || editor.String() != value {
		t.Fatal("the preexisting Undo was changed")
	}
}

func TestRequireUndoRetainsLargeSingleUnitAndDiscardsOnlyRedoOnCommit(t *testing.T) {
	value := "a\n" + strings.Repeat("x", 1<<20) + "\n"
	for _, redo := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "redo"}[redo], func(t *testing.T) {
			editor := NewEditor(value)
			cursor := mustTrackHistory(t, editor)
			if !editor.EnableTentativeComposition() {
				t.Fatal("native composition capability")
			}
			if redo {
				editor.Insert("old redo")
				editor.Undo()
				_, cursor, _ = editor.HistorySince(cursor)
			}
			edits := sparseLineEndingBatch(editor)
			if err := editor.ValidateReplaceRanges(edits, ReplaceRangesOptions{RequireUndo: true}); err != nil {
				t.Fatal(err)
			}
			if editor.CanRedo() != redo || editor.String() != value {
				t.Fatal("preflight changed Redo or source")
			}
			if err := editor.ReplaceRangesWith(edits, ReplaceRangesOptions{RequireUndo: true}); err != nil {
				t.Fatal(err)
			}
			if !editor.CanUndo() || editor.CanRedo() {
				t.Fatal("batch was not one retained native action")
			}
			if frames, _, ok := editor.HistorySince(cursor); !ok || len(frames) != 1 {
				t.Fatal("accepted batch lost its complete producer frame")
			}
			if !editor.Undo() || editor.String() != value || editor.CanUndo() {
				t.Fatal("one Undo did not restore the original source")
			}
			if !editor.Redo() || editor.String() != strings.ReplaceAll(value, "\n", "\r\n") {
				t.Fatal("one Redo did not restore the conversion")
			}
		})
	}
}

func TestRequireUndoChecksActualSingleActionBoundary(t *testing.T) {
	// Two sparse replacements retain both payload spans and two primitives.
	// The payload is 2*n+6 runes; the two primitives cost 12 more.
	for _, excess := range []int{0, 1} {
		n := (maxSingleEditRunes-18)/2 + excess
		editor := NewEditor("a\n" + strings.Repeat("x", n) + "\n")
		before := editor.String()
		err := editor.ReplaceRangesWith(sparseLineEndingBatch(editor), ReplaceRangesOptions{RequireUndo: true})
		if excess == 0 {
			if err != nil || !editor.CanUndo() || !editor.Undo() || editor.String() != before {
				t.Fatalf("exact retained boundary=%v", err)
			}
		} else if !errors.Is(err, ErrUndoBudget) || editor.String() != before || editor.CanUndo() {
			t.Fatalf("boundary plus one=%v", err)
		}
	}
}

func TestRequireUndoIncludesLFLabelAndLineContextHistoryCost(t *testing.T) {
	const count = 120000
	editor := NewEditor(strings.Repeat("a\n", count))
	labels := make([]byte, count)
	if !editor.TrackLFLabels(labels, 0, func(change LFLabelReplacement) []byte {
		return []byte{1}
	}) {
		t.Fatal("labels")
	}
	before, revision := editor.String(), editor.journal.revision
	labelRevision, _ := editor.LFLabelRevision()
	edits := make([]Replacement, count)
	for i := range edits {
		edits[i] = Replacement{Range: Range{Start: 2*i + 1, End: 2*i + 2}, Text: "\n"}
	}
	if err := editor.ReplaceRangesWith(edits, ReplaceRangesOptions{RequireUndo: true}); !errors.Is(err, ErrUndoBudget) {
		t.Fatalf("LF metadata budget=%v", err)
	}
	got, _ := editor.LFLabels(nil)
	if editor.String() != before || !slices.Equal(got, labels) || editor.journal.revision != revision || editor.CanUndo() {
		t.Fatal("label budget refusal changed source, labels or history")
	}
	if next, _ := editor.LFLabelRevision(); next != labelRevision {
		t.Fatal("label preflight advanced metadata")
	}
}

func TestRequireUndoDefaultKeepsExistingOversizedBatchBehavior(t *testing.T) {
	editor := NewEditor("a\n" + strings.Repeat("x", 3<<20) + "\n")
	if err := editor.ReplaceRangesWith(sparseLineEndingBatch(editor), ReplaceRangesOptions{}); err != nil || editor.CanUndo() {
		t.Fatalf("default changed: %v", err)
	}
}
