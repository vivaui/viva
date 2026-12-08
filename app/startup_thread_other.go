//go:build !viva_host && (!darwin || ios)

package app

func defaultCheckNativeApplicationThread() error { return nil }
