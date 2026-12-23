//go:build darwin && !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Rapid scrolling submits partial rectangle updates while earlier Metal command
// buffers are still reading the active shared MTLBuffer. This compiles the
// renderer directly and checks that partial updates switch to an idle pooled
// buffer instead of overwriting an in-flight buffer in place.
func TestNativeRectangleBufferInFlightSync(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "rectangle-buffer")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/rectangle_buffer.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native rectangle buffer test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native rectangle buffer: %v\n%s", err, output)
	} else if len(output) > 0 {
		t.Logf("%s", output)
	}
}
