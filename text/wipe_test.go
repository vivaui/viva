package text

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

// The buffers an editor kept a secret in hold zeros once it is wiped: its
// text, the runes of its undo and redo units, and an input method's original
// runes, read through the slices the editor itself held. The editor is left
// empty, with nothing to undo or redo, and keeps its restrictions.
func TestWipeZeroesTheTextAndItsHistory(t *testing.T) {
	const secret = "test-key-not-real"
	editor := NewEditor("")
	digitsOnly := func(r rune) bool { return r >= '0' && r <= '9' }
	for _, r := range secret {
		editor.Insert(string(r))
		editor.BreakUndoGroup()
	}
	editor.DeleteBackward()
	editor.Undo() // a redo unit holds the deleted rune
	editor.SetSelection(Range{Start: 0, End: 4})
	editor.SetMarkedText("composed", Range{Start: 8, End: 8})
	if editor.String() == secret || !editor.CanUndo() {
		t.Fatalf("setup: text %q, can undo %v", editor.String(), editor.CanUndo())
	}

	var held [][]byte
	for _, leaf := range editor.runes.leaves {
		held = append(held, leaf.text[:cap(leaf.text)])
	}
	var heldRunes [][]rune
	for _, history := range [][]historyEdit{editor.history, editor.compositionHistory} {
		for _, edit := range history {
			heldRunes = append(heldRunes, edit.removed, edit.inserted)
		}
	}
	heldRunes = append(heldRunes, editor.compositionOriginal)
	if len(heldRunes) < 3 {
		t.Fatalf("setup: only %d rune buffers in history", len(heldRunes))
	}

	editor.Restrict(digitsOnly, 6)
	editor.Wipe()

	for index, buffer := range held {
		if !bytes.Equal(buffer, make([]byte, len(buffer))) {
			t.Errorf("text leaf %d still holds %q after Wipe", index, buffer)
		}
	}
	for index, buffer := range heldRunes {
		for _, r := range buffer {
			if r != 0 {
				t.Errorf("history buffer %d still holds %q after Wipe", index, string(buffer))
				break
			}
		}
	}
	if editor.String() != "" || editor.CanUndo() || editor.CanRedo() {
		t.Errorf("after Wipe: text %q, can undo %v, can redo %v", editor.String(), editor.CanUndo(), editor.CanRedo())
	}
	if _, composing := editor.Composition(); composing {
		t.Error("after Wipe the editor is still composing")
	}
	editor.Insert("a1b2345678")
	if got := editor.String(); got != "123456" || !utf8.ValidString(got) {
		t.Errorf("after Wipe the restriction no longer holds: %q", got)
	}
}
