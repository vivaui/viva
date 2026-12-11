//go:build (!darwin && !windows && !linux) || ios || android

package app

func nativeAddRecentDocument(string) error { return ErrUnsupported }
