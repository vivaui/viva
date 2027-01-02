package text

import (
	"unicode/utf8"

	"github.com/vivaui/viva/internal/textdiff"
)

// Follow applies a model snapshot as one undoable replacement. Selection
// endpoints track their text, and a caret at the end follows appended text.
// It leaves the editor alone and reports false if composition, restrictions
// or replacement validation prevent the edit.
func (editor *Editor) Follow(value string) bool {
	if editor.composing {
		return false
	}
	old := editor.String()
	if old == value {
		return true
	}
	prefix := textdiff.Prefix(old, value)
	for prefix > 0 && (prefix < len(old) && !utf8.RuneStart(old[prefix]) || prefix < len(value) && !utf8.RuneStart(value[prefix])) {
		prefix--
	}
	suffix := textdiff.Suffix(old[prefix:], value[prefix:])
	for suffix > 0 && !utf8.RuneStart(old[len(old)-suffix]) {
		suffix--
	}
	// Both ends are rune boundaries, which the editor's index turns into rune indexes
	// without counting the runes before them.
	start, end := editor.RuneIndex(prefix), editor.RuneIndex(len(old)-suffix)
	inserted := value[prefix : len(value)-suffix]
	shift := utf8.RuneCountInString(inserted) - (end - start)
	last := editor.RuneCount()
	place := func(at int) int {
		switch {
		case at < start || at == start && (at != end || at != last):
			return at
		case at >= end:
			return at + shift
		default:
			return end + shift
		}
	}
	selection, caret := editor.Selection(), editor.Caret()
	anchor := selection.Start
	if caret == selection.Start {
		anchor = selection.End
	}
	after := Range{Start: place(anchor), End: place(caret)}
	edits := [1]Replacement{{Range: Range{Start: start, End: end}, Text: inserted}}
	if editor.ReplaceRangesWith(edits[:], ReplaceRangesOptions{AfterSelection: &after}) != nil {
		return false
	}
	// Both retained ends come from the editor's valid UTF-8. Only the
	// changed span can have been normalized by conversion to runes.
	if utf8.ValidString(inserted) {
		editor.text, editor.textValid, editor.textBase = value, true, false
		editor.textAppend = nil
	}
	return true
}
