//go:build !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The attention request belongs to the system: this compiles the adapter's own
// function with a program that initializes AppKit first, so the bridge reaches
// a real NSApplication instead of a nil one.
func TestNativeAttentionReachesAppKit(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "attention")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/attention.m", "attention_darwin.m",
		"-o", executable, "-framework", "Cocoa")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native attention test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native attention: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
