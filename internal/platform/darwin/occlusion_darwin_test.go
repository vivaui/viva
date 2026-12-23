//go:build !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A window that another window wholly covers is still on the active space and
// still visible, so a screen share, remote desktop or recorder still captures
// it and it must keep painting. Only hiding, minimizing or leaving its space
// stops it. Before this, macOS treated a covered window as invisible and
// stopped painting, so a remote session on a covered screen froze on a stale
// frame (t8y2/motty#2425).
func TestCoveredWindowKeepsPainting(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "occlusion-covered")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/occlusion_covered.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native occlusion test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native occlusion test: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}

// A covered window keeps painting and retrying a deferred frame, but it must
// not ask the layer for a drawable when all of the layer's drawables are still
// in flight: -nextDrawable blocks the window thread (and its input) for up to a
// second when the window server is not giving the covered window drawables.
func TestCoveredWindowPaintsWithoutBlockingOnDrawable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "covered-paint")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/covered_paint.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native covered paint test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native covered paint test: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
