package text

import (
	"errors"
	"unicode/utf8"
)

// ErrUndoBudget means a RequireUndo batch cannot retain its Undo unit or the
// editor's enabled complete-history producer under the existing budgets.
var ErrUndoBudget = errors.New("replacement exceeds the retained Undo history budget")

// Check the mandatory text/primitive cost before building a large replacement
// buffer. Optional LF metadata is checked from the actual shared batch plan.
func (editor *Editor) validateUndoMinimum(edits []Replacement, options ReplaceRangesOptions) error {
	start, end := edits[0].Range.Start, edits[len(edits)-1].Range.End
	removed, inserted, primitives := end-start, end-start, 0
	changed := false
	for _, edit := range edits {
		count := utf8.RuneCountInString(edit.Text)
		inserted += count - (edit.Range.End - edit.Range.Start)
		if edit.Range.Start != edit.Range.End || count != 0 {
			primitives++
		}
		if !changed {
			changed = edit.Range.End-edit.Range.Start != count
			if !changed {
				index := edit.Range.Start
				for _, character := range edit.Text {
					if editor.runes.At(index) != character {
						changed = true
						break
					}
					index++
				}
			}
		}
	}
	if primitives == 0 || !changed && !options.ApplyUnchanged && !editor.retainEqualEdits() {
		// Equal text may still change LF labels. The plan decides that case;
		// refusing it here could turn a valid no-op into a budget error.
		return nil
	}
	if removed > maxSingleEditRunes || inserted > maxSingleEditRunes || primitives > maxSingleEditRunes/historyPrimitiveRunes {
		return ErrUndoBudget
	}
	return editor.validateUndoCost(historyTextRunes(removed, inserted, primitives), primitives)
}

func (editor *Editor) validateUndoPlan(plan rangeReplacementPlan) error {
	if !plan.applies || len(plan.primitives) == 0 {
		return nil
	}
	cost := historyTextRunes(plan.target.End-plan.target.Start, len(plan.replacement), len(plan.primitives))
	cost += len(plan.contexts) * lineContextRunes
	if labels := editor.lfLabelState(); labels != nil {
		var pending []lfLabelEdit
		pending = append(pending, labels.pending...)
		if plan.labels != nil {
			pending = append(pending, plan.labels.staged.events...)
		}
		if len(pending) != 0 {
			// New separate units use the same append-from-nil backing in
			// recordLFLabels. Charge its actual retained capacity and cells.
			entry := lfLabelEntry{edits: append([]lfLabelEdit(nil), pending...)}
			for _, edit := range entry.edits {
				entry.fragments += cap(edit.removed) + cap(edit.inserted)
			}
			cost += entry.retainedRunes()
		}
	}
	return editor.validateUndoCost(cost, len(plan.primitives))
}

func (editor *Editor) validateUndoCost(unitCost, primitives int) error {
	// Redo is removed only by an accepted mutation. Read its retained costs
	// without deleting entries, LF labels or line-context history during a check.
	prefixCost := editor.historyRunes
	for index := editor.historyIndex; index < len(editor.history); index++ {
		edit := &editor.history[index]
		prefixCost -= editor.historyUnitRunes(edit) + editor.lineBatchCost(edit)
	}
	unsettledComposition, settledComposition := editor.compositionCost(), editor.compositionCost()
	if state := editor.compositionState(); state != nil && (!state.retentionActive() || state.completed) {
		settledComposition = editor.compositionBaseCost()
		unsettledComposition = settledComposition + max(0, cap(editor.history)-maxHistoryEntries)*historyEditRunes
		if state.completed && !state.enabled && !state.live && !state.active && cap(editor.history) <= maxHistoryEntries {
			unsettledComposition, settledComposition = 0, 0
		}
	}
	history := editor.historyState()
	if history == nil {
		persistent := editor.undoValueCost()
		if editor.journal != nil && editor.journal.historyJournal() != nil {
			// A producer that was already unavailable has no live prefix for
			// this batch to invalidate. Its retained header still costs room.
			persistent += editor.journal.historyJournal().cost
		}
		if unitCost+persistent+settledComposition > maxSingleEditRunes {
			return ErrUndoBudget
		}
		return nil
	}
	frames, capacity := len(history.frames), cap(history.frames)
	if frames == historyFrameLimit {
		frames--
	}
	if frames == capacity {
		capacity = min(historyFrameLimit, max(1, capacity*2))
	}
	// Old delivery frames may expire normally. The new frame and its backing
	// must remain; this is the exact minimum after enforceHistoryBudget drops
	// older frames. captureHistoryPrimitives reserves two steps per primitive.
	frameCost := historyHeaderRunes + capacity*historyFrameRunes + 2*primitives*historyStepRunes + editor.undoValueCost()
	if prefixCost+unitCost+frameCost+unsettledComposition > maxSingleEditRunes {
		return ErrUndoBudget
	}
	if editor.historyIndex != 0 && (editor.historyIndex+1 > maxHistoryEntries || prefixCost+unitCost+frameCost+settledComposition > maxHistoryRunes) {
		// Evicting an older Undo unit invalidates the complete producer even
		// when the newest unit itself would still be Undoable.
		return ErrUndoBudget
	}
	return nil
}
