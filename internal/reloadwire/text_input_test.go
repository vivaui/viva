package reloadwire

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

func TestTextInputCodecs(t *testing.T) {
	wantContext := window.TextInputContext{
		ID:                 gfx.Item(17),
		Bounds:             gfx.Rect{X: 10, Y: 20, Width: 240, Height: 34},
		Layer:              3,
		Multiline:          true,
		ReadOnly:           true,
		Secure:             true,
		NavigationKeys:     true,
		SelectAllOnFocus:   true,
		EnterRouting:       true,
		Terminal:           true,
		TypeAhead:          true,
		TextBounds:         gfx.Rect{X: 18, Y: 25, Width: 224, Height: 24},
		FontSize:           14,
		FontWeight:         500,
		Face:               gfx.FontFamily("Wire Input Prose"),
		TextColor:          gfx.Color{Red: 0.1, Green: 0.2, Blue: 0.3, Alpha: 1},
		Alignment:          gfx.AlignEnd,
		TextScroll:         12.5,
		HideNativeOverlays: true,
	}
	if got, err := decodeTextInputContext(encodeTextInputContext(wantContext)); err != nil || got != wantContext {
		t.Fatalf("context = %+v, want %+v, err = %v", got, wantContext, err)
	}

	inactiveData, err := encodeTextInputSnapshot(TextInputSnapshot{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeTextInputSnapshot(inactiveData); err != nil || got != (TextInputSnapshot{}) {
		t.Fatalf("inactive snapshot = %+v, err = %v", got, err)
	}

	wantSnapshot := TextInputSnapshot{
		Active:             true,
		Bounds:             gfx.Rect{X: 12, Y: 24, Width: 200, Height: 28},
		FontSize:           13.5,
		Weight:             600,
		Face:               gfx.FontStack(gfx.FontFamily("Wire Snapshot Prose"), "Wire Snapshot CJK"),
		Color:              gfx.Color{Red: 0.8, Green: 0.7, Blue: 0.6, Alpha: 1},
		MonoFace:           gfx.MonoClassic,
		Alignment:          gfx.AlignCenter,
		CopyOverride:       true,
		CopyRectangular:    true,
		HasCopyText:        true,
		AltSendsEscape:     true,
		KeyReleases:        true,
		DisableIME:         true,
		NavigationKeys:     true,
		EnterRouting:       true,
		HideNativeOverlays: true,
		HasEventHandler:    true,
		HasPaste:           true,
		State: TextStateSnapshot{
			State: window.TextState{
				SelectionReversed:    true,
				Value:                "你好世界",
				Selection:            window.TextRange{Start: 1, End: 3},
				Composition:          window.TextRange{Start: 2, End: 4},
				Composing:            true,
				TentativeComposition: true,
				Redraw:               true,
			},
			CompositionOwner: 42,
		},
	}
	snapshotData, err := encodeTextInputSnapshot(wantSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeTextInputSnapshot(snapshotData); err != nil || got != wantSnapshot {
		t.Fatalf("snapshot = %+v, want %+v, err = %v", got, wantSnapshot, err)
	}

	events := []window.TextEvent{
		{Kind: window.TextInsert, Text: "你好", Replacement: window.TextRange{Start: 0, End: 2}, HasReplacement: true, CompositionPhase: text.CompositionResult},
		{Kind: window.TextSetMarked, Text: "nihao", MarkedSelection: window.TextRange{Start: 2, End: 5}, CompositionPhase: text.CompositionUpdate, ReplacementUTF16: text.UTF16Range{Start: 1, Length: 3}, HasReplacementUTF16: true},
		{Kind: window.TextUnmark, CompositionPhase: text.CompositionCommit},
		{Kind: window.TextCommandEvent, Command: window.TextDeleteBackward},
		{Kind: window.TextSetSelection, Selection: window.TextRange{Start: 1, End: 4}},
		{Kind: window.TextPaste, Text: "中文粘贴", Rectangular: true},
		{Kind: window.TextPasteNoText},
		{Kind: window.TextCancelComposition, CompositionPhase: text.CompositionCancel},
	}
	for _, wantEvent := range events {
		data, err := encodeTextEvent(wantEvent)
		if err != nil {
			t.Fatalf("encode %+v: %v", wantEvent, err)
		}
		if got, err := decodeTextEvent(data); err != nil || got != wantEvent {
			t.Fatalf("event = %+v, want %+v, err = %v", got, wantEvent, err)
		}
	}

	hello := Hello{Token: "text", Config: WindowConfig{Title: "ime", Width: 480, Height: 240, HasTextInput: true}}
	helloData, err := encodeHello(hello)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeHello(helloData); err != nil || got != hello {
		t.Fatalf("hello = %+v, want %+v, err = %v", got, hello, err)
	}
}

func TestTextInputCodecsRejectInvalidPayloads(t *testing.T) {
	ctxData := encodeTextInputContext(window.TextInputContext{Alignment: gfx.AlignEnd})
	ctxBadAlign := replaceByte(ctxData, byteThatFlips(t, encodeTextInputContext(window.TextInputContext{Alignment: gfx.AlignLeft}), encodeTextInputContext(window.TextInputContext{Alignment: gfx.AlignRight})), byte(gfx.AlignEnd+1))
	if _, err := decodeTextInputContext(ctxBadAlign); err == nil {
		t.Fatal("invalid text input context alignment was accepted")
	}

	snapGood, err := encodeTextInputSnapshot(TextInputSnapshot{Active: true, Alignment: gfx.AlignLeft})
	if err != nil {
		t.Fatal(err)
	}
	snapOther, err := encodeTextInputSnapshot(TextInputSnapshot{Active: true, Alignment: gfx.AlignRight})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeTextInputSnapshot(replaceByte(snapGood, byteThatFlips(t, snapGood, snapOther), byte(gfx.AlignEnd+1))); err == nil {
		t.Fatal("invalid text input snapshot alignment was accepted")
	}

	for _, invalid := range []window.TextEvent{
		{Kind: 0},
		{Kind: window.TextCancelComposition + 1},
		{Kind: window.TextCommandEvent, Command: 0},
		{Kind: window.TextCommandEvent, Command: window.TextDeleteToLineEnd + 1},
		{Kind: window.TextInsert, CompositionPhase: text.CompositionEmptyCommit + 1},
	} {
		data, err := encodeTextEvent(invalid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodeTextEvent(data); err == nil {
			t.Fatalf("invalid text event %+v was accepted", invalid)
		}
	}
}

type testTextPlacement struct {
	caret    gfx.Rect
	hasCaret bool
}

func (testTextPlacement) OffsetAt(gfx.Point) (int, bool)  { return 0, false }
func (p testTextPlacement) CaretBounds() (gfx.Rect, bool) { return p.caret, p.hasCaret }

func TestCanvasCodecPreservesTextInputHitGeometryAndPlacement(t *testing.T) {
	var canvas gfx.Canvas
	caret := gfx.Rect{X: 44, Y: 88, Width: 1, Height: 18}
	canvas.HitWithOptions(gfx.Item(5), gfx.Rect{X: 12, Y: 16, Width: 240, Height: 34}, "Search", gfx.HitOptions{
		Role:               gfx.RoleTextField,
		TextBounds:         gfx.Rect{X: 20, Y: 20, Width: 224, Height: 24},
		TextSize:           14,
		TextWeight:         500,
		TextColor:          gfx.Color{},
		TextAlignment:      gfx.AlignRight,
		TextScroll:         18,
		HideNativeOverlays: true,
		NavigationKeys:     true,
		EnterRouting:       true,
		TypeAhead:          true,
		Placement:          testTextPlacement{caret: caret, hasCaret: true},
	})

	want := CaptureCanvas(&canvas)
	data, err := encodeCanvas(want)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeCanvas(data)
	if err != nil {
		t.Fatal(err)
	}
	var restored gfx.Canvas
	ApplyCanvas(&restored, decoded)
	got := CaptureCanvas(&restored)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored canvas differs\ngot:  %#v\nwant: %#v", got, want)
	}
	hits := restored.Hits()
	if len(hits) != 1 || !hits[0].HideNativeOverlays || !hits[0].NavigationKeys || !hits[0].EnterRouting || !hits[0].TypeAhead {
		t.Fatalf("restored hit flags = %+v", hits)
	}
	hitText, ok := restored.HitText(&hits[0])
	if !ok || hitText.Alignment != gfx.AlignRight || hitText.Scroll != 18 || hitText.Placement == nil {
		t.Fatalf("restored hitText = %+v (ok=%v)", hitText, ok)
	}
	gotCaret, hasCaret := hitText.Placement.CaretBounds()
	if !hasCaret || gotCaret != caret {
		t.Fatalf("restored placement caret = %+v (%v), want %+v", gotCaret, hasCaret, caret)
	}
}

func TestWorkerProtocolForwardsTextInputIMEAndCallbacks(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv(AddressEnvironment, listener.Addr().String())
	t.Setenv(TokenEnvironment, "ime-worker")

	editor := text.NewEditor("")
	if !editor.EnableTentativeComposition() {
		t.Fatal("failed to enable tentative composition on test editor")
	}
	fieldID := gfx.Item(10)
	customID := gfx.Item(11)
	var pastedText string
	customState := window.TextState{Value: "custom"}

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- Serve(WorkerConfig{
			Window: WindowConfig{Title: "ime", Width: 480, Height: 240, HasTextInput: true},
			Paint: func(canvas *gfx.Canvas, size gfx.Size) {
				canvas.HitWithOptions(fieldID, gfx.Rect{Width: 200, Height: 30}, "Name", gfx.HitOptions{
					Role: gfx.RoleTextField, Value: editor.String(), HideNativeOverlays: true,
				})
			},
			TextInput: func(ctx window.TextInputContext) *window.TextInput {
				switch ctx.ID {
				case fieldID:
					return &window.TextInput{
						Editor:             editor,
						HideNativeOverlays: true,
						Paste: func(value string) bool {
							pastedText = value
							return true
						},
					}
				case customID:
					return &window.TextInput{
						State:        customState,
						CopyOverride: true,
						CopyText:     func() string { return "copied-columns" },
						OnEvent: func(event window.TextEvent) (window.TextState, error) {
							if event.Kind == window.TextInsert {
								customState.Value += event.Text
								customState.Selection = window.TextRange{Start: len([]rune(customState.Value)), End: len([]rune(customState.Value))}
							}
							return customState, nil
						},
					}
				default:
					return nil
				}
			},
		})
	}()

	connection, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	hello, client, err := Accept(connection, "ime-worker")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if !hello.Config.HasTextInput {
		t.Fatalf("hello did not advertise HasTextInput: %+v", hello.Config)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Resolve focused editor field.
	snapshot, err := client.TextInput(ctx, window.TextInputContext{ID: fieldID, Bounds: gfx.Rect{Width: 200, Height: 30}, FontSize: 14})
	if err != nil || !snapshot.Active || !snapshot.HasEventHandler || !snapshot.HasPaste || !snapshot.State.State.TentativeComposition || snapshot.State.CompositionOwner == 0 {
		t.Fatalf("editor snapshot = %+v, err = %v", snapshot, err)
	}

	// Preedit update -> commit -> backspace -> new preedit -> cancel.
	preedit, err := client.TextEvent(ctx, window.TextEvent{
		Kind: window.TextSetMarked, Text: "nihao",
		MarkedSelection:  window.TextRange{Start: 5, End: 5},
		CompositionPhase: text.CompositionUpdate,
	})
	if err != nil || !preedit.State.Composing || preedit.State.Value != "nihao" || preedit.State.Composition != (window.TextRange{Start: 0, End: 5}) {
		t.Fatalf("preedit state = %+v, err = %v", preedit, err)
	}
	committed, err := client.TextEvent(ctx, window.TextEvent{
		Kind: window.TextInsert, Text: "你好",
		CompositionPhase: text.CompositionResult,
	})
	if err != nil || committed.State.Composing || committed.State.Value != "你好" || committed.State.Selection != (window.TextRange{Start: 2, End: 2}) {
		t.Fatalf("committed state = %+v, err = %v", committed, err)
	}
	afterDelete, err := client.TextEvent(ctx, window.TextEvent{Kind: window.TextCommandEvent, Command: window.TextDeleteBackward})
	if err != nil || afterDelete.State.Value != "你" {
		t.Fatalf("after backspace = %+v, err = %v", afterDelete, err)
	}
	if _, err := client.TextEvent(ctx, window.TextEvent{
		Kind: window.TextSetMarked, Text: "shijie",
		MarkedSelection:  window.TextRange{Start: 6, End: 6},
		CompositionPhase: text.CompositionUpdate,
	}); err != nil {
		t.Fatal(err)
	}
	cancelled, err := client.TextEvent(ctx, window.TextEvent{Kind: window.TextUnmark, CompositionPhase: text.CompositionCancel})
	if err != nil || cancelled.State.Composing || cancelled.State.Value != "你" {
		t.Fatalf("cancelled state = %+v, err = %v", cancelled, err)
	}

	// Paste callback forwarding.
	if handled, err := client.TextPaste(ctx, "世界"); err != nil || !handled || pastedText != "世界" {
		t.Fatalf("paste = %v (%q), err = %v", handled, pastedText, err)
	}

	// Active tentative composition settles on Paint when focus leaves the field.
	if _, err := client.TextEvent(ctx, window.TextEvent{
		Kind: window.TextSetMarked, Text: "好",
		MarkedSelection:  window.TextRange{Start: 1, End: 1},
		CompositionPhase: text.CompositionUpdate,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Paint(ctx, PaintRequest{Width: 480, Height: 240, Focused: gfx.ID{}}); err != nil {
		t.Fatal(err)
	}
	if editor.TentativeCompositionActive() || editor.String() != "你好" {
		t.Fatalf("editor did not settle on focus loss: composing=%v value=%q", editor.TentativeCompositionActive(), editor.String())
	}

	// Custom OnEvent + CopyOverride/CopyText.
	customSnap, err := client.TextInput(ctx, window.TextInputContext{ID: customID})
	if err != nil || !customSnap.Active || !customSnap.CopyOverride || !customSnap.HasCopyText || !customSnap.HasEventHandler {
		t.Fatalf("custom snapshot = %+v, err = %v", customSnap, err)
	}
	if copied, err := client.TextCopy(ctx); err != nil || copied != "copied-columns" {
		t.Fatalf("copy = %q, err = %v", copied, err)
	}
	if next, err := client.TextEvent(ctx, window.TextEvent{Kind: window.TextInsert, Text: "中文"}); err != nil || next.State.Value != "custom中文" {
		t.Fatalf("custom event = %+v, err = %v", next, err)
	}

	// Unfocused / unknown field resolves to inactive.
	if none, err := client.TextInput(ctx, window.TextInputContext{ID: gfx.Item(99)}); err != nil || none.Active {
		t.Fatalf("unknown field = %+v, err = %v", none, err)
	}

	if err := client.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-serveDone; err != nil {
		t.Fatal(err)
	}
}
