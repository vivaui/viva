package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/internal/grapheme"
)

// SingleLine folds pasted lines and tabs into spaces and drops other control
// characters. Printable Unicode and spaces within each line are preserved. Text that
// already fits one line is returned as it is, so typing costs no allocation.
func SingleLine(value string) string {
	for _, r := range value {
		if r == '\t' || r == '\u2028' || r == '\u2029' || unicode.IsControl(r) {
			return singleLineFold(value)
		}
	}
	return value
}

func singleLineFold(value string) string {
	lines := strings.FieldsFunc(value, func(r rune) bool {
		return r == '\r' || r == '\n' || r == '\u0085' || r == '\u2028' || r == '\u2029'
	})
	value = strings.Join(lines, " ")
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\u0085', '\u2028', '\u2029':
			return -1
		case '\t':
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
}

// wordClass groups runs for word navigation. Letters, numbers and underscores are
// one class, so a word is a whole run of them. That includes a run of Han
// characters: Control+Backspace in 主机地址 removes all four, where a native word
// breaker removes one. Host, path and URL fields are the target here, and their runs
// are separated by punctuation, not by script.
func wordClass(r rune) int {
	if unicode.IsSpace(r) {
		return 0
	}
	if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' {
		return 1
	}
	return 2
}

// wordBoundary walks whole grapheme clusters, keeping combining characters and
// emoji together. Punctuation separates components of addresses and paths.
func (editor *Editor) wordBoundary(forward bool) int {
	at := editor.caret
	if forward {
		if at < editor.runes.Len() {
			kind := wordClass(editor.runes.At(at))
			for at < editor.runes.Len() && wordClass(editor.runes.At(at)) == kind {
				at = editor.runes.Next(at)
			}
		}
		for at < editor.runes.Len() && wordClass(editor.runes.At(at)) == 0 {
			at = editor.runes.Next(at)
		}
	} else {
		for at > 0 && wordClass(editor.runes.At(editor.runes.Prev(at))) == 0 {
			at = editor.runes.Prev(at)
		}
		if at > 0 {
			kind := wordClass(editor.runes.At(editor.runes.Prev(at)))
			for at > 0 {
				previous := editor.runes.Prev(at)
				if wordClass(editor.runes.At(previous)) != kind {
					break
				}
				at = previous
			}
		}
	}
	return at
}

// MoveWord moves to the next/previous word boundary, optionally extending the selection.
func (editor *Editor) MoveWord(forward, extend bool) {
	editor.MoveTo(editor.wordBoundary(forward), extend)
}

// WordRange returns the run around a pointer position, on grapheme boundaries.
// It reads value in place: what it walks is the word, and the rune index is found
// by counting, so a drag that extends a selection by words through a long text
// allocates nothing. WordSpan is the same run in byte offsets, without the count.
func WordRange(value string, index int) Range {
	at, index, ok := lastRuneAt(value, index)
	if !ok {
		return Range{}
	}
	start, end := wordSpanAt(value, at)
	return Range{
		Start: index - utf8.RuneCountInString(value[start:at]),
		End:   index + utf8.RuneCountInString(value[at:end]),
	}
}

// LineRange returns the logical line around a pointer position, including its
// trailing newline when it has one. It is the selection a triple click takes.
// LineSpan is the same run in byte offsets, without the count.
func LineRange(value string, index int) Range {
	at, index, ok := lastRuneAt(value, index)
	if !ok {
		return Range{}
	}
	start, end := lineSpanAt(value, at)
	return Range{
		Start: index - utf8.RuneCountInString(value[start:at]),
		End:   index + utf8.RuneCountInString(value[at:end]),
	}
}

// WordSpan is the run around the byte offset at in value, on grapheme boundaries,
// as byte offsets: the same run WordRange finds for the rune at that offset. An
// offset inside a rune counts as the rune's start, and one at or past the end as
// the last rune; an empty value has an empty run. It reads only the word and what
// borders it, so its cost does not depend on the length of value.
func WordSpan(value string, at int) (start, end int) {
	at, ok := runeStart(value, at)
	if !ok {
		return 0, 0
	}
	return wordSpanAt(value, at)
}

// wordSpanAt is WordSpan for an at that is already the start of a rune, as
// ranging over value gives it.
func wordSpanAt(value string, at int) (start, end int) {
	start = at
	for start > 0 && !grapheme.Boundary(value, start) {
		_, size := utf8.DecodeLastRuneInString(value[:start])
		start -= size
	}
	first, _ := utf8.DecodeRuneInString(value[start:])
	kind := wordClass(first)
	end = grapheme.Next(value, start)
	for start > 0 {
		previous := grapheme.Prev(value, start)
		if r, _ := utf8.DecodeRuneInString(value[previous:]); wordClass(r) != kind {
			break
		}
		start = previous
	}
	for end < len(value) {
		if r, _ := utf8.DecodeRuneInString(value[end:]); wordClass(r) != kind {
			break
		}
		end = grapheme.Next(value, end)
	}
	return start, end
}

// LineSpan is the logical line around the byte offset at in value, with its
// trailing newline when it has one, as byte offsets: the same run LineRange finds
// for the rune at that offset, clamped as WordSpan clamps it.
func LineSpan(value string, at int) (start, end int) {
	at, ok := runeStart(value, at)
	if !ok {
		return 0, 0
	}
	return lineSpanAt(value, at)
}

// lineSpanAt is LineSpan for an at that is already the start of a rune.
func lineSpanAt(value string, at int) (start, end int) {
	start = strings.LastIndexByte(value[:at], '\n') + 1
	end = len(value)
	if newline := strings.IndexByte(value[at:], '\n'); newline >= 0 {
		end = at + newline + 1 // the newline belongs to the line it ends
	}
	return start, end
}

// runeStart is the start of the rune holding the byte offset at in value: the
// last rune for an offset at or past the end, and not ok for an empty value.
func runeStart(value string, at int) (int, bool) {
	if value == "" {
		return 0, false
	}
	at = min(max(at, 0), len(value)-1)
	// A byte inside a rune belongs to the rune that starts at most UTFMax-1 bytes
	// before it; a byte no rune holds is a rune of its own, as ranging over value
	// reads it.
	for back := 1; back < utf8.UTFMax && back <= at; back++ {
		if candidate := at - back; utf8.RuneStart(value[candidate]) {
			if _, size := utf8.DecodeRuneInString(value[candidate:]); candidate+size > at {
				return candidate, true
			}
			break
		}
	}
	return at, true
}

// lastRuneAt is the byte offset of the rune at index in value, index clamped to
// the runes value has (the last one past its end), and the clamped index; ok is
// false for an empty value.
func lastRuneAt(value string, index int) (at, clamped int, ok bool) {
	if value == "" {
		return 0, 0, false
	}
	index = max(index, 0)
	n, last := 0, 0
	for offset := range value {
		if n == index {
			return offset, index, true
		}
		last = offset
		n++
	}
	return last, n - 1, true
}

// DeleteWord removes a selection or a word as one undo unit. Undo restores the
// original caret, rather than an artificial selection used to delete the word.
func (editor *Editor) DeleteWord(forward bool) {
	editor.BreakUndoGroup()
	editor.clearSecondary() // a word deletion is a single-selection edit
	if editor.Selection().Start != editor.Selection().End || editor.composing {
		editor.DeleteBackward()
		editor.BreakUndoGroup()
		return
	}
	before := editor.selectionState()
	end := editor.wordBoundary(forward)
	selection := ordered(Range{Start: editor.caret, End: end})
	change := editor.replace(selection, "", false)
	editor.collapse(selection.Start)
	editor.record(change, before, editor.selectionState(), editSeparate)
}

func (editor *Editor) insideCRLF(at int) bool {
	return at > 0 && at < editor.runes.Len() && editor.runes.At(at-1) == '\r' && editor.runes.At(at) == '\n'
}

// lineBoundary finds the logical line's start or the first rune of its LF or
// CRLF ending, or the end of the text.
func (editor *Editor) lineBoundary(end bool) int {
	if !end {
		return editor.runes.LineStart(editor.caret)
	}
	at := editor.runes.LineEnd(editor.caret)
	if at > 0 && at < editor.runes.Len() && editor.runes.At(at-1) == '\r' {
		at--
	}
	return at
}

// MoveLineBoundary implements Home/End for an unwrapped logical line.
func (editor *Editor) MoveLineBoundary(end, extend bool) {
	anchorInsideCRLF := extend && editor.insideCRLF(editor.anchor)
	editor.MoveTo(editor.lineBoundary(end), extend)
	if anchorInsideCRLF {
		editor.anchor--
	}
}

// DeleteToLineBoundary removes a selection, or the text from the caret to the
// start (end false) or end (end true) of its logical line, as one undo unit. A
// caret already on the boundary removes the one grapheme beyond it, which joins
// the line to its neighbour, as DeleteBackward and DeleteForward do. Rows a
// field wraps to are not lines here; a field that lays its own rows out moves
// by them with MoveTo.
func (editor *Editor) DeleteToLineBoundary(end bool) {
	editor.BreakUndoGroup()
	editor.clearSecondary() // a line deletion is a single-selection edit
	selection := editor.Selection()
	if selection.Start != selection.End || editor.composing {
		editor.DeleteBackward()
		editor.BreakUndoGroup()
		return
	}
	before := editor.selectionState()
	if editor.insideCRLF(editor.caret) {
		// A caret between CR and LF is at the start of that ending for line
		// purposes. Normalizing it first keeps the boundary and the deletion on
		// one position, so the pair is never split.
		editor.collapse(editor.runes.Prev(editor.caret))
	}
	boundary := editor.lineBoundary(end)
	target := ordered(Range{Start: editor.caret, End: boundary})
	kind := editSeparate
	if target.Start == target.End {
		// A caret already on the boundary removes the grapheme beyond it, which
		// joins the line, as DeleteForward and DeleteBackward do.
		if end && editor.caret < editor.runes.Len() {
			target = Range{Start: editor.caret, End: editor.runes.Next(editor.caret)}
			kind = editDeleteForward
		} else if !end && editor.caret > 0 {
			target = Range{Start: editor.runes.Prev(editor.caret), End: editor.caret}
			kind = editDeleteBackward
		}
	}
	if target.Start != target.End {
		change := editor.replace(target, "", false)
		editor.collapse(target.Start)
		editor.record(change, before, editor.selectionState(), kind)
	}
	editor.BreakUndoGroup()
}
