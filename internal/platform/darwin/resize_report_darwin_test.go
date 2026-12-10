//go:build !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A window manager animates a geometry change in many steps. Relaying every step
// to the application made it lay out and draw for sizes the window never stops
// at, and each draw took a drawable from the layer; a blocked drawable then held
// the main thread. The report belongs to the run loop, once, and only a live
// resize (whose frame has to land in the transaction that changes the bounds) is
// reported inside the layout pass.
func TestResizeReportsOncePerRunLoopTurn(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "resize-report")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/resize_report.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native resize report test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native resize report: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
