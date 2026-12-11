//go:build !darwin && !linux && !windows

package app

// threadID has no portable form on this platform: it reports the same id for
// every thread, so a tracked value is not checked for the window thread here.
func threadID() int64 { return 0 }
