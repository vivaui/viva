//go:build !android

package linux

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/text"
)

func TestNormalizedKeysym(t *testing.T) {
	for _, test := range []struct {
		keysym uint32
		want   input.Key
	}{
		{keysymTab, input.KeyTab},
		{keysymISOTab, input.KeyTab},
		{keysymEnter, input.KeyEnter},
		{keysymKPEnter, input.KeyEnter},
		{' ', input.KeySpace},
		{keysymEscape, input.KeyEscape},
		{keysymLeft, input.KeyLeft},
		{keysymKPRight, input.KeyRight},
		{keysymUp, input.KeyUp},
		{keysymKPDown, input.KeyDown},
		{keysymHome, input.KeyHome},
		{keysymKPEnd, input.KeyEnd},
		{keysymBackspace, input.KeyBackspace},
		{keysymKPDelete, input.KeyDelete},
		{keysymCapsLock, input.KeyCapsLock},
		{'A', input.KeyUnknown},
	} {
		if got := normalizedKeysym(test.keysym); got != test.want {
			t.Errorf("normalizedKeysym(%#x) = %d, want %d", test.keysym, got, test.want)
		}
	}
}

func TestKeymapUsesServerKeysyms(t *testing.T) {
	keymap := xcbKeymap{
		first:      8,
		last:       10,
		perKeycode: 2,
		keysyms: []uint32{
			0, 0,
			keysymTab, keysymISOTab,
			'A', 'a',
		},
	}
	if got := keymap.key(9); got != input.KeyTab {
		t.Fatalf("key 9 = %d, want Tab", got)
	}
	for _, keycode := range []uint8{7, 8, 10, 11} {
		if got := keymap.key(keycode); got != input.KeyUnknown {
			t.Errorf("key %d = %d, want unknown", keycode, got)
		}
	}
}

func TestKeymapProducesUTF8TextWithShiftAndCapsLock(t *testing.T) {
	keymap := xcbKeymap{first: 8, last: 9, perKeycode: 2, keysyms: []uint32{'a', 'A', 0x01004e2d, 0}}
	for _, test := range []struct {
		keycode uint8
		state   uint16
		want    string
	}{
		{8, 0, "a"},
		{8, xcbModShift, "A"},
		{8, xcbModLock, "A"},
		{8, xcbModShift | xcbModLock, "a"},
		{9, 0, "中"},
		{7, 0, ""},
	} {
		if got := keymap.text(test.keycode, test.state); got != test.want {
			t.Errorf("text(%d, %#x) = %q, want %q", test.keycode, test.state, got, test.want)
		}
	}
}

func TestXCBModifiers(t *testing.T) {
	state := uint16(xcbModShift | xcbModControl | xcbMod1 | xcbMod4 | 1<<8 | 1<<xcbGroupShift | 1<<(xcbGroupShift+1))
	want := input.ModifierShift | input.ModifierControl | input.ModifierAlt | input.ModifierMeta
	if got := xcbModifiers(state); got != want {
		t.Fatalf("modifiers = %08b, want %08b", got, want)
	}
}

func TestXCBPointerButtons(t *testing.T) {
	for _, testCase := range []struct {
		button uint8
		want   gfx.PointerButton
	}{
		{xcbButtonLeft, gfx.PointerButtonPrimary},
		{xcbButtonRight, gfx.PointerButtonSecondary},
		{xcbButtonMiddle, gfx.PointerButtonMiddle},
		{xcbButtonBack, gfx.PointerButtonBack},
		{xcbButtonForward, gfx.PointerButtonForward},
		{xcbButtonScrollUp, gfx.PointerButtonNone},
	} {
		if got := xcbPointerButton(testCase.button); got != testCase.want {
			t.Fatalf("button %d = %d, want %d", testCase.button, got, testCase.want)
		}
	}
}

func TestXCBScrollEvent(t *testing.T) {
	for _, test := range []struct {
		button uint8
		want   platform.ScrollEvent
		ok     bool
	}{
		{xcbButtonScrollUp, platform.ScrollEvent{DeltaY: -48}, true},
		{xcbButtonScrollDown, platform.ScrollEvent{DeltaY: 48}, true},
		{xcbButtonScrollLeft, platform.ScrollEvent{DeltaX: -48}, true},
		{xcbButtonScrollRight, platform.ScrollEvent{DeltaX: 48}, true},
		{xcbButtonLeft, platform.ScrollEvent{}, false},
	} {
		got, ok := xcbScrollEvent(test.button)
		if got != test.want || ok != test.ok {
			t.Errorf("scroll button %d = %+v, %v; want %+v, %v", test.button, got, ok, test.want, test.ok)
		}
	}
}

func TestEventRouterRoutesNativeInputAndFrames(t *testing.T) {
	frame := platform.Frame{Update: render.Update{Rebuild: true}}
	var pointers []platform.PointerEvent
	var keys []platform.KeyEvent
	var scrolls []platform.ScrollEvent
	var frames []platform.Frame
	router := eventRouter{
		config: platform.Config{
			OnPointer: func(event platform.PointerEvent) (platform.Frame, error) {
				pointers = append(pointers, event)
				return frame, nil
			},
			OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
				keys = append(keys, event)
				return frame, nil
			},
			OnScroll: func(event platform.ScrollEvent) (platform.Frame, error) {
				scrolls = append(scrolls, event)
				return frame, nil
			},
		},
		present: func(got platform.Frame) error {
			frames = append(frames, got)
			return nil
		},
	}
	native := xcbInputEvent{Detail: xcbButtonLeft, EventX: 17, EventY: 23, State: xcbModShift}
	if err := router.pointer(platform.PointerDown, &native); err != nil {
		t.Fatal(err)
	}
	if err := router.pointerExit(); err != nil {
		t.Fatal(err)
	}
	keymap := xcbKeymap{first: 9, last: 9, perKeycode: 1, keysyms: []uint32{keysymTab}}
	native.Detail = 9
	if err := router.key(&keymap, &native, true); err != nil {
		t.Fatal(err)
	}
	native.Detail = xcbButtonScrollDown
	if handled, err := router.scroll(&native); err != nil || !handled {
		t.Fatalf("scroll handled=%v err=%v", handled, err)
	}
	if len(pointers) != 2 || pointers[0] != (platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, Modifiers: input.ModifierShift, X: 17, Y: 23, ClickCount: 1}) || pointers[1].Kind != platform.PointerExit {
		t.Fatalf("pointer events = %+v", pointers)
	}
	if len(keys) != 1 || keys[0] != (platform.KeyEvent{Key: input.KeyTab, Modifiers: input.ModifierShift, Repeat: true}) {
		t.Fatalf("key events = %+v", keys)
	}
	if len(scrolls) != 1 || scrolls[0] != (platform.ScrollEvent{Modifiers: input.ModifierShift, X: 17, Y: 23, DeltaY: 48}) {
		t.Fatalf("scroll events = %+v", scrolls)
	}
	if len(frames) != 4 {
		t.Fatalf("presented %d frames, want 4", len(frames))
	}
}

func TestEventRouterSkipsUnknownKeysAndPropagatesErrors(t *testing.T) {
	called := false
	want := errors.New("pointer failed")
	router := eventRouter{
		config: platform.Config{
			OnPointer: func(platform.PointerEvent) (platform.Frame, error) {
				return platform.Frame{}, want
			},
			OnKey: func(platform.KeyEvent) (platform.Frame, error) {
				called = true
				return platform.Frame{}, nil
			},
		},
		present: func(platform.Frame) error {
			called = true
			return nil
		},
	}
	if err := router.pointer(platform.PointerMove, &xcbInputEvent{}); !errors.Is(err, want) {
		t.Fatalf("pointer error = %v", err)
	}
	if err := router.key(&xcbKeymap{}, &xcbInputEvent{Detail: 99}, false); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("unknown key reached handler or presenter")
	}
}

func TestEventRouterNumbersConsecutivePressesAsClicks(t *testing.T) {
	var got []platform.PointerEvent
	router := eventRouter{
		config: platform.Config{OnPointer: func(event platform.PointerEvent) (platform.Frame, error) {
			got = append(got, event)
			return platform.Frame{}, nil
		}},
		present: func(platform.Frame) error { return nil },
		clicks:  &input.ClickCounter{Interval: 500 * time.Millisecond, Distance: 4},
	}
	at := func(milliseconds uint32, x int16) *xcbInputEvent {
		return &xcbInputEvent{Detail: 1, Time: milliseconds, EventX: x, EventY: 10}
	}
	steps := []struct {
		kind  platform.PointerEventKind
		event *xcbInputEvent
		want  int
	}{
		{platform.PointerDown, at(1000, 10), 1},
		{platform.PointerUp, at(1050, 10), 1},
		{platform.PointerDown, at(1200, 11), 2},
		{platform.PointerUp, at(1250, 11), 2},
		{platform.PointerMove, at(1260, 40), 0},
		{platform.PointerDown, at(1300, 40), 1},
		{platform.PointerDown, at(2000, 40), 1},
	}
	for index, step := range steps {
		if err := router.pointer(step.kind, step.event); err != nil {
			t.Fatal(err)
		}
		if got[index].ClickCount != step.want {
			t.Errorf("step %d (kind %d): click count %d, want %d", index, step.kind, got[index].ClickCount, step.want)
		}
	}

	// Without a counter every press is a lone click.
	got = got[:0]
	router.clicks = nil
	router.pointer(platform.PointerDown, at(0, 1))
	router.pointer(platform.PointerDown, at(10, 1))
	if got[0].ClickCount != 1 || got[1].ClickCount != 1 {
		t.Errorf("uncounted presses = %+v", got)
	}
}

func TestCustomTitlebarMovesAndResizesTheWindowOnceThePointerDrags(t *testing.T) {
	var ungrabbed uint32
	var target, mask uint32
	var message xcbClientEvent
	var sent int
	win := &window{
		connection: 7, id: 8, moveResizeAtom: 9, screen: &xcbScreen{Root: 10}, width: 800, height: 600,
		api: &xcbAPI{
			ungrabPointer: func(_ uintptr, timestamp uint32) xcbVoidCookie { ungrabbed = timestamp; return xcbVoidCookie{} },
			sendEvent: func(_ uintptr, _ uint8, destination, eventMask uint32, data *byte) xcbVoidCookie {
				sent++
				target, mask = destination, eventMask
				message = *(*xcbClientEvent)(unsafe.Pointer(data))
				return xcbVoidCookie{}
			},
			flush: func(uintptr) int32 { return 1 },
		},
	}
	config := platform.Config{WindowMode: platform.WindowCustomTitlebar, TitlebarHeight: 40, PressAt: func(x, y float32) platform.PressKind {
		switch {
		case y >= 40:
			return platform.PressClient
		case x >= 400 && x < 700:
			return platform.PressMoveOnDrag
		case x >= 100 && x < 400:
			return platform.PressControl
		}
		return platform.PressMove
	}}
	motion := func(event *xcbInputEvent) bool {
		consumed, cancelled := win.dragMotion(event)
		if cancelled {
			t.Fatal("a press the application never saw was reported as cancelled")
		}
		return consumed
	}
	direction := func() uint32 { return binary.LittleEndian.Uint32(message.Data[8:12]) }

	// A press on the empty titlebar is taken, but the window manager hears
	// nothing until the pointer drags.
	if !win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, Time: 11, RootX: 320, RootY: 240, EventX: 50, EventY: 20}) {
		t.Fatal("empty titlebar did not take the press")
	}
	if sent != 0 {
		t.Fatal("a press alone asked the window manager to move the window")
	}
	if !motion(&xcbInputEvent{State: xcbButton1Mask, Time: 12, RootX: 322, RootY: 241}) || sent != 0 {
		t.Fatal("a motion within the slop started the move")
	}
	if !motion(&xcbInputEvent{State: xcbButton1Mask, Time: 13, RootX: 340, RootY: 250}) {
		t.Fatal("a drag was not taken")
	}
	if ungrabbed != 13 || target != 10 || mask != xcbEventSubstructureRedirect|xcbEventSubstructureNotify || message.Type != 9 {
		t.Fatalf("move request = ungrab %d target %d mask %#x message %+v", ungrabbed, target, mask, message)
	}
	if direction() != moveResizeMove || binary.LittleEndian.Uint32(message.Data[0:4]) != 340 || binary.LittleEndian.Uint32(message.Data[4:8]) != 250 {
		t.Fatalf("move request data = %v", message.Data)
	}
	if motion(&xcbInputEvent{State: xcbButton1Mask, RootX: 400, RootY: 300}) || sent != 1 {
		t.Fatal("the drag was asked for more than once")
	}

	// A press that is released without dragging asks for nothing.
	win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, RootX: 320, RootY: 240, EventX: 50, EventY: 20})
	win.endPress()
	if motion(&xcbInputEvent{State: xcbButton1Mask, RootX: 400, RootY: 300}) || sent != 1 {
		t.Fatal("a released press still started a move")
	}

	// A press on an edge resizes from that edge.
	win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, RootX: 900, RootY: 700, EventX: 799, EventY: 300})
	motion(&xcbInputEvent{State: xcbButton1Mask, RootX: 920, RootY: 700})
	if sent != 2 || direction() != moveResizeDirection(platform.EdgeRight) {
		t.Fatalf("edge press: %d requests, direction %d", sent, direction())
	}

	if win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, EventX: 120, EventY: 20}) {
		t.Fatal("interactive titlebar control took the press")
	}
	if win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, EventX: 50, EventY: 50}) {
		t.Fatal("content below titlebar took the press")
	}

	// A maximized window cannot be resized from its edges, and a drag from it
	// is still a move.
	win.frame.maximized = true
	win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, RootX: 5, RootY: 20, EventX: 2, EventY: 20})
	motion(&xcbInputEvent{State: xcbButton1Mask, RootX: 60, RootY: 80})
	if sent != 3 || direction() != moveResizeMove {
		t.Fatalf("maximized press: %d requests, direction %d", sent, direction())
	}
	win.frame.maximized = false

	// A press on a backdrop in the strip is the application's too, to dismiss an
	// overlay on a click. Motion within the slop is still its own; a drag moves
	// the window and tells the application its press ended.
	if win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, RootX: 500, RootY: 20, EventX: 500, EventY: 20}) {
		t.Fatal("a backdrop in the strip did not leave the press to the application")
	}
	if consumed, cancelled := win.dragMotion(&xcbInputEvent{State: xcbButton1Mask, RootX: 502, RootY: 21}); consumed || cancelled || sent != 3 {
		t.Fatal("a motion within the slop was taken from the application")
	}
	if consumed, cancelled := win.dragMotion(&xcbInputEvent{State: xcbButton1Mask, RootX: 520, RootY: 21}); !consumed || !cancelled || sent != 4 || direction() != moveResizeMove {
		t.Fatalf("a drag from a backdrop: consumed %v cancelled %v, %d requests", consumed, cancelled, sent)
	}
	win.beginWindowMove(config, &xcbInputEvent{Detail: xcbButtonLeft, RootX: 500, RootY: 20, EventX: 500, EventY: 20})
	win.endPress()
	if consumed, cancelled := win.dragMotion(&xcbInputEvent{State: xcbButton1Mask, RootX: 520, RootY: 21}); consumed || cancelled || sent != 4 {
		t.Fatal("a click on a backdrop still started a move")
	}
}

func TestTerminalThatAsksForReleasesGetsPairedKeysAndModifiers(t *testing.T) {
	var keys []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			keys = append(keys, event)
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	// keycode 9 is a, keycode 10 is Shift_L.
	keymap := xcbKeymap{first: 9, last: 10, perKeycode: 2, keysyms: []uint32{'a', 'A', keysymShiftL, 0}}
	shift := xcbInputEvent{Detail: 10}
	letter := xcbInputEvent{Detail: 9, State: xcbModShift}
	if err := router.key(&keymap, &shift, false); err != nil {
		t.Fatal(err)
	}
	if err := router.key(&keymap, &letter, false); err != nil {
		t.Fatal(err)
	}
	shift.State = xcbModShift
	if err := router.release(&keymap, &shift); err != nil {
		t.Fatal(err)
	}
	letter.State = 0
	if err := router.release(&keymap, &letter); err != nil {
		t.Fatal(err)
	}
	want := []platform.KeyEvent{
		{Key: input.KeyShiftLeft, Modifiers: input.ModifierShift, Code: 10},
		{Modifiers: input.ModifierShift, Text: "a", Typed: "A", Code: 9}, // the base character is the identity, the capital what it types
		{Key: input.KeyShiftLeft, Release: true, Code: 10},
		{Release: true, Code: 9},
	}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys =\n%+v\nwant\n%+v", keys, want)
	}
}

// A Control chord names its base key, Shift or not: Control+Shift+C arrives as
// Text "c" with Shift in Modifiers, the same as Control+C. KeyEvent.Text is the
// character without modifiers (see gfx.KeyEvent), so an application looking for
// "c" finds the copy chord whether or not Shift came along.
func TestControlShiftChordNamesTheBaseCharacter(t *testing.T) {
	var keys []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			keys = append(keys, event)
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	// Keycode 9 types c and C.
	keymap := xcbKeymap{first: 9, last: 9, perKeycode: 2, keysyms: []uint32{'c', 'C'}}
	if err := router.key(&keymap, &xcbInputEvent{Detail: 9, State: xcbModShift | xcbModControl}, false); err != nil {
		t.Fatal(err)
	}
	want := []platform.KeyEvent{{Modifiers: input.ModifierShift | input.ModifierControl, Text: "c"}}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys =\n%+v\nwant\n%+v", keys, want)
	}
}

func TestModifierKeysAreNotDeliveredToTerminalsThatDidNotAsk(t *testing.T) {
	called := false
	router := eventRouter{
		config:  platform.Config{OnKey: func(platform.KeyEvent) (platform.Frame, error) { called = true; return platform.Frame{}, nil }},
		present: func(platform.Frame) error { return nil },
	}
	keymap := xcbKeymap{first: 9, last: 9, perKeycode: 1, keysyms: []uint32{keysymShiftL}}
	_ = router.key(&keymap, &xcbInputEvent{Detail: 9}, false)
	_ = router.release(&keymap, &xcbInputEvent{Detail: 9})
	if called {
		t.Fatal("a modifier key or a release reached a handler that never asked")
	}
}

// X reports device pixels; the application is given logical ones, and a screen
// position in the same units as the window's Frame.
func TestEventRouterGivesLogicalCoordinatesAtADisplayScale(t *testing.T) {
	var pointers []platform.PointerEvent
	var scrolls []platform.ScrollEvent
	router := eventRouter{
		config: platform.Config{
			OnPointer: func(event platform.PointerEvent) (platform.Frame, error) {
				pointers = append(pointers, event)
				return platform.Frame{}, nil
			},
			OnScroll: func(event platform.ScrollEvent) (platform.Frame, error) {
				scrolls = append(scrolls, event)
				return platform.Frame{}, nil
			},
		},
		present: func(platform.Frame) error { return nil },
		scale:   func() float32 { return 1.5 },
	}
	native := xcbInputEvent{Detail: xcbButtonLeft, EventX: 30, EventY: 45, RootX: 330, RootY: 645}
	if err := router.pointer(platform.PointerMove, &native); err != nil {
		t.Fatal(err)
	}
	native.Detail = xcbButtonScrollUp
	if handled, err := router.scroll(&native); err != nil || !handled {
		t.Fatalf("scroll handled=%v err=%v", handled, err)
	}
	if len(pointers) != 1 || pointers[0].X != 20 || pointers[0].Y != 30 || pointers[0].ScreenX != 220 || pointers[0].ScreenY != 430 {
		t.Fatalf("pointer = %+v, want 20,30 in the window and 220,430 on the screen", pointers)
	}
	if len(scrolls) != 1 || scrolls[0].X != 20 || scrolls[0].Y != 30 {
		t.Fatalf("scroll = %+v, want 20,30", scrolls)
	}
}

func TestEventRouterOffersAShortcutItsLatinLetterOnAnyLayout(t *testing.T) {
	var shortcuts []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
			shortcuts = append(shortcuts, event)
			return platform.Frame{}, true, nil
		}},
		present: func(platform.Frame) error { return nil },
	}
	// US then Russian: the key that types c on the first layout types с on the second.
	keymap := xcbKeymap{first: 54, last: 54, perKeycode: 4, keysyms: []uint32{'c', 'C', 0x6d3, 0x6f3}}
	event := xcbInputEvent{Detail: 54, State: xcbModControl | 1<<xcbGroupShift}
	if err := router.key(&keymap, &event, false); err != nil {
		t.Fatal(err)
	}
	if len(shortcuts) != 1 || shortcuts[0].Text != "c" || shortcuts[0].Modifiers != input.ModifierControl {
		t.Fatalf("shortcut = %+v", shortcuts)
	}
}

func TestEventRouterComposesDeadKeysIntoTheTextTyped(t *testing.T) {
	var typed []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			typed = append(typed, event)
			return platform.Frame{}, nil
		}},
		present: func(platform.Frame) error { return nil },
		text:    &linuxTextInput{},
	}
	keymap := xcbKeymap{first: 20, last: 22, perKeycode: 2, keysyms: []uint32{0xfe51, 0xfe51, 'e', 'E', 'x', 'X'}} // dead_acute, e, x
	press := func(keycode uint8) {
		t.Helper()
		if err := router.key(&keymap, &xcbInputEvent{Detail: keycode}, false); err != nil {
			t.Fatal(err)
		}
	}
	press(20)
	press(21)
	press(20)
	press(22)
	if len(typed) != 2 || typed[0].Text != "é" || typed[1].Text != "´x" {
		t.Fatalf("typed = %+v", typed)
	}
}

func TestEventRouterUsesTheDesktopsDoubleClickTime(t *testing.T) {
	var got []platform.PointerEvent
	settings := xsettings{DoubleClickTime: 100, hasDoubleClick: true}
	router := eventRouter{
		config: platform.Config{OnPointer: func(event platform.PointerEvent) (platform.Frame, error) {
			got = append(got, event)
			return platform.Frame{}, nil
		}},
		present:  func(platform.Frame) error { return nil },
		clicks:   &input.ClickCounter{Interval: defaultDoubleClick, Distance: defaultDoubleClickDistance},
		settings: func() xsettings { return settings },
	}
	press := func(milliseconds uint32) {
		if err := router.pointer(platform.PointerDown, &xcbInputEvent{Detail: 1, Time: milliseconds, EventX: 10, EventY: 10}); err != nil {
			t.Fatal(err)
		}
	}
	press(1000)
	press(1200) // beyond the desktop's 100 ms, inside the default 500
	settings.DoubleClickTime = 400
	press(1400)
	if got[1].ClickCount != 1 || got[2].ClickCount != 2 {
		t.Fatalf("click counts = %d, %d, %d", got[0].ClickCount, got[1].ClickCount, got[2].ClickCount)
	}
}

func TestX11ModifierReleaseKeepsOtherSideHeld(t *testing.T) {
	var keys []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			keys = append(keys, event)
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	// keycode 10 is Shift_L, 11 is Shift_R.
	keymap := xcbKeymap{first: 10, last: 11, perKeycode: 1, keysyms: []uint32{keysymShiftL, keysymShiftR}}
	if err := router.key(&keymap, &xcbInputEvent{Detail: 10}, false); err != nil {
		t.Fatal(err)
	}
	if err := router.key(&keymap, &xcbInputEvent{Detail: 11}, false); err != nil {
		t.Fatal(err)
	}
	if err := router.release(&keymap, &xcbInputEvent{Detail: 11, State: xcbModShift}); err != nil {
		t.Fatal(err)
	}
	if err := router.release(&keymap, &xcbInputEvent{Detail: 10}); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 4 {
		t.Fatalf("got %d key events, want two presses and two releases", len(keys))
	}
	if keys[2].Modifiers&input.ModifierShift == 0 {
		t.Fatalf("Shift_R release dropped Shift while Shift_L is held: %+v", keys[2])
	}
	if keys[3].Modifiers&input.ModifierShift != 0 {
		t.Fatalf("last Shift release still reports Shift: %+v", keys[3])
	}
}

func TestX11KeyReleasedWhileGrabbedIsReleasedOnReturn(t *testing.T) {
	var keys []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			keys = append(keys, event)
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	// keycode 37 is Control_L, 50 is Shift_L.
	keymap := xcbKeymap{first: 37, last: 50, perKeycode: 1, keysyms: make([]uint32, 50-37+1)}
	keymap.keysyms[0] = keysymControlL
	keymap.keysyms[50-37] = keysymShiftL
	state := &linuxWindowState{win: &window{keymap: keymap}, router: router}

	// Control went down here, then a grab took the keyboard and Control came up
	// under it: no release event reached this window. Shift is still held.
	router.modifierKeys.press(37, keysymControlL, input.KeyControlLeft)
	router.modifierKeys.press(50, keysymShiftL, input.KeyShiftLeft)
	var server [32]byte
	server[50/8] |= 1 << (50 % 8)

	dropped := router.modifierKeys.retain(server)
	if err := state.releaseScancodes(dropped); err != nil {
		t.Fatal(err)
	}

	if len(keys) != 1 {
		t.Fatalf("got %d key events, want the synthesized Control release", len(keys))
	}
	if !keys[0].Release || keys[0].Key != input.KeyControlLeft {
		t.Fatalf("the synthesized event is not a Control release: %+v", keys[0])
	}
	if keys[0].Modifiers&input.ModifierShift == 0 {
		t.Fatalf("the synthesized release dropped Shift, which is still held: %+v", keys[0])
	}
	if keys[0].Modifiers&input.ModifierControl != 0 {
		t.Fatalf("the synthesized release still reports Control: %+v", keys[0])
	}
}

func TestX11FocusInForgetsHeldKeys(t *testing.T) {
	tracker := newModifierTracker()
	tracker.press(50, keysymShiftL, input.KeyShiftLeft)
	state := &linuxWindowState{
		win:         &window{},
		application: &linuxApplication{},
		text:        &linuxTextInput{},
		router:      eventRouter{modifierKeys: tracker},
	}
	previous := activeWindow.Load()
	defer activeWindow.Store(previous)

	// Mode 0 is NotifyNormal. Detail 5 (NotifyPointer) accompanies a focus
	// change elsewhere and must not forget keys held here.
	pointer := xcbFocusEvent{ResponseType: xcbFocusIn, Detail: 5}
	if _, err := state.handleEvent(unsafe.Pointer(&pointer)); err != nil {
		t.Fatal(err)
	}
	if len(tracker.down) != 1 {
		t.Fatalf("a pointer-detail FocusIn forgot held keys: %v", tracker.down)
	}

	// Detail 0 is NotifyAncestor: this window gained the keyboard.
	event := xcbFocusEvent{ResponseType: xcbFocusIn}
	if _, err := state.handleEvent(unsafe.Pointer(&event)); err != nil {
		t.Fatal(err)
	}
	if len(tracker.down) != 0 {
		t.Fatalf("held keys survived a real focus gain: %v", tracker.down)
	}
}

func TestX11FocusInRefreshesInputBeforeNextQueuedKey(t *testing.T) {
	var calls []string
	input := &platform.TextInput{State: platform.TextState{Value: "writable"}}
	state := &linuxWindowState{
		win:         &window{},
		application: &linuxApplication{},
		text:        &linuxTextInput{},
		config: platform.Config{
			DynamicTextInput:    true,
			ReadOnlyTextFocused: func() bool { return true },
			OnActivate:          func() { calls = append(calls, "activate") },
			OnRedraw: func() (platform.Frame, error) {
				calls = append(calls, "redraw")
				return platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: input}}, nil
			},
		},
		router: eventRouter{present: func(frame platform.Frame) error {
			if !frame.TextInput.Changed || frame.TextInput.Input != input {
				t.Fatalf("activation did not publish the new text input: %+v", frame.TextInput)
			}
			calls = append(calls, "present")
			return nil
		}},
	}
	previous := activeWindow.Load()
	defer activeWindow.Store(previous)
	for _, event := range []xcbFocusEvent{
		{ResponseType: xcbFocusIn, Detail: 5}, // NotifyPointer
		{ResponseType: xcbFocusIn, Mode: xcbNotifyGrab},
	} {
		if closed, err := state.handleEvent(unsafe.Pointer(&event)); closed || err != nil {
			t.Fatalf("non-keyboard focus: closed=%v err=%v", closed, err)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("spurious focus refreshed input: %v", calls)
	}
	event := xcbFocusEvent{ResponseType: xcbFocusIn, Detail: xcbNotifyAncestor}
	if closed, err := state.handleEvent(unsafe.Pointer(&event)); closed || err != nil {
		t.Fatalf("keyboard focus: closed=%v err=%v", closed, err)
	}
	if want := []string{"activate", "redraw", "present"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("input was not refreshed before returning to the queued key: %v, want %v", calls, want)
	}
	state.config.ReadOnlyTextFocused = func() bool { return false }
	if closed, err := state.handleEvent(unsafe.Pointer(&event)); closed || err != nil {
		t.Fatalf("non-read-only activation: closed=%v err=%v", closed, err)
	}
	if want := []string{"activate", "redraw", "present", "activate"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("non-read-only activation repainted before the queued key: %v, want %v", calls, want)
	}
}

func TestX11RevalidatesDisabledEditorBeforeFirstNativeKey(t *testing.T) {
	editor := text.NewEditor("cat")
	editor.MoveTo(0, false)
	textInput := &linuxTextInput{engine: fixedAdvanceEngine{}}
	defer textInput.close()
	redraws := 0
	config := platform.Config{
		DynamicTextInput:    true,
		ReadOnlyTextFocused: func() bool { return !textInput.enabled },
		OnRedraw: func() (platform.Frame, error) {
			redraws++
			field := callbackTextField(editor)
			return platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: &field}}, nil
		},
	}
	textInput.config = &config
	state := &linuxWindowState{
		win:    &window{keymap: xcbKeymap{first: 9, last: 9, perKeycode: 2, keysyms: []uint32{'x', 'X'}}},
		config: config, text: textInput,
		router: eventRouter{config: config, text: textInput, present: func(frame platform.Frame) error {
			_, _, err := textInput.prepare(frame)
			return err
		}},
	}
	previous := activeWindow.Load()
	defer activeWindow.Store(previous)
	key := xcbInputEvent{ResponseType: xcbKeyPress, Detail: 9}
	if closed, err := state.handleEvent(unsafe.Pointer(&key)); closed || err != nil {
		t.Fatalf("first key: closed=%v err=%v", closed, err)
	}
	if editor.String() != "xcat" || redraws == 0 {
		t.Fatalf("first native key lost after read-only input: text=%q redraws=%d", editor.String(), redraws)
	}
	before := redraws
	if closed, err := state.handleEvent(unsafe.Pointer(&key)); closed || err != nil {
		t.Fatalf("next key: closed=%v err=%v", closed, err)
	}
	if editor.String() != "xxcat" || redraws != before+1 {
		t.Fatalf("enabled input was revalidated unnecessarily: text=%q redraws=%d->%d", editor.String(), before, redraws)
	}
}

// BenchmarkX11KeyOnDisabledText compares a nonmodifier key on a focused field
// whose native input is disabled, with and without the read-only refresh that
// repaints before each key. The difference is the steady-state cost of a
// focused read-only field; the application's paint itself is not included.
func BenchmarkX11KeyOnDisabledText(b *testing.B) {
	b.Run("not read-only", func(b *testing.B) { benchmarkDisabledTextKey(b, false) })
	b.Run("read-only", func(b *testing.B) { benchmarkDisabledTextKey(b, true) })
}

func benchmarkDisabledTextKey(b *testing.B, readOnly bool) {
	textInput := &linuxTextInput{engine: fixedAdvanceEngine{}}
	defer textInput.close()
	config := platform.Config{
		DynamicTextInput:    true,
		ReadOnlyTextFocused: func() bool { return readOnly },
		OnRedraw: func() (platform.Frame, error) {
			// A read-only field is painted without a native input.
			return platform.Frame{TextInput: platform.TextInputUpdate{Changed: true}}, nil
		},
	}
	textInput.config = &config
	state := &linuxWindowState{
		win:    &window{keymap: xcbKeymap{first: 9, last: 9, perKeycode: 2, keysyms: []uint32{'x', 'X'}}},
		config: config, text: textInput,
		router: eventRouter{config: config, text: textInput, present: func(frame platform.Frame) error {
			_, _, err := textInput.prepare(frame)
			return err
		}},
	}
	previous := activeWindow.Load()
	defer activeWindow.Store(previous)
	key := xcbInputEvent{ResponseType: xcbKeyPress, Detail: 9}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := state.handleEvent(unsafe.Pointer(&key)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestModifierTrackerRetainsKeysStillDown(t *testing.T) {
	tracker := newModifierTracker()
	tracker.press(10, 0, input.KeyUnknown)
	tracker.press(20, 0, input.KeyUnknown)
	var keys [32]byte
	keys[20/8] = 1 << (20 % 8)

	dropped := tracker.retain(keys)

	if _, ok := tracker.down[10]; ok {
		t.Fatal("a key the server says is up survived")
	}
	if _, ok := tracker.down[20]; !ok {
		t.Fatal("a key still held across the focus change was forgotten")
	}
	if len(dropped) != 1 || dropped[0] != 10 {
		t.Fatalf("retain dropped %v, want [10]", dropped)
	}
}

func TestModifierTrackerSeedsHeldModifiers(t *testing.T) {
	tracker := newModifierTracker()
	tracker.press(30, 0, input.KeyUnknown) // released while unfocused
	var keys [32]byte
	keys[10/8] = 1 << (10 % 8) // Shift_L is down on the server

	tracker.seed(keys, func(scancode uint32) input.Modifiers {
		if scancode == 10 {
			return input.ModifierShift
		}
		return 0
	})

	if _, ok := tracker.down[30]; ok {
		t.Fatal("a key the server says is up survived")
	}
	if tracker.down[10] != input.ModifierShift {
		t.Fatalf("a held modifier was not seeded: %v", tracker.down)
	}
}

func TestX11KeymapReloadReclassifiesHeldKeys(t *testing.T) {
	state := &linuxWindowState{win: &window{}}
	state.win.keymap = xcbKeymap{first: 100, last: 100, perKeycode: 2, keysyms: []uint32{keysymAltR, 0}}
	tracker := newModifierTracker()
	tracker.press(100, keysymLevel3, input.KeyAltRight) // held as AltGr
	state.router = eventRouter{modifierKeys: tracker}

	state.refreshModifierKeys()

	if got := tracker.down[100]; got != input.ModifierAlt {
		t.Fatalf("held key bit after reload = %#x, want Alt", got)
	}
}

func TestX11FocusOutSynthesizesReleasesForTerminal(t *testing.T) {
	var released []platform.KeyEvent
	tracker := newModifierTracker()
	tracker.press(9, 'a', input.Key('a'))
	tracker.press(10, keysymShiftL, input.KeyShiftLeft)

	keymap := xcbKeymap{first: 9, last: 10, perKeycode: 2, keysyms: []uint32{'a', 'A', keysymShiftL, 0}}
	terminalInput := &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}}
	state := &linuxWindowState{
		win:         &window{keymap: keymap},
		application: &linuxApplication{},
		text:        terminalInput,
		router: eventRouter{
			config: platform.Config{
				OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
					released = append(released, event)
					return platform.Frame{}, nil
				},
			},
			text:         terminalInput,
			present:      func(platform.Frame) error { return nil },
			modifierKeys: tracker,
		},
	}

	// FocusOut with Detail NotifyAncestor and Mode NotifyNormal: real focus loss.
	event := xcbFocusEvent{ResponseType: xcbFocusOut, Detail: xcbNotifyAncestor, Mode: 0}
	if _, err := state.handleEvent(unsafe.Pointer(&event)); err != nil {
		t.Fatal(err)
	}

	if len(released) != 2 {
		t.Fatalf("got %d synthetic releases, want 2: %+v", len(released), released)
	}
	if !released[0].Release || released[0].Code != 9 {
		t.Fatalf("first release want key 'a' (code 9): %+v", released[0])
	}
	if released[0].Modifiers&input.ModifierShift == 0 {
		t.Fatalf("first release dropped Shift while Shift_L is still held: %+v", released[0])
	}
	if !released[1].Release || released[1].Code != 10 {
		t.Fatalf("second release want Shift_L (code 10): %+v", released[1])
	}
	if released[1].Modifiers&input.ModifierShift != 0 {
		t.Fatalf("final release still reports Shift: %+v", released[1])
	}
	if len(tracker.down) != 0 {
		t.Fatalf("tracker.down still has keys after synthetic release: %v", tracker.down)
	}
}

func TestModifierBitLayoutLevels(t *testing.T) {
	if got := modifierBit(keysymLevel3, input.KeyAltRight); got != 0 {
		t.Fatalf("modifierBit(keysymLevel3) = %#x, want 0", got)
	}
	if got := modifierBit(keysymModeSwitch, input.KeyAltRight); got != 0 {
		t.Fatalf("modifierBit(keysymModeSwitch) = %#x, want 0", got)
	}
	if got := modifierBit(keysymAltR, input.KeyAltRight); got != input.ModifierAlt {
		t.Fatalf("modifierBit(keysymAltR) = %#x, want Alt", got)
	}
}

// An application that listens for a modifier pressed on its own hears the
// press and release of modifiers only, with the code that pairs them; a letter
// stays with the text system as it does without the option.
func TestX11ModifierTapsDeliverOnlyModifiers(t *testing.T) {
	for _, listens := range []bool{false, true} {
		var keys []platform.KeyEvent
		router := eventRouter{
			config: platform.Config{ModifierTaps: listens, OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
				keys = append(keys, event)
				return platform.Frame{}, nil
			}},
			present:      func(platform.Frame) error { return nil },
			modifierKeys: newModifierTracker(),
		}
		keymap := xcbKeymap{first: 9, last: 10, perKeycode: 2, keysyms: []uint32{'a', 'A', keysymShiftL, 0}}
		shift := xcbInputEvent{Detail: 10}
		if err := router.key(&keymap, &shift, false); err != nil {
			t.Fatal(err)
		}
		shift.State = xcbModShift
		if err := router.release(&keymap, &shift); err != nil {
			t.Fatal(err)
		}
		letter := xcbInputEvent{Detail: 9}
		if err := router.release(&keymap, &letter); err != nil {
			t.Fatal(err)
		}
		var want []platform.KeyEvent
		if listens {
			want = []platform.KeyEvent{
				{Key: input.KeyShiftLeft, Modifiers: input.ModifierShift, Code: 10},
				{Key: input.KeyShiftLeft, Release: true, Code: 10},
			}
		}
		if !reflect.DeepEqual(keys, want) {
			t.Fatalf("listens=%v: keys =\n%+v\nwant\n%+v", listens, keys, want)
		}
	}
}

func TestTerminalRawKeypadRespectsNumLock(t *testing.T) {
	for _, test := range []struct {
		name       string
		navigation uint32
		digit      uint32
		state      uint16
		wantKey    input.Key
		wantText   string
	}{
		{"digit 0", 0xff9e, 0xffb0, xcbMod2, input.KeyUnknown, "0"},
		{"digit 1", keysymKPEnd, 0xffb1, xcbMod2, input.KeyUnknown, "1"},
		{"digit 2", keysymKPDown, 0xffb2, xcbMod2, input.KeyUnknown, "2"},
		{"digit 3", 0xff9b, 0xffb3, xcbMod2, input.KeyUnknown, "3"},
		{"digit 4", keysymKPLeft, 0xffb4, xcbMod2, input.KeyUnknown, "4"},
		{"digit 5", 0xff9d, 0xffb5, xcbMod2, input.KeyUnknown, "5"},
		{"digit 6", keysymKPRight, 0xffb6, xcbMod2, input.KeyUnknown, "6"},
		{"digit 7", keysymKPHome, 0xffb7, xcbMod2, input.KeyUnknown, "7"},
		{"digit 8", keysymKPUp, 0xffb8, xcbMod2, input.KeyUnknown, "8"},
		{"digit 9", 0xff9a, 0xffb9, xcbMod2, input.KeyUnknown, "9"},
		{"decimal", keysymKPDelete, 0xffae, xcbMod2, input.KeyUnknown, "."},
		{"left", keysymKPLeft, 0xffb4, 0, input.KeyLeft, ""},
		{"right", keysymKPRight, 0xffb6, 0, input.KeyRight, ""},
		{"shift left", keysymKPLeft, 0xffb4, xcbMod2 | xcbModShift, input.KeyLeft, ""},
		{"shift digit", keysymKPLeft, 0xffb4, xcbModShift, input.KeyUnknown, "4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var keys []platform.KeyEvent
			router := eventRouter{
				config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
					keys = append(keys, event)
					return platform.Frame{}, nil
				}},
				text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
				present:      func(platform.Frame) error { return nil },
				modifierKeys: newModifierTracker(),
			}
			keymap := xcbKeymap{first: 79, last: 79, perKeycode: 2, keysyms: []uint32{test.navigation, test.digit}}
			event := xcbInputEvent{Detail: 79, State: test.state}
			if err := router.key(&keymap, &event, false); err != nil {
				t.Fatal(err)
			}
			if err := router.release(&keymap, &event); err != nil {
				t.Fatal(err)
			}
			want := []platform.KeyEvent{
				{Key: test.wantKey, Text: test.wantText, Typed: test.wantText, Code: 79, Modifiers: xcbModifiers(test.state)},
				{Key: test.wantKey, Code: 79, Release: true, Modifiers: xcbModifiers(test.state)},
			}
			if !reflect.DeepEqual(keys, want) {
				t.Fatalf("keys = %+v, want %+v", keys, want)
			}
		})
	}
}

// TestLevel3HeldKeyTypesThirdLevelWithoutStateBit covers motty#2999: an AltGr
// press whose level-3 bit the server leaves out of the core event state must
// still type the third level, selected by the held key as an XKB client does.
func TestLevel3HeldKeyTypesThirdLevelWithoutStateBit(t *testing.T) {
	// The es '2' key as core GetKeyboardMapping packs it: 2 " on the first
	// layout, the level-3 pair @ oneeighth, then the second layout's symbols.
	keymap := &xcbKeymap{first: 11, last: 11, perKeycode: 7, keysyms: []uint32{'2', '"', '2', '"', '@', 0xac3, '@'}}
	tracker := newModifierTracker()
	router := eventRouter{modifierKeys: tracker}

	// AltGr held; '2' arrives with only Num Lock in state (0x10), the symptom.
	tracker.press(92, keysymLevel3, input.KeyAltRight)
	if got := keymap.text(11, router.effectiveState(keymap, 0x10)); got != "@" {
		t.Fatalf("held AltGr without a level-3 state bit typed %q, want @", got)
	}
	// A server that does carry the bit is unchanged: the OR is idempotent.
	if got := keymap.text(11, router.effectiveState(keymap, 0x80|0x10)); got != "@" {
		t.Fatalf("level-3 state bit typed %q, want @", got)
	}
	// Releasing AltGr returns to the unshifted symbol.
	tracker.release(92)
	if tracker.level3Active() {
		t.Fatal("level-3 still active after the AltGr release")
	}
	if got := keymap.text(11, router.effectiveState(keymap, 0x10)); got != "2" {
		t.Fatalf("after release typed %q, want 2", got)
	}
}

func TestLevel3TrackerClearedByRetainAndReset(t *testing.T) {
	tracker := newModifierTracker()
	tracker.press(92, keysymLevel3, input.KeyAltRight)
	if !tracker.level3Active() {
		t.Fatal("level-3 not active after the Level3 press")
	}
	var up [32]byte // the server reports every key up
	tracker.retain(up)
	if tracker.level3Active() {
		t.Fatal("level-3 survived retain dropping the key")
	}
	tracker.press(92, keysymLevel3, input.KeyAltRight)
	tracker.reset()
	if tracker.level3Active() {
		t.Fatal("level-3 survived reset")
	}
}

func TestLevel3TrackerSeedsHeldKey(t *testing.T) {
	tracker := newModifierTracker()
	var keys [32]byte
	keys[100/8] = 1 << (100 % 8)
	tracker.seedLevel3(keys, func(scancode uint32) bool { return scancode == 100 })
	if !tracker.level3Active() {
		t.Fatal("a held Level3 key was not seeded")
	}
}

// TestX11AltGrTypesThirdLevelWithoutStateBit drives the whole key path: the
// AltGr press reaches the tracker, and the '2' that follows with no level-3 bit
// in state is delivered as @ because the held key selects the third level.
func TestX11AltGrTypesThirdLevelWithoutStateBit(t *testing.T) {
	var typed []string
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			if event.Typed != "" {
				typed = append(typed, event.Typed)
			}
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	keymap := xcbKeymap{first: 11, last: 92, perKeycode: 7, keysyms: make([]uint32, int(92-11+1)*7)}
	setRow := func(keycode uint8, row []uint32) {
		off := int(keycode-11) * 7
		copy(keymap.keysyms[off:off+7], row)
	}
	setRow(11, []uint32{'2', '"', '2', '"', '@', 0xac3, '@'})
	setRow(92, []uint32{keysymLevel3, 0, keysymLevel3, 0, 0, 0, 0})

	// AltGr pressed and released as its own key; '2' arrives with only Num Lock
	// in state, so the server delivered no level-3 modifier bit.
	if err := router.key(&keymap, &xcbInputEvent{Detail: 92, State: 0x10}, false); err != nil {
		t.Fatal(err)
	}
	if err := router.key(&keymap, &xcbInputEvent{Detail: 11, State: 0x10}, false); err != nil {
		t.Fatal(err)
	}
	if len(typed) != 1 || typed[0] != "@" {
		t.Fatalf("typed %v while AltGr was held without a level-3 state bit, want [@]", typed)
	}
	// Releasing AltGr types the unshifted symbol again.
	if err := router.release(&keymap, &xcbInputEvent{Detail: 92}); err != nil {
		t.Fatal(err)
	}
	if err := router.key(&keymap, &xcbInputEvent{Detail: 11, State: 0x10}, false); err != nil {
		t.Fatal(err)
	}
	if len(typed) != 2 || typed[1] != "2" {
		t.Fatalf("typed %v after the AltGr release, want [@ 2]", typed)
	}
}

func TestX11AltGrIdentifiesTheModifierAndResolvedTextForRemoteInput(t *testing.T) {
	var events []platform.KeyEvent
	router := eventRouter{
		config: platform.Config{OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			events = append(events, event)
			return platform.Frame{}, nil
		}},
		text:         &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true, DisableIME: true}},
		present:      func(platform.Frame) error { return nil },
		modifierKeys: newModifierTracker(),
	}
	keymap := &xcbKeymap{first: 11, last: 92, perKeycode: 7, keysyms: make([]uint32, int(92-11+1)*7)}
	set := func(code uint8, symbols ...uint32) { copy(keymap.keysyms[int(code-11)*7:], symbols) }
	set(11, '2', '"', '2', '@', '@', 0x20ac, '@')
	set(92, keysymAltR, 0, keysymLevel3, 0, 0, 0, 0)
	for _, event := range []*xcbInputEvent{{Detail: 92, State: xcbMod2}, {Detail: 11, State: xcbMod1 | xcbMod2 | xcbModControl}} {
		if err := router.key(keymap, event, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := router.release(keymap, &xcbInputEvent{Detail: 11, State: xcbMod1 | xcbMod2}); err != nil {
		t.Fatal(err)
	}
	if err := router.release(keymap, &xcbInputEvent{Detail: 92, State: xcbMod1 | xcbMod2}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 || !events[0].AltGr || events[0].Key != input.KeyAltRight || events[0].Modifiers&input.ModifierAlt != 0 ||
		!events[1].AltGr || events[1].Text != "2" || events[1].Typed != "@" || events[1].Modifiers&(input.ModifierAlt|input.ModifierControl) != 0 ||
		!events[2].Release || !events[3].Release || !events[3].AltGr || events[3].Modifiers&input.ModifierAlt != 0 {
		t.Fatalf("events = %+v", events)
	}
}
