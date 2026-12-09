//go:build !windows && !linux && !darwin

package app

func nativeRegisterGlobalShortcutWithResult(GlobalShortcut, func(), func(GlobalShortcutResult)) (func(), error) {
	return nil, ErrUnsupported
}
