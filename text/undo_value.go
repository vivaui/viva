package text

import "unsafe"

// undoValueState belongs to one editor independently of the optional, bounded
// primitive-history producer. A native unit holds a slot only when a batch
// changes the value. The spare slot allows append before the oldest of 256
// ordinary units is trimmed; composition cannot create value changes.
type undoValueState struct {
	owner   *Editor
	current uint64
	values  [maxHistoryEntries + 1]undoValueChange
}

type undoValueChange struct{ before, after uint64 }

const undoValueHeaderRunes = int((unsafe.Sizeof(undoValueState{}) + unsafe.Sizeof(rune(0)) - 1) / unsafe.Sizeof(rune(0)))

// TrackUndoValue enables an opaque scalar that follows native Undo/Redo. Enable
// it before the first edit; it does not create an Undo unit or enable primitive
// history delivery. Calling it again preserves the current value while Undo or
// Redo exists, and sets initial again when history is empty. Initialization is
// refused during composition, on a copied editor, or in a transaction draft.
// ReplaceRangesOptions.AfterUndoValue changes it with an accepted text unit.
func (editor *Editor) TrackUndoValue(initial uint64) bool {
	if editor == nil || editor.composing {
		return false
	}
	journal := editor.journal
	if journal != nil && journal.private {
		return false
	}
	if history := journal.historyJournal(); history != nil && history.owner != editor {
		return false
	}
	if state := journal.compositionState(); state != nil && state.owner != editor {
		return false
	}
	if journal != nil && journal.optional != nil && journal.optional.undoValue != nil {
		state := journal.optional.undoValue
		if state.owner != editor {
			return false
		}
		if !editor.CanUndo() && !editor.CanRedo() {
			state.current = initial
		}
		return true
	}
	if editor.CanUndo() || editor.CanRedo() {
		return false
	}
	if journal == nil {
		journal = &editJournal{}
		editor.journal = journal
	}
	if journal.optional == nil {
		journal.optional = &editorSidecar{}
	}
	journal.optional.undoValue = &undoValueState{owner: editor, current: initial}
	editor.chargeCompositionCapacity()
	return true
}

// UndoValue returns the current tracked value without allocating or consuming
// history events. It remains available after primitive-history expiry and
// ClearHistory, and changes directly with Editor.Undo/Redo. The boolean is false
// when TrackUndoValue was not enabled for this editor.
func (editor *Editor) UndoValue() (uint64, bool) {
	if state := editor.undoValueState(); state != nil {
		return state.current, true
	}
	return 0, false
}

func (editor *Editor) undoValueState() *undoValueState {
	if editor == nil || editor.journal == nil || editor.journal.optional == nil {
		return nil
	}
	state := editor.journal.optional.undoValue
	if state == nil || state.owner != editor {
		return nil
	}
	return state
}

func (editor *Editor) undoValueCost() int {
	if editor.undoValueState() == nil {
		return 0
	}
	cost := undoValueHeaderRunes
	// History owns the shared optional header even after producer expiry;
	// otherwise this state owns it, including when composition is released.
	if editor.journal.historyJournal() == nil {
		cost += editorSidecarRunes
	}
	return cost
}

func (state *undoValueState) record(after uint64) uint16 {
	var used [maxHistoryEntries + 1]bool
	for _, edit := range state.owner.history {
		if edit.undoValue != 0 {
			used[edit.undoValue-1] = true
		}
	}
	if state.owner.compositionHistoryHeld {
		for _, edit := range state.owner.compositionHistory {
			if edit.undoValue != 0 {
				used[edit.undoValue-1] = true
			}
		}
	}
	for index := range used {
		if !used[index] {
			state.values[index] = undoValueChange{before: state.current, after: after}
			state.current = after
			return uint16(index + 1)
		}
	}
	panic("text: native Undo value slots exhausted")
}
