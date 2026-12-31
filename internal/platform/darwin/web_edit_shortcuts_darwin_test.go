package darwin

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWebViewEditShortcutsReachFocusedPage(t *testing.T) {
	runWebFixture(t, "web_edit_shortcuts")
}

func TestWebViewFileInput(t *testing.T) {
	runWebFixture(t, "web_file_input")
}

func TestWebViewInspectorViewport(t *testing.T) {
	runWebFixture(t, "web_inspector_viewport")
}

func TestWebViewRoundedCut(t *testing.T) {
	runWebFixture(t, "web_rounded_cut")
}

func runWebFixture(t *testing.T, name string) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), name)
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "-Wno-nullability-completeness",
		"-framework", "Cocoa", "-framework", "WebKit", "-framework", "QuartzCore", "-framework", "Network",
		"testdata/"+name+".m", "-o", binary)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile %s: %v\n%s", name, err, output)
	}
	if output, err := exec.Command(binary).CombinedOutput(); err != nil {
		t.Fatalf("run %s: %v\n%s", name, err, output)
	}
}
