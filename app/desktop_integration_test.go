//go:build darwin || windows || linux

package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
)

type desktopTestControl struct {
	fakeWindow
	minimizes int
	document  DocumentIdentity
}

func (control *desktopTestControl) Minimize() error { control.minimizes++; return nil }
func (control *desktopTestControl) SetDocumentIdentity(value DocumentIdentity) error {
	control.document = value
	return nil
}

func TestDesktopMinimizeDoesNotHideCloseOrInventNativeState(t *testing.T) {
	control := &desktopTestControl{}
	window := &Window{control: control}
	if err := window.Minimize(); err != nil || control.minimizes != 1 {
		t.Fatalf("minimize calls=%d err=%v", control.minimizes, err)
	}
	if window.Hidden() || window.Closed() || window.Minimized() {
		t.Fatal("a requested minimize changed visibility/lifetime before the platform reported it")
	}
	window.closed.Store(true)
	if err := window.Minimize(); err == nil || control.minimizes != 1 {
		t.Fatalf("closed window accepted minimize: %v", err)
	}
	unsupported := &Window{control: &fakeWindow{}}
	if err := unsupported.Minimize(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported minimize=%v", err)
	}
}

func TestDesktopDocumentIdentityTracksSaveAsAndClearsUntitled(t *testing.T) {
	control := &desktopTestControl{}
	window := &Window{control: control}
	for _, identity := range []DocumentIdentity{
		{Path: filepath.Join(t.TempDir(), "中文 ' notes.md"), Edited: true},
		{Path: filepath.Join(t.TempDir(), "saved.md")},
		{Edited: true},
	} {
		if err := window.SetDocumentIdentity(identity); err != nil || control.document != identity {
			t.Fatalf("document=%+v want=%+v err=%v", control.document, identity, err)
		}
	}
	for _, path := range []string{"relative.md", "bad\x00.md", "bad\xff.md"} {
		if err := window.SetDocumentIdentity(DocumentIdentity{Path: path}); err == nil {
			t.Fatalf("accepted invalid identity %q", path)
		}
	}
	unsupported := &Window{control: &fakeWindow{}}
	if err := unsupported.SetDocumentIdentity(DocumentIdentity{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported document identity=%v", err)
	}
}

type desktopTestHost struct {
	fakeHost
	dock []MenuBarItem
	jump JumpList
}

func (host *desktopTestHost) SetDockMenu(items []MenuBarItem) error { host.dock = items; return nil }
func (host *desktopTestHost) SetJumpList(value JumpList) error      { host.jump = value; return nil }

func TestDesktopDockNewWindowRunsWithoutAnActiveWindow(t *testing.T) {
	host := &desktopTestHost{}
	application := &Application{host: host}
	selected := 0
	items := []MenuBarItem{{Title: "New Window", OnSelect: func() gfx.EventResult { selected++; return gfx.EventResult{} }}}
	if err := application.SetDockMenu(items); err != nil {
		t.Fatal(err)
	}
	items[0].Title = "changed"
	host.dock[0].OnSelect()
	if host.dock[0].Title != "New Window" || selected != 1 {
		t.Fatalf("dock menu=%+v selected=%d", host.dock, selected)
	}
	if err := (&Application{host: &fakeHost{}}).SetDockMenu(nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported dock menu=%v", err)
	}
}

func TestDesktopJumpListPreservesArgumentBoundariesAndOwnership(t *testing.T) {
	host := &desktopTestHost{}
	application := &Application{host: host}
	list := JumpList{Recent: true, Tasks: []JumpListTask{{Title: "New Window", Arguments: []string{"--new-window", "中文 ' spaced.md", ""}}}}
	if err := application.SetJumpList(list); err != nil {
		t.Fatal(err)
	}
	list.Tasks[0].Arguments[1] = "changed"
	if got := host.jump.Tasks[0].Arguments; len(got) != 3 || got[1] != "中文 ' spaced.md" || got[2] != "" || !host.jump.Recent {
		t.Fatalf("jump list arguments=%q", got)
	}
	for _, bad := range []JumpList{
		{Tasks: []JumpListTask{{Title: ""}}},
		{Tasks: []JumpListTask{{Title: "Task without launch arguments"}}},
		{Tasks: []JumpListTask{{Title: "bad\x00title"}}},
		{Tasks: []JumpListTask{{Title: "New Window", Arguments: []string{"bad\x00arg"}}}},
	} {
		if err := application.SetJumpList(bad); err == nil {
			t.Fatalf("invalid jump list accepted: %+v", bad)
		}
	}
	if err := (&Application{host: &fakeHost{}}).SetJumpList(JumpList{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported jump list=%v", err)
	}
}

func TestDesktopRecentDocumentDriverRecordsWithoutSystemWrites(t *testing.T) {
	driver, err := NewDriver(Config{Width: 100, Height: 100}, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "中文 ' notes.md")
	if err := os.WriteFile(path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := AddRecentDocument(path); err != nil {
		t.Fatal(err)
	}
	if got, ok := driver.LastRecentDocument(); !ok || got != path {
		t.Fatalf("recent=%q ok=%t", got, ok)
	}
	if err := AddRecentDocument("relative.md"); err == nil {
		t.Fatal("relative recent document accepted")
	}
	driver.Close()
	if err := AddRecentDocument(path); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("late headless request could escape to the real OS: %v", err)
	}
}
