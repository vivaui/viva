package base

// Wipe overwrites with zeros the buffers the field's editor holds of its text,
// as text.Editor.Wipe does (the text, its undo and redo, an input method's
// composition), drops the field's other references to it and leaves the field
// empty. Strings are immutable: one the field or the application already took
// (the bound string, a String read earlier) cannot be cleared, only let go of.
// The change is the program's, not an edit: Changed does not report it.
//
// A Secure field bound to a string is wiped by the page; a Field the
// application keeps is the application's to wipe, once the secret is done with.
//
//	m.password.Wipe()
func (field *Field) Wipe() {
	if field.editor != nil {
		field.editor.Wipe()
	}
	field.seen = ""
	field.seenCommitted = ""
	field.scroll = InputScroll{}
}
