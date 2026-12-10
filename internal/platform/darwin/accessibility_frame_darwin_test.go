//go:build !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// An accessibility frame is what a client places the element by. The window
// managers that move a window over the accessibility API read it right after
// the move, so it has to be screen coordinates and follow the window even when
// the application has not painted again. The window is never ordered front, so
// the test opens nothing on screen.
func TestAccessibilityFramesAreScreenCoordinates(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "accessibility-frame")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/accessibility_frame.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native accessibility frame test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native accessibility frame test: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
