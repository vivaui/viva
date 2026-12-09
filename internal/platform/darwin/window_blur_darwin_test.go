package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The blur API is private to the window server. This proves the symbols this
// build resolves are there on the macOS running the test; the visible blur
// still needs a composited window.
func TestWindowBlurSymbolsAreAvailable(t *testing.T) {
	if !windowBlurAvailable() {
		t.Skip("this macOS release has no window-server background blur")
	}
}

// A fully clear window background disables AppKit's rounded corner mask, so the
// window server's blur fills the square corners. The blur path swaps in a
// near-transparent background while it is on and restores the clear one at zero.
func TestWindowBlurKeepsRoundedCornerMaskClipping(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "window-blur")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/window_blur.m", "window_blur_darwin.m",
		"-o", executable, "-framework", "Cocoa")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native window blur test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native window blur: %v\n%s", err, output)
	}
}
