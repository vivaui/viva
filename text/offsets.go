package text

import "strings"

// spliceText records an edit that replaces runes [start, end) with replacement,
// made before the runes change, against the cached String: the bytes before start
// and after end are still the cached text's, so the next String keeps them and
// copies only what changed from the store. An input method's many small edits
// between two reads cost one rebuild, not one copy each.
func (editor *Editor) spliceText(start, end int) {
	editor.invalidateDeferredEdit()
	head := editor.runes.ByteOffset(start)
	tail := editor.runes.Bytes() - editor.runes.ByteOffset(end)
	switch {
	case editor.textValid:
		editor.keepPrefixBytes, editor.keepSuffixBytes = head, tail
		editor.textValid, editor.textBase = false, true
	case editor.textBase:
		editor.keepPrefixBytes = min(editor.keepPrefixBytes, head)
		editor.keepSuffixBytes = min(editor.keepSuffixBytes, tail)
	}
}

// rebuildText makes text the value again: from the cached text's kept ends and the
// store's bytes between them when it has them, else from the whole store.
func (editor *Editor) rebuildText() {
	head, tail, size := editor.keepPrefixBytes, editor.keepSuffixBytes, editor.runes.Bytes()
	switch {
	case !editor.textBase:
		editor.text = editor.runes.String()
		editor.textAppend = nil
	case head == len(editor.text) && tail == 0:
		// Builder.String promises an immutable prefix. Never grow an existing
		// builder beyond its capacity: its normal growth would reserve space
		// proportional to the document for just one more keystroke.
		b := editor.textAppend
		if b == nil {
			b = new(strings.Builder)
			editor.textAppend = b
		}
		if b.Len() != head || b.Cap() < size {
			b.Reset()
			b.Grow(size + min(size/8, leafBytes))
			b.WriteString(editor.text)
		}
		editor.runes.WriteBytes(b, head, size)
		editor.text = b.String()
	case head == size && editor.textAppend != nil && size >= editor.textAppend.Len()/2:
		// Backspace can shorten the view, never the published backing bytes.
		// A subsequent append will see the length mismatch and start afresh.
		editor.text = editor.text[:size]
	default:
		editor.textAppend = nil
		var builder strings.Builder
		builder.Grow(size)
		builder.WriteString(editor.text[:head])
		editor.runes.WriteBytes(&builder, head, size-tail)
		builder.WriteString(editor.text[len(editor.text)-tail:])
		editor.text = builder.String()
	}
	editor.runes.visualLine = ""
	editor.textValid, editor.textBase = true, false
}

// ByteOffset converts a rune index, as Caret and Selection count, to the byte
// offset of that rune in String: what a component that works on the UTF-8 text
// wants. An index outside the text is clamped.
func (editor *Editor) ByteOffset(index int) int {
	return editor.runes.ByteOffset(index)
}

// RuneIndex converts a byte offset in String to the index of the rune it falls
// in: ByteOffset the other way round. An offset inside a multi-byte character
// gives the character's index, and one outside the text is clamped.
func (editor *Editor) RuneIndex(offset int) int {
	return editor.runes.RuneIndex(offset)
}
