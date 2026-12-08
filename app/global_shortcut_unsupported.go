//go:build !viva_host && !windows && !linux && !darwin

package app

func defaultNativeRegisterGlobalShortcut(GlobalShortcut, func()) (func(), error) {
	return nil, ErrUnsupported
}
