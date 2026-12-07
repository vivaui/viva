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

func TestNativeSystemQuitWakesEventLoop(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "system-quit")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/system_quit.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native system quit test: %v\n%s", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native system quit: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
