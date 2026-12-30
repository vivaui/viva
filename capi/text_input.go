//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// textNode is one control's text-service registration. It lives in the
// instance, keyed by the full control ID, because the editor state outlives a
// single declaration frame.
type textNode struct {
	callback   uintptr
	user       uintptr
	paste      uintptr
	pasteUser  uintptr
	flags      uint32
	owner      uint64
	generation uint64
	state      window.TextState
}

func (i *Instance) textNodeFor(key gfx.ID) *textNode {
	i.textMu.Lock()
	defer i.textMu.Unlock()
	if i.textNodes == nil {
		i.textNodes = make(map[gfx.ID]*textNode)
	}
	node := i.textNodes[key]
	if node == nil {
		node = new(textNode)
		i.textNodes[key] = node
	}
	return node
}

func (i *Instance) resetTextInputs() {
	i.textMu.Lock()
	i.textNodes = nil
	i.textMu.Unlock()
}

// input builds the window.TextInput the page asks the control for. It reads
// the node's state and updates the same node in place.
func (n *textNode) input(i *Instance) *window.TextInput {
	in := &window.TextInput{
		State:              n.state,
		AltSendsEscape:     n.flags&controlTextAltSendsEscape != 0,
		KeyReleases:        n.flags&controlTextKeyReleases != 0,
		DisableIME:         n.flags&controlTextDisableIME != 0,
		NavigationKeys:     n.flags&controlTextNavigationKeys != 0,
		HideNativeOverlays: n.flags&controlTextHideNativeOverlays != 0,
	}
	if n.callback != 0 {
		in.OnEvent = func(event window.TextEvent) (window.TextState, error) {
			return i.applyTextEvent(n, event)
		}
	}
	if n.paste != 0 {
		in.Paste = func(text string) bool {
			return i.invokePaste(n, text)
		}
	}
	return in
}

func textEventKindToC(kind window.TextEventKind) uint32 {
	switch kind {
	case window.TextInsert:
		return textEventInsert
	case window.TextSetMarked:
		return textEventSetMarked
	case window.TextUnmark:
		return textEventUnmark
	case window.TextCommandEvent:
		return textEventCommand
	case window.TextSetSelection:
		return textEventSetSelection
	case window.TextPaste:
		return textEventPaste
	case window.TextPasteNoText:
		return textEventPasteNoText
	case window.TextCancelComposition:
		return textEventCancelComposition
	}
	return 0
}

func textCommandToC(command window.TextCommand) uint32 {
	switch command {
	case window.TextDeleteBackward:
		return textCommandDeleteBackward
	case window.TextDeleteForward:
		return textCommandDeleteForward
	case window.TextMoveLeft:
		return textCommandMoveLeft
	case window.TextMoveRight:
		return textCommandMoveRight
	case window.TextMoveLeftAndModifySelection:
		return textCommandMoveLeftAndModifySelection
	case window.TextMoveRightAndModifySelection:
		return textCommandMoveRightAndModifySelection
	case window.TextInsertNewline:
		return textCommandInsertNewline
	case window.TextInsertTab:
		return textCommandInsertTab
	case window.TextInsertLineBreak:
		return textCommandInsertLineBreak
	case window.TextUndo:
		return textCommandUndo
	case window.TextRedo:
		return textCommandRedo
	case window.TextSelectAll:
		return textCommandSelectAll
	case window.TextMoveLineStart:
		return textCommandMoveLineStart
	case window.TextMoveLineEnd:
		return textCommandMoveLineEnd
	case window.TextMoveLineStartAndModifySelection:
		return textCommandMoveLineStartAndModifySelection
	case window.TextMoveLineEndAndModifySelection:
		return textCommandMoveLineEndAndModifySelection
	case window.TextMoveDocumentStart:
		return textCommandMoveDocumentStart
	case window.TextMoveDocumentEnd:
		return textCommandMoveDocumentEnd
	case window.TextMoveDocumentStartAndModifySelection:
		return textCommandMoveDocumentStartAndModifySelection
	case window.TextMoveDocumentEndAndModifySelection:
		return textCommandMoveDocumentEndAndModifySelection
	case window.TextMoveWordLeft:
		return textCommandMoveWordLeft
	case window.TextMoveWordRight:
		return textCommandMoveWordRight
	case window.TextMoveWordLeftAndModifySelection:
		return textCommandMoveWordLeftAndModifySelection
	case window.TextMoveWordRightAndModifySelection:
		return textCommandMoveWordRightAndModifySelection
	case window.TextDeleteWordBackward:
		return textCommandDeleteWordBackward
	case window.TextDeleteWordForward:
		return textCommandDeleteWordForward
	case window.TextDeleteToLineStart:
		return textCommandDeleteToLineStart
	case window.TextDeleteToLineEnd:
		return textCommandDeleteToLineEnd
	}
	return 0
}

var textBuffers = sync.Pool{New: func() any { return new([maxTextBytes]byte) }}

// applyTextEvent forwards one text-service event to the plugin's on_text
// callback with the editor state in and out, and stores the accepted state.
func (i *Instance) applyTextEvent(node *textNode, event window.TextEvent) (window.TextState, error) {
	if node.callback == 0 {
		return node.state, nil
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return node.state, nil
	}
	if !i.enter() {
		return node.state, nil
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return node.state, nil
	}
	ev := new(textEventC)
	ev.Size = abiSizeVivaTextEvent
	ev.Kind = textEventKindToC(event.Kind)
	ev.Command = textCommandToC(event.Command)
	if event.HasReplacement {
		ev.Flags |= textEventHasReplacement
	}
	if event.Rectangular {
		ev.Flags |= textEventRectangular
	}
	if len(event.Text) > 0 {
		ev.Text.Data = uintptr(unsafe.Pointer(unsafe.StringData(event.Text)))
		ev.Text.Len = uint32(len(event.Text))
	}
	ev.SelectionStart = clampRangeIndex(event.Selection.Start)
	ev.SelectionEnd = clampRangeIndex(event.Selection.End)
	ev.MarkedStart = clampRangeIndex(event.MarkedSelection.Start)
	ev.MarkedEnd = clampRangeIndex(event.MarkedSelection.End)
	ev.ReplacementStart = clampRangeIndex(event.Replacement.Start)
	ev.ReplacementEnd = clampRangeIndex(event.Replacement.End)

	state := new(textStateC)
	state.Size = abiSizeVivaTextState
	if node.state.Composing {
		state.Flags |= textStateComposing
	}
	if node.state.TentativeComposition {
		state.Flags |= textStateTentative
	}
	if node.state.SelectionReversed {
		state.Flags |= textStateReversed
	}
	if node.state.Redraw {
		state.Flags |= textStateRedraw
	}
	buffer := textBuffers.Get().(*[maxTextBytes]byte)
	defer func() { clear(buffer[:]); textBuffers.Put(buffer) }()
	state.Buffer = uintptr(unsafe.Pointer(buffer))
	state.Capacity = maxTextBytes
	state.Len = uint32(copy(buffer[:], node.state.Value))
	state.SelectionStart = clampRangeIndex(node.state.Selection.Start)
	state.SelectionEnd = clampRangeIndex(node.state.Selection.End)
	state.CompositionStart = clampRangeIndex(node.state.Composition.Start)
	state.CompositionEnd = clampRangeIndex(node.state.Composition.End)

	var pins runtime.Pinner
	pins.Pin(ev)
	pins.Pin(state)
	pins.Pin(buffer)
	defer pins.Unpin()
	stats.textCallbacks.Add(1)
	result := callText(node.callback, node.owner, node.generation, ev, state, node.user)
	runtime.KeepAlive(event.Text)
	if result == 0 && validTextState(state, buffer) {
		next := window.TextState{
			Value:                string(buffer[:state.Len]),
			Selection:            window.TextRange{Start: int(state.SelectionStart), End: int(state.SelectionEnd)},
			Composing:            state.Flags&textStateComposing != 0,
			TentativeComposition: state.Flags&textStateTentative != 0,
			SelectionReversed:    state.Flags&textStateReversed != 0,
			Redraw:               state.Flags&textStateRedraw != 0,
		}
		if next.Composing {
			next.Composition = window.TextRange{Start: int(state.CompositionStart), End: int(state.CompositionEnd)}
		}
		node.state = next
	}
	return node.state, nil
}

func clampRangeIndex(v int) uint32 {
	if v < 0 {
		return 0
	}
	return uint32(v)
}

// Never dereference a plugin-supplied pointer, even on a successful return.
func validTextState(s *textStateC, buffer *[maxTextBytes]byte) bool {
	if s.Size != abiSizeVivaTextState || s.Reserved != 0 || s.Flags&^textStateMaskAll != 0 ||
		s.Buffer != uintptr(unsafe.Pointer(buffer)) || s.Capacity != maxTextBytes || s.Len > maxTextBytes || !utf8.Valid(buffer[:s.Len]) {
		return false
	}
	runes := uint32(utf8.RuneCount(buffer[:s.Len]))
	return s.SelectionStart <= s.SelectionEnd && s.SelectionEnd <= runes &&
		s.CompositionStart <= s.CompositionEnd && s.CompositionEnd <= runes &&
		(s.Flags&textStateComposing != 0 || s.CompositionEnd == 0)
}

// invokePaste offers a paste to the plugin before the editor takes it. A
// nonzero return takes the paste and leaves the editor untouched.
func (i *Instance) invokePaste(node *textNode, text string) bool {
	if node.paste == 0 {
		return false
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return false
	}
	if !i.enter() {
		return false
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return false
	}
	ev := new(pasteEventC)
	ev.Size = abiSizeVivaPasteEvent
	if len(text) > 0 {
		ev.Text.Data = uintptr(unsafe.Pointer(unsafe.StringData(text)))
		ev.Text.Len = uint32(len(text))
	} else {
		ev.Flags |= pasteNoText
	}
	var pins runtime.Pinner
	pins.Pin(ev)
	defer pins.Unpin()
	stats.pasteCallbacks.Add(1)
	result := callPaste(node.paste, node.owner, node.generation, ev, node.pasteUser)
	runtime.KeepAlive(text)
	return result != 0
}
