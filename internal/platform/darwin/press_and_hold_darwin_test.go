//go:build darwin && !ios

package darwin

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Viva routes a terminal's printable keys through the native text system for
// input methods and dead keys. The macOS Press and Hold accent menu would then
// swallow held letters instead of repeating them, so the runtime registers
// ApplePressAndHoldEnabled off at startup, as Terminal.app does. A preference
// the user set explicitly still wins.
func TestNativePressAndHoldDefault(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "press-and-hold")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/press_and_hold.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native press-and-hold test: %v\n%s", err, output)
	}
	run := func(name string, args ...string) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if output, err := exec.CommandContext(ctx, executable, args...).CombinedOutput(); err != nil {
				t.Fatalf("native press-and-hold test: %v\n%s", err, output)
			} else {
				t.Logf("%s", output)
			}
		})
	}
	run("default")
	run("user override", "-ApplePressAndHoldEnabled", "YES")
}
