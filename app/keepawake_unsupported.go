//go:build !viva_host && !darwin && !windows && !linux && !(js && wasm)

package app

func defaultNativePreventSleep(string) (func(), error) { return nil, ErrSleepPreventionUnavailable }
