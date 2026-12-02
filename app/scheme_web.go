//go:build !viva_host && js && wasm

package app

func defaultNativeSchemeHandlerAvailable(string) (bool, error) { return false, ErrUnsupported }
