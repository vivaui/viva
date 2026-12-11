//go:build !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A frame the window server could not take (a covered window gets no drawable)
// stays in the renderer; if nothing asks for another paint, the window keeps
// showing the frame before it until the user interacts. The view must draw the
// deferred scene when it becomes visible again, and retry a drawable that never
// comes, while a hidden window keeps neither.
func TestDeferredFrameIsDrawnWhenTheWindowCanShowIt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "deferred-draw")
	command := exec.CommandContext(ctx, "xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/deferred_draw.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native deferred draw test: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(ctx, executable).CombinedOutput(); err != nil {
		t.Fatalf("native deferred draw: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
