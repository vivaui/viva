package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appimageTestRuntime is a minimal 64-bit little-endian ELF with one section
// header at the end, enough for the runtime check. It is not runnable.
func appimageTestRuntime(machine uint16) []byte {
	runtime := make([]byte, 128)
	copy(runtime, "\x7fELF")
	runtime[4] = 2
	runtime[5] = 1
	runtime[6] = 1
	binary.LittleEndian.PutUint16(runtime[16:], 3)
	binary.LittleEndian.PutUint16(runtime[18:], machine)
	binary.LittleEndian.PutUint32(runtime[20:], 1)
	binary.LittleEndian.PutUint64(runtime[40:], 64)
	binary.LittleEndian.PutUint16(runtime[52:], 64)
	binary.LittleEndian.PutUint16(runtime[58:], 64)
	binary.LittleEndian.PutUint16(runtime[60:], 1)
	return runtime
}

func writeTestRuntime(t *testing.T, machine uint16) (string, []byte) {
	t.Helper()
	runtime := appimageTestRuntime(machine)
	path := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(path, runtime, 0o755); err != nil {
		t.Fatal(err)
	}
	return path, runtime
}

func TestPackageLinuxMakesAnAppImage(t *testing.T) {
	dir := packageLinuxFixture(t, linuxTOML, 512)
	runtimePath, runtime := writeTestRuntime(t, 62)
	output, err := runLinuxPackage(t, dir, "--format", "appimage", "--appimage-runtime", runtimePath)
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	for _, want := range []string{"  appimage ", "fixture-notes-2.0.1-linux-amd64.AppImage", "  signing  none"} {
		if !strings.Contains(output, want) {
			t.Errorf("the report lacks %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "  tar.gz") || strings.Contains(output, "  deb ") {
		t.Errorf("a format was reported without being asked for:\n%s", output)
	}
	path := filepath.Join(dir, "build", "fixture-notes-2.0.1-linux-amd64.AppImage")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %o, want 644", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, runtime) {
		t.Fatal("the AppImage does not start with the runtime")
	}
	if got := data[len(runtime) : len(runtime)+4]; string(got) != "hsqs" {
		t.Errorf("SquashFS magic at %x, want hsqs", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "build")); len(entries) != 1 {
		t.Errorf("build/ holds %d entries, want only the AppImage", len(entries))
	}
}

func TestPackageLinuxAppImageWithOtherFormatsIsReproducible(t *testing.T) {
	dir := packageLinuxFixture(t, linuxTOML, 256)
	runtimePath, _ := writeTestRuntime(t, 62)
	pack := func() []byte {
		output, err := runLinuxPackage(t, dir, "--format", "tar.gz,appimage", "--appimage-runtime", runtimePath)
		if err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		if !strings.Contains(output, "  tar.gz   ") || !strings.Contains(output, "  appimage ") {
			t.Errorf("the report:\n%s", output)
		}
		data, err := os.ReadFile(filepath.Join(dir, "build", "fixture-notes-2.0.1-linux-amd64.AppImage"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if first, second := pack(), pack(); !bytes.Equal(first, second) {
		t.Error("the AppImage differs between builds")
	}
}

func TestPackageLinuxMakesAnArm64AppImage(t *testing.T) {
	dir := packageLinuxFixture(t, linuxTOML, 256)
	runtimePath, _ := writeTestRuntime(t, 183)
	var output bytes.Buffer
	err := runCLI([]string{"package", "-C", dir, "--target", "linux", "--arch", "arm64",
		"--format", "appimage", "--appimage-runtime", runtimePath}, &output, io.Discard)
	if err != nil {
		t.Fatalf("%v\n%s", err, output.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "fixture-notes-2.0.1-linux-arm64.AppImage")); err != nil {
		t.Error(err)
	}
}

func TestPackageLinuxAppImageFailures(t *testing.T) {
	runtimePath, _ := writeTestRuntime(t, 62)
	arm64Path, _ := writeTestRuntime(t, 183)
	noIcon := strings.Replace(linuxTOML, "icon = \"icon.png\"\n", "", 1)
	for _, test := range []struct {
		name, toml string
		iconSize   int
		arguments  []string
		want       string
	}{
		{"missing runtime flag", linuxTOML, 256, []string{"--format", "appimage"}, "--appimage-runtime"},
		{"missing runtime file", linuxTOML, 256, []string{"--format", "appimage", "--appimage-runtime", filepath.Join(t.TempDir(), "absent")}, "reading the AppImage runtime"},
		{"wrong architecture runtime", linuxTOML, 256, []string{"--format", "appimage", "--appimage-runtime", arm64Path}, "ELF machine"},
		{"loong64", linuxTOML, 256, []string{"--arch", "loong64", "--format", "appimage", "--appimage-runtime", runtimePath}, "loong64"},
		{"missing icon", noIcon, 0, []string{"--format", "appimage", "--appimage-runtime", runtimePath}, "application icon"},
	} {
		dir := packageLinuxFixture(t, test.toml, test.iconSize)
		_, err := runLinuxPackage(t, dir, test.arguments...)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want it to mention %q", test.name, err, test.want)
		}
		if entries, _ := os.ReadDir(filepath.Join(dir, "build")); len(entries) != 0 {
			t.Errorf("%s: left %d files in build/", test.name, len(entries))
		}
	}
}
