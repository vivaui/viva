package text

import (
	"github.com/vivaui/viva/internal/bidi"
	"github.com/vivaui/viva/internal/grapheme"
)

// Range is a half-open rune range.
type Range struct {
	Start int
	End   int
}

// Span is a half-open range of byte offsets into the UTF-8 text String returns:
// what a component that paints that text, or a search of it, works in. Range is
// the editor's own, counted in runes; Editor.ByteOffset and RuneIndex convert.
type Span struct {
	Start int
	End   int
}

const (
	maxHistoryEntries     = 256
	maxHistoryRunes       = 256 * 1024
	historyPrimitiveRunes = 6
	// maxSingleEditRunes is the largest edit the history keeps once it is all that
	// is left: a replace-all in a big file is one undo unit however many runes it
	// touches, and losing every undo because it is large would cost more than the
	// memory of keeping it.
	maxSingleEditRunes = 4 * 1024 * 1024
)

type editKind uint8

const (
	editSeparate editKind = iota + 1
	editInsert
	editDeleteBackward
	editDeleteForward
	editComposition
)

type editorSelection struct {
	anchor int
	caret  int
}

type historyEdit struct {
	start             int
	removed, inserted []rune
	before, after     editorSelection
	kind              editKind
	// undoValue uses the existing alignment padding, so disabled editors keep
	// their native unit size and tentative-composition capacity unchanged.
	undoValue  uint16
	primitives []Edit
}

func (edit *historyEdit) retainedRunes() int {
	return historyTextRunes(len(edit.removed), len(edit.inserted), len(edit.primitives))
}

func historyTextRunes(removed, inserted, primitives int) int {
	return removed + inserted + historyPrimitiveRunes*primitives
}

type textChange struct {
	start             int
	removed, inserted []rune
}

// Editor retains text, selection, and an optional IME composition range.
// All access must be serialized, including getters: String and CommittedString
// populate caches. When attached to a window, access it only on that window's
// thread, where native input and painting run. Read a string snapshot there
// before starting background work; the returned string remains valid after edits.
type Editor struct {
	// OnDeleteAtEdge runs when DeleteBackward finds nothing before the caret to
	// remove (forward false) or DeleteForward finds nothing after it (forward
	// true): Backspace in an empty field, which a tag input takes as "remove the
	// last tag". It runs on the event-loop thread; nil leaves the key a no-op.
	OnDeleteAtEdge func(forward bool)

	runes  runeStore
	anchor int
	caret  int
	// secondary is the multi-selection's other selections, normalized: ordered
	// and disjoint from the primary. It is empty in every editor that never
	// calls AddSelection or SetSelections. See multiselection.go.
	secondary           []editorSelection
	composition         Range
	composing           bool
	compositionOriginal []rune
	compositionBase     string
	compositionAnchor   int
	compositionCaret    int
	// compositionBaseValid says compositionBase holds the built value. The value
	// itself may legitimately be empty, so it cannot serve as its own sentinel.
	compositionBaseValid bool
	legacyComposition    bool
	// compositionHistory and its counters are the history a cancel restores. The
	// provisional composition edit may drop redo, merge, or trim older units.
	compositionHistory      []historyEdit
	compositionHistoryIndex int
	compositionHistoryRunes int
	compositionCoalescing   editKind
	compositionHistoryHeld  bool

	// accept and maxRunes constrain what an edit may leave in the text; see
	// Restrict.
	accept    func(rune) bool
	maxRunes  int
	overwrite bool
	// code and codeSet make the typed-text methods code-aware; see SetCode.
	code    CodeOptions
	codeSet bool
	// lastReplaceStart is where the latest replace began; see replace.
	lastReplaceStart int

	// text caches String's conversion so a paint that reads the value every
	// frame does not allocate; every mutation of runes clears textValid.
	text      string
	textValid bool
	// textBase says text is the value as it was before the edits since, and
	// that its first keepPrefixBytes and last keepSuffixBytes bytes are still
	// the value's: String then rebuilds only what lies between, once, however
	// many edits came between two reads.
	textBase                         bool
	keepPrefixBytes, keepSuffixBytes int

	journal  *editJournal
	revision uint64
	// rollback is the composition planner's reading of the text before the
	// tentative suffix, reused from event to event.
	rollback rolledBackText

	history      []historyEdit
	historyIndex int
	historyRunes int
	coalescing   editKind
	// deleteRun backs the removed text of the newest entry while Backspace
	// coalesces into it: the entry's runes are the buffer's tail, so each
	// further deletion is copied into the free head before them instead of
	// reallocating the whole run, as append does for typing.
	deleteRun []rune

	// visualStarts, visualOrder and visualOdd are the bidi caret walk's scratch,
	// reused by every arrow key on a line that needs reordering, and the
	// resolver that orders the line keeps its own scratch between them too.
	visualStarts  []int
	visualOrder   []int
	visualOdd     []bool
	visualResolve bidi.Resolver
}

// NewEditor creates an editor with its caret at the end of initial text.
func NewEditor(initial string) *Editor {
	editor := new(Editor)
	editor.start(initial)
	return editor
}

// start gives a new editor its text, with the caret at the end. A UTF-8 initial
// text is already what String returns.
func (editor *Editor) start(initial string) {
	editor.runes, editor.textValid = newRuneStore(initial)
	editor.text = initial
	editor.anchor, editor.caret = editor.runes.Len(), editor.runes.Len()
	editor.revision++
}

// Revision returns a monotonically increasing counter incremented whenever
// the editor's text, selection, caret, secondary selections, or composition
// state changes. Asynchronous callers (such as Web clipboard reads and writes)
// compare Revision before and after awaiting completion so intervening edits
// invalidate the result even if undone back to the same text and selection.
func (editor *Editor) Revision() uint64 {
	return editor.revision
}

// String returns the current UTF-8 text. The conversion is cached until the
// text next changes, so repeated calls between edits allocate nothing.
// Like all Editor methods, it is not safe for concurrent use. The returned
// string is an immutable snapshot that can be passed to background work.
func (editor *Editor) String() string {
	if !editor.composing {
		editor.releaseCompositionHistory()
		editor.compositionOriginal = nil
		editor.compositionBase = ""
		editor.compositionBaseValid = false
	}
	if !editor.textValid {
		editor.rebuildText()
	}
	return editor.text
}

// CommittedString returns the text before marked input until the IME commits it.
// Like String, it populates a cache and is not safe for concurrent use.
func (editor *Editor) CommittedString() string {
	if editor.composing {
		if state := editor.compositionState(); state != nil && state.active && state.enabled && state.ops.committed != nil {
			if value, ok := state.ops.committed(state); ok {
				return value
			}
		}
		if !editor.compositionBaseValid {
			committed := make([]rune, 0, editor.runes.Len()-editor.composition.End+editor.composition.Start+len(editor.compositionOriginal))
			committed = append(committed, editor.runes.Slice(0, editor.composition.Start)...)
			committed = append(committed, editor.compositionOriginal...)
			committed = append(committed, editor.runes.Slice(editor.composition.End, editor.runes.Len())...)
			editor.compositionBase = string(committed)
			editor.compositionBaseValid = true
		}
		return editor.compositionBase
	}
	return editor.String()
}

// Restrict limits what edits may put into the editor: accept reports whether a
// rune may be typed (nil accepts every rune) and maxRunes caps the length of
// the text (zero or less means no cap). It is how a one-time code takes only
// digits, six of them, or a port field only digits.
//
// The limits apply to edits made after the call, whether typed, pasted or
// composed by an IME: unacceptable runes are dropped from the inserted text,
// and what does not fit is cut off the end, so a paste of "12ab3456789" into an
// empty six-digit editor leaves "123456". Text already present is left alone,
// and deleting is never restricted.
func (editor *Editor) Restrict(accept func(rune) bool, maxRunes int) {
	editor.disableTentativeForConfiguration()
	editor.accept = accept
	editor.maxRunes = maxRunes
}

// SetOverwrite switches the editor between inserting and overwriting. When
// overwriting, text typed at a caret replaces the runes after it instead of
// pushing them along, and at the length cap set by Restrict it replaces the last
// rune instead of being refused: the behavior of a fixed-width field such as a
// one-time code, where the caret sits on a slot and the next digit fills it. A
// selection is replaced as always, and runes the restriction rejects delete
// nothing.
func (editor *Editor) SetOverwrite(overwrite bool) {
	editor.overwrite = overwrite
}

// RuneCount returns the number of Unicode code points.
func (editor *Editor) RuneCount() int {
	return editor.runes.Len()
}

// Selection returns the normalized selection range.
func (editor *Editor) Selection() Range {
	return ordered(Range{Start: editor.anchor, End: editor.caret})
}

// Caret returns the rune index of the caret: the end of the selection that moves
// when it is extended, which is the Start of a selection made backwards.
func (editor *Editor) Caret() int {
	return editor.caret
}

// SetSelection updates the selection and ends active composition. A range whose
// Start is after its End is a selection made backwards: the caret is at the
// Start, as Caret reports, and Selection still returns it in order.
func (editor *Editor) SetSelection(selection Range) {
	editor.sealTentativeHistory()
	anchor := clamp(selection.Start, 0, editor.runes.Len())
	caret := clamp(selection.End, 0, editor.runes.Len())
	changed := editor.anchor != anchor || editor.caret != caret || editor.composing || len(editor.secondary) > 0
	if editor.anchor != anchor || editor.caret != caret || editor.composing {
		editor.BreakUndoGroup()
	}
	editor.anchor = anchor
	editor.caret = caret
	editor.clearSecondary()
	editor.composing = false
	editor.releaseCompositionHistory()
	if changed {
		editor.revision++
	}
}

// MoveTo puts the caret at rune index, or with extend moves it there from where
// it was and keeps the other end of the selection where it is. It is how an
// editor applies a movement the text itself does not know, such as one line up
// in text a view has wrapped. It ends active composition and, like any single
// selection movement, drops the secondary selections.
func (editor *Editor) MoveTo(index int, extend bool) {
	editor.sealTentativeHistory()
	editor.BreakUndoGroup()
	beforeAnchor, beforeCaret, wasComposing, hadSecondary := editor.anchor, editor.caret, editor.composing, len(editor.secondary) > 0
	index = clamp(index, 0, editor.runes.Len())
	if extend {
		editor.caret = index
	} else {
		editor.collapse(index)
	}
	editor.clearSecondary()
	editor.composing = false
	editor.releaseCompositionHistory()
	if editor.anchor != beforeAnchor || editor.caret != beforeCaret || wasComposing || hadSecondary {
		editor.revision++
	}
}

// Composition returns the active marked-text range.
func (editor *Editor) Composition() (Range, bool) {
	return editor.composition, editor.composing
}

// Insert replaces the current selection or composition and places the caret
// after inserted text. With several selections it replaces every one and leaves
// a caret after each copy, as CodeMirror does; a composition, an overwriting
// editor and a restricted one take the primary alone.
func (editor *Editor) Insert(value string) {
	if editor.multiInsert(value) {
		return
	}
	target := editor.Selection()
	wasComposing := editor.composing
	if wasComposing {
		editor.sealTentativeHistory()
		editor.invalidateHistoryFrom(0)
		target = editor.composition
	}
	overwrite := editor.overwrite && !wasComposing && target.Start == target.End
	before := editor.selectionState()
	change := editor.replace(target, value, overwrite)
	// An overwrite that had to reach back to the last rune (the code is full)
	// left the caret after the rune it replaced.
	caret := editor.lastReplaceStart + len(change.inserted)
	if !overwrite {
		caret = target.Start + len(change.inserted)
	}
	editor.collapse(caret)
	editor.composing = false
	// Release the live composition's bookkeeping before recording the edit:
	// record opens the next undo unit, and the composition's history has to
	// close in the unit it was typed into.
	editor.releaseCompositionHistory()
	kind := editInsert
	if wasComposing {
		kind = editComposition
	} else if overwrite || target.Start != target.End || hasUndoBoundary(value) {
		kind = editSeparate
	}
	editor.record(change, before, editor.selectionState(), kind)
}

// Paste inserts text as one undo unit, separate from adjacent typing.
func (editor *Editor) Paste(value string) {
	editor.sealTentativeHistory()
	editor.BreakUndoGroup()
	editor.Insert(value)
	editor.BreakUndoGroup()
}

// SetMarkedText replaces the current composition or selection with marked
// text. selected is relative to the marked text, matching native IME APIs.
func (editor *Editor) SetMarkedText(value string, selected Range) {
	editor.sealTentativeHistory()
	editor.invalidateHistoryFrom(0)
	wasComposing := editor.composing
	target := editor.Selection()
	if wasComposing {
		target = editor.composition
	}
	before := editor.selectionState()
	change := editor.replace(target, value, false)
	if !wasComposing {
		// End the multi-selection after replacement policy has accepted the
		// change, so a rejected marked update leaves the selection set intact.
		editor.clearSecondary()
		editor.compositionOriginal = change.removed
		editor.compositionBase = ""
		editor.compositionBaseValid = false
		editor.compositionAnchor = before.anchor
		editor.compositionCaret = before.caret
		editor.discardCompositionHistory()
		editor.compositionHistory = append(editor.compositionHistory[:0], editor.history...)
		editor.compositionHistoryIndex = editor.historyIndex
		editor.compositionHistoryRunes = editor.historyRunes
		editor.compositionCoalescing = editor.coalescing
		editor.compositionHistoryHeld = true
		if labels := editor.lfLabelState(); labels != nil {
			labels.ops.hold(labels, change)
		}
		editor.legacyComposition = true
	}
	inserted := len(change.inserted)
	if inserted == 0 && value != "" {
		// Everything the IME proposed is unacceptable here (pinyin in a digit
		// field): there is nothing to mark.
		editor.collapse(target.Start)
		editor.composing = false
		editor.record(change, before, editor.selectionState(), editComposition)
		editor.releaseCompositionHistory()
		return
	}
	prevComp, prevAnchor, prevCaret := editor.composition, editor.anchor, editor.caret
	editor.composition = Range{Start: target.Start, End: target.Start + inserted}
	editor.composing = true
	selected = normalizeRange(selected, inserted)
	editor.anchor = target.Start + selected.Start
	editor.caret = target.Start + selected.End
	if !wasComposing || editor.composition != prevComp || editor.anchor != prevAnchor || editor.caret != prevCaret {
		editor.revision++
	}
	editor.record(change, before, editor.selectionState(), editComposition)
}

// Unmark commits the current marked text without changing it.
func (editor *Editor) Unmark() {
	editor.sealTentativeHistory()
	if editor.composing {
		editor.revision++
	}
	editor.composing = false
	editor.releaseCompositionHistory()
	editor.BreakUndoGroup()
}

// CancelComposition ends an active composition and restores the text, selection
// and history it replaced, without creating an undo unit. A composition the
// input method has already committed or unmarked is left alone: cancellation is
// an explicit native event, never an empty marked string by itself.
func (editor *Editor) CancelComposition() bool {
	if !editor.composing {
		return false
	}
	if !editor.legacyComposition {
		if editor.tentativeActive() {
			return editor.ApplyComposition(CompositionEvent{Phase: CompositionCancel})
		}
		return false
	}
	target := editor.composition
	labels := editor.lfLabelState()
	if labels != nil {
		labels.replaying = true
		defer func() { labels.replaying = false }()
	}
	editor.replaceExact(target.Start, target.End-target.Start, editor.compositionOriginal)
	if labels != nil {
		labels.ops.cancel(labels)
	}
	editor.anchor = clamp(editor.compositionAnchor, 0, editor.runes.Len())
	editor.caret = clamp(editor.compositionCaret, 0, editor.runes.Len())
	editor.composing = false
	editor.legacyComposition = false
	editor.composition = Range{}
	editor.compositionOriginal = nil
	editor.compositionBase = ""
	editor.compositionBaseValid = false
	history := editor.compositionHistory
	historyIndex := editor.compositionHistoryIndex
	historyRunes := editor.compositionHistoryRunes
	coalescing := editor.compositionCoalescing
	editor.compositionHistory = nil
	editor.compositionHistoryIndex = 0
	editor.compositionHistoryRunes = 0
	editor.compositionCoalescing = 0
	editor.compositionHistoryHeld = false
	editor.history = history
	editor.historyIndex = historyIndex
	editor.historyRunes = historyRunes
	editor.coalescing = coalescing
	editor.revision++
	return true
}

// DeleteBackward removes the selection or previous grapheme cluster. With
// several selections it removes at every one, as one undo unit.
func (editor *Editor) DeleteBackward() bool {
	editor.sealTentativeHistory()
	if editor.multiDelete(false) {
		return true
	}
	if editor.deleteSelectionOrComposition() {
		return true
	}
	// An IME that has cleared its marked text leaves an empty composition; the
	// edit below shortens the text under it, so it ends here rather than keep a
	// range that no longer exists.
	editor.composing = false
	editor.releaseCompositionHistory()
	caret := editor.caret
	if caret == 0 {
		if editor.OnDeleteAtEdge != nil {
			editor.OnDeleteAtEdge(false)
		}
		return false
	}
	start := editor.runes.Prev(caret)
	before := editor.selectionState()
	change := editor.replace(Range{Start: start, End: caret}, "", false)
	editor.collapse(start)
	editor.record(change, before, editor.selectionState(), editDeleteBackward)
	return true
}

// DeleteForward removes the selection or next grapheme cluster. With several
// selections it removes at every one, as one undo unit.
func (editor *Editor) DeleteForward() bool {
	editor.sealTentativeHistory()
	if editor.multiDelete(true) {
		return true
	}
	if editor.deleteSelectionOrComposition() {
		return true
	}
	editor.composing = false // see DeleteBackward
	editor.releaseCompositionHistory()
	caret := editor.caret
	if caret == editor.runes.Len() {
		if editor.OnDeleteAtEdge != nil {
			editor.OnDeleteAtEdge(true)
		}
		return false
	}
	end := editor.runes.Next(caret)
	before := editor.selectionState()
	change := editor.replace(Range{Start: caret, End: end}, "", false)
	editor.record(change, before, editor.selectionState(), editDeleteForward)
	return true
}

// MoveLeft moves or extends selection by one grapheme cluster to the left on the screen:
// the previous one, except in a line with right-to-left text, where the order is the one
// UAX #9 displays it in.
func (editor *Editor) MoveLeft(extend bool) bool {
	editor.sealTentativeHistory()
	editor.BreakUndoGroup()
	editor.clearSecondary() // a movement moves the primary selection alone
	editor.composing = false
	editor.releaseCompositionHistory()
	selection := editor.Selection()
	if !extend && selection.Start != selection.End {
		editor.collapse(selection.Start)
		return true
	}
	caret := editor.caret
	next := editor.stepLeft(caret)
	if next == caret {
		return false
	}
	if extend {
		editor.caret = next
	} else {
		editor.collapse(next)
	}
	return true
}

// MoveRight moves or extends selection by one grapheme cluster to the right on the screen
// (see MoveLeft).
func (editor *Editor) MoveRight(extend bool) bool {
	editor.sealTentativeHistory()
	editor.BreakUndoGroup()
	editor.clearSecondary() // see MoveLeft
	editor.composing = false
	editor.releaseCompositionHistory()
	selection := editor.Selection()
	if !extend && selection.Start != selection.End {
		editor.collapse(selection.End)
		return true
	}
	caret := editor.caret
	next := editor.stepRight(caret)
	if next == caret {
		return false
	}
	if extend {
		editor.caret = next
	} else {
		editor.collapse(next)
	}
	return true
}

// RuneIndexToUTF16 converts a rune index to a native UTF-16 code-unit index.
func (editor *Editor) RuneIndexToUTF16(index int) int {
	return editor.runes.UTF16Offset(index)
}

// UTF16ToRuneIndex converts a native UTF-16 code-unit index to the nearest
// preceding rune boundary.
func (editor *Editor) UTF16ToRuneIndex(units int) int {
	index, _ := editor.runes.RuneAtUTF16(units)
	return index
}

func (editor *Editor) deleteSelectionOrComposition() bool {
	target := editor.Selection()
	if editor.composing {
		target = editor.composition
	}
	if target.Start == target.End {
		return false
	}
	before := editor.selectionState()
	change := editor.replace(target, "", false)
	editor.collapse(target.Start)
	editor.composing = false
	editor.releaseCompositionHistory()
	editor.record(change, before, editor.selectionState(), editSeparate)
	return true
}

func (editor *Editor) collapse(index int) {
	if editor.anchor != index || editor.caret != index {
		editor.revision++
	}
	editor.anchor = index
	editor.caret = index
	editor.clearSecondary()
}

// replace swaps target for value, applying the Restrict limits, and returns the
// number of runes inserted. With overwrite, an empty target is widened to the
// runes the new text lands on (see SetOverwrite); lastReplaceStart records where
// the replacement began, which differs from target.Start only when a full field
// had to replace its last rune.
func (editor *Editor) replace(target Range, value string, overwrite bool) textChange {
	return editor.replaceRunes(target, []rune(value), overwrite)
}

// Explicit composition passes one borrowed scalar at a time; ordinary callers
// still pass the same newly allocated rune slice through replace.
func (editor *Editor) replaceRunes(target Range, replacement []rune, overwrite bool) textChange {
	target = normalizeRange(target, editor.runes.Len())
	if editor.accept != nil {
		kept := replacement[:0]
		for _, r := range replacement {
			if editor.accept(r) {
				kept = append(kept, r)
			}
		}
		replacement = kept
	}
	if overwrite && len(replacement) > 0 {
		if editor.maxRunes > 0 && editor.runes.Len() >= editor.maxRunes && target.Start >= editor.runes.Len() {
			target.Start = editor.runes.Len() - 1 // a full field: the last rune is replaced
		}
		target.End = min(target.Start+len(replacement), editor.runes.Len())
	}
	editor.lastReplaceStart = target.Start
	removed := target.End - target.Start
	if editor.maxRunes > 0 {
		room := max(editor.maxRunes-(editor.runes.Len()-removed), 0)
		if len(replacement) > room {
			replacement = replacement[:room]
		}
	}
	change := textChange{
		start:    target.Start,
		removed:  editor.runes.Slice(target.Start, target.End),
		inserted: replacement,
	}
	edit := editor.prepareEdit(target.Start, target.End, replacement)
	var lines *lineJournal
	var context lineContext
	if editor.journal != nil {
		lines = editor.journal.lines
		if lines != nil {
			context = editor.prepareLineContext(target.Start, target.End, replacement)
		}
	}
	if lines != nil && lines.labels != nil {
		lines.labels.ops.replace(lines.labels, context.line, change.removed, replacement)
	}
	editor.spliceText(target.Start, target.End)
	editor.runes.Replace(target.Start, target.End, replacement)
	editor.recordEdit(edit)
	if lines != nil {
		editor.recordLineContext(edit, context)
	}
	return change
}

// CanUndo reports whether Undo would restore an earlier edit.
func (editor *Editor) CanUndo() bool { return editor.historyIndex > 0 }

// CanRedo reports whether Redo would reapply an undone edit.
func (editor *Editor) CanRedo() bool { return editor.historyIndex < len(editor.history) }

// Undo restores the text and selection before the latest undo unit.
func (editor *Editor) Undo() bool {
	if editor.composing && editor.tentativeActive() {
		return false
	}
	if !editor.CanUndo() {
		return false
	}
	if labels := editor.lfLabelState(); labels != nil && labels.mapping {
		panic("text: LF label mapper reentered Undo")
	}
	editor.retireCompletedRetention()
	editor.historyIndex--
	edit := &editor.history[editor.historyIndex]
	editor.replaceHistory(edit, true)
	if state := editor.undoValueState(); state != nil && edit.undoValue != 0 {
		state.current = state.values[edit.undoValue-1].before
	}
	editor.restoreSelection(edit.before)
	editor.BreakUndoGroup()
	if history := editor.historyState(); history != nil {
		history.ops.replay(history, editor.historyIndex, true)
	}
	if state := editor.compositionState(); state != nil && state.ops.settle != nil {
		state.ops.settle(state)
	}
	return true
}

// Redo reapplies the next undone edit and restores its resulting selection.
func (editor *Editor) Redo() bool {
	if editor.composing && editor.tentativeActive() {
		return false
	}
	if !editor.CanRedo() {
		return false
	}
	editor.retireCompletedRetention()
	edit := &editor.history[editor.historyIndex]
	editor.replaceHistory(edit, false)
	if state := editor.undoValueState(); state != nil && edit.undoValue != 0 {
		state.current = state.values[edit.undoValue-1].after
	}
	editor.restoreSelection(edit.after)
	editor.historyIndex++
	editor.BreakUndoGroup()
	if history := editor.historyState(); history != nil {
		history.ops.replay(history, editor.historyIndex-1, false)
	}
	if state := editor.compositionState(); state != nil && state.ops.settle != nil {
		state.ops.settle(state)
	}
	return true
}

// BreakUndoGroup keeps the next edit from merging with adjacent typing or
// deletion. Movement, selection changes, paste and line breaks call it
// automatically; applications may call it at another semantic boundary.
func (editor *Editor) BreakUndoGroup() { editor.coalescing = 0 }

func (editor *Editor) clearHistory(manual bool) {
	if labels := editor.lfLabelState(); labels != nil && labels.mapping {
		panic("text: LF label mapper reentered history reset")
	}
	state := editor.compositionState()
	if editor.composing || state != nil && state.active {
		if state != nil {
			state.active = false
		}
		editor.invalidateHistoryFrom(0)
	} else if history := editor.historyState(); history != nil {
		history.ops.clear(history, manual && !editor.composing)
	}
	if editor.journal != nil && editor.journal.lines != nil {
		editor.journal.lines.batches = nil
		editor.journal.lines.delivery = nil
		if labels := editor.journal.lines.labels; labels != nil {
			labels.ops.clear(labels)
		}
	}
	editor.history = nil
	editor.deleteRun = nil
	editor.historyIndex = 0
	editor.historyRunes = 0
	if labels := editor.lfLabelState(); labels != nil {
		editor.historyRunes = labels.ops.extra(labels)
	}
	editor.coalescing = 0
	if state != nil {
		state.live, state.completed, state.passive = false, false, false
		state.eventStart, state.completedStart, state.unitStart = -1, -1, -1
		state.cost = editor.compositionBaseCost()
		if !state.enabled && !state.active {
			editor.journal.setCompositionState(nil)
		}
	}
	if point := editor.savePointIndex(); point != nil {
		*point = 0
	}
}

// ClearHistory forgets every undo and redo unit without changing the text. It
// also forgets the history a cancel could restore, so a composition active
// while it is called cannot bring back cleared units.
// A proven complete-history producer starts a new generation; an unavailable
// producer stays unavailable. Use ClearChangeHistory to preserve unsaved truth.
func (editor *Editor) ClearHistory() {
	editor.clearHistory(true)
	if labels := editor.lfLabelState(); labels != nil {
		labels.ops.discard(labels)
	}
	editor.compositionHistoryIndex = 0
	editor.compositionHistoryRunes = 0
	editor.compositionCoalescing = 0
	editor.releaseCompositionHistory()
}

func (editor *Editor) releaseCompositionHistory() {
	if labels := editor.lfLabelState(); labels != nil {
		labels.ops.release(labels)
	}
	if !editor.composing {
		editor.legacyComposition = false
	}
	if !editor.compositionHistoryHeld {
		return
	}
	editor.compositionHistoryHeld = false
	if editor.compositionHistory != nil {
		clear(editor.compositionHistory[:cap(editor.compositionHistory)])
		editor.compositionHistory = editor.compositionHistory[:0]
	}
	editor.compositionHistoryIndex = 0
	editor.compositionHistoryRunes = 0
	editor.compositionCoalescing = 0
}

func (editor *Editor) discardCompositionHistory() {
	editor.releaseCompositionHistory()
}

func (editor *Editor) selectionState() editorSelection {
	return editorSelection{anchor: editor.anchor, caret: editor.caret}
}

func (editor *Editor) restoreSelection(selection editorSelection) {
	anchor := clamp(selection.anchor, 0, editor.runes.Len())
	caret := clamp(selection.caret, 0, editor.runes.Len())
	if editor.anchor != anchor || editor.caret != caret || editor.composing || len(editor.secondary) > 0 {
		editor.revision++
	}
	editor.anchor = anchor
	editor.caret = caret
	editor.clearSecondary()
	editor.composing = false
	editor.releaseCompositionHistory()
}

func (editor *Editor) record(change textChange, before, after editorSelection, kind editKind) {
	if runesEqual(change.removed, change.inserted) && !editor.pendingLFLabels() && (len(change.removed) == 0 || !editor.retainEqualEdits()) {
		return
	}
	editor.recordRetiresCompleted()
	editor.dropRedo()
	var primitive Edit
	owned := false
	if history := editor.historyState(); history != nil {
		primitive, owned = history.ops.record(history, change, kind)
	}
	owned = owned && kind != editSeparate
	if editor.merge(change, before, after, kind, primitive, owned) {
		editor.trimHistory()
		return
	}
	edit := historyEdit{
		start: change.start, removed: change.removed, inserted: change.inserted,
		before: before, after: after, kind: kind,
	}
	if owned {
		edit.primitives = []Edit{primitive}
	}
	editor.appendHistory(edit)
}

func (editor *Editor) recordWithPrimitives(change textChange, before, after editorSelection, kind editKind, primitives []Edit, afterUndoValue *uint64) {
	if len(primitives) == 0 {
		editor.record(change, before, after, kind)
		return
	}
	if runesEqual(change.removed, change.inserted) && !editor.pendingLFLabels() && !editor.retainEqualEdits() && !editor.compositionRetainEqual() {
		return
	}
	editor.recordRetiresCompleted()
	editor.dropRedo()
	if history := editor.historyState(); history != nil {
		history.ops.capturePrimitives(history, primitives)
	}
	var value uint16
	if state := editor.undoValueState(); state != nil && afterUndoValue != nil && state.current != *afterUndoValue {
		value = state.record(*afterUndoValue)
	}
	editor.appendHistory(historyEdit{
		start: change.start, removed: change.removed, inserted: change.inserted,
		before: before, after: after, kind: kind,
		primitives: primitives,
		undoValue:  value,
	})
}

// prependDeleted returns deleted followed by run. While run is the tail of
// deleteRun and the head has room, the deletion is written in place there;
// otherwise both move into a new buffer with as much room again at its head.
// Runes already in run are never written, so earlier views of it stay valid.
func (editor *Editor) prependDeleted(run, deleted []rune) []rune {
	buffer := editor.deleteRun
	free := len(buffer) - len(run)
	if editor.deleteRunHolds(run) && free >= len(deleted) {
		start := free - len(deleted)
		copy(buffer[start:free], deleted)
		return buffer[start:]
	}
	size := len(run) + len(deleted)
	buffer = make([]rune, max(2*size, 16))
	start := len(buffer) - size
	copy(buffer[start:], deleted)
	copy(buffer[start+len(deleted):], run)
	editor.deleteRun = buffer
	return buffer[start:]
}

// deleteRunHolds reports whether run is the tail of deleteRun, whose free head
// is capacity the run retains beyond its length.
func (editor *Editor) deleteRunHolds(run []rune) bool {
	buffer := editor.deleteRun
	return len(run) != 0 && len(run) <= len(buffer) && &buffer[len(buffer)-1] == &run[len(run)-1]
}

func (editor *Editor) appendHistory(edit historyEdit) {
	editor.deleteRun = nil
	editor.history = append(editor.history, edit)
	editor.historyIndex = len(editor.history)
	if labels := editor.lfLabelState(); labels != nil {
		labels.ops.record(labels, nil, lfLabelHistoryKey(&editor.history[editor.historyIndex-1]))
	}
	editor.historyRunes += editor.historyUnitRunes(&edit)
	if edit.kind == editSeparate {
		editor.coalescing = 0
	} else {
		editor.coalescing = edit.kind
	}
	editor.trimHistory()
}

func (editor *Editor) merge(change textChange, before, after editorSelection, kind editKind, primitive Edit, owned bool) bool {
	if editor.coalescing != kind || editor.historyIndex == 0 || editor.historyIndex != len(editor.history) {
		return false
	}
	if editor.AtSavePoint() {
		return false
	}
	previous := &editor.history[editor.historyIndex-1]
	if previous.kind != kind || previous.after != before {
		return false
	}
	labels := editor.lfLabelState()
	var labelKey *rune
	labelRunes := 0
	if labels != nil {
		labelKey = lfLabelHistoryKey(previous)
		labelRunes = labels.ops.cost(labels, labelKey)
	}
	switch kind {
	case editInsert:
		if len(previous.removed) != 0 || len(change.removed) != 0 || previous.start+len(previous.inserted) != change.start {
			return false
		}
		previous.inserted = append(previous.inserted, change.inserted...)
		editor.historyRunes += len(change.inserted)
	case editDeleteBackward:
		if len(previous.inserted) != 0 || len(change.inserted) != 0 || change.start+len(change.removed) != previous.start {
			return false
		}
		previous.start = change.start
		previous.removed = editor.prependDeleted(previous.removed, change.removed)
		editor.historyRunes += len(change.removed)
	case editDeleteForward:
		if len(previous.inserted) != 0 || len(change.inserted) != 0 || change.start != previous.start {
			return false
		}
		previous.removed = append(previous.removed, change.removed...)
		editor.historyRunes += len(change.removed)
	case editComposition:
		if change.start != previous.start || len(change.removed) != len(previous.inserted) {
			return false
		}
		editor.historyRunes += len(change.inserted) - len(previous.inserted)
		previous.inserted = change.inserted
	default:
		return false
	}
	if owned {
		capacity := cap(previous.primitives)
		previous.primitives = append(previous.primitives, primitive)
		editor.historyRunes += (cap(previous.primitives) - capacity) * historyPrimitiveRunes
	}
	previous.after = after
	if labels != nil {
		labels.ops.record(labels, labelKey, lfLabelHistoryKey(previous))
		editor.historyRunes += labels.ops.cost(labels, lfLabelHistoryKey(previous)) - labelRunes
	}
	return true
}

func (editor *Editor) historyUnitRunes(edit *historyEdit) int {
	cost := edit.retainedRunes()
	if labels := editor.lfLabelState(); labels != nil {
		cost += labels.ops.cost(labels, lfLabelHistoryKey(edit))
	}
	if edit.kind != editSeparate {
		cost += (cap(edit.primitives) - len(edit.primitives)) * historyPrimitiveRunes
	}
	return cost
}

func (editor *Editor) dropRedo() {
	if editor.historyIndex < len(editor.history) {
		editor.discardRedo()
	}
}

func (editor *Editor) discardRedo() {
	if point := editor.savePointIndex(); point != nil && *point > editor.historyIndex {
		*point = -1
	}
	for index := editor.historyIndex; index < len(editor.history); index++ {
		editor.historyRunes -= editor.historyUnitRunes(&editor.history[index]) + editor.forgetLineBatch(&editor.history[index])
		if labels := editor.lfLabelState(); labels != nil {
			labels.ops.forget(labels, lfLabelHistoryKey(&editor.history[index]))
		}
	}
	clear(editor.history[editor.historyIndex:])
	editor.history = editor.history[:editor.historyIndex]
}

func (editor *Editor) trimHistory() {
	if state := editor.compositionState(); state != nil && state.ops.trim != nil {
		state.ops.trim(state)
		return
	}
	if history := editor.historyState(); history != nil {
		history.ops.enforce(history)
	}
	// The newest unit is always kept, unless it alone is beyond what is worth
	// keeping.
	remove := 0
	for len(editor.history)-remove > 1 && (len(editor.history)-remove > maxHistoryEntries || editor.historyCost() > maxHistoryRunes) {
		edit := editor.history[remove]
		editor.historyRunes -= editor.historyUnitRunes(&edit) + editor.forgetLineBatch(&editor.history[remove])
		if labels := editor.lfLabelState(); labels != nil {
			labels.ops.forget(labels, lfLabelHistoryKey(&edit))
		}
		remove++
	}
	if remove > 0 {
		// Recheck delivery costs after removing the old Undo prefix.
		if history := editor.historyState(); history != nil {
			history.ops.enforce(history)
		}
	}
	if len(editor.history)-remove == 1 && editor.historyCost() > maxSingleEditRunes {
		editor.clearHistory(false)
		if point := editor.savePointIndex(); point != nil {
			*point = -1
		}
		return
	}
	if remove == 0 {
		return
	}
	editor.invalidateHistoryFrom(remove)
	if point := editor.savePointIndex(); point != nil && *point >= 0 {
		*point -= remove
		if *point < 0 {
			*point = -1
		}
	}
	copy(editor.history, editor.history[remove:])
	clear(editor.history[len(editor.history)-remove:])
	editor.history = editor.history[:len(editor.history)-remove]
	editor.historyIndex = max(0, editor.historyIndex-remove)
}

func (editor *Editor) replaceExact(start, removed int, replacement []rune) {
	start = clamp(start, 0, editor.runes.Len())
	end := clamp(start+removed, start, editor.runes.Len())
	edit := editor.prepareEdit(start, end, replacement)
	var lines *lineJournal
	var context lineContext
	if editor.journal != nil {
		lines = editor.journal.lines
		if lines != nil {
			context = editor.prepareLineContext(start, end, replacement)
		}
	}
	if lines != nil && lines.labels != nil {
		lines.labels.ops.replace(lines.labels, context.line, editor.runes.Slice(start, end), replacement)
	}
	editor.spliceText(start, end)
	editor.runes.Replace(start, end, replacement)
	if start < end || len(replacement) > 0 {
		editor.revision++
	}
	editor.lastReplaceStart = start
	editor.recordEdit(edit)
	if lines != nil {
		editor.recordLineContext(edit, context)
	}
}

func hasUndoBoundary(value string) bool {
	for _, current := range value {
		if current == '\n' || current == '\r' || current == '\t' {
			return true
		}
	}
	return false
}

func runesEqual(left, right []rune) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// nextBoundary and previousBoundary move by one extended grapheme cluster
// (UAX #29), so a flag, a ZWJ family, a Devanagari conjunct, a Hangul jamo
// syllable or CR LF is one caret step. DeleteBackward removes the same whole
// cluster, a base letter with its combining marks included: the editor has
// always deleted by cluster, and a combining mark cannot be re-entered alone
// on most keyboards.
func nextBoundary(values []rune, start int) int { return grapheme.NextRunes(values, start) }

func previousBoundary(values []rune, end int) int { return grapheme.PrevRunes(values, end) }

func normalizeRange(value Range, length int) Range {
	value.Start = clamp(value.Start, 0, length)
	value.End = clamp(value.End, 0, length)
	return ordered(value)
}

func ordered(value Range) Range {
	if value.Start > value.End {
		value.Start, value.End = value.End, value.Start
	}
	return value
}

func clamp(value int, minimum int, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
