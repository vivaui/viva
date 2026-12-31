//go:build windows

package winpkg

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

const (
	probeEnvMode     = "WINPKG_ISAPPRUNNING_PROBE"
	probeExeName     = "winpkg-isapprunning-probe.exe"
	daclSecurityInfo = 0x00000004
)

func TestIsAppRunningProbeHelper(t *testing.T) {
	mode := os.Getenv(probeEnvMode)
	if mode == "" {
		return
	}
	if mode == "deny" {
		if err := denyCurrentProcessAccess(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	fmt.Println("READY")
	_, _ = io.ReadAll(os.Stdin)
	os.Exit(0)
}

func denyCurrentProcessAccess() error {
	advapi32 := syscall.NewLazyDLL("advapi32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	convert := advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	setSecurity := advapi32.NewProc("SetKernelObjectSecurity")
	localFree := kernel32.NewProc("LocalFree")
	getCurrentProcess := kernel32.NewProc("GetCurrentProcess")

	sddl, err := syscall.UTF16PtrFromString("D:P")
	if err != nil {
		return err
	}
	var sd uintptr
	if r, _, callErr := convert.Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&sd)), 0); r == 0 {
		return fmt.Errorf("ConvertStringSecurityDescriptorToSecurityDescriptorW: %w", callErr)
	}
	defer localFree.Call(sd)

	self, _, _ := getCurrentProcess.Call()
	if r, _, callErr := setSecurity.Call(self, daclSecurityInfo, sd); r == 0 {
		return fmt.Errorf("SetKernelObjectSecurity: %w", callErr)
	}
	return nil
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func startProbe(t *testing.T, exe, mode string) func() {
	t.Helper()
	cmd := exec.Command(exe, "-test.run=^TestIsAppRunningProbeHelper$")
	cmd.Env = append(os.Environ(), probeEnvMode+"="+mode)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(stdout, buf); err != nil || string(buf) != "READY" {
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("probe did not become ready: %q (%v)", buf, err)
	}
	return func() {
		_ = stdin.Close()
		_ = stdout.Close()
		_ = cmd.Wait()
	}
}

func extractMacroFunction(t *testing.T, generated, name string) string {
	t.Helper()
	start := strings.Index(generated, "Function "+name+"\n")
	if start < 0 {
		t.Fatalf("generated script lacks Function %s", name)
	}
	rest := generated[start:]
	end := strings.Index(rest, "FunctionEnd")
	if end < 0 {
		t.Fatalf("Function %s has no FunctionEnd", name)
	}
	return strings.ReplaceAll(rest[:end+len("FunctionEnd")], "${un}", "")
}

func runGeneratedIsAppRunning(t *testing.T, makensis, fnBody, instDir string) string {
	t.Helper()
	tmp := t.TempDir()
	outExe := filepath.Join(tmp, "check.exe")
	outFile := filepath.Join(tmp, "result.txt")
	scriptPath := filepath.Join(tmp, "check.nsi")
	nsi := fmt.Sprintf(`Unicode true
Name "Probe"
OutFile "%s"
RequestExecutionLevel user
SilentInstall silent
InstallDir "%s"
!include "LogicLib.nsh"
!define APP_EXE "%s"
%s
Section "Main"
  Call IsAppRunning
  FileOpen $9 "%s" w
  FileWrite $9 "$0"
  FileClose $9
SectionEnd
`, outExe, instDir, probeExeName, fnBody, outFile)
	if err := os.WriteFile(scriptPath, []byte(nsi), 0o600); err != nil {
		t.Fatal(err)
	}
	compile := exec.Command(makensis, "-INPUTCHARSET", "UTF8", "-NOCD", "-V2", scriptPath)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("makensis failed: %v\n%s", err, out)
	}
	if out, err := exec.Command(outExe).CombinedOutput(); err != nil {
		t.Fatalf("probe executable failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(got))
}

func TestIsAppRunningRestartManagerFallback(t *testing.T) {
	makensis, err := Find()
	if err != nil {
		t.Skipf("makensis unavailable: %v", err)
	}

	s := sample()
	s.Executable = probeExeName
	fnBody := extractMacroFunction(t, generate(t, s), "${un}IsAppRunning")

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	deniedDir := t.TempDir()
	otherDir := t.TempDir()
	deniedExe := filepath.Join(deniedDir, probeExeName)
	otherExe := filepath.Join(otherDir, probeExeName)
	copyFile(t, self, deniedExe)
	copyFile(t, self, otherExe)

	stopDenied := startProbe(t, deniedExe, "deny")
	defer stopDenied()

	if got := runGeneratedIsAppRunning(t, makensis, fnBody, deniedDir); got != "2" {
		t.Fatalf("protected running copy with unverifiable identity: IsAppRunning = %q, want \"2\"", got)
	}
	if got := runGeneratedIsAppRunning(t, makensis, fnBody, otherDir); got != "0" {
		t.Fatalf("unrelated directory while protected copy runs elsewhere: IsAppRunning = %q, want \"0\"", got)
	}

	// An unrelated process holding the idle executable open must not be
	// reported as the target app running (which would trigger force shutdown).
	holder, err := os.Open(otherExe)
	if err != nil {
		t.Fatal(err)
	}
	if got := runGeneratedIsAppRunning(t, makensis, fnBody, otherDir); got != "0" {
		_ = holder.Close()
		t.Fatalf("idle executable held open by unrelated process: IsAppRunning = %q, want \"0\"", got)
	}
	defer holder.Close()

	stopOther := startProbe(t, otherExe, "normal")
	defer stopOther()

	if got := runGeneratedIsAppRunning(t, makensis, fnBody, otherDir); got != "1" {
		t.Fatalf("normal running copy while unrelated process holds it open and protected copy runs elsewhere: IsAppRunning = %q, want \"1\"", got)
	}
}
