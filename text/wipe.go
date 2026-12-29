package text

// Wipe overwrites with zeros what the editor holds of its text and leaves it
// empty: the text itself, every undo and redo unit, the history an input
// method's cancel would restore, and the composition's original runes. It is
// for a secret, a password or a key, once it is done with: dropping the editor
// would leave those buffers to the garbage collector with the secret in them.
//
// What Restrict, SetCode, the overwrite mode and OnDeleteAtEdge set stays. The
// journals TrackEdits and TrackLineEdits keep are dropped, so a cursor taken
// before Wipe reads as expired. Strings the editor handed out (String,
// CommittedString) are immutable and the caller's: Wipe drops the editor's own
// references to them and cannot clear them. Memory an earlier edit already
// gave back to the garbage collector is not the editor's to reach either.
func (editor *Editor) Wipe() {
	for _, history := range [2][]historyEdit{editor.history, editor.compositionHistory} {
		history = history[:cap(history)]
		for index := range history {
			clear(history[index].removed)
			clear(history[index].inserted)
		}
	}
	clear(editor.deleteRun) // it may outlive the entry it backed
	clear(editor.compositionOriginal)
	pieces := editor.rollback.pieces[:cap(editor.rollback.pieces)]
	for index := range pieces {
		clear(pieces[index].removed)
	}
	for index := range editor.runes.leaves {
		leaf := editor.runes.leaves[index].text
		clear(leaf[:cap(leaf)])
	}
	clear(editor.runes.scratch[:cap(editor.runes.scratch)])

	*editor = Editor{
		OnDeleteAtEdge: editor.OnDeleteAtEdge,
		accept:         editor.accept,
		maxRunes:       editor.maxRunes,
		overwrite:      editor.overwrite,
		code:           editor.code,
		codeSet:        editor.codeSet,
	}
	editor.start("")
}
