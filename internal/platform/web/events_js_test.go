//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestPlainEventFieldsReadAsZeroValues(t *testing.T) {
	event := js.Global().Get("Event").New("keydown")
	if eventBool(event, "shiftKey") || eventString(event, "key") != "" || eventInt(event, "keyCode") != 0 {
		t.Fatal("a plain Event's fields did not read as zero values")
	}
	if _, ok := eventNumber(event, "clientX"); ok {
		t.Fatal("a plain Event has no numeric clientX")
	}
	if isKeyEvent(event) {
		t.Fatal("a plain Event is not a key event")
	}
}

func TestPointerEventRejectsAnEventWithoutCoordinates(t *testing.T) {
	plain := js.Global().Get("Event").New("pointerdown")
	if _, ok := pointerEvent(gfx.PointerDown, plain); ok {
		t.Fatal("a plain Event was decoded as a pointer event")
	}
	pointer := js.ValueOf(map[string]any{
		"clientX": 12.0, "clientY": 34.0, "pointerId": 3, "button": 2, "detail": 1,
		"pointerType": "pen", "shiftKey": true,
	})
	decoded, ok := pointerEvent(gfx.PointerDown, pointer)
	if !ok {
		t.Fatal("a pointer event with coordinates was rejected")
	}
	if decoded.X != 12 || decoded.Y != 34 || decoded.PointerID != 3 || decoded.Button != gfx.PointerButtonSecondary ||
		decoded.Device != gfx.PointerPen || decoded.Modifiers&gfx.ModifierShift == 0 {
		t.Fatalf("decoded pointer = %+v", decoded)
	}
}

func TestKeyEventFromAnotherScriptCarriesAllItsFields(t *testing.T) {
	event := js.ValueOf(map[string]any{"key": "a", "code": "KeyA", "shiftKey": true, "repeat": true})
	if !isKeyEvent(event) {
		t.Fatal("a KeyboardEvent-shaped object was not a key event")
	}
	decoded, code, ok := webTerminalKey(event)
	if !ok || decoded.Modifiers&gfx.ModifierShift == 0 || !decoded.Repeat || decoded.Text != "a" || code == 0 {
		t.Fatalf("decoded key = %+v, code %d, ok %v", decoded, code, ok)
	}
}
