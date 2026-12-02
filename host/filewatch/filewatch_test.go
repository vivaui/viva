package filewatch_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/vivaui/viva/app"
	hostfw "github.com/vivaui/viva/host/filewatch"
)

func TestUseOpenerDrivesWatchDirectoryAndWatchTree(t *testing.T) {
	var (
		gotDir   string
		gotTree  bool
		gotSink  hostfw.Sink
		closed   int
		gotSkips []string
	)
	release := hostfw.UseOpener(func(dir string, tree bool, skip func(string) bool, sink hostfw.Sink) (func(), error) {
		gotDir = dir
		gotTree = tree
		gotSink = sink
		if skip != nil && skip(".git") {
			gotSkips = append(gotSkips, ".git")
		}
		return func() { closed++ }, nil
	})
	t.Cleanup(release)

	wakes := 0
	w, err := app.WatchDirectory("/sandbox/docs", func() { wakes++ })
	if err != nil {
		t.Fatalf("WatchDirectory: %v", err)
	}
	if gotDir != "/sandbox/docs" || gotTree {
		t.Fatalf("WatchDirectory args = (%q, tree=%v)", gotDir, gotTree)
	}
	gotSink.Post("a.txt")
	gotSink.Post("a.txt") // deduplicated
	gotSink.Post("b.txt")
	if wakes != 1 {
		t.Fatalf("wakes = %d, want 1", wakes)
	}
	changes := w.Changes(nil)
	if changes.Resync || !slices.Equal(changes.Names, []string{"a.txt", "b.txt"}) {
		t.Fatalf("changes = %+v, want [a.txt b.txt]", changes)
	}
	gotSink.Resync()
	if wakes != 2 {
		t.Fatalf("wakes after resync = %d, want 2", wakes)
	}
	if changes := w.Changes(nil); !changes.Resync || len(changes.Names) != 0 {
		t.Fatalf("resync changes = %+v", changes)
	}
	w.Close()
	w.Close()
	if closed != 1 {
		t.Fatalf("close count = %d, want 1", closed)
	}

	// WatchTree enforces skip filtering and translates ErrTooLarge.
	treeWakes := 0
	tw, err := app.WatchTree("/sandbox/tree", func(name string) bool { return name == ".git" }, func() { treeWakes++ })
	if err != nil {
		t.Fatalf("WatchTree: %v", err)
	}
	if gotDir != "/sandbox/tree" || !gotTree || !slices.Equal(gotSkips, []string{".git"}) {
		t.Fatalf("WatchTree args = (%q, tree=%v, skips=%v)", gotDir, gotTree, gotSkips)
	}
	gotSink.Post(".git/HEAD")
	gotSink.Post("src/main.go")
	if treeWakes != 1 {
		t.Fatalf("treeWakes = %d, want 1", treeWakes)
	}
	if changes := tw.Changes(nil); !slices.Equal(changes.Names, []string{"src/main.go"}) {
		t.Fatalf("tree changes = %+v, want [src/main.go]", changes)
	}
	tw.Close()

	// Older release must not clear a newer registration; error translation works.
	release2 := hostfw.UseOpener(func(string, bool, func(string) bool, hostfw.Sink) (func(), error) {
		return nil, hostfw.ErrTooLarge
	})
	t.Cleanup(release2)
	release()
	release()
	if _, err := app.WatchTree("/big", nil, func() {}); !errors.Is(err, app.ErrWatchTooLarge) {
		t.Fatalf("WatchTree err = %v, want ErrWatchTooLarge", err)
	}
}
