//go:build js && wasm

package web

import "syscall/js"

// A script or browser extension can dispatch a plain Event under any native
// event's name. Such an event has none of the fields of the interface that
// normally fires there, and js.Value panics when a missing property is read as
// a bool, number or string, which would end the program. These readers take a
// missing or mistyped property as the zero value, as reading it in JavaScript
// does.

func eventBool(event js.Value, name string) bool {
	field := event.Get(name)
	return field.Type() == js.TypeBoolean && field.Bool()
}

func eventNumber(event js.Value, name string) (float64, bool) {
	field := event.Get(name)
	if field.Type() != js.TypeNumber {
		return 0, false
	}
	return field.Float(), true
}

func eventInt(event js.Value, name string) int {
	value, _ := eventNumber(event, name)
	return int(value)
}

func eventString(event js.Value, name string) string {
	field := event.Get(name)
	if field.Type() != js.TypeString {
		return ""
	}
	return field.String()
}

// isKeyEvent reports whether event carries the fields of a KeyboardEvent. A
// plain Event has no key, so it is not a key press and must not change input
// state.
func isKeyEvent(event js.Value) bool {
	return event.Get("key").Type() == js.TypeString
}
