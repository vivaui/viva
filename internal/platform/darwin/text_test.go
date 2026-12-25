//go:build darwin && !ios

package darwin

import (
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func TestMeasureTextSupportsSystemFallback(t *testing.T) {
	for _, value := range []string{"Viva", "原生界面", "👩‍💻"} {
		metrics, err := MeasureText(value, 16, 0)
		if err != nil {
			t.Fatalf("MeasureText(%q): %v", value, err)
		}
		if metrics.Width <= 0 || metrics.Height <= 0 || metrics.Ascent <= 0 {
			t.Fatalf("metrics for %q = %+v", value, metrics)
		}
	}
}

func TestMeasureTextRejectsInvalidFontSize(t *testing.T) {
	if _, err := MeasureText("Viva", 0, 0); err == nil {
		t.Fatal("zero font size was accepted")
	}
}

func TestUTF16RangeUsesRuneBoundaries(t *testing.T) {
	value := "A中😀B"
	for _, test := range []struct {
		start  int
		length int
		want   text.Range
	}{
		{start: 0, length: 2, want: text.Range{Start: 0, End: 2}},
		{start: 2, length: 2, want: text.Range{Start: 2, End: 3}},
		{start: 3, length: 1, want: text.Range{Start: 2, End: 3}},
		{start: 4, length: 1, want: text.Range{Start: 3, End: 4}},
	} {
		if got := utf16Range(value, test.start, test.length); got != test.want {
			t.Fatalf("utf16Range(%d, %d) = %+v, want %+v", test.start, test.length, got, test.want)
		}
	}
}

func BenchmarkSelectionUTF16Range(b *testing.B) {
	value := "Viva 原生界面 👩‍💻 A中😀B"
	b.ReportAllocs()
	for range b.N {
		selection := utf16Range(value, 4, 14)
		if selection != (text.Range{Start: 4, End: 16}) {
			b.Fatalf("selection = %+v", selection)
		}
	}
}

func TestValidateTextInput(t *testing.T) {
	valid := &TextInput{
		Width:    100,
		Height:   32,
		FontSize: 16,
		State: TextState{
			Value:     "你好",
			Selection: text.Range{Start: 2, End: 2},
		},
		OnEvent: func(TextEvent) (TextState, error) { return TextState{}, nil },
	}
	if err := validateTextInput(valid); err != nil {
		t.Fatal(err)
	}

	invalid := *valid
	invalid.State.Selection = text.Range{Start: 3, End: 3}
	if err := validateTextInput(&invalid); err == nil {
		t.Fatal("out-of-range selection was accepted")
	}
	invalid = *valid
	invalid.OnEvent = nil
	if err := validateTextInput(&invalid); err == nil {
		t.Fatal("missing text handler was accepted")
	}
}

func TestMakeNativeTextLabelsFiltersInvalidDimensions(t *testing.T) {
	labels := []TextLabel{
		{Value: "zero width", Width: 0, Height: 16, FontSize: 14},
		{Value: "negative width", Width: -10, Height: 16, FontSize: 14},
		{Value: "zero height", Width: 100, Height: 0, FontSize: 14},
		{Value: "zero font", Width: 100, Height: 16, FontSize: 0},
		{Value: "valid text", Width: 100, Height: 16, FontSize: 14},
		{Value: "valid bitmap", Width: 20, Height: 20, Bitmap: make([]byte, 20*20*4), BitmapWidth: 20, BitmapHeight: 20, BitmapStride: 20 * 4},
		{Width: 20, Height: 20, Bitmap: make([]byte, 20*20*4), BitmapWidth: 20, BitmapHeight: 20, BitmapStride: 20 * 4},
		{Value: "invalid bitmap dims", Width: 0, Height: 20, Bitmap: make([]byte, 20*20*4), BitmapWidth: 20, BitmapHeight: 20, BitmapStride: 20 * 4},
	}
	staging, err := makeNativeTextLabels(labels)
	if err != nil {
		t.Fatalf("makeNativeTextLabels failed: %v", err)
	}
	defer staging.free()
	if staging.count != 3 {
		t.Fatalf("valid count = %d, want 3", staging.count)
	}
}

func TestMakeNativeTextLabelsAllInvalidReturnsNil(t *testing.T) {
	labels := []TextLabel{
		{Value: "zero width", Width: 0, Height: 16, FontSize: 14},
		{Value: "zero height", Width: 100, Height: 0, FontSize: 14},
	}
	staging, err := makeNativeTextLabels(labels)
	if err != nil {
		t.Fatalf("makeNativeTextLabels failed: %v", err)
	}
	defer staging.free()
	if staging.count != 0 || staging.memory != nil {
		t.Fatalf("count = %d, memory = %p; want count=0 and memory=nil", staging.count, staging.memory)
	}
}

func TestDynamicTextInputRequiresSceneShaderWithoutInitialEditor(t *testing.T) {
	if !needsSceneShader(Config{DynamicTextInput: true}) {
		t.Fatal("dynamic text input did not request the text rendering pipeline")
	}
}

func TestRunStateTextInputOwnerEnableReplaceDisable(t *testing.T) {
	firstEvents := 0
	secondEvents := 0
	first := &TextInput{
		X: 10, Y: 20, Width: 180, Height: 32, FontSize: 14,
		State: TextState{Value: "first", Selection: text.Range{Start: 5, End: 5}},
		OnEvent: func(TextEvent) (TextState, error) {
			firstEvents++
			return TextState{}, nil
		},
	}
	second := *first
	second.X = 30
	second.State = TextState{Value: "second", Selection: text.Range{Start: 6, End: 6}}
	second.OnEvent = func(TextEvent) (TextState, error) {
		secondEvents++
		return TextState{}, nil
	}

	state := &runState{}
	state.setTextInput(first)
	if !state.textInputActive || state.textState != first.State {
		t.Fatalf("first editor state = %+v", state)
	}
	if _, err := state.textHandler(TextEvent{}); err != nil {
		t.Fatal(err)
	}
	state.setTextInput(&second)
	if !state.textInputActive || state.textInput.X != second.X || state.textState != second.State {
		t.Fatalf("replacement editor state = %+v", state)
	}
	if _, err := state.textHandler(TextEvent{}); err != nil {
		t.Fatal(err)
	}
	if firstEvents != 1 || secondEvents != 1 {
		t.Fatalf("handler ownership = first %d second %d", firstEvents, secondEvents)
	}

	state.setTextInput(nil)
	if state.textInputActive || state.textHandler != nil || state.textState != (TextState{}) {
		t.Fatalf("disabled editor state = %+v", state)
	}
}

func TestTextEventRedrawRecognizesAlreadyAppliedNativeState(t *testing.T) {
	input := &TextInput{
		X: 10, Y: 20, Width: 180, Height: 32, FontSize: 14,
		State:   TextState{Value: "你好", Selection: text.Range{Start: 2, End: 2}},
		OnEvent: func(TextEvent) (TextState, error) { return TextState{}, nil },
	}
	state := &runState{}
	state.setTextInput(input)
	if state.textInputAlreadyUpdated(input) {
		t.Fatal("ordinary frame update was mistaken for a text-event synchronization")
	}
	state.textEventRedraw = true
	if !state.textInputAlreadyUpdated(input) {
		t.Fatal("text-event synchronization rebuilt the active native editor")
	}

	moved := *input
	moved.X++
	if state.textInputAlreadyUpdated(&moved) {
		t.Fatal("changed editor geometry was skipped")
	}
	aligned := *input
	aligned.Alignment = gfx.AlignRight
	if state.textInputAlreadyUpdated(&aligned) {
		t.Fatal("changed editor alignment was skipped")
	}
	copied := *input
	copied.CopyOverride, copied.CopyText = true, func() string { return "column rows" }
	if state.textInputAlreadyUpdated(&copied) {
		t.Fatal("changed clipboard selection was skipped")
	}
	caretMoved := *input
	caretMoved.Placed = true
	caretMoved.CaretX, caretMoved.CaretY, caretMoved.CaretWidth, caretMoved.CaretHeight = 42, 24, 1, 21
	if state.textInputAlreadyUpdated(&caretMoved) {
		t.Fatal("changed placed caret geometry was skipped")
	}
	state.setTextInput(&caretMoved)
	caretNext := caretMoved
	caretNext.CaretX += 28
	if state.textInputAlreadyUpdated(&caretNext) {
		t.Fatal("advanced placed caret was skipped during text-event redraw")
	}
	caretWrapped := caretMoved
	caretWrapped.CaretX, caretWrapped.CaretY = 12, 45
	if state.textInputAlreadyUpdated(&caretWrapped) {
		t.Fatal("wrapped placed caret row was skipped during text-event redraw")
	}
	if state.textInputAlreadyUpdated(nil) {
		t.Fatal("disable update was skipped")
	}
}

func TestTextInputReplacementDecidesWhetherCompositionSurvives(t *testing.T) {
	composing := TextState{Value: "ni", Composing: true, Composition: text.Range{End: 2}}
	input := &TextInput{
		Target: gfx.Item(7), X: 10, Y: 20, Width: 180, Height: 32, FontSize: 14,
		Multiline: true, Placed: true, State: composing,
	}
	state := &runState{}
	state.setTextInput(input)

	// The same editor with the same acknowledged text, moved or resized by a
	// layout change, keeps the composition: a repaint may ask for a frame and
	// mark the state as needing a redraw.
	grown := *input
	grown.Y, grown.Height = 10, 48
	grown.State.Redraw = true
	if !state.textInputKeepsComposition(&grown) {
		t.Fatal("a layout update of the composing editor was treated as a replacement")
	}
	caretMoved := *input
	caretMoved.CaretX, caretMoved.CaretY, caretMoved.CaretWidth, caretMoved.CaretHeight = 84, 24, 1, 21
	if !state.textInputKeepsComposition(&caretMoved) {
		t.Fatal("a placed caret update of the composing editor was treated as a replacement")
	}
	// A different field replacing this one ends the composition even when the
	// text, geometry and presentation are identical.
	switched := grown
	switched.Target = gfx.Item(8)
	if state.textInputKeepsComposition(&switched) {
		t.Fatal("switching fields kept the previous composition")
	}
	// So does changing the kind of editor, or rewriting text the application
	// has not acknowledged.
	rewritten := *input
	rewritten.State = TextState{Value: "nih", Composing: true, Composition: text.Range{End: 3}}
	terminal, secure, multiline, placed := *input, *input, *input, *input
	terminal.Terminal, secure.Secure, multiline.Multiline, placed.Placed = true, true, false, false
	for name, changed := range map[string]TextInput{
		"terminal": terminal, "secure": secure, "multiline": multiline, "placed": placed, "text": rewritten,
	} {
		if state.textInputKeepsComposition(&changed) {
			t.Errorf("a %s update kept the composition", name)
		}
	}
	if state.textInputKeepsComposition(nil) {
		t.Fatal("disabling the editor kept the composition")
	}
	state.setTextInput(nil)
	if state.textInputKeepsComposition(&grown) {
		t.Fatal("a composition survived the editor being disabled")
	}
}

func TestNativeCaretTimerPolicy(t *testing.T) {
	tests := []struct {
		name           string
		enabled        bool
		selectedLength int
		composing      bool
		terminal       bool
		hideOverlays   bool
		wantCaretTimer bool
	}{
		{name: "disabled"},
		{name: "collapsed selection", enabled: true, wantCaretTimer: true},
		{name: "range selection", enabled: true, selectedLength: 2},
		{name: "composition", enabled: true, composing: true},
		{name: "a terminal keeps its cursor steady", enabled: true, terminal: true},
		{name: "a self-painting component keeps its cursor steady", enabled: true, hideOverlays: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := nativeCaretShouldBlink(test.enabled, test.selectedLength, test.composing, test.terminal, test.hideOverlays); got != test.wantCaretTimer {
				t.Fatalf("nativeCaretShouldBlink() = %v, want %v", got, test.wantCaretTimer)
			}
		})
	}
}

func TestNativeTextInputKeyRouting(t *testing.T) {
	for _, key := range []input.Key{input.KeyBackspace, input.KeyDelete, input.KeyLeft, input.KeyRight} {
		if !nativeTextInputShouldInterpretKey(true, false, false, int(key)) {
			t.Fatalf("editing key %v did not route to AppKit", key)
		}
	}
	for _, key := range []input.Key{input.KeyTab, input.KeyEnter, input.KeyEscape} {
		if nativeTextInputShouldInterpretKey(true, false, false, int(key)) {
			t.Fatalf("single-line focus key %v was consumed by AppKit", key)
		}
	}
	for _, multiline := range []bool{false, true} {
		if !nativeTextInputShouldInterpretKey(true, multiline, true, int(input.KeyTab)) {
			t.Fatalf("composing Tab did not reach the input method (multiline=%t)", multiline)
		}
		if nativeTextInputShouldInterpretKey(true, multiline, false, int(input.KeyTab)) {
			t.Fatalf("Tab outside composition did not return to the application (multiline=%t)", multiline)
		}
	}
	for _, key := range []input.Key{input.KeyEnter, input.KeyEscape} {
		if !nativeTextInputShouldInterpretKey(true, false, true, int(key)) {
			t.Fatalf("composing key %v did not route to AppKit", key)
		}
	}
	if !nativeTextInputShouldInterpretKey(true, true, false, int(input.KeyEnter)) {
		t.Fatal("multiline Enter did not route to AppKit")
	}
	if nativeTextInputShouldInterpretKey(false, false, false, int(input.KeyBackspace)) {
		t.Fatal("disabled editor consumed Backspace")
	}
}

// A field that asked for Enter routing sends Return to the application as a raw
// key event (a completion popup takes it), while it stays multi-line and an
// input method that is composing keeps Return.
func TestNativeEnterRoutingSendsReturnToTheApplication(t *testing.T) {
	// enterRouting off: unchanged behavior.
	if !nativeTextInputShouldInterpretKeyEx(true, true, false, false, int(input.KeyEnter)) {
		t.Fatal("multiline Enter without routing stopped going to the text system")
	}
	// enterRouting on, not composing: Return reaches the application.
	if nativeTextInputShouldInterpretKeyEx(true, true, false, true, int(input.KeyEnter)) {
		t.Fatal("EnterRouting did not send Return to the application")
	}
	// Other keys keep their routing while enterRouting is on.
	if !nativeTextInputShouldInterpretKeyEx(true, true, false, true, int(input.KeyBackspace)) {
		t.Fatal("EnterRouting changed the routing of a non-Enter key")
	}
	// Composing: the input method keeps Return even with enterRouting on.
	if !nativeTextInputShouldInterpretKeyEx(true, true, true, true, int(input.KeyEnter)) {
		t.Fatal("EnterRouting took Return from an input method that is composing")
	}
}

// A non-terminal field with DisableIME set (such as a masked Secure input)
// maps editing keys directly to text commands so Backspace, Delete, arrows,
// Home and End still work without invoking AppKit's input context.
func TestNativeDisableIMEKeepsEditingKeysOnNonTerminalFields(t *testing.T) {
	cases := []struct {
		name         string
		multiline    bool
		enterRouting bool
		mods         int
		key          input.Key
		want         int
	}{
		{"backspace", false, false, 0, input.KeyBackspace, 1},
		{"delete", false, false, 0, input.KeyDelete, 2},
		{"left", false, false, 0, input.KeyLeft, 3},
		{"right", false, false, 0, input.KeyRight, 4},
		{"shift-left", false, false, int(input.ModifierShift), input.KeyLeft, 5},
		{"shift-right", false, false, int(input.ModifierShift), input.KeyRight, 6},
		{"option-backspace", false, false, int(input.ModifierAlt), input.KeyBackspace, int(platform.TextDeleteWordBackward)},
		{"option-delete", false, false, int(input.ModifierAlt), input.KeyDelete, int(platform.TextDeleteWordForward)},
		{"command-backspace", false, false, int(input.ModifierMeta), input.KeyBackspace, int(platform.TextDeleteToLineStart)},
		{"command-delete", false, false, int(input.ModifierMeta), input.KeyDelete, 0},
		{"option-left", false, false, int(input.ModifierAlt), input.KeyLeft, int(platform.TextMoveWordLeft)},
		{"option-shift-right", false, false, int(input.ModifierAlt | input.ModifierShift), input.KeyRight, int(platform.TextMoveWordRightAndModifySelection)},
		{"command-left", false, false, int(input.ModifierMeta), input.KeyLeft, int(platform.TextMoveLineStart)},
		{"command-right", false, false, int(input.ModifierMeta), input.KeyRight, int(platform.TextMoveLineEnd)},
		{"home", false, false, 0, input.KeyHome, int(platform.TextMoveDocumentStart)},
		{"end", false, false, 0, input.KeyEnd, int(platform.TextMoveDocumentEnd)},
		{"tab", false, false, 0, input.KeyTab, 0},
		{"escape", false, false, 0, input.KeyEscape, 0},
		{"single-line-enter", false, false, 0, input.KeyEnter, 0},
		{"multiline-enter", true, false, 0, input.KeyEnter, 7},
		{"multiline-shift-enter", true, false, int(input.ModifierShift), input.KeyEnter, 9},
		{"multiline-enter-routed", true, true, 0, input.KeyEnter, 0},
		{"f1", false, false, 0, input.KeyF1, 0},
	}
	for _, tc := range cases {
		if got := nativeTextInputDirectCommand(true, tc.multiline, tc.enterRouting, tc.mods, int(tc.key)); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
	if got := nativeTextInputDirectCommand(false, false, false, 0, int(input.KeyBackspace)); got != 0 {
		t.Fatalf("disabled editor mapped Backspace to %d", got)
	}
}

// A field that lays its rows out itself gets the keys that move between rows as
// raw events, the text system knowing one line only; an input method that is
// composing keeps every key.
func TestNativeRowKeysReachThePlacedFieldRaw(t *testing.T) {
	for _, key := range []input.Key{input.KeyUp, input.KeyDown, input.KeyHome, input.KeyEnd, input.KeyPageUp, input.KeyPageDown} {
		if !nativeTextInputRowKeyIsRaw(true, false, int(key), false) {
			t.Errorf("%v did not reach a placed field raw", key)
		}
		if nativeTextInputRowKeyIsRaw(false, false, int(key), false) {
			t.Errorf("%v was taken from an ordinary field", key)
		}
		if nativeTextInputRowKeyIsRaw(true, true, int(key), false) {
			t.Errorf("%v was taken from an input method that is composing", key)
		}
	}
	if !nativeTextInputRowKeyIsRaw(true, false, int(input.KeyLeft), true) || nativeTextInputRowKeyIsRaw(true, false, int(input.KeyLeft), false) {
		t.Error("only Command+Left is the end of a row; Left alone is the text system's")
	}
}

func TestNativeNavigationKeysReachTheFieldRaw(t *testing.T) {
	for _, key := range []input.Key{input.KeyUp, input.KeyDown, input.KeyPageUp, input.KeyPageDown} {
		if !nativeTextInputNavigationKeyIsRaw(true, false, int(key)) {
			t.Errorf("%v did not reach a field requesting navigation keys raw", key)
		}
		if nativeTextInputNavigationKeyIsRaw(false, false, int(key)) {
			t.Errorf("%v was taken from an ordinary field", key)
		}
		if nativeTextInputNavigationKeyIsRaw(true, true, int(key)) {
			t.Errorf("%v was taken from an input method that is composing", key)
		}
	}
	for _, key := range []input.Key{input.KeyHome, input.KeyEnd, input.KeyLeft, input.KeyRight} {
		if nativeTextInputNavigationKeyIsRaw(true, false, int(key)) {
			t.Errorf("%v must stay with the native text system", key)
		}
	}
}

func BenchmarkMeasureTextMixed(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		if _, err := MeasureText("Viva 原生界面 👩‍💻", 16, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func TestTerminalKeyRoutingSendsNonTextRawAndTextToTheInputSystem(t *testing.T) {
	for _, test := range []struct {
		name                                                         string
		composing, named, control, command, alt, altSendsEscape, raw bool
	}{
		{name: "a printable character", raw: false},
		{name: "a named key such as an arrow", named: true, raw: true},
		{name: "Control+C", control: true, raw: true},
		{name: "a Command chord", command: true, raw: true},
		{name: "Option types text by default", alt: true, raw: false},
		{name: "Option sends Meta when requested", alt: true, altSendsEscape: true, raw: true},
		{name: "a character while composing", composing: true, raw: false},
		{name: "Enter that commits a composition", composing: true, named: true, raw: false},
		{name: "an arrow that picks a candidate", composing: true, named: true, raw: false},
		{name: "Control while composing", composing: true, control: true, raw: false},
		{name: "Option while composing", composing: true, alt: true, altSendsEscape: true, raw: false},
	} {
		if got := nativeTerminalKeyRoutesRaw(test.composing, test.named, test.control, test.command, test.alt, test.altSendsEscape); got != test.raw {
			t.Errorf("%s: raw = %v, want %v", test.name, got, test.raw)
		}
	}
}

func BenchmarkTerminalKeyRouting(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if !nativeTerminalKeyRoutesRaw(false, false, false, false, true, true) {
			b.Fatal("Option+printable did not route raw")
		}
	}
}

func TestNativeTextInputCarriesAltSendsEscape(t *testing.T) {
	native := makeNativeTextInput(TextInput{AltSendsEscape: true}, nil)
	if native.alt_sends_escape == 0 {
		t.Fatal("AltSendsEscape was not passed to AppKit")
	}
}

func TestNativeTextInputCarriesDisableIME(t *testing.T) {
	native := makeNativeTextInput(TextInput{DisableIME: true}, nil)
	if native.disable_ime == 0 {
		t.Fatal("DisableIME was not passed to AppKit")
	}
}

func TestNativeTextInputCarriesPointerPlacement(t *testing.T) {
	native := makeNativeTextInput(TextInput{PointerPlacement: true}, nil)
	if native.pointer_placement == 0 {
		t.Fatal("PointerPlacement was not passed to AppKit")
	}
}

// A surface that keeps the input method off must not take a composition as
// kept: its text state belongs to the machine it shows.
func TestTextInputThatDisablesIMEKeepsNoComposition(t *testing.T) {
	state := runState{textInputActive: true, textInput: TextInput{Target: gfx.Item(1), DisableIME: true}}
	next := TextInput{Target: gfx.Item(1), DisableIME: false}
	if state.textInputKeepsComposition(&next) {
		t.Fatal("a surface that stopped disabling the input method kept a composition")
	}
	state.textInput.DisableIME = false
	if !state.textInputKeepsComposition(&next) {
		t.Fatal("an unchanged field no longer kept its composition")
	}
}

// A focused field has no editing command for the function keys, so they must
// reach the application as Windows and Linux deliver them; an input method that
// converts on F6-F10 keeps them for as long as it composes.
func TestNativeFocusedTextInputDeliversFunctionKeysToTheApplication(t *testing.T) {
	interpret := func(enabled, composing bool, key int) bool {
		return nativeTextInputShouldInterpretKey(enabled, false, composing, key)
	}
	for key := input.KeyF1; key <= input.KeyF12; key++ {
		if interpret(true, false, int(key)) {
			t.Errorf("F%d went to the text system instead of the application", int(key)-int(input.KeyF1)+1)
		}
		if !interpret(true, true, int(key)) {
			t.Errorf("F%d was taken from an input method that is composing", int(key)-int(input.KeyF1)+1)
		}
	}
	if interpret(false, false, int(input.KeyF1)) {
		t.Error("a function key was sent to the text system by a field that is not focused")
	}
	if !interpret(true, false, int(input.KeyLeft)) {
		t.Error("an arrow key stopped going to the text system")
	}
}

func TestNativeTextInputCarriesFontWeight(t *testing.T) {
	native := makeNativeTextInput(TextInput{Weight: gfx.WeightSemibold}, nil)
	if float32(native.font_weight) != gfx.WeightSemibold {
		t.Fatalf("native font weight = %v, want %v", native.font_weight, gfx.WeightSemibold)
	}
}

func TestNativeTextInputCarriesAlignment(t *testing.T) {
	for _, alignment := range []gfx.Alignment{gfx.AlignLeft, gfx.AlignCenter, gfx.AlignRight} {
		native := makeNativeTextInput(TextInput{Alignment: alignment}, nil)
		if got := gfx.Alignment(native.alignment); got != alignment {
			t.Errorf("native alignment = %v, want %v", got, alignment)
		}
	}
}

func TestNativeTextInputCarriesCopyOverride(t *testing.T) {
	native := makeNativeTextInput(TextInput{CopyOverride: true}, nil)
	if native.copy_override == 0 {
		t.Fatal("native copy override was disabled")
	}
}

func TestTerminalKeyCodesNameTheNonTextKeys(t *testing.T) {
	const (
		upArrow, pageUp, forwardDelete, insert, f1, f12 = 0xF700, 0xF72C, 0xF728, 0xF727, 0xF704, 0xF70F
	)
	for _, test := range []struct {
		character uint16
		want      input.Key
		name      string
	}{
		{'\t', input.KeyTab, "tab"},
		{0x19, input.KeyTab, "shift+tab"},
		{'\r', input.KeyEnter, "return"},
		{0x1b, input.KeyEscape, "escape"},
		{upArrow, input.KeyUp, "up"},
		{pageUp, input.KeyPageUp, "page up"},
		{0x7f, input.KeyBackspace, "the Mac delete key is backspace"},
		{forwardDelete, input.KeyDelete, "forward delete"},
		{insert, input.KeyInsert, "insert"},
		{f1, input.KeyF1, "f1"},
		{f12, input.KeyF12, "f12"},
		{'a', input.KeyUnknown, "a letter is text"},
		{' ', input.KeyUnknown, "space is text"},
		{0x4e16, input.KeyUnknown, "a character beyond ASCII is text"},
	} {
		if got := nativeTerminalKeyCode(test.character); got != test.want {
			t.Errorf("%s: key = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestOnlyMovedRecognizesAFollowedTerminalCursor(t *testing.T) {
	base := TextInput{X: 10, Y: 20, Width: 8, Height: 16, FontSize: 13, Terminal: true}
	moved := base
	moved.X, moved.Y = 18, 36
	if !onlyMoved(base, moved) {
		t.Error("a moved terminal cursor was not recognized")
	}
	composing := moved
	composing.State = TextState{Value: "ni", Composing: true}
	if onlyMoved(base, composing) {
		t.Error("new text counted as a move")
	}
	layered := moved
	layered.Layer = 600
	if onlyMoved(base, layered) {
		t.Error("a compositing-layer change counted as a move")
	}
	policy := moved
	policy.AltSendsEscape = true
	if onlyMoved(base, policy) {
		t.Error("a changed Alt policy counted as a move")
	}
	field := base
	field.Terminal = false
	if onlyMoved(field, field) || onlyMoved(base, field) {
		t.Error("an ordinary text field counted as a terminal move")
	}
}

func TestTextEventPlanRedrawsAFieldAlwaysAndATerminalOnlyWhenItsPreeditChanges(t *testing.T) {
	typed := TextState{Value: "a", Selection: text.Range{Start: 1, End: 1}}
	for _, test := range []struct {
		name           string
		terminal       bool
		previous, next TextState
		want           textEventPlan
	}{
		{"typing in a field", false, TextState{}, typed, textEventPlan{update: true, render: true}},
		{"a field's caret move that changes nothing", false, typed, typed, textEventPlan{update: true, render: true}},
		{"plain text going to a program", true, TextState{}, TextState{}, textEventPlan{}},
		{"a paste going to a program", true, TextState{}, TextState{}, textEventPlan{}},
		{"an input method starting a composition", true, TextState{}, TextState{Value: "ni", Composition: text.Range{End: 2}, Composing: true}, textEventPlan{update: true, render: true}},
		{"the composition changing", true, TextState{Value: "ni", Composing: true}, TextState{Value: "nih", Composing: true}, textEventPlan{update: true, render: true}},
		{"the composition being committed", true, TextState{Value: "ni", Composing: true}, TextState{}, textEventPlan{update: true, render: true}},
		{"a composition that did not change", true, TextState{Value: "ni", Composing: true}, TextState{Value: "ni", Composing: true}, textEventPlan{}},
	} {
		if got := planTextEvent(test.terminal, test.previous, test.next); got != test.want {
			t.Errorf("%s: plan = %+v, want %+v", test.name, got, test.want)
		}
	}
}

// A heavier weight is a wider line, and a label fitted at the regular weight
// would clip at the heavier one.
func TestMeasureTextIsWiderAtAHeavierWeight(t *testing.T) {
	regular, err := MeasureText("Import SSH Config", 14, 0)
	if err != nil {
		t.Fatal(err)
	}
	bold, err := MeasureText("Import SSH Config", 14, 0.40)
	if err != nil {
		t.Fatal(err)
	}
	if bold.Width <= regular.Width {
		t.Fatalf("bold %.2f is not wider than regular %.2f", bold.Width, regular.Width)
	}
}

func TestARegisteredFamilyIsMeasuredAndAnUnknownOneFallsBackToTheSystemFace(t *testing.T) {
	system, systemHeight, err := MeasureMono(13, gfx.MonoSystem)
	if err != nil || system <= 0 {
		t.Fatalf("system mono: %v %v", system, err)
	}
	courier := gfx.MonoFamily("Courier New")
	width, height, err := MeasureMono(13, courier)
	if err != nil || width <= 0 || height <= 0 {
		t.Fatalf("Courier New: %v %v %v", width, height, err)
	}
	if width == system && height == systemHeight {
		t.Fatalf("Courier New measures like the system face (%v x %v): the family was not used", width, height)
	}
	missing := gfx.MonoFamily("No Such Family Installed")
	fallbackWidth, fallbackHeight, err := MeasureMono(13, missing)
	if err != nil || fallbackWidth != system || fallbackHeight != systemHeight {
		t.Fatalf("a missing family measured %v x %v (%v), want the system face %v x %v", fallbackWidth, fallbackHeight, err, system, systemHeight)
	}
}

func TestFallbackFamiliesNeverChangeTheCell(t *testing.T) {
	base := gfx.MonoFamily("Menlo")
	plainWidth, plainHeight, err := MeasureMono(13, base)
	if err != nil || plainWidth <= 0 {
		t.Fatalf("Menlo: %v %v", plainWidth, err)
	}
	for _, fallbacks := range [][]string{{"Songti SC"}, {"No Such Family Installed", "Songti SC"}, {"Courier New", "Songti SC", "STHeiti"}} {
		width, height, err := MeasureMono(13, gfx.MonoStack(base, fallbacks...))
		if err != nil || width != plainWidth || height != plainHeight {
			t.Errorf("Menlo with %q measures %v x %v (%v), want Menlo's own %v x %v", fallbacks, width, height, err, plainWidth, plainHeight)
		}
	}
	system, systemHeight, _ := MeasureMono(13, gfx.MonoSystem)
	if width, height, err := MeasureMono(13, gfx.MonoStack(gfx.MonoSystem, "Songti SC")); err != nil || width != system || height != systemHeight {
		t.Errorf("the system face with a fallback measures %v x %v (%v), want %v x %v", width, height, err, system, systemHeight)
	}
}

// A canvas on the platform engine lays a terminal out on the cell of the font that draws
// it, as the platform measures that font, not on the reference 0.6 by 1.18.
func TestACanvasOnTheEngineSizesTheTerminalCellByTheFont(t *testing.T) {
	var canvas gfx.Canvas
	canvas.SetPixelScale(2)
	canvas.SetTextEngine(SharedTextEngine())
	for _, face := range []gfx.MonoFace{gfx.MonoSystem, gfx.MonoFamily("Courier New")} {
		advance, line, err := MeasureMono(13, face)
		if err != nil {
			t.Fatal(err)
		}
		width, height := canvas.MonoCellSize(13, face)
		if diff := width - advance; diff < -0.25 || diff > 0.25 { // whole device pixels at scale 2
			t.Errorf("face %v: cell width %v, font advance %v", face, width, advance)
		}
		if want := float32(math.Round(float64(line))); height != want {
			t.Errorf("face %v: cell height %v, font line %v rounded to %v", face, height, line, want)
		}
		if baseline := canvas.MonoBaseline(13, face, height); baseline <= 0 || baseline >= height {
			t.Errorf("face %v: baseline %v of a cell %v tall, want a row inside it", face, baseline, height)
		}
	}
}

// The engine reports the thicknesses the face draws its own box drawing lines with, in
// logical pixels at the size asked: those are the strokes a cell glyph is drawn with, so box
// drawing geometry weighs what the font's own glyphs weigh. CoreText measures the ink of the
// light and heavy stems; a face that lacks one answers 0 for it.
func TestTheEngineReportsTheFontsBoxDrawingStrokes(t *testing.T) {
	engine := SharedTextEngine()
	for _, face := range []gfx.MonoFace{gfx.MonoSystem, gfx.MonoFamily("Courier New")} {
		cell := engine.MonoCell(13, face)
		if cell.Advance <= 0 {
			t.Fatalf("face %v: no cell", face)
		}
		if cell.Rule <= 0 || cell.Rule >= cell.Advance {
			t.Errorf("face %v: light line %v of a cell %v wide, want a positive stroke narrower than the cell", face, cell.Rule, cell.Advance)
		}
		if cell.HeavyRule > 0 && cell.HeavyRule < cell.Rule {
			t.Errorf("face %v: heavy line %v is thinner than the light one %v", face, cell.HeavyRule, cell.Rule)
		}
		at26 := engine.MonoCell(26, face)
		if at26.Rule <= cell.Rule {
			t.Errorf("face %v: light line %v at 26, %v at 13, want it to follow the size", face, at26.Rule, cell.Rule)
		}
		if cell.HeavyRule > 0 && at26.HeavyRule <= cell.HeavyRule {
			t.Errorf("face %v: heavy line %v at 26, %v at 13, want it to follow the size", face, at26.HeavyRule, cell.HeavyRule)
		}
	}
}

func TestNativeOffsetsMatchIndependentConversions(t *testing.T) {
	for _, s := range []string{"", "1234567😀abcdefgh中", "👩‍💻a\xff\xffb", "abcdefghijklmnopQ"} {
		for a := -1; a <= len(s)+1; a++ {
			for b := -1; b <= len(s)+1; b++ {
				selection, marked := text.Range{Start: a, End: b}, text.Range{Start: b / 2, End: a + 2}
				w, x, y, z := nativeOffsets(s, selection, marked)
				for i, offset := range []int{a, b, b / 2, a + 2} {
					if got, want := [4]int{w, x, y, z}[i], text.UTF16Offset(s, offset); got != want {
						t.Fatalf("%q selection %v marked %v endpoint %d = %d want %d", s, selection, marked, i, got, want)
					}
				}
			}
		}
	}
}

func BenchmarkInputOffsets(b *testing.B) {
	for _, piece := range []string{"abcdefgh", "a中😀"} {
		b.Run(piece, func(b *testing.B) {
			value := strings.Repeat(piece, 1<<16)
			selection, marked := text.Range{Start: 160000, End: 160004}, text.Range{Start: 159998, End: 160005}
			b.ReportAllocs()
			for b.Loop() {
				a, c, d, e := nativeOffsets(value, selection, marked)
				if d >= a || a >= c || c >= e {
					b.Fatal("invalid endpoints")
				}
			}
		})
	}
}

func TestIndexedInputOffsetsMatchNativeScan(t *testing.T) {
	e := text.NewEditor(strings.Repeat("中😀a\n", 5000))
	check := func(s TextState) {
		t.Helper()
		a, b, c, d := inputOffsets(s)
		w, x, y, z := nativeOffsets(s.Value, s.Selection, s.Composition)
		if a != w || b != x || c != y || d != z {
			t.Fatalf("got %d,%d,%d,%d want %d,%d,%d,%d", a, b, c, d, w, x, y, z)
		}
	}
	for _, sel := range []text.Range{{Start: 13000, End: 13000}, {Start: 9880, End: 9770}, {Start: 0, End: 5}} {
		e.SetSelection(sel)
		saved := EditorState(e)
		check(saved)
		e.SetMarkedText("候选😀", text.Range{Start: 1, End: 2})
		check(EditorState(e))
		e.Unmark()
		check(saved)
		saved.Value = "new"
		check(saved)
	}
}
