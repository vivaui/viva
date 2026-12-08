//go:build !viva_host && js && wasm

package app

// nativePreventSleep has no page API to ask: a page cannot keep the machine
// awake.
func defaultNativePreventSleep(string) (func(), error) { return nil, ErrSleepPreventionUnavailable }
