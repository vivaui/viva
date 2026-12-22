//go:build darwin && !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSystemQuitDispatchRunsOutsideLockAndCanBeCanceled(t *testing.T) {
	application := &nativeApplication{}
	t.Cleanup(func() { application.SetQuitRequestHandler(nil) })
	application.SetQuitRequestHandler(nil)
	if deliverQuitRequest() {
		t.Fatal("handled an unregistered quit")
	}
	count := 0
	application.SetQuitRequestHandler(func() { count++; application.SetQuitRequestHandler(nil) })
	if !deliverQuitRequest() || count != 1 || deliverQuitRequest() {
		t.Fatal("quit handler lifecycle")
	}
}

// TestNativeQuitFromStatusMenuTrackingEndsLoop guards the force-quit path a
// status item's menu reaches. AppKit runs that menu in a nested tracking loop
// which dequeues and drops application-defined events, so viva_application_quit
// must not depend on one: a Quit chosen from the status menu still has to close
// the windows and end the event loop.
func TestNativeQuitFromStatusMenuTrackingEndsLoop(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "quit-in-status-menu")
	// native.m calls the window blur helper, so the harness compiles it too.
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/quit_in_status_menu.m", "language_font.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native status-menu quit test: %v\n%s", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native status-menu quit: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}

func TestNativeSystemQuitWakesEventLoop(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "system-quit")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/system_quit.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native system quit test: %v\n%s", err, output)
	}
	t.Run("bundled startup", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, testAppBundle(t, executable)).CombinedOutput(); err != nil {
			t.Fatalf("bundled startup: %v\n%s", err, output)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native system quit: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
