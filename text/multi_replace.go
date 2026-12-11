package text

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

// Replacement changes one half-open rune range in the editor's original text.
type Replacement struct {
	Range Range
	Text  string
}

// ReplaceRangesOptions opts into target-replacement behavior without changing
// ReplaceRanges defaults. The batch still performs one buffer replacement and undo unit.
type ReplaceRangesOptions struct {
	// Forward reports primitives from first target to last, adjusting positions
	// after each replacement. The default reports last to first.
	Forward bool
	// AfterSelection is copied, validated against the resulting rune count, and
	// retained by Undo/Redo. Nil keeps the default caret after the last target.
	AfterSelection *Range
	// AfterUndoValue changes a TrackUndoValue scalar with this text Undo unit.
	// The value is copied, and Undo/Redo restore its before/after values. It
	// requires prior TrackUndoValue initialization and does not force an empty
	// or equal-text no-op to create history or discard Redo.
	AfterUndoValue *uint64
	// ApplyUnchanged reports target primitives even when final text is equal.
	// Without save-point or complete-history tracking, equal text and LF labels
	// add no Undo unit and preserve Redo. Save points, complete history and
	// pending LF labels retain actual replacements in history.
	ApplyUnchanged bool
	// RequireUndo refuses a batch before mutation if its Undo unit cannot be
	// retained, or its committed primitives could not be delivered by an
	// enabled complete-history producer. Ordinary frame-window expiry is still bounded.
	// The default keeps the editor's existing eviction behavior.
	RequireUndo bool
}

// ReplaceRanges applies sorted, disjoint replacements as one undo unit, subject
// to the editor's existing history size limit.
// A rejected batch leaves both the text and undo/redo history untouched.
func (editor *Editor) ReplaceRanges(edits []Replacement) error {
	return editor.ReplaceRangesWith(edits, ReplaceRangesOptions{})
}

// ValidateReplaceRanges checks the same constraints as ReplaceRangesWith without
// changing text, selection, composition, history or the edit journal. The default
// does not allocate a replacement buffer. RequireUndo evaluates the shared batch
// plan, including an enabled LF label mapper, to check actual retained costs.
// Editors remain single-threaded; callers must
// not mutate a source between validating it and committing a coordinated batch.
func (editor *Editor) ValidateReplaceRanges(edits []Replacement, options ReplaceRangesOptions) error {
	if err := editor.validateReplaceRanges(edits, options); err != nil {
		return err
	}
	if !options.RequireUndo || len(edits) == 0 {
		return nil
	}
	if err := editor.validateUndoMinimum(edits, options); err != nil {
		return err
	}
	plan, err := editor.planReplaceRanges(edits, options)
	if err != nil {
		return err
	}
	return editor.validateUndoPlan(plan)
}

func (editor *Editor) validateReplaceRanges(edits []Replacement, options ReplaceRangesOptions) error {
	if len(edits) == 0 {
		return nil
	}
	if editor.composing {
		return fmt.Errorf("cannot replace ranges during composition")
	}
	if editor.accept != nil || editor.maxRunes > 0 {
		return fmt.Errorf("cannot replace ranges in a restricted editor")
	}
	if options.AfterUndoValue != nil && editor.undoValueState() == nil {
		return fmt.Errorf("Undo value tracking must be enabled before replacement")
	}
	previousStart, previousEnd := -1, -1
	resultingRunes := editor.runes.Len()
	for index, edit := range edits {
		if edit.Range.Start < 0 || edit.Range.End < edit.Range.Start || edit.Range.End > editor.runes.Len() ||
			index > 0 && (edit.Range.Start <= previousStart || edit.Range.Start < previousEnd) {
			return fmt.Errorf("invalid or overlapping replacement at index %d", index)
		}
		remaining := resultingRunes - (edit.Range.End - edit.Range.Start)
		inserted := utf8.RuneCountInString(edit.Text)
		if inserted > int(^uint(0)>>1)-remaining {
			return fmt.Errorf("replacement result is too large")
		}
		resultingRunes = remaining + inserted
		previousStart, previousEnd = edit.Range.Start, edit.Range.End
	}
	if after := options.AfterSelection; after != nil && (after.Start < 0 || after.End < 0 || after.Start > resultingRunes || after.End > resultingRunes) {
		return fmt.Errorf("final selection is outside the replacement result")
	}
	return nil
}

// ReplaceRangesWith validates and applies a batch with optional primitive order
// and final selection. An empty batch is a no-op. Unchanged text and LF labels
// are also a no-op unless ApplyUnchanged, save-point mode or complete history
// is enabled;
// otherwise final selection is unchanged.
func (editor *Editor) ReplaceRangesWith(edits []Replacement, options ReplaceRangesOptions) error {
	if err := editor.validateReplaceRanges(edits, options); err != nil {
		return err
	}
	if len(edits) == 0 {
		return nil
	}
	if options.AfterUndoValue != nil {
		value := *options.AfterUndoValue
		options.AfterUndoValue = &value
	}
	if options.RequireUndo {
		if err := editor.validateUndoMinimum(edits, options); err != nil {
			return err
		}
	}
	plan, err := editor.planReplaceRanges(edits, options)
	if err != nil || !plan.applies {
		return err
	}
	if options.RequireUndo {
		if err := editor.validateUndoPlan(plan); err != nil {
			return err
		}
	}
	editor.commitBatch(plan.target, string(plan.replacement), plan.primitives, plan.contexts, options.AfterSelection, options.AfterUndoValue, plan.labels)
	return nil
}

type rangeReplacementPlan struct {
	target      Range
	replacement []rune
	primitives  []Edit
	contexts    []lineContext
	labels      *lfLabelPlan
	applies     bool
}

func (editor *Editor) planReplaceRanges(edits []Replacement, options ReplaceRangesOptions) (rangeReplacementPlan, error) {
	var plan rangeReplacementPlan
	start, end := edits[0].Range.Start, edits[len(edits)-1].Range.End
	replacement := make([]rune, 0, end-start)
	primitives := make([]Edit, 0, len(edits))
	var contexts []lineContext
	if editor.journal != nil && editor.journal.lines != nil {
		contexts = make([]lineContext, 0, len(edits))
	}
	position := start
	lineShift := 0
	labels := editor.lfLabelState()
	var labelSpans []lfLabelSpan
	for _, edit := range edits {
		// Where the edit is in the original text, in bytes and lines, from the store's
		// index rather than a walk from the start: a batch near the end of a long text
		// costs its own runes.
		from := editor.runes.ByteOffset(edit.Range.Start)
		primitive := Edit{Start: from, Removed: editor.runes.ByteOffset(edit.Range.End) - from}
		sourceLine := 0
		if contexts != nil {
			sourceLine = editor.runes.Line(edit.Range.Start)
		}
		inserted := []rune(edit.Text)
		for _, character := range inserted {
			primitive.Inserted += runeBytes(character)
		}
		replacement = append(replacement, editor.runes.Slice(position, edit.Range.Start)...)
		if primitive.Removed != 0 || primitive.Inserted != 0 {
			primitives = append(primitives, primitive)
			if contexts != nil {
				atLineStart := edit.Range.Start == 0 || editor.runes.At(edit.Range.Start-1) == '\n'
				if options.Forward {
					atLineStart = start == 0 || editor.runes.At(start-1) == '\n'
					if len(replacement) > 0 {
						atLineStart = replacement[len(replacement)-1] == '\n'
					}
				}
				line := sourceLine
				if options.Forward {
					line += lineShift
				}
				context := makeLineContext(line, atLineStart, editor.runes.Slice(edit.Range.Start, edit.Range.End), inserted)
				contexts = append(contexts, context)
				lineShift += context.inserted - context.removed
				if labels != nil && (context.removed != 0 || context.inserted != 0) {
					labelSpans = append(labelSpans, lfLabelSpan{line: line, removed: editor.runes.Slice(edit.Range.Start, edit.Range.End), inserted: inserted})
				}
			}
		}
		replacement = append(replacement, inserted...)
		position = edit.Range.End
	}
	changed := !slices.Equal(replacement, editor.runes.Slice(start, end))
	if !options.Forward {
		slices.Reverse(labelSpans)
	}
	var labelPlan *lfLabelPlan
	if len(labelSpans) != 0 {
		var err error
		labelPlan, err = labels.ops.batch(labels, labelSpans)
		if err != nil {
			return plan, err
		}
	}
	retained := len(primitives) > 0 && editor.retainEqualEdits()
	if !changed && !options.ApplyUnchanged && !retained && editor.savePointIndex() == nil && (labelPlan == nil || !labelPlan.changed) {
		labelPlan = nil
		return plan, nil
	}
	if options.Forward {
		shift := 0
		for index := range primitives {
			primitives[index].Start += shift
			shift += primitives[index].Inserted - primitives[index].Removed
		}
	} else {
		slices.Reverse(primitives)
		slices.Reverse(contexts)
	}
	return rangeReplacementPlan{target: Range{Start: start, End: end}, replacement: replacement, primitives: primitives, contexts: contexts, labels: labelPlan, applies: true}, nil
}

func (editor *Editor) commitBatch(target Range, replacement string, primitives []Edit, contexts []lineContext, after *Range, afterUndoValue *uint64, labelPlan *lfLabelPlan) {
	target = normalizeRange(target, editor.runes.Len())
	// Empty targets do not become primitives. Retain only the accepted backing
	// in producer mode, including the line contexts keyed by that same slice.
	if editor.historyState() != nil {
		if cap(primitives) > len(primitives) {
			retained := make([]Edit, len(primitives))
			copy(retained, primitives)
			primitives = retained
		}
		if cap(contexts) > len(contexts) {
			retained := make([]lineContext, len(contexts))
			copy(retained, contexts)
			contexts = retained
		}
	}
	// A batch leaves the one selection it names; the multi-selection paths
	// reinstall their set after the call.
	editor.clearSecondary()
	before := editor.selectionState()
	journal := editor.journal
	editor.journal = nil
	change := editor.replace(target, replacement, false)
	editor.journal = journal
	if labelPlan != nil {
		labels := editor.lfLabelState()
		labels.ops.commit(labels, labelPlan)
	}
	editor.collapse(target.Start + len(change.inserted))
	editor.composing = false
	if after != nil {
		editor.SetSelection(*after)
	}
	if len(primitives) != 0 {
		editor.recordWithPrimitives(change, before, editor.selectionState(), editSeparate, primitives, afterUndoValue)
	}
	editor.rememberLineBatch(primitives, contexts)
	editor.recordBatchEdits(primitives, contexts, false)
}
