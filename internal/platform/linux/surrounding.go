package linux

import (
	"unicode/utf8"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// What an input method is told of the text around the caret, and how what it asks
// to delete maps back to the field.
//
// A field keeps text being composed inside its value, so the text told to the
// engine leaves that part out and puts the caret where it appears: the engine
// has the composition itself. Only a window of surroundingLimit characters on
// each side of the caret is sent, so that a long document costs no more per
// keystroke than a short one.

const surroundingLimit = 512

type surrounding struct {
	// Text is the window; Cursor and Anchor are character offsets into it.
	Text           string
	Cursor, Anchor int

	// base is where Text begins in the field, in characters. The composition, if
	// any, was cut out at cutAt (an offset into Text) and was cutLength characters.
	base, cutAt, cutLength int
}

// surroundingOf builds the window from a field's state. The selection is ordered,
// so the anchor is its start and the caret its end.
//
// It reads the field's text in place: only the window it sends is cut out of it,
// so a long document does not cost a copy per request.
func surroundingOf(state surroundingState) surrounding {
	value := state.Value
	count := state.RuneCount()
	selection, composition := state.Selection, state.Composition
	cutStart, cutLength := 0, 0
	if state.Composing && composition.Start >= 0 && composition.End > composition.Start && composition.End <= count {
		cutStart, cutLength = composition.Start, composition.End-composition.Start
		count -= cutLength
		selection = text.Range{Start: cutStart, End: cutStart}
	}
	selection.Start = min(max(selection.Start, 0), count)
	selection.End = min(max(selection.End, selection.Start), count)
	from, to := max(selection.Start-surroundingLimit, 0), min(selection.End+surroundingLimit, count)
	// Slice the window before removing preedit. Joining the entire document
	// first would allocate the document's size on every composition update.
	start, end := state.ByteRange(text.Range{Start: from, End: to + cutLength})
	window := value[start:end]
	if cutLength > 0 {
		cut := cutStart - from
		left, right := text.ByteRange(window, text.Range{Start: cut, End: cut + cutLength})
		window = window[:left] + window[right:]
	}
	if !utf8.ValidString(window) {
		// The bus carries only well-formed UTF-8; a malformed byte reads as the
		// replacement character, as it counts as one rune of the field.
		window = string([]rune(window))
	}
	result := surrounding{
		Text: window, Cursor: selection.End - from, Anchor: selection.Start - from,
		base: from, cutLength: cutLength,
	}
	if cutLength > 0 {
		result.cutAt = cutStart - from
	}
	return result
}

// Keep the editor checkpoint with the immutable value it indexes.
type surroundingState = platform.TextState

func sameSurrounding(a, b *surroundingState) bool {
	return a.Selection == b.Selection && a.Composition == b.Composition && a.Composing == b.Composing && a.Value == b.Value
}

// fieldRange maps a request to delete count characters starting offset from the
// caret onto the field's characters. It fails for a request outside the window,
// or one that reaches across text being composed.
func (window surrounding) fieldRange(offset, count int) (text.Range, bool) {
	length := utf8.RuneCountInString(window.Text)
	start := window.Cursor + offset
	if count <= 0 || start < 0 || start > length || count > length-start {
		return text.Range{}, false
	}
	end := start + count
	if window.cutLength > 0 && start < window.cutAt && end > window.cutAt {
		return text.Range{}, false
	}
	shift := func(position int, isEnd bool) int {
		if window.cutLength > 0 && (position > window.cutAt || position == window.cutAt && !isEnd) {
			position += window.cutLength
		}
		return window.base + position
	}
	return text.Range{Start: shift(start, false), End: shift(end, true)}, true
}
