package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestWindowBorderNeedsAnExplicitColor(t *testing.T) {
	state := &runState{customTitlebar: true}
	if _, visible := state.windowBorder(); visible {
		t.Fatal("a window that names no border color must draw none")
	}
	color := platform.Color{Red: 0.2, Green: 0.4, Blue: 0.6, Alpha: 1}
	state.windowBorderColor = func() platform.Color { return color }
	if got, visible := state.windowBorder(); !visible || got != color {
		t.Fatalf("window border = %v, visible %v; want %v, visible", got, visible, color)
	}
	state.windowChrome = &platform.WindowChrome{HideBorder: true}
	if _, visible := state.windowBorder(); visible {
		t.Fatal("the inner stroke remained visible with HideBorder")
	}
	state.windowChrome.HideBorder = false
	if got, visible := state.windowBorder(); !visible || got != color {
		t.Fatal("the inner stroke did not return")
	}
	state.fullscreen = true
	if _, visible := state.windowBorder(); visible {
		t.Fatal("a fullscreen window must draw no border")
	}
}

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
