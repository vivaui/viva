//go:build darwin && !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWebViewEditShortcutsReachFocusedPage(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "web-edit-shortcuts")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "-Wno-nullability-completeness",
		"-framework", "Cocoa", "-framework", "WebKit", "-framework", "QuartzCore", "-framework", "Network",
		"testdata/web_edit_shortcuts.m", "-o", binary)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native web edit shortcuts test: %v\n%s", err, output)
	}
	if output, err := exec.Command(binary).CombinedOutput(); err != nil {
		t.Fatalf("native web edit shortcuts test: %v\n%s", err, output)
	}
}
