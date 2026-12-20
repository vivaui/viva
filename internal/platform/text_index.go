package platform

import (
	"runtime"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
)

// textIndex is a single immutable checkpoint into the editor's indexed UTF-8
// store. Native callbacks may outlive an edit, so they never borrow the
// editor. The value guards against applying the checkpoint to a replacement
// string (including the masked text of a password field).
type textIndex struct {
	value                    string
	count, at, offset, units int
}

// WithEditorIndex takes the checkpoint from the same editor as the snapshot.
// Short fields fit within a few store leaves and need no extra lookups.
func (s TextState) WithEditorIndex(editor *text.Editor) TextState {
	s.index = textIndex{}
	if editor == nil || len(s.Value) < 4096 || s.Value != editor.String() {
		return s
	}
	at := s.Selection.Start
	if s.Composing {
		at = min(at, s.Composition.Start)
	}
	at = min(max(at, 0), editor.RuneCount())
	s.index = textIndex{value: s.Value, count: editor.RuneCount(), at: at, offset: editor.ByteOffset(at)}
	if runtime.GOOS == "darwin" {
		s.index.units = editor.RuneIndexToUTF16(at)
	}
	return s
}

func (s *TextState) indexed() bool { return s.index.value != "" && s.index.value == s.Value }

func (s *TextState) RuneCount() int {
	if s.indexed() {
		return s.index.count
	}
	return utf8.RuneCountInString(s.Value)
}

// Position reports the indexed rune, byte and (on Darwin) UTF-16 offsets.
func (s *TextState) Position() (at, offset, units int) {
	if s.indexed() {
		return s.index.at, s.index.offset, s.index.units
	}
	return 0, 0, 0
}

// indexedByte seeks from the nearest of the checkpoint and the two ends.
func (s *TextState) indexedByte(i int) int {
	if i <= 0 {
		return 0
	}
	idx := &s.index
	if i >= idx.count {
		return len(s.Value)
	}
	at, offset := idx.at, idx.offset
	if i < at && i <= at-i {
		return text.ByteOffsetOf(s.Value, i)
	}
	if i > at && i-at > idx.count-i {
		at, offset = idx.count, len(s.Value)
	}
	if i >= at {
		return offset + text.ByteOffsetOf(s.Value[offset:], i-at)
	}
	for ; at > i; at-- {
		_, size := utf8.DecodeLastRuneInString(s.Value[:offset])
		offset -= size
	}
	return offset
}

func (s *TextState) ByteRange(r text.Range) (int, int) {
	if !s.indexed() {
		return text.ByteRange(s.Value, r)
	}
	return s.indexedByte(r.Start), s.indexedByte(r.End)
}

// TextLine finds a caret line locally, including mandatory Unicode breaks.
// A custom input with no editor, or a masked value, uses the full scanner.
func (s *TextState) TextLine(shown string, caret int) (start, end, first int) {
	if !s.indexed() || shown != s.Value {
		return TextLine(shown, caret)
	}
	first = min(max(0, caret), s.index.count)
	start = s.indexedByte(first)
	end = start
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(shown[:start])
		if isLineBreak(r) {
			break
		}
		start -= n
		first--
	}
	for end < len(shown) {
		r, n := utf8.DecodeRuneInString(shown[end:])
		if isLineBreak(r) {
			break
		}
		end += n
	}
	return
}
