package linux

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/text"
)

const linuxTextCaretWidth = 2

type linuxTextInput struct {
	config *platform.Config

	// engine places the caret, the selection and the composition underline, and finds
	// the character a click is on, from the same shaped line the glyphs are drawn from.
	engine gfx.TextEngine

	input   platform.TextInput
	state   platform.TextState
	enabled bool
	closed  bool
	// Every acknowledgment advances both counters, even if its value is the
	// same. Geometry alone supersedes a redraw, but not an event's text result.
	stateRevision uint64
	inputRevision uint64

	caretVisible bool
	// unfocused is a window that lost the keyboard: its field shows no caret and
	// nothing blinks until the keyboard comes back, as a native field does.
	unfocused       bool
	caretGeneration uint32
	caretTimer      *time.Timer
	postCaret       func(uint32)
	caret           render.Rectangle
	// settings is the desktop's caret blink setting, as it stands; nil blinks at the
	// default rate.
	settings func() xsettings
	// scale reads the window's device pixels per logical pixel; nil means one.
	scale func() float32
	// scroll is how far the field's text is shifted left so the caret stays inside it, in
	// logical pixels; the label and the highlight are clipped to the field.
	scroll float32
	// dragging is a primary press that began in the field and is still down, selecting from
	// dragAnchor, a character index, to wherever the pointer is.
	dragging   bool
	dragAnchor int
	// compose follows a dead key or Compose sequence under way in this window.
	compose composer

	baseRectangles []render.Rectangle
	baseLabels     []platform.TextLabel
	rectangles     []render.Rectangle
	labels         []platform.TextLabel
}

func newLinuxTextInput(config *platform.Config) (*linuxTextInput, error) {
	state := &linuxTextInput{config: config}
	state.baseRectangles = append(state.baseRectangles, config.Rectangles...)
	state.baseLabels = copyTextLabels(state.baseLabels, config.TextLabels)
	if config.DynamicTextInput || config.TextInput != nil {
		// The caret, the selection and the composition underline stand where the glyphs are
		// drawn: on the character boundaries of the engine's shaped line.
		state.engine = TextEngine()
		if state.engine == nil {
			state.engine = gfx.ReferenceTextEngine()
		}
	}
	if config.TextInput != nil {
		if err := validateLinuxTextInput(config.TextInput); err != nil {
			state.close()
			return nil, err
		}
		state.input = *config.TextInput
		state.state = config.TextInput.State
		state.enabled = true
		state.caretVisible = true
	}
	if err := state.rebuild(); err != nil {
		state.close()
		return nil, err
	}
	return state, nil
}

func (state *linuxTextInput) close() {
	if state.closed {
		return
	}
	state.closed, state.enabled = true, false
	state.stateRevision++
	state.inputRevision++
	state.stopCaretBlink()
	state.input = platform.TextInput{}
	state.state = platform.TextState{}
	state.engine = nil
	state.labels, state.baseLabels = nil, nil
	state.rectangles, state.baseRectangles = nil, nil
}

func (state *linuxTextInput) bindCaretWaker(post func(uint32)) {
	state.postCaret = post
	state.restartCaretBlink()
}

// bindScale tells the editor where to read the window's scale, which places the
// composition underline against the text baseline on the device pixel grid.
func (state *linuxTextInput) bindScale(scale func() float32) { state.scale = scale }

func (state *linuxTextInput) displayScale() float32 {
	if state.scale == nil {
		return 1
	}
	return state.scale()
}

// bindSettings tells the caret where to read the desktop's blink setting. The
// setting applies from the next time the caret starts blinking.
func (state *linuxTextInput) bindSettings(settings func() xsettings) {
	state.settings = settings
	state.restartCaretBlink()
}

// blinkSetting is whether the caret blinks and how long each state lasts.
func (state *linuxTextInput) blinkSetting() (bool, time.Duration) {
	if state.settings == nil {
		return true, defaultBlinkInterval
	}
	return caretBlink(state.settings())
}

func copyTextLabels(destination []platform.TextLabel, source []platform.TextLabel) []platform.TextLabel {
	if cap(destination) < len(source) || destination == nil && source != nil {
		destination = make([]platform.TextLabel, len(source))
	} else {
		if len(destination) > len(source) {
			clear(destination[len(source):])
		}
		destination = destination[:len(source)]
	}
	for index, label := range source {
		runs := destination[index].Runs
		if len(label.Runs) == 0 {
			runs = nil
		}
		label.Runs = append(runs[:0], label.Runs...)
		destination[index] = label
	}
	return destination
}

func validateLinuxTextInput(inputState *platform.TextInput) error {
	if inputState == nil {
		return nil
	}
	if inputState.Width <= 0 || inputState.Height <= 0 || !platform.ValidFontSize(inputState.FontSize) {
		return fmt.Errorf("linux: text input dimensions and font size must be positive")
	}
	if inputState.OnEvent == nil {
		return fmt.Errorf("linux: text input handler is required")
	}
	return validateLinuxTextState(inputState.State)
}

func validateLinuxTextState(state platform.TextState) error {
	runeCount := state.RuneCount()
	if !validLinuxTextRange(state.Selection, runeCount) {
		return fmt.Errorf("linux: invalid text selection %+v for %d runes", state.Selection, runeCount)
	}
	if state.Composing && !validLinuxTextRange(state.Composition, runeCount) {
		return fmt.Errorf("linux: invalid text composition %+v for %d runes", state.Composition, runeCount)
	}
	return nil
}

func validLinuxTextRange(value text.Range, length int) bool {
	return value.Start >= 0 && value.End >= value.Start && value.End <= length
}

func (state *linuxTextInput) initial() ([]render.Rectangle, []platform.TextLabel) {
	return state.rectangles, state.labels
}

func (state *linuxTextInput) prepare(frame platform.Frame) (platform.Frame, bool, error) {
	if state.closed {
		return platform.Frame{}, false, nil
	}
	rectanglesChanged := !frame.Update.Empty()
	labelsChanged := frame.TextLabels != nil
	oldBaseLength, oldMergedLength := len(state.baseRectangles), len(state.rectangles)
	if rectanglesChanged {
		if frame.Update.First < 0 || frame.Update.Count < 0 || frame.Update.First > len(frame.Rectangles) || frame.Update.Count > len(frame.Rectangles)-frame.Update.First {
			return platform.Frame{}, false, fmt.Errorf("linux: invalid canvas rectangle update")
		}
		switch {
		case frame.Update.Rebuild:
			state.baseRectangles = append(state.baseRectangles[:0], frame.Rectangles...)
		case len(frame.Rectangles) < len(state.baseRectangles):
			if !frame.Update.Shrink || frame.Update.First > len(frame.Rectangles) || frame.Update.First+frame.Update.Count != len(frame.Rectangles) {
				return platform.Frame{}, false, fmt.Errorf("linux: canvas rectangle count shrank outside a suffix update")
			}
			state.baseRectangles = state.baseRectangles[:len(frame.Rectangles)]
			copy(state.baseRectangles[frame.Update.First:], frame.Rectangles[frame.Update.First:])
		case len(frame.Rectangles) > len(state.baseRectangles):
			// The scene appended instances. Keep the old ones and grow the base.
			if frame.Update.First > len(state.baseRectangles) || frame.Update.First+frame.Update.Count != len(frame.Rectangles) {
				return platform.Frame{}, false, fmt.Errorf("linux: canvas rectangle count grew outside a suffix update")
			}
			state.baseRectangles = append(state.baseRectangles, frame.Rectangles[len(state.baseRectangles):]...)
			copy(state.baseRectangles[frame.Update.First:frame.Update.First+frame.Update.Count], frame.Rectangles[frame.Update.First:frame.Update.First+frame.Update.Count])
		default:
			copy(state.baseRectangles[frame.Update.First:frame.Update.First+frame.Update.Count], frame.Rectangles[frame.Update.First:frame.Update.First+frame.Update.Count])
		}
	}
	if labelsChanged {
		state.baseLabels = copyTextLabels(state.baseLabels, frame.TextLabels)
	}
	inputChanged, err := state.applyUpdate(frame.TextInput)
	if err != nil {
		return platform.Frame{}, false, err
	}
	if !rectanglesChanged && !labelsChanged && !inputChanged {
		return platform.Frame{Accessibility: frame.Accessibility}, false, nil
	}
	// The base kept its length and nothing about the text state or labels changed:
	// the overlay stays at the same slots, so the base update passes through.
	if rectanglesChanged && !frame.Update.Rebuild && !labelsChanged && !inputChanged && len(state.baseRectangles) == oldBaseLength {
		copy(state.rectangles[frame.Update.First:frame.Update.First+frame.Update.Count], state.baseRectangles[frame.Update.First:frame.Update.First+frame.Update.Count])
		return platform.Frame{Update: frame.Update, Rectangles: state.rectangles, Accessibility: frame.Accessibility}, true, nil
	}
	if err := state.rebuild(); err != nil {
		return platform.Frame{}, false, err
	}
	merged := platform.Frame{Accessibility: frame.Accessibility}
	if rectanglesChanged || inputChanged {
		if frame.Update.Rebuild {
			merged.Update = render.Update{Count: len(state.rectangles), Rebuild: true}
		} else {
			// The base update and any overlay change are both suffixes of the merged
			// list. Report the shortest suffix that covers them instead of rebuilding
			// the whole merged list: the soft scene diffs that suffix by shape ID, so
			// a blinking caret or one changed instance damages only its own pixels.
			first := len(state.rectangles)
			if rectanglesChanged {
				first = min(first, frame.Update.First)
			}
			if inputChanged {
				first = min(first, len(state.baseRectangles))
			}
			merged.Update = render.Update{First: first, Count: len(state.rectangles) - first, Shrink: len(state.rectangles) < oldMergedLength}
		}
		merged.Rectangles = state.rectangles
	}
	if labelsChanged || inputChanged {
		merged.TextLabels = state.labels
	}
	return merged, !merged.Update.Empty() || merged.TextLabels != nil, nil
}

func (state *linuxTextInput) applyUpdate(update platform.TextInputUpdate) (bool, error) {
	if !update.Changed || state.closed {
		return false, nil
	}
	if !state.config.DynamicTextInput {
		return false, fmt.Errorf("linux: dynamic text input update is disabled")
	}
	if err := validateLinuxTextInput(update.Input); err != nil {
		return false, err
	}
	state.inputRevision++
	if !state.enabled || update.Input == nil || !sameLinuxTextSession(state.input, *update.Input) {
		state.stateRevision++
	}
	if update.Input == nil {
		state.stopCaretBlink()
		state.compose.reset()
		state.scroll, state.dragging = 0, false
		state.input = platform.TextInput{}
		state.state = platform.TextState{}
		state.enabled = false
		state.caretVisible = false
		state.caret = render.Rectangle{}
		return true, nil
	}
	if !state.enabled || update.Input.Target != state.input.Target || update.Input.DisableIME != state.input.DisableIME {
		state.compose.reset()
		state.scroll, state.dragging = 0, false
	}
	state.input = *update.Input
	state.state = update.Input.State
	state.enabled = true
	state.restartCaretBlink()
	return true, nil
}

func sameLinuxTextSession(previous, next platform.TextInput) bool {
	return previous.Target == next.Target && previous.State == next.State &&
		previous.Multiline == next.Multiline && previous.Secure == next.Secure &&
		previous.Terminal == next.Terminal && previous.CopyOverride == next.CopyOverride &&
		previous.AltSendsEscape == next.AltSendsEscape && previous.KeyReleases == next.KeyReleases &&
		previous.DisableIME == next.DisableIME && previous.NavigationKeys == next.NavigationKeys &&
		previous.EnterRouting == next.EnterRouting &&
		previous.Placed == next.Placed && previous.PointerPlacement == next.PointerPlacement
}

func (state *linuxTextInput) rebuild() error {
	extraRectangles, extraLabels := 0, 0
	if state.enabled {
		extraRectangles, extraLabels = 2, 1
		if state.state.Composing {
			extraRectangles++
		}
	}
	state.rectangles = append(state.rectangles[:0], state.baseRectangles...)
	// Both lists belong to this input. The overlay only appends labels, so
	// the base's owned runs can be shared until the next prepare.
	if len(state.labels) > len(state.baseLabels) {
		clear(state.labels[len(state.baseLabels):])
	}
	state.labels = append(state.labels[:0], state.baseLabels...)
	if state.labels == nil && state.baseLabels != nil {
		state.labels = []platform.TextLabel{}
	}
	if !state.enabled {
		return nil
	}
	state.rectangles = append(state.rectangles, make([]render.Rectangle, extraRectangles)...)
	state.labels = append(state.labels, make([]platform.TextLabel, extraLabels)...)
	inputState := &state.input
	shown := state.state.Value
	if inputState.Secure {
		shown = strings.Repeat("•", len([]rune(shown)))
	}
	state.labels[len(state.baseLabels)] = platform.TextLabel{
		Value: shown, X: inputState.X, Y: inputState.Y, Width: inputState.Width, Height: inputState.Height,
		FontSize: inputState.FontSize, Weight: inputState.Weight, Face: inputState.Face, FontGeneration: inputState.FontGeneration, Color: inputState.Color, Layer: inputState.Layer, Mono: inputState.Terminal, MonoFace: inputState.MonoFace, Baseline: inputState.Baseline,
		// The editor draws over the field, caret and selection: after every shape.
		ShapesBefore: uint32(len(state.rectangles)),
	}
	if inputState.Terminal {
		state.rebuildTerminalPreedit(shown)
		return nil
	}
	base := len(state.baseRectangles)
	// The engine shapes one line, and a multi-line field's value is a document: the
	// caret, the selection and the label are the line the caret is on, whatever the
	// length of the rest.
	caretIndex := state.caretIndex()
	start, end, first := state.state.TextLine(shown, caretIndex)
	shown = shown[start:end]
	state.labels[len(state.baseLabels)].Value = shown
	prefixWidth := func(index int) (float32, error) {
		return state.prefixWidth(shown, index-first, inputState.FontSize)
	}
	// The caret decides what part of a long text shows. A component that places its own
	// text (Placed or PointerPlacement) scrolls it itself.
	caretX, err := prefixWidth(caretIndex)
	if err != nil {
		return err
	}
	var textWidth float32
	if engine, ok := state.engine.(gfx.FaceTextEngine); ok {
		textWidth = engine.WidthFace(shown, gfx.TextStyle{Size: inputState.FontSize, Weight: inputState.Weight, Face: inputState.Face})
	} else {
		textWidth = state.engine.Width(shown, inputState.FontSize, inputState.Weight)
	}
	state.scroll = 0
	if !inputState.Placed && !inputState.PointerPlacement {
		state.scroll = state.scrollFor(inputState.Width, caretX, textWidth)
	}
	inset := platform.TextAlignmentInset(inputState.Alignment, inputState.Width, textWidth, inputState.Terminal, inputState.Placed)
	originX := inputState.X + inset - state.scroll
	label := &state.labels[len(state.baseLabels)]
	label.X, label.Width = originX, max(inputState.Width+state.scroll, textWidth+linuxTextCaretWidth)
	label.Clipped, label.Clip = true, gfx.Rect{X: inputState.X, Y: inputState.Y, Width: inputState.Width, Height: inputState.Height}
	// Whatever the field shows of a highlight is the part inside it.
	visible := func(left, width float32) (float32, float32) {
		right := min(left+width, inputState.X+inputState.Width)
		left = max(left, inputState.X)
		return left, max(right-left, 0)
	}
	// The caret's place is where the engine puts its candidate window, so it is kept
	// even when the field paints no native caret of its own.
	caretTop, caretHeight := platform.TextCaretBand(inputState.Y, inputState.Height, inputState.FontSize)
	state.caret = render.Rectangle{
		Bounds: scene.Rect{X: platform.TextCaretInsideField(inputState.Alignment, inputState.X, inputState.Width, originX+caretX, linuxTextCaretWidth), Y: caretTop, Width: linuxTextCaretWidth, Height: caretHeight},
		Color:  scene.Color{Red: float32(inputState.Color.Red), Green: float32(inputState.Color.Green), Blue: float32(inputState.Color.Blue), Alpha: float32(inputState.Color.Alpha)},
		Layer:  inputState.Layer,
	}
	if !inputState.HideNativeOverlays {
		selection := state.state.Selection
		selectionStart, err := prefixWidth(selection.Start)
		if err != nil {
			return err
		}
		selectionEnd, err := prefixWidth(selection.End)
		if err != nil {
			return err
		}
		left, width := visible(originX+min(selectionStart, selectionEnd), max(selectionEnd-selectionStart, selectionStart-selectionEnd))
		state.rectangles[base] = render.Rectangle{
			Bounds: scene.Rect{X: left, Y: caretTop, Width: width, Height: caretHeight},
			Color:  scene.Color{Red: 0.22, Green: 0.48, Blue: 1, Alpha: 0.34},
			Layer:  inputState.Layer,
		}
		if state.caretVisible && state.caretShown() {
			state.rectangles[base+1] = state.caret
		}
	}
	if state.state.Composing {
		composition := state.state.Composition
		compositionStart, err := prefixWidth(composition.Start)
		if err != nil {
			return err
		}
		compositionEnd, err := prefixWidth(composition.End)
		if err != nil {
			return err
		}
		left, width := visible(originX+compositionStart, compositionEnd-compositionStart)
		state.rectangles[base+2] = render.Rectangle{
			Bounds: scene.Rect{X: left, Y: platform.CompositionUnderlineTop(inputState.Y, inputState.Height, inputState.FontSize, state.displayScale(), 1.5), Width: width, Height: 1.5},
			Color:  scene.Color{Red: float32(inputState.Color.Red), Green: float32(inputState.Color.Green), Blue: float32(inputState.Color.Blue), Alpha: float32(inputState.Color.Alpha)},
			Layer:  inputState.Layer,
		}
	}
	return nil
}

// scrollFor is the shift of a field width wide that keeps the caret, at caretX in a text
// textWidth wide, in view, moving as little as it can from where the text already is.
func (state *linuxTextInput) scrollFor(width, caretX, textWidth float32) float32 {
	visible := max(1, width-linuxTextCaretWidth)
	scroll := max(0, min(state.scroll, caretX, max(0, textWidth-visible)))
	if caretX-scroll > visible {
		scroll = caretX - visible
	}
	return scroll
}

// rebuildTerminalPreedit lays a terminal's composition on the terminal's cells, the columns its
// grid will give the text once it is committed, in the fixed-pitch face: a wide character on two
// cells, a combining mark on its base's. Drawn with the font's own advances it would be narrower
// than the grid and jump when committed. There is no caret or selection (see
// platform.TextInput.Terminal), only the underline of the composition.
func (state *linuxTextInput) rebuildTerminalPreedit(shown string) {
	input := &state.input
	cell := input.CellWidth
	color := gfx.Color{Red: float32(input.Color.Red), Green: float32(input.Color.Green), Blue: float32(input.Color.Blue), Alpha: float32(input.Color.Alpha)}
	label := &state.labels[len(state.baseLabels)]
	// A new slice every time: the renderer may still compare against the last frame's label.
	label.CellWidth, label.Runs = cell, platform.TerminalPreeditRuns(nil, shown, color)
	if !state.state.Composing {
		return
	}
	composition := state.state.Composition
	start := float32(platform.TerminalPreeditColumn(shown, composition.Start)) * cell
	end := float32(platform.TerminalPreeditColumn(shown, composition.End)) * cell
	state.rectangles[len(state.baseRectangles)+2] = render.Rectangle{
		Bounds: scene.Rect{X: input.X + start, Y: input.Y + min(input.Height-2, input.FontSize*1.3), Width: end - start, Height: 1.5},
		Color:  scene.Color{Red: float32(input.Color.Red), Green: float32(input.Color.Green), Blue: float32(input.Color.Blue), Alpha: float32(input.Color.Alpha)},
		Layer:  input.Layer,
	}
}

// prefixWidth is the x of the caret before the end-th character of shown:
// the edge of the boundary in the shaped line, which a ligature or a combining mark
// may place differently from the width of the characters before it.
func (state *linuxTextInput) prefixWidth(shown string, end int, size float32) (float32, error) {
	if end <= 0 {
		return 0, nil
	}
	if engine, ok := state.engine.(gfx.FaceTextEngine); ok {
		return engine.CaretFace(shown, gfx.TextStyle{Size: size, Weight: state.input.Weight, Face: state.input.Face}, text.ByteOffsetOf(shown, end)), nil
	}
	return state.engine.Caret(shown, size, state.input.Weight, text.ByteOffsetOf(shown, end)), nil
}

// ownsChord reports whether the focused field takes this key itself, ahead of the
// application's shortcuts: the clipboard and editing chords of a field that is not a
// terminal, as on Windows. Otherwise an application's own Paste binding would take
// Control+V from the box the person is typing in.
func (state *linuxTextInput) ownsChord(event platform.KeyEvent) bool {
	if state == nil || !state.enabled || state.input.Terminal {
		return false
	}
	if state.state.Composing {
		// Enter belongs to the composition, which it commits.
		return event.Key == input.KeyEnter
	}
	if platform.TextClipboardAction(event) != 0 {
		return true
	}
	_, editing := platform.TextEditingCommand(event)
	return editing
}

func (state *linuxTextInput) key(event platform.KeyEvent) (platform.Frame, bool, error) {
	if !state.enabled {
		return platform.Frame{}, false, nil
	}
	if event.Modifiers&(input.ModifierControl|input.ModifierAlt|input.ModifierMeta) == 0 && event.Text != "" {
		frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextInsert, Text: event.Text})
		return frame, true, err
	}
	if state.input.Terminal {
		return platform.Frame{}, false, nil
	}
	// A field that asked for Enter routing sends Return to the application as a
	// raw key event (a completion popup takes it) while it stays multi-line; an
	// input method that is composing keeps Return, which ownsChord already gave
	// the composition ahead of this.
	if event.Key == input.KeyEnter && event.Modifiers == 0 && state.input.EnterRouting && !state.state.Composing {
		return platform.Frame{}, false, nil
	}
	if command, ok := platform.TextHistoryCommand(event); ok {
		frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
		return frame, true, err
	}
	if action := platform.TextClipboardAction(event); action != 0 {
		before, beforeState, revision := state.input, state.state, state.inputRevision
		current := func() bool {
			return state.enabled && state.inputRevision == revision && sameLinuxTextSession(before, state.input) && state.state == beforeState
		}
		if action == 'x' {
			if !before.CutAllowed() || !current() {
				return platform.Frame{}, true, nil
			}
		}
		clipboardState := state.input.ClipboardState(action)
		if action == 'x' && !current() {
			return platform.Frame{}, true, nil
		}
		// A clipboard that cannot be read or written leaves the field as it is.
		clipboard, changed, err := platform.TextClipboardEvent(clipboardState, state.input.Secure, action, ClipboardText, SetClipboardText)
		if err != nil || !changed {
			return platform.Frame{}, true, nil
		}
		if action == 'x' && !current() {
			return platform.Frame{}, true, nil
		}
		frame, err := state.textEvent(clipboard)
		return frame, true, err
	}
	// Control with Alt edits nothing: the chord is a shortcut of the application.
	if chord := input.ModifierControl | input.ModifierAlt; event.Modifiers&chord == chord {
		return platform.Frame{}, false, nil
	}
	// A component that places its own text moves by visual rows, so it keeps Home and End.
	if !state.input.Placed || event.Key != input.KeyHome && event.Key != input.KeyEnd {
		if command, ok := platform.TextEditingCommand(event); ok {
			frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
			return frame, true, err
		}
	}
	command := platform.TextCommand(0)
	switch event.Key {
	case input.KeyBackspace:
		command = platform.TextDeleteBackward
	case input.KeyDelete:
		command = platform.TextDeleteForward
	case input.KeyLeft:
		command = platform.TextMoveLeft
		if event.Modifiers&input.ModifierShift != 0 {
			command = platform.TextMoveLeftAndModifySelection
		}
	case input.KeyRight:
		command = platform.TextMoveRight
		if event.Modifiers&input.ModifierShift != 0 {
			command = platform.TextMoveRightAndModifySelection
		}
	case input.KeyEnter:
		if state.input.Multiline {
			command = platform.TextInsertNewline
			if event.Modifiers&input.ModifierShift != 0 {
				command = platform.TextInsertLineBreak
			}
		}
	}
	if command == 0 {
		return platform.Frame{}, false, nil
	}
	frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
	return frame, true, err
}

func (state *linuxTextInput) pointer(event platform.PointerEvent) (platform.Frame, bool, error) {
	if !state.enabled || state.input.Terminal || state.input.Placed || state.input.PointerPlacement || state.state.Composing {
		state.dragging = false
		return platform.Frame{}, false, nil
	}
	inputState := &state.input
	switch event.Kind {
	case platform.PointerDown:
		state.dragging = false
		if event.Button != gfx.PointerButtonPrimary && event.Button != gfx.PointerButtonMiddle {
			return platform.Frame{}, false, nil
		}
		if event.X < inputState.X || event.X > inputState.X+inputState.Width || event.Y < inputState.Y || event.Y > inputState.Y+inputState.Height {
			return platform.Frame{}, false, nil
		}
	case platform.PointerMove:
		if !state.dragging {
			return platform.Frame{}, false, nil
		}
	case platform.PointerUp, platform.PointerExit:
		state.dragging = false
		return platform.Frame{}, false, nil
	default:
		return platform.Frame{}, false, nil
	}
	// The pointer is measured against the text as it is scrolled, and a drag keeps
	// selecting once it leaves the field, to the nearest end.
	index, err := state.nearestTextIndex(event.X - state.labels[len(state.baseLabels)].X)
	if err != nil {
		return platform.Frame{}, true, err
	}
	if event.Kind == platform.PointerMove {
		frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextSetSelection, Selection: text.Range{Start: state.dragAnchor, End: index}})
		return frame, true, err
	}
	if event.Button == gfx.PointerButtonPrimary {
		state.dragging, state.dragAnchor = true, index
		if event.Modifiers&input.ModifierShift != 0 {
			state.dragAnchor = state.state.Selection.Start
			if state.state.SelectionReversed {
				state.dragAnchor = state.state.Selection.End
			}
		} else if event.ClickCount >= 2 {
			selection := text.WordRange(state.state.Value, index)
			if event.ClickCount >= 3 || inputState.Secure {
				selection = text.Range{End: utf8.RuneCountInString(state.state.Value)}
			}
			state.dragAnchor = selection.Start
			frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextSetSelection, Selection: selection})
			return frame, true, err
		}
		frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextSetSelection, Selection: text.Range{Start: state.dragAnchor, End: index}})
		return frame, true, err
	}
	frame, err := state.textEvent(platform.TextEvent{Kind: platform.TextSetSelection, Selection: text.Range{Start: index, End: index}})
	if err != nil {
		return frame, true, err
	}
	// A middle press pastes the PRIMARY selection where it lands.
	pasted, err := PrimaryText()
	if err != nil || pasted == "" {
		return frame, true, nil
	}
	if !state.input.Multiline {
		pasted = strings.Join(strings.FieldsFunc(pasted, func(r rune) bool { return r == '\n' || r == '\r' }), " ")
	}
	next, err := state.textEvent(platform.TextEvent{Kind: platform.TextPaste, Text: pasted})
	if err != nil {
		return frame, true, err
	}
	return next, true, nil
}

// publishPrimary makes the text the user just selected the PRIMARY selection, as
// every X11 toolkit does, so a middle click elsewhere pastes it.
func (state *linuxTextInput) publishPrimary(previous, next platform.TextState) {
	if selected, ok := primaryCandidate(state.input.Secure || state.input.Terminal, previous, next); ok {
		_ = SetPrimaryText(selected)
	}
}

// primaryCandidate is the text to offer as the PRIMARY selection after an edit: the
// newly selected text, never a password's, and nothing when the selection did not
// change or is empty.
func primaryCandidate(private bool, previous, next platform.TextState) (string, bool) {
	if private || next.Selection == previous.Selection && next.Value == previous.Value {
		return "", false
	}
	selection := next.Selection
	if selection.Start > selection.End {
		selection.Start, selection.End = selection.End, selection.Start
	}
	if selection.Start == selection.End || selection.Start < 0 {
		return "", false
	}
	start, end, runeIndex := 0, len(next.Value), 0
	for offset := range next.Value {
		if runeIndex == selection.Start {
			start = offset
		}
		if runeIndex == selection.End {
			end = offset
			break
		}
		runeIndex++
	}
	if runeIndex != selection.End {
		return "", false
	}
	selected := next.Value[start:end]
	if !utf8.ValidString(selected) {
		return string([]rune(selected)), true
	}
	return strings.Clone(selected), true
}

// caretIndex is the rune index of the caret: the end of the selection, or of the composition
// while one is being typed.
func (state *linuxTextInput) caretIndex() int {
	if state.state.Composing {
		return state.state.Composition.End
	}
	return state.state.Selection.End
}

func (state *linuxTextInput) nearestTextIndex(x float32) (int, error) {
	shown := state.state.Value
	if state.input.Secure {
		shown = strings.Repeat("•", len([]rune(shown)))
	}
	if shown == "" {
		return 0, nil
	}
	// One line is laid out: the caret's (see rebuild), and the click is on it.
	start, end, first := state.state.TextLine(shown, state.caretIndex())
	shown = shown[start:end]
	var offset int
	if engine, ok := state.engine.(gfx.FaceTextEngine); ok {
		offset = engine.HitFace(shown, gfx.TextStyle{Size: state.input.FontSize, Weight: state.input.Weight, Face: state.input.Face}, x).Offset
	} else {
		offset = state.engine.OffsetAt(shown, state.input.FontSize, state.input.Weight, x)
	}
	return first + utf8.RuneCountInString(shown[:max(0, min(offset, len(shown)))]), nil
}

func (state *linuxTextInput) textEvent(event platform.TextEvent) (platform.Frame, error) {
	frame, _, err := state.dispatchTextEvent(event)
	return frame, err
}

// accepted distinguishes this event's acknowledgment from a state update made
// reentrantly by its handler, even when either advances the revision only once.
func (state *linuxTextInput) dispatchTextEvent(event platform.TextEvent) (frame platform.Frame, accepted bool, err error) {
	if !state.enabled || state.input.OnEvent == nil {
		return platform.Frame{}, false, nil
	}
	previous := state.state
	revision := state.stateRevision
	next, err := state.input.OnEvent(event)
	if err == nil && state.stateRevision != revision {
		return state.currentTextFrame(), false, nil
	}
	if err == nil {
		err = validateLinuxTextState(next)
	}
	if err != nil {
		return platform.Frame{}, false, err
	}
	redraw := platform.TextInputPresentationChanged(state.input.Terminal, previous, next)
	next = next.WithoutRedraw() // a one-shot request, not editor state
	state.stateRevision++
	state.inputRevision++
	state.state = next
	state.input.State = next
	state.publishPrimary(previous, next)
	if !redraw {
		return platform.Frame{}, true, nil
	}
	state.restartCaretBlink()
	revision = state.inputRevision
	if textRedraw := state.config.TextRedraw(); textRedraw != nil {
		frame, err := textRedraw()
		if err == nil && state.inputRevision != revision {
			// The callback's scene and input belong to an older acknowledgment.
			// Refresh the current mirror, including after a nested terminal no-op.
			return state.currentTextFrame(), true, nil
		}
		if err == nil && !frame.TextInput.Changed {
			frame.TextInput = platform.TextInputUpdate{Changed: true, Input: &state.input}
		}
		return frame, true, err
	}
	return platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: &state.input}}, true, nil
}

func (state *linuxTextInput) currentTextFrame() platform.Frame {
	if state.closed {
		return platform.Frame{}
	}
	var current *platform.TextInput
	if state.enabled {
		current = &state.input
	}
	return platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: current}}
}

// caretShown says whether the field has a native caret to draw: not in a window
// without the keyboard, not a terminal, not while a component paints its own
// caret, not while composing, and not over a selection.
func (state *linuxTextInput) caretShown() bool {
	return state.enabled && !state.unfocused && !state.input.Terminal && !state.input.HideNativeOverlays && !state.state.Composing && state.state.Selection.Start == state.state.Selection.End
}

// setWindowFocused follows the window gaining or losing the keyboard: the caret
// shows again and blinks from its visible phase, or hides and its timer stops, so
// a window in the background wakes for nothing. The frame redraws the caret's one
// rectangle.
func (state *linuxTextInput) setWindowFocused(focused bool) (platform.Frame, bool) {
	if state.unfocused == !focused {
		return platform.Frame{}, false
	}
	state.unfocused = !focused
	state.restartCaretBlink()
	index := len(state.baseRectangles) + 1
	if !state.enabled || state.input.Terminal || index >= len(state.rectangles) {
		return platform.Frame{}, false
	}
	caret := render.Rectangle{}
	if state.caretShown() {
		caret = state.caret
	}
	if state.rectangles[index] == caret {
		return platform.Frame{}, false
	}
	state.rectangles[index] = caret
	return platform.Frame{
		Update:     render.Update{First: index, Count: 1},
		Rectangles: state.rectangles,
	}, true
}

func (state *linuxTextInput) caretShouldBlink() bool {
	blinks, _ := state.blinkSetting()
	return blinks && state.caretShown()
}

func (state *linuxTextInput) restartCaretBlink() {
	state.stopCaretBlink()
	state.caretVisible = true
	state.caretGeneration++
	state.armCaretBlink()
}

func (state *linuxTextInput) armCaretBlink() {
	if !state.caretShouldBlink() || state.postCaret == nil {
		return
	}
	generation := state.caretGeneration
	_, interval := state.blinkSetting()
	state.caretTimer = time.AfterFunc(interval, func() {
		state.postCaret(generation)
	})
}

func (state *linuxTextInput) stopCaretBlink() {
	state.caretGeneration++
	if state.caretTimer != nil {
		state.caretTimer.Stop()
		state.caretTimer = nil
	}
}

func (state *linuxTextInput) blinkCaret(generation uint32) (platform.Frame, bool) {
	if generation != state.caretGeneration || !state.caretShown() {
		return platform.Frame{}, false
	}
	blinks := state.caretShouldBlink()
	if !blinks && state.caretVisible {
		return platform.Frame{}, false
	}
	// A desktop that stopped the blinking while the caret was hidden gets it back.
	state.caretVisible = !blinks || !state.caretVisible
	index := len(state.baseRectangles) + 1
	state.rectangles[index] = render.Rectangle{}
	if state.caretVisible {
		state.rectangles[index] = state.caret
	}
	if blinks {
		state.armCaretBlink()
	}
	return platform.Frame{
		Update:     render.Update{First: index, Count: 1},
		Rectangles: state.rectangles,
	}, true
}
