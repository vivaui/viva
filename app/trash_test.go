package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A driver-backed run records the request and never touches the user's trash.
func TestMoveToTrashUnderADriverMovesNothing(t *testing.T) {
	driver, err := NewDriver(Config{Width: 100, Height: 100}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	item := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(item, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MoveToTrash(item); err != nil {
		t.Fatal(err)
	}
	if got, ok := driver.LastTrashedPath(); !ok || got != item {
		t.Fatalf("LastTrashedPath = %q, %v; want %q", got, ok, item)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatalf("a driver-backed run moved the file: %v", err)
	}
	if _, err := MoveToTrash("relative.txt"); err == nil {
		t.Fatal("a relative path was accepted")
	}
}
