package text

// DeferredEdit is a one-use ticket for an edit whose input arrives later, such
// as an asynchronous clipboard read. Use it on the editor's thread.
type DeferredEdit struct{ ticket *byte }

// BeginDeferredEdit invalidates any previous ticket for this editor. A text
// edit (including Undo or Redo), selection change or composition invalidates it.
func (editor *Editor) BeginDeferredEdit() DeferredEdit {
	if editor.journal == nil {
		editor.journal = &editJournal{}
	}
	if editor.journal.optional == nil {
		editor.journal.optional = &editorSidecar{}
	}
	ticket := new(byte)
	editor.journal.optional.deferredEdit = ticket
	return DeferredEdit{ticket: ticket}
}

// Take reports whether the ticket still belongs to editor and consumes it.
// Pass the editor that currently owns the target, which may be nil.
func (edit DeferredEdit) Take(editor *Editor) bool {
	if edit.ticket == nil || editor == nil || editor.journal == nil ||
		editor.journal.optional == nil || editor.journal.optional.deferredEdit != edit.ticket {
		return false
	}
	editor.invalidateDeferredEdit()
	return true
}

func (editor *Editor) invalidateDeferredEdit() {
	if journal := editor.journal; journal != nil && journal.optional != nil {
		journal.optional.deferredEdit = nil
	}
}
