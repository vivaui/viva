package base

// Wipe overwrites with zeros what the field holds of its text, as
// text.Editor.Wipe does for its editor (the text, its undo and redo, an input
// method's composition), and leaves the field empty. The change is the
// program's, not an edit: Changed does not report it.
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
	field.scroll = InputScroll{}
}
