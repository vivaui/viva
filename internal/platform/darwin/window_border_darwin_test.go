//go:build darwin && !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNativeWindowBorderUsesTheRequestedColorAndVisibility(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "window-border")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/window_border.m", "window_border_darwin.m",
		"-o", executable, "-framework", "Cocoa", "-framework", "QuartzCore")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native window border test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native window border: %v\n%s", err, output)
	}
}
