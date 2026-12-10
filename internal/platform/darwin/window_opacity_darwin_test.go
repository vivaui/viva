//go:build !ios

package darwin

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNativeWindowOpacityPreservesBackgroundRedraw(t *testing.T) {
	executable := compileWindowOpacityFixture(t)
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native window opacity: %v\n%s", err, output)
	}
}

func BenchmarkNativeWindowOpacity(b *testing.B) {
	executable := compileWindowOpacityFixture(b)
	b.ResetTimer()
	for b.Loop() {
		output, err := exec.Command(executable, "--benchmark").CombinedOutput()
		if err != nil {
			b.Fatalf("native window opacity benchmark: %v\n%s", err, output)
		}
		fields := strings.Fields(string(output))
		if len(fields) < 2 || fields[1] != "ns/query" {
			b.Fatalf("missing native opacity timing: %s", output)
		}
		elapsed, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			b.Fatalf("parse native opacity timing: %v\n%s", err, output)
		}
		b.ReportMetric(elapsed, "ns/query")
	}
}

func compileWindowOpacityFixture(t testing.TB) string {
	t.Helper()
	executable := filepath.Join(t.TempDir(), "window-opacity")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/window_opacity.m", "window_blur_darwin.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native window opacity fixture: %v\n%s", err, output)
	}
	return executable
}
