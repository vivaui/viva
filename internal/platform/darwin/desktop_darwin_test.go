//go:build darwin && !ios

package darwin

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

func TestDesktopMenuBarAndDockCallbacksStayIndependent(t *testing.T) {
	menuBarActions.Lock()
	oldBar, oldDock := menuBarActions.actions, menuBarActions.dock
	bar, dock := 0, 0
	menuBarActions.actions = map[int32]func(){0: func() { bar++ }}
	menuBarActions.dock = map[int32]func(){-1: func() { dock++ }}
	menuBarActions.Unlock()
	t.Cleanup(func() {
		menuBarActions.Lock()
		menuBarActions.actions, menuBarActions.dock = oldBar, oldDock
		menuBarActions.Unlock()
	})
	vivaMenuAction(0)
	vivaMenuAction(-1)
	menuBarActions.Lock()
	menuBarActions.actions = nil
	menuBarActions.Unlock()
	vivaMenuAction(-1)
	if bar != 1 || dock != 2 {
		t.Fatalf("menu bar callbacks=%d Dock callbacks=%d", bar, dock)
	}
}

func TestDockMenuUpdateIsPostedAsOneEventLoopOperation(t *testing.T) {
	var pending []func()
	installed := false
	posted := runOnMainThread(false, func(fn func()) bool {
		pending = append(pending, fn)
		return true
	}, func() {
		installed = true
	})
	if !posted || installed || len(pending) != 1 {
		t.Fatalf("off-thread update accepted=%v ran inline=%v queued=%d", posted, installed, len(pending))
	}
	pending[0]()
	if !installed {
		t.Fatal("event-loop update did not install the Dock menu")
	}
	installed = false
	accepted := runOnMainThread(false, func(func()) bool { return false }, func() {
		installed = true
	})
	if accepted || installed {
		t.Fatal("Dock menu update was reported accepted after the event loop stopped")
	}
}

func TestPostQueueDrainsAcceptedWorkAndRejectsAfterStop(t *testing.T) {
	var queue applicationPostQueue
	queue.start()
	if queue.postIfLoopActive(func() {}) {
		t.Fatal("event-loop-only operation was accepted during startup")
	}
	ran := 0
	if !queue.post(func() {
		ran++
		if !queue.postIfLoopActive(func() { ran++ }) {
			t.Error("queue rejected a post while draining an active loop")
		}
	}) {
		t.Fatal("running event loop rejected a post")
	}
	if queue.tryStop() {
		t.Fatal("queue stopped while accepted work was pending")
	}
	queue.startLoop()
	queue.pauseAndDrain()
	if ran != 2 {
		t.Fatalf("drained %d accepted posts, want 2", ran)
	}
	if !queue.tryStop() {
		t.Fatal("empty queue did not stop")
	}
	if queue.postIfLoopActive(func() { ran++ }) {
		t.Fatal("stopped event loop accepted a post")
	}
}

func TestNativeLoopDrainsPostsBeforeStopping(t *testing.T) {
	t.Cleanup(startApplicationPosts)
	var ran, nestedAccepted, nestedRan bool
	type result struct {
		runErr    error
		dockErr   error
		recentErr error
	}
	done := make(chan result, 1)
	Post(func() {
		var native *nativeApplication
		wantRecentErr := errors.New("recent-document operation failed")
		recentAccepted := make(chan struct{})
		recentDone := make(chan error, 1)
		runErr := RunApplication(func(application platform.Application) error {
			native = application.(*nativeApplication)
			Post(func() {
				ran = true
				nestedAccepted = PostIfRunning(func() { nestedRan = true })
				go func() {
					recentDone <- postRecentDocument("/document.md", func(fn func()) bool {
						accepted := PostIfRunning(fn)
						if accepted {
							close(recentAccepted)
						}
						return accepted
					}, func(string) error {
						return wantRecentErr
					})
				}()
				select {
				case <-recentAccepted:
				case <-time.After(5 * time.Second):
					t.Error("recent-document call was not accepted during loop shutdown")
				}
			})
			return nil
		})
		done <- result{runErr: runErr, dockErr: native.SetDockMenu(nil), recentErr: <-recentDone}
	})
	select {
	case result := <-done:
		if result.runErr != nil {
			t.Fatalf("run empty native loop: %v", result.runErr)
		}
		if result.dockErr == nil {
			t.Fatal("stopped native loop accepted a Dock menu update")
		}
		if result.recentErr == nil || result.recentErr.Error() != "recent-document operation failed" {
			t.Fatalf("drained recent-document call error = %v", result.recentErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("empty native loop did not drain and stop")
	}
	if !ran || !nestedAccepted || !nestedRan {
		t.Fatalf("loop stopped before draining accepted callbacks: ran=%v nested accepted=%v ran=%v", ran, nestedAccepted, nestedRan)
	}
	if PostIfRunning(func() {}) {
		t.Fatal("stopped native loop accepted a post")
	}
}

func TestRecentDocumentReturnsErrorWhenEventLoopRejectsPost(t *testing.T) {
	ran := false
	err := postRecentDocument("/document.md", func(func()) bool { return false }, func(string) error {
		ran = true
		return nil
	})
	if err == nil {
		t.Fatal("recent document request succeeded after the event loop stopped")
	}
	if ran {
		t.Fatal("rejected recent document request ran")
	}
}

func TestRecentDocumentReturnsAcceptedCallbackError(t *testing.T) {
	want := errors.New("native recent-document failure")
	queued := make(chan func(), 1)
	done := make(chan error, 1)
	go func() {
		done <- postRecentDocument("/document.md", func(fn func()) bool {
			queued <- fn
			return true
		}, func(string) error {
			return want
		})
	}()
	fn := <-queued
	select {
	case err := <-done:
		t.Fatalf("request returned before the event-loop callback: %v", err)
	default:
	}
	fn()
	select {
	case err := <-done:
		if err != want {
			t.Fatalf("recent-document error = %v, want %v", err, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("accepted callback did not complete its waiting request")
	}
}

func TestDockMenuSnapshotOwnsNestedItems(t *testing.T) {
	items := []platform.MenuBarItem{{Title: "File", Items: []platform.MenuBarItem{{Title: "Open"}}}}
	snapshot := cloneMenuBarItems(items)
	items[0].Title = "Changed"
	items[0].Items[0].Title = "Changed"
	if snapshot[0].Title != "File" || snapshot[0].Items[0].Title != "Open" {
		t.Fatalf("Dock menu snapshot changed with caller data: %+v", snapshot)
	}
}

func TestDesktopNativeDocumentMinimizeAndDockMenu(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop-document")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror", "-Wno-deprecated-declarations",
		"testdata/desktop_document.m", "language_font.m", "window_blur_darwin.m", "-o", path,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile desktop native fixture: %v\n%s", err, output)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("desktop native fixture: %v\n%s", err, output)
	}
}

func TestDesktopRecentUsesAFileURLWithoutWritingUserHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop-recent")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror", "-Wno-deprecated-declarations", "testdata/desktop_recent.m", "-o", path, "-framework", "Cocoa")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile recent helper fixture: %v\n%s", err, output)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("recent helper fixture: %v\n%s", err, output)
	}
}
