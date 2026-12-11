package platform

import (
	"testing"

	"github.com/vivaui/viva/window"
)

// TextEvent.Apply hands the event to the window contract's algorithm by value:
// every kind and command must be the same number on both sides.
func TestTextEventKindsAndCommandsMatchTheWindowContract(t *testing.T) {
	kinds := []struct {
		platform TextEventKind
		window   window.TextEventKind
	}{
		{TextInsert, window.TextInsert}, {TextSetMarked, window.TextSetMarked}, {TextUnmark, window.TextUnmark},
		{TextCommandEvent, window.TextCommandEvent}, {TextSetSelection, window.TextSetSelection},
		{TextPaste, window.TextPaste}, {TextPasteNoText, window.TextPasteNoText},
		{TextCancelComposition, window.TextCancelComposition},
	}
	for _, kind := range kinds {
		if uint8(kind.platform) != uint8(kind.window) {
			t.Errorf("kind %d is %d in the window contract", kind.platform, kind.window)
		}
	}
	commands := []struct {
		platform TextCommand
		window   window.TextCommand
	}{
		{TextDeleteBackward, window.TextDeleteBackward}, {TextDeleteForward, window.TextDeleteForward},
		{TextMoveLeft, window.TextMoveLeft}, {TextMoveRight, window.TextMoveRight},
		{TextMoveLeftAndModifySelection, window.TextMoveLeftAndModifySelection},
		{TextMoveRightAndModifySelection, window.TextMoveRightAndModifySelection},
		{TextInsertNewline, window.TextInsertNewline}, {TextInsertTab, window.TextInsertTab},
		{TextInsertLineBreak, window.TextInsertLineBreak}, {TextUndo, window.TextUndo}, {TextRedo, window.TextRedo},
		{TextSelectAll, window.TextSelectAll}, {TextMoveLineStart, window.TextMoveLineStart},
		{TextMoveLineEnd, window.TextMoveLineEnd},
		{TextMoveLineStartAndModifySelection, window.TextMoveLineStartAndModifySelection},
		{TextMoveLineEndAndModifySelection, window.TextMoveLineEndAndModifySelection},
		{TextMoveDocumentStart, window.TextMoveDocumentStart}, {TextMoveDocumentEnd, window.TextMoveDocumentEnd},
		{TextMoveDocumentStartAndModifySelection, window.TextMoveDocumentStartAndModifySelection},
		{TextMoveDocumentEndAndModifySelection, window.TextMoveDocumentEndAndModifySelection},
		{TextMoveWordLeft, window.TextMoveWordLeft}, {TextMoveWordRight, window.TextMoveWordRight},
		{TextMoveWordLeftAndModifySelection, window.TextMoveWordLeftAndModifySelection},
		{TextMoveWordRightAndModifySelection, window.TextMoveWordRightAndModifySelection},
		{TextDeleteWordBackward, window.TextDeleteWordBackward}, {TextDeleteWordForward, window.TextDeleteWordForward},
		{TextDeleteToLineStart, window.TextDeleteToLineStart}, {TextDeleteToLineEnd, window.TextDeleteToLineEnd},
	}
	for _, command := range commands {
		if uint8(command.platform) != uint8(command.window) {
			t.Errorf("command %d is %d in the window contract", command.platform, command.window)
		}
	}
}
