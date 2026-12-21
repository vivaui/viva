//go:build !windows

package app

func nativeLocalFolderShortcut(string) (string, bool) { return "", false }
