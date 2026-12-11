//go:build !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A window reports its content size and display scale to the application: once
// when it opens, before its first draw, and again whenever the size or the
// display scale changes. The application rounds cells, icons and strokes to
// whole device pixels of that scale; without it a terminal cell is a fraction of
// a device pixel wide and the background under a cell-filling glyph rounds to a
// different pixel than the glyph (#2032).
func TestWindowReportsItsDisplayScale(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "resize-scale")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/resize_scale.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native resize scale test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native resize scale: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
