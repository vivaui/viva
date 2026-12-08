//go:build !viva_host && !windows

package app

func defaultNativeHighContrast() bool { return false }
