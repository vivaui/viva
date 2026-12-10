package text

import (
	"errors"
	"strings"
	"testing"
	"unsafe"
)

func expectUndoValue(t *testing.T, editor *Editor, want uint64) {
	t.Helper()
	if got, ok := editor.UndoValue(); !ok || got != want {
		t.Fatalf("Undo value = %d, %v; want %d", got, ok, want)
	}
}

func replaceWithUndoValue(t *testing.T, editor *Editor, value string, after uint64) {
	t.Helper()
	if err := editor.ReplaceRangesWith([]Replacement{{Range: Range{End: editor.RuneCount()}, Text: value}}, ReplaceRangesOptions{AfterUndoValue: &after, RequireUndo: true}); err != nil {
		t.Fatal(err)
	}
}

func TestUndoValueDefaultAndInitialization(t *testing.T) {
	var absent *Editor
	if _, ok := absent.UndoValue(); ok || absent.TrackUndoValue(1) {
		t.Fatal("nil editor exposed an Undo value")
	}
	editor := NewEditor("abc")
	if _, ok := editor.UndoValue(); ok || editor.journal != nil {
		t.Fatal("reading the default editor enabled metadata")
	}
	before, selection := editor.String(), editor.Selection()
	if !editor.TrackUndoValue(0) || !editor.TrackUndoValue(2) {
		t.Fatal("initialization or empty-history reinitialization refused")
	}
	expectUndoValue(t, editor, 2)
	if editor.String() != before || editor.Selection() != selection || editor.CanUndo() || editor.CanRedo() {
		t.Fatal("initializing metadata changed editing state")
	}
	editor.Insert("x")
	if !editor.TrackUndoValue(99) {
		t.Fatal("enabling existing state with retained history refused")
	}
	expectUndoValue(t, editor, 2)
	foreign := *editor
	if _, ok := foreign.UndoValue(); ok || foreign.TrackUndoValue(3) {
		t.Fatal("copied editor borrowed the owner's metadata")
	}
	late := NewEditor("abc")
	late.Insert("x")
	if late.TrackUndoValue(1) || late.journal != nil {
		t.Fatal("late initialization rewrote retained history")
	}
	if allocations := testing.AllocsPerRun(100, func() { editor.UndoValue() }); allocations != 0 {
		t.Fatalf("metadata reads allocated %.0f times", allocations)
	}
}

func TestUndoValueSharesOptionalStorageAcrossCompositionEnableOrder(t *testing.T) {
	for _, compositionFirst := range []bool{false, true} {
		editor := NewEditor("a")
		if compositionFirst {
			enableTentativeCore(t, editor)
		}
		if !editor.TrackUndoValue(1) {
			t.Fatal("value initialization refused")
		}
		if !compositionFirst {
			enableTentativeCore(t, editor)
		}
		if editor.historyCost() != compositionHeaderRunes+editorSidecarRunes+undoValueHeaderRunes {
			t.Fatal("shared sidecar storage was omitted or charged twice")
		}
		if !editor.DisableTentativeComposition() || editor.historyCost() != editorSidecarRunes+undoValueHeaderRunes {
			t.Fatal("composition release lost the remaining sidecar cost")
		}
		expectUndoValue(t, editor, 1)
	}
}

func TestUndoValueFollowsTwoNativeBatchesWithoutObservingIntermediateUndo(t *testing.T) {
	editor := NewEditor("a\r\nb")
	if !editor.TrackUndoValue(2) {
		t.Fatal("initialization refused")
	}
	mustTrackHistory(t, editor)
	editor.SetSelection(Range{Start: 4, End: 1})
	after, selection := uint64(1), Range{Start: 3, End: 1}
	if err := editor.ReplaceRangesWith([]Replacement{{Range: Range{Start: 1, End: 3}, Text: "\n"}}, ReplaceRangesOptions{AfterUndoValue: &after, AfterSelection: &selection, RequireUndo: true}); err != nil {
		t.Fatal(err)
	}
	after = 99 // The caller's pointer is not retained by native history.
	expectUndoValue(t, editor, 1)
	editor.MoveTo(editor.RuneCount(), false)
	editor.Insert("x")
	editor.BreakUndoGroup()
	replaceWithUndoValue(t, editor, "a\r\nbx", 2)
	editor.MoveTo(editor.RuneCount(), false)
	editor.Insert("y")
	for range 4 {
		if !editor.Undo() {
			t.Fatal("a native Undo unit was lost")
		}
	}
	if editor.String() != "a\r\nb" || editor.Caret() != 1 || editor.Selection() != (Range{Start: 1, End: 4}) {
		t.Fatal("native Undo did not restore source and directed selection")
	}
	expectUndoValue(t, editor, 2)
	for _, want := range []uint64{1, 1, 2, 2} {
		if !editor.Redo() {
			t.Fatal("a native Redo unit was lost")
		}
		expectUndoValue(t, editor, want)
	}
}

func TestUndoValueSurvivesProducerExpiryAndAllowsAnotherRetainedBatch(t *testing.T) {
	editor := NewEditor("a\r\nb")
	editor.TrackUndoValue(2)
	mustTrackHistory(t, editor)
	editor.MoveTo(0, false)
	editor.Insert("p")
	editor.BreakUndoGroup()
	replaceWithUndoValue(t, editor, "pa\nb", 1)
	insertions := 0
	for ; insertions < maxHistoryEntries; insertions++ {
		editor.MoveTo(editor.RuneCount(), false)
		editor.Insert("x")
		editor.BreakUndoGroup()
		if editor.historyState() == nil {
			insertions++
			break
		}
	}
	if editor.historyState() != nil {
		t.Fatal("producer fixture did not invalidate after native prefix trimming")
	}
	for range insertions + 1 {
		if !editor.Undo() {
			t.Fatal("producer expiry lost native Undo")
		}
	}
	if editor.String() != "pa\r\nb" {
		t.Fatal("native conversion Undo lost source")
	}
	expectUndoValue(t, editor, 2)
	if !editor.Redo() {
		t.Fatal("native conversion Redo refused")
	}
	expectUndoValue(t, editor, 1)
	replaceWithUndoValue(t, editor, "pa\r\nb", 2)
	if editor.CanRedo() || !editor.Undo() || editor.String() != "pa\nb" {
		t.Fatal("post-expiry batch did not retain one native Undo and discard Redo")
	}
	expectUndoValue(t, editor, 1)
}

func TestUndoValueBranchTrimSaveAndClear(t *testing.T) {
	editor := NewEditor("a")
	editor.TrackUndoValue(0)
	const count = maxHistoryEntries + 32
	for index := 1; index <= count; index++ {
		value := "a"
		if index%2 != 0 {
			value = "b"
		}
		replaceWithUndoValue(t, editor, value, uint64(index))
	}
	if len(editor.history) != maxHistoryEntries {
		t.Fatal("metadata changed the native entry limit")
	}
	for range maxHistoryEntries {
		if !editor.Undo() {
			t.Fatal("trimmed history lost a retained unit")
		}
	}
	expectUndoValue(t, editor, count-maxHistoryEntries)
	if editor.CanUndo() {
		t.Fatal("trimmed prefix survived")
	}
	for range maxHistoryEntries - 1 {
		editor.Redo()
	}
	expectUndoValue(t, editor, count-1)
	editor.Insert("branch")
	if editor.CanRedo() {
		t.Fatal("branch retained old metadata Redo")
	}
	expectUndoValue(t, editor, count-1)
	editor.SetSavePoint()
	expectUndoValue(t, editor, count-1)
	editor.ClearChangeHistory()
	if !editor.AtSavePoint() || editor.CanUndo() || editor.CanRedo() {
		t.Fatal("clearing history changed save truth or retained units")
	}
	expectUndoValue(t, editor, count-1)
}

func TestUndoValueLegacyAndTentativeComposition(t *testing.T) {
	for _, tentative := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "tentative"}[tentative], func(t *testing.T) {
			editor := NewEditor("a\r\nb")
			editor.TrackUndoValue(2)
			if tentative && !editor.EnableTentativeComposition() {
				t.Fatal("composition enable refused")
			}
			replaceWithUndoValue(t, editor, "a\nb", 1)
			editor.MoveTo(editor.RuneCount(), false)
			if tentative {
				applyTentativeCore(t, editor, CompositionEvent{Phase: CompositionUpdate, Text: "p"})
			} else {
				editor.SetMarkedText("p", Range{})
			}
			if editor.TrackUndoValue(9) {
				t.Fatal("composition allowed metadata reinitialization")
			}
			expectUndoValue(t, editor, 1)
			before := editor.String()
			after := uint64(9)
			if err := editor.ReplaceRangesWith([]Replacement{{Range: Range{End: 1}, Text: "z"}}, ReplaceRangesOptions{AfterUndoValue: &after}); err == nil || editor.String() != before {
				t.Fatal("batch mutated live composition")
			}
			if !editor.CancelComposition() || editor.String() != "a\nb" {
				t.Fatal("composition cancel lost the committed source")
			}
			expectUndoValue(t, editor, 1)
			if tentative {
				applyTentativeCore(t, editor, CompositionEvent{Phase: CompositionResult, Text: "q"})
			} else {
				editor.SetMarkedText("q", Range{})
				editor.Unmark()
			}
			if !editor.Undo() || editor.String() != "a\nb" {
				t.Fatal("composition commit Undo changed another unit")
			}
			expectUndoValue(t, editor, 1)
			if !editor.Undo() || editor.String() != "a\r\nb" {
				t.Fatal("conversion metadata did not survive composition history")
			}
			expectUndoValue(t, editor, 2)
			if !editor.Redo() {
				t.Fatal("conversion Redo after composition refused")
			}
			expectUndoValue(t, editor, 1)
		})
	}
}

func TestUndoValueLegacyCancelRestoresConversionRedo(t *testing.T) {
	editor := NewEditor("a")
	editor.TrackUndoValue(1)
	replaceWithUndoValue(t, editor, "b", 2)
	editor.Undo()
	editor.SetMarkedText("p", Range{})
	if !editor.CancelComposition() || !editor.Redo() || editor.String() != "b" {
		t.Fatal("legacy cancel did not restore the original Redo unit")
	}
	expectUndoValue(t, editor, 2)
}

func TestUndoValueCompositionUsesThePhysicalBudget(t *testing.T) {
	count := (maxSingleEditRunes - compositionHeaderRunes - editorSidecarRunes - undoValueHeaderRunes) / (historyEditRunes + 2)
	for _, excess := range []int{0, 1} {
		editor := NewEditor(strings.Repeat("a", count+excess))
		editor.TrackUndoValue(1)
		enableTentativeCore(t, editor)
		editor.SetOverwrite(true)
		editor.MoveTo(0, false)
		before := editor.String()
		accepted := editor.ApplyComposition(CompositionEvent{Phase: CompositionResult, Text: strings.Repeat("q", count+excess)})
		if excess == 0 {
			if !accepted || editor.historyCost() > maxSingleEditRunes || !editor.Undo() {
				t.Fatal("bounded metadata did not fit with the accepted physical action")
			}
		} else if accepted || editor.String() != before || editor.CanUndo() {
			t.Fatal("over-budget composition changed source or history")
		}
		expectUndoValue(t, editor, 1)
	}
}

func TestUndoValueNoopAndRejectedBatchAreAtomic(t *testing.T) {
	editor := NewEditor("a")
	editor.TrackUndoValue(1)
	replaceWithUndoValue(t, editor, "b", 2)
	editor.Undo()
	after := uint64(3)
	options := ReplaceRangesOptions{AfterUndoValue: &after, ApplyUnchanged: true}
	for _, edits := range [][]Replacement{nil, {{Range: Range{End: 1}, Text: "a"}}, {{Range: Range{}, Text: ""}}} {
		if err := editor.ReplaceRangesWith(edits, options); err != nil || editor.String() != "a" || editor.CanUndo() || !editor.CanRedo() {
			t.Fatalf("no-op changed source or history: %v", err)
		}
		expectUndoValue(t, editor, 1)
	}
	options.RequireUndo = true
	for _, check := range []func([]Replacement, ReplaceRangesOptions) error{editor.ValidateReplaceRanges, editor.ReplaceRangesWith} {
		if err := check([]Replacement{{Range: Range{Start: 2, End: 3}, Text: "x"}}, options); err == nil {
			t.Fatal("invalid range accepted")
		}
		expectUndoValue(t, editor, 1)
		if !editor.CanRedo() || editor.String() != "a" {
			t.Fatal("refusal destroyed source or Redo")
		}
	}
	plain := NewEditor("a")
	if err := plain.ReplaceRangesWith([]Replacement{{Range: Range{End: 1}, Text: "b"}}, options); err == nil || plain.String() != "a" || plain.journal != nil {
		t.Fatal("untracked AfterUndoValue was silently accepted")
	}
	if err := editor.Transact(func(draft *Editor) error {
		if draft.TrackUndoValue(3) {
			t.Fatal("private draft accepted public metadata")
		}
		draft.Insert("x")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	expectUndoValue(t, editor, 1)
}

func TestUndoValueBudgetIncludesMetadataWithoutChangingDefaultBoundary(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "value"}[tracked], func(t *testing.T) {
			// This fits exactly without optional state. Opting in must charge
			// its bounded value storage before any mutation.
			n := (maxSingleEditRunes - 18) / 2
			editor := NewEditor("a\n" + strings.Repeat("x", n) + "\n")
			before, selection := editor.String(), editor.Selection()
			after := uint64(2)
			options := ReplaceRangesOptions{RequireUndo: true}
			if tracked {
				editor.TrackUndoValue(1)
				options.AfterUndoValue = &after
			}
			for _, check := range []func([]Replacement, ReplaceRangesOptions) error{editor.ValidateReplaceRanges, editor.ReplaceRangesWith} {
				err := check(sparseLineEndingBatch(editor), options)
				if tracked {
					if !errors.Is(err, ErrUndoBudget) || editor.String() != before || editor.Selection() != selection || editor.CanUndo() || editor.CanRedo() {
						t.Fatalf("metadata budget refusal mutated state: %v", err)
					}
					expectUndoValue(t, editor, 1)
				} else if err != nil {
					t.Fatalf("default boundary regressed: %v", err)
				}
			}
		})
	}
	if unsafe.Sizeof(undoValueChange{}) != 16 {
		t.Fatal("opaque before/after payload grew beyond two scalars")
	}
}
