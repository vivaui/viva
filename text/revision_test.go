package text

import "testing"

func TestEditorRevisionTracksMutationsAndABA(t *testing.T) {
	editor := NewEditor("hello world")
	base := editor.Revision()
	if base == 0 {
		t.Fatal("initial Revision must be non-zero")
	}

	// No-op selection and Undo/Redo do not advance Revision.
	editor.SetSelection(editor.Selection())
	if editor.Undo() {
		t.Fatal("expected Undo on fresh editor to return false")
	}
	if editor.Revision() != base {
		t.Fatalf("no-op changed Revision from %d to %d", base, editor.Revision())
	}

	// Selection move advances Revision.
	editor.SetSelection(Range{Start: 0, End: 5})
	afterSel := editor.Revision()
	if afterSel <= base {
		t.Fatalf("SetSelection did not advance Revision (%d -> %d)", base, afterSel)
	}

	// ABA: edit, undo, and restore the exact original selection must advance Revision.
	editor.Insert("!")
	afterInsert := editor.Revision()
	if afterInsert <= afterSel {
		t.Fatalf("Insert did not advance Revision (%d -> %d)", afterSel, afterInsert)
	}
	if !editor.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	afterUndo := editor.Revision()
	if afterUndo <= afterInsert {
		t.Fatalf("Undo did not advance Revision (%d -> %d)", afterInsert, afterUndo)
	}
	editor.SetSelection(Range{Start: 0, End: 5})
	if editor.String() != "hello world" || editor.Selection() != (Range{Start: 0, End: 5}) {
		t.Fatalf("ABA precondition failed: text=%q sel=%v", editor.String(), editor.Selection())
	}
	if editor.Revision() <= afterSel {
		t.Fatalf("ABA edit+undo+reselect did not advance Revision (%d <= %d)", editor.Revision(), afterSel)
	}

	// Redo, MoveTo, and composition advance Revision.
	beforeRedo := editor.Revision()
	if !editor.Redo() {
		t.Fatal("expected Redo to succeed")
	}
	if editor.Revision() <= beforeRedo {
		t.Fatalf("Redo did not advance Revision (%d <= %d)", editor.Revision(), beforeRedo)
	}
	beforeMove := editor.Revision()
	editor.MoveTo(0, false)
	if editor.Revision() <= beforeMove {
		t.Fatalf("MoveTo did not advance Revision (%d <= %d)", editor.Revision(), beforeMove)
	}
	beforeMark := editor.Revision()
	editor.SetMarkedText("a", Range{Start: 0, End: 1})
	if editor.Revision() <= beforeMark {
		t.Fatalf("SetMarkedText did not advance Revision (%d <= %d)", editor.Revision(), beforeMark)
	}
	beforeCancel := editor.Revision()
	if !editor.CancelComposition() {
		t.Fatal("expected CancelComposition to return true")
	}
	if editor.Revision() <= beforeCancel {
		t.Fatalf("CancelComposition did not advance Revision (%d <= %d)", editor.Revision(), beforeCancel)
	}
}
