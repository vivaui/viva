//go:build !android

package linux

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopRecentUnsupportedLeavesOtherApplicationsHistoryUntouched(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_DATA_HOME", directory)
	path := filepath.Join(directory, "recently-used.xbel")
	before := []byte("<xbel><bookmark href=\"file:///other-app/notes.md\"/></xbel>")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	if err := AddRecentDocument(filepath.Join(directory, "document.md")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("recent result=%v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("unsupported recent operation changed another application's history: %v", err)
	}
}
