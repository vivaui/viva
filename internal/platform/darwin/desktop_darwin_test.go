//go:build darwin && !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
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

func TestDesktopNativeDocumentMinimizeAndDockMenu(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop-document")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror", "-Wno-deprecated-declarations",
		"testdata/desktop_document.m", "window_blur_darwin.m", "-o", path,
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
