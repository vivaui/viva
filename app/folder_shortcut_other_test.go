//go:build !windows

package app

import "testing"

func TestLocalFolderShortcutUnsupported(t *testing.T) {
	if got, ok := LocalFolderShortcut("/tmp/folder.lnk"); ok || got != "" {
		t.Fatalf("unexpected shortcut target %q, %v", got, ok)
	}
}
