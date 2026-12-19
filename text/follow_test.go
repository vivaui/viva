package text

import (
	"strings"
	"testing"
	"unsafe"
)

func TestFollowSnapshotAndUndo(t *testing.T) {
	e := NewEditor("a界🙂b")
	e.SetSelection(Range{Start: 4, End: 2})
	v := strings.Clone("a新字🙂b")
	if !e.Follow(v) || e.String() != v || unsafe.StringData(e.String()) != unsafe.StringData(v) || e.Caret() != 3 {
		t.Fatal("model snapshot or reverse selection lost")
	}
	if !e.Undo() || e.String() != "a界🙂b" || e.Caret() != 2 || !e.Redo() || e.String() != v {
		t.Fatal("lost replacement history")
	}
	if !e.Follow("a\xffb") || e.String() != "a�b" || e.ByteOffset(e.RuneCount()) != len(e.String()) {
		t.Fatal("retained invalid UTF-8")
	}
	e.SetMarkedText("x", Range{Start: 1, End: 1})
	before := e.String()
	if e.Follow("other") || e.String() != before {
		t.Fatal("overwrote a composition")
	}
}
