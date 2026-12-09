//go:build !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

func nativeRegisterGlobalShortcutWithResult(s GlobalShortcut, pressed func(), completed func(GlobalShortcutResult)) (func(), error) {
	stop, err := darwinplatform.RegisterGlobalShortcut(s.Modifiers, s.Key, pressed)
	if err == nil && completed != nil {
		completed(GlobalShortcutResult{Status: GlobalShortcutBound})
	}
	return stop, err
}
