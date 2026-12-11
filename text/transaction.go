package text

import (
	"fmt"
	"slices"
)

// Transact edits an isolated draft and commits its text, selection and actual
// primitives as one existing history unit. The draft has no source Undo/Redo.
// The callback must only edit the draft
// through its methods; it must not copy/replace it or mutate the source. Editors
// remain single-threaded. Callback errors leave the source unchanged. Temporary
// storage grows with staged edits; the source keeps its usual history/journal limits.
// Enabled LF labels follow the draft and commit with the same source undo unit.
func (editor *Editor) Transact(apply func(*Editor) error) error {
	if editor == nil || apply == nil {
		return fmt.Errorf("transaction source and callback are required")
	}
	if editor.composing {
		return fmt.Errorf("cannot transact during composition")
	}
	if editor.accept != nil || editor.maxRunes > 0 {
		return fmt.Errorf("cannot transact in a restricted editor")
	}
	before, selection := editor.String(), editor.selectionState()
	secondary := slices.Clone(editor.secondary)
	draft := NewEditor(before)
	draft.anchor, draft.caret = selection.anchor, selection.caret
	draft.code, draft.codeSet, draft.overwrite = editor.code, editor.codeSet, editor.overwrite
	recorder := &editJournal{unlimited: true, tracking: true, retainEqual: editor.retainEqualEdits(), private: true}
	if editor.journal != nil && editor.journal.lines != nil {
		recorder.lines = &lineJournal{}
	}
	draft.journal = recorder
	labels := editor.lfLabelState()
	var labelRevision uint64
	if labels != nil {
		labelRevision = labels.revision
		recorder.lines.labels = labels.ops.clone(labels, draft)
	}
	if editor.savePointIndex() != nil {
		draft.SetSavePoint()
	}
	defer func() { draft.journal = nil }()
	if err := apply(draft); err != nil {
		return err
	}
	if draft.journal != recorder || draft.composing {
		return fmt.Errorf("transaction draft lost its recorder or has unfinished composition")
	}
	if editor.String() != before || editor.selectionState() != selection || !slices.Equal(editor.secondary, secondary) {
		return fmt.Errorf("transaction source changed during callback")
	}
	if editor.lfLabelState() != labels || labels != nil && labels.revision != labelRevision {
		return fmt.Errorf("transaction source LF labels changed during callback")
	}
	value := draft.String()
	after := Range{Start: draft.anchor, End: draft.caret}
	target := Range{End: editor.runes.Len()}
	if err := editor.ValidateReplaceRanges([]Replacement{{Range: target, Text: value}}, ReplaceRangesOptions{AfterSelection: &after}); err != nil {
		return err
	}
	primitives := slices.Clone(recorder.entries)
	var contexts []lineContext
	if recorder.lines != nil {
		contexts = slices.Clone(recorder.lines.entries)
	}
	// The transaction restores one selection, so a multi-selection ends when the
	// batch commits (and after a failed callback the source keeps it).
	editor.clearSecondary()
	if len(primitives) == 0 && value == before {
		editor.SetSelection(after)
		return nil
	}
	var labelPlan *lfLabelPlan
	if labels != nil {
		labelPlan = labels.ops.finish(labels, recorder.lines.labels)
		if value == before && editor.savePointIndex() == nil && labelPlan != nil && !labelPlan.changed {
			labelPlan = nil
		}
	}
	editor.commitBatch(target, value, primitives, contexts, &after, nil, labelPlan)
	return nil
}
