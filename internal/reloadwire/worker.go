package reloadwire

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

const (
	AddressEnvironment = "VIVA_RELOAD_ADDRESS"
	TokenEnvironment   = "VIVA_RELOAD_TOKEN"
)

type WorkerConfig struct {
	lastSize        gfx.Size // the size of the last paint request, for the event pass
	textState       workerTextState
	Window          WindowConfig
	Canvas          *gfx.Canvas
	Paint           func(*gfx.Canvas, gfx.Size)
	TextInput       window.TextInputProvider
	Pointer         func(gfx.PointerEvent) gfx.EventResult
	Key             func(gfx.KeyEvent) gfx.EventResult
	Shortcut        func(gfx.KeyEvent) gfx.EventResult
	Scroll          func(gfx.ScrollEvent) gfx.EventResult
	ModifierTap     func(gfx.ModifierTapEvent) gfx.EventResult
	ModifierRelease func(gfx.ModifierReleaseEvent) gfx.EventResult
	CloseRequest    func(func())
	Snapshot        func() ([]StateSlot, error)
	Restore         func([]StateSlot) error
}

func Enabled() bool {
	return os.Getenv(AddressEnvironment) != "" || os.Getenv(TokenEnvironment) != ""
}

func Serve(config WorkerConfig) error {
	address := os.Getenv(AddressEnvironment)
	token := os.Getenv(TokenEnvironment)
	if address == "" || token == "" {
		return fmt.Errorf("reload worker requires both %s and %s", AddressEnvironment, TokenEnvironment)
	}
	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect reload host: %w", err)
	}
	defer connection.Close()
	payload, err := encodeHello(Hello{Token: token, Config: config.Window})
	if err != nil {
		return err
	}
	if err := writeFrame(connection, frame{kind: messageHello, payload: payload}); err != nil {
		return err
	}
	ack, err := readFrame(connection)
	if err != nil {
		return err
	}
	if ack.kind != messageHelloAck || ack.id != 0 || len(ack.payload) != 0 {
		return fmt.Errorf("reload host rejected worker handshake")
	}

	canvas := config.Canvas
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	base := CaptureCanvas(canvas)
	var writeMu sync.Mutex
	respond := func(value frame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return writeFrame(connection, value)
	}

	for {
		request, readErr := readFrame(connection)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) || errors.Is(readErr, net.ErrClosed) {
				return nil
			}
			return readErr
		}
		if request.id == 0 {
			return fmt.Errorf("reload worker received request without an id")
		}
		responsePayload, handleErr, shutdown := handleRequest(&config, canvas, base, request, respond)
		responseKind := request.kind | responseFlag
		if handleErr != nil {
			responseKind = messageError
			responsePayload = []byte(handleErr.Error())
		}
		if err := respond(frame{kind: responseKind, id: request.id, payload: responsePayload}); err != nil {
			return nil
		}
		if shutdown {
			return nil
		}
	}
}

func handleRequest(config *WorkerConfig, canvas *gfx.Canvas, base CanvasSnapshot, request frame, respond func(frame) error) ([]byte, error, bool) {
	switch request.kind {
	case messagePaint:
		value, err := decodePaintRequest(request.payload)
		if err != nil {
			return nil, err, false
		}
		if !config.textState.target.IsZero() && value.Focused != config.textState.target {
			config.textState.settle()
		}
		canvas.SetInteraction(value.Hovered, value.Pressed, value.Focused, value.FocusVisible)
		// SetInteraction clears the surface flag, so the request has to restore it:
		// the paint below decides what a row does from where the pointer is.
		canvas.SetPointerOnSurface(value.PointerOnSurface)
		canvas.SetScroll(value.ScrollX, value.ScrollY)
		canvas.SetReduceMotion(value.ReduceMotion)
		if config.Paint != nil {
			canvas.Reset()
			// The host owns the clock: transitions advance on the frame time it sent.
			canvas.SetClock(func() time.Duration { return time.Duration(value.Now) })
			canvas.BeginFrame()
			config.lastSize = gfx.Size{Width: value.Width, Height: value.Height}
			config.Paint(canvas, config.lastSize)
			canvas.EndFrame()
		} else {
			ApplyCanvas(canvas, base)
		}
		payload, err := encodeCanvas(CaptureCanvas(canvas))
		return payload, err, false
	case messageClick:
		value := decoder{data: request.payload}
		id := value.id()
		info := gfx.ClickInfo{Modifiers: gfx.Modifiers(value.u32()), Clicks: int(value.u8())}
		if err := value.finish(); err != nil {
			return nil, err, false
		}
		// A paint that asks Clicked takes the click in its event pass, here in the
		// worker, where the application's state lives.
		if config.Paint != nil && canvas.ListensForClicks() {
			canvas.BeginEventPass(id, info)
			canvas.Reset()
			canvas.BeginFrame()
			config.Paint(canvas, config.lastSize)
			canvas.EndFrame()
			canvas.EndEventPass()
			canvas.RunAfterPaint()
		}
		return nil, nil, false
	case messagePointer:
		event, err := decodePointerEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.Pointer != nil {
			result = config.Pointer(event)
		}
		// A paint that asks PointerOn takes the event in its own pass, here in the
		// worker, where its state lives.
		if !result.Handled && config.Paint != nil && canvas.ListensForPointer() {
			canvas.BeginPointerPass(event)
			canvas.Reset()
			canvas.BeginFrame()
			config.Paint(canvas, config.lastSize)
			canvas.EndFrame()
			if canvas.EndPointerPass() {
				result.Handled, result.Repaint = true, true
			}
			if canvas.RunAfterPaint() {
				result.Repaint = true
			}
		}
		return encodeEventResult(result), nil, false
	case messageKey:
		event, err := decodeKeyEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.Key != nil {
			result = config.Key(event)
		}
		return encodeEventResult(result), nil, false
	case messageShortcut:
		event, err := decodeKeyEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.Shortcut != nil {
			result = config.Shortcut(event)
		}
		return encodeEventResult(result), nil, false
	case messageScroll:
		event, err := decodeScrollEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.Scroll != nil {
			result = config.Scroll(event)
		}
		return encodeEventResult(result), nil, false
	case messageModifierTap:
		event, err := decodeModifierTapEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.ModifierTap != nil {
			result = config.ModifierTap(event)
		}
		return encodeEventResult(result), nil, false
	case messageModifierRelease:
		event, err := decodeModifierReleaseEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		result := gfx.EventResult{}
		if config.ModifierRelease != nil {
			result = config.ModifierRelease(event)
		}
		return encodeEventResult(result), nil, false
	case messageTextInput:
		context, err := decodeTextInputContext(request.payload)
		if err != nil {
			return nil, err, false
		}
		snapshot := config.textState.resolve(config.TextInput, context)
		payload, err := encodeTextInputSnapshot(snapshot)
		return payload, err, false
	case messageTextEvent:
		event, err := decodeTextEvent(request.payload)
		if err != nil {
			return nil, err, false
		}
		next, err := config.textState.applyEvent(event)
		if err != nil {
			return nil, err, false
		}
		payload, err := encodeTextStateSnapshot(next)
		return payload, err, false
	case messageTextCopy:
		if len(request.payload) != 0 {
			return nil, fmt.Errorf("text-copy request must be empty"), false
		}
		payload, err := encodeStringPayload(config.textState.copyText())
		return payload, err, false
	case messageTextPaste:
		value, err := decodeStringPayload(request.payload)
		if err != nil {
			return nil, err, false
		}
		return encodeBoolPayload(config.textState.paste(value)), nil, false
	case messageSnapshotState:
		if len(request.payload) != 0 {
			return nil, fmt.Errorf("snapshot-state request must be empty"), false
		}
		if config.Snapshot == nil {
			payload, err := encodeState(nil)
			return payload, err, false
		}
		slots, err := config.Snapshot()
		if err != nil {
			return nil, err, false
		}
		payload, err := encodeState(slots)
		return payload, err, false
	case messageRestoreState:
		slots, err := decodeState(request.payload)
		if err != nil {
			return nil, err, false
		}
		if config.Restore != nil {
			err = config.Restore(slots)
		}
		return nil, err, false
	case messageCloseRequest:
		if len(request.payload) != 0 {
			return nil, fmt.Errorf("close request must be empty"), false
		}
		if config.CloseRequest == nil {
			_ = respond(frame{kind: messageCloseAllowed})
			return nil, nil, false
		}
		var once sync.Once
		config.CloseRequest(func() {
			once.Do(func() { _ = respond(frame{kind: messageCloseAllowed}) })
		})
		return nil, nil, false
	case messageShutdown:
		if len(request.payload) != 0 {
			return nil, fmt.Errorf("shutdown request must be empty"), false
		}
		return nil, nil, true
	default:
		return nil, fmt.Errorf("unsupported reload request kind %d", request.kind), false
	}
}

type workerTextState struct {
	active    *window.TextInput
	editor    *text.Editor
	target    gfx.ID
	secure    bool
	terminal  bool
	owners    map[text.CompositionIdentity]uint64
	nextOwner uint64
}

func (state *workerTextState) resolve(provider window.TextInputProvider, context window.TextInputContext) TextInputSnapshot {
	if provider == nil {
		state.settle()
		return TextInputSnapshot{}
	}
	input := provider(context)
	var nextEditor *text.Editor
	if input != nil {
		nextEditor = input.Editor
	}
	if state.editor != nil && (state.editor != nextEditor || state.target != context.ID) {
		state.settle()
	}
	if input == nil {
		state.active, state.editor, state.target = nil, nil, gfx.ID{}
		return TextInputSnapshot{}
	}
	state.active = input
	state.editor = input.Editor
	state.target = context.ID
	state.secure = context.Secure
	state.terminal = context.Terminal || context.TypeAhead
	current := input.State
	if input.Editor != nil {
		current = textStateOf(input.Editor)
		input.State = current
	}
	return TextInputSnapshot{
		Active:             true,
		Bounds:             input.Bounds,
		FontSize:           input.FontSize,
		Weight:             input.Weight,
		Face:               input.Face,
		Color:              input.Color,
		MonoFace:           input.MonoFace,
		Alignment:          input.Alignment,
		CopyOverride:       input.CopyOverride,
		CopyRectangular:    input.CopyRectangular,
		HasCopyText:        input.CopyText != nil,
		AltSendsEscape:     input.AltSendsEscape,
		KeyReleases:        input.KeyReleases,
		DisableIME:         input.DisableIME,
		NavigationKeys:     input.NavigationKeys,
		EnterRouting:       input.EnterRouting,
		HideNativeOverlays: input.HideNativeOverlays,
		HasEventHandler:    input.Editor != nil || input.OnEvent != nil,
		HasPaste:           input.Paste != nil,
		State:              state.snapshot(current),
	}
}

func (state *workerTextState) applyEvent(event window.TextEvent) (TextStateSnapshot, error) {
	active := state.active
	editor := state.editor
	if editor == nil && active != nil {
		editor = active.Editor
	}
	if active == nil || (editor == nil && active.OnEvent == nil) {
		return TextStateSnapshot{}, fmt.Errorf("reload worker: native text event without an active handler")
	}
	var next window.TextState
	if editor != nil {
		accepted := event.Apply(editor)
		if state.secure && accepted && !editor.TentativeCompositionActive() {
			editor.ClearHistory()
		}
		next = textStateOf(editor)
	} else {
		var err error
		next, err = active.OnEvent(event)
		if err != nil {
			return TextStateSnapshot{}, err
		}
	}
	active.State = next
	return state.snapshot(next), nil
}

func (state *workerTextState) copyText() string {
	if state.active == nil || state.active.CopyText == nil {
		return ""
	}
	return state.active.CopyText()
}

func (state *workerTextState) paste(value string) bool {
	if state.active == nil || state.active.Paste == nil {
		return false
	}
	return state.active.Paste(value)
}

func (state *workerTextState) settle() {
	editor := state.editor
	state.editor = nil
	state.active = nil
	state.target = gfx.ID{}
	if editor == nil {
		return
	}
	if editor.TentativeCompositionActive() {
		phase := text.CompositionCommit
		if state.terminal {
			phase = text.CompositionCancel
		}
		editor.ApplyComposition(text.CompositionEvent{Phase: phase})
		if phase == text.CompositionCommit && state.secure {
			editor.ClearHistory()
		}
	}
	editor.BreakUndoGroup()
}

func (state *workerTextState) snapshot(value window.TextState) TextStateSnapshot {
	var owner uint64
	if value.TentativeComposition && value.CompositionIdentity != (text.CompositionIdentity{}) {
		owner = state.ownerToken(value.CompositionIdentity)
	}
	value.CompositionIdentity = text.CompositionIdentity{}
	return TextStateSnapshot{State: value, CompositionOwner: owner}
}

func (state *workerTextState) ownerToken(identity text.CompositionIdentity) uint64 {
	if token, ok := state.owners[identity]; ok {
		return token
	}
	if state.owners == nil {
		state.owners = make(map[text.CompositionIdentity]uint64)
	}
	state.nextOwner++
	state.owners[identity] = state.nextOwner
	return state.nextOwner
}

func textStateOf(editor *text.Editor) window.TextState {
	selection := editor.Selection()
	composition, composing := editor.Composition()
	return window.TextState{
		Value:                editor.String(),
		Selection:            window.TextRange{Start: selection.Start, End: selection.End},
		SelectionReversed:    selection.Start != selection.End && editor.Caret() == selection.Start,
		Composition:          window.TextRange{Start: composition.Start, End: composition.End},
		Composing:            composing,
		TentativeComposition: editor.TentativeCompositionEnabled(),
		CompositionIdentity:  editor.TentativeCompositionIdentity(),
	}
}
