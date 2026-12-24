package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vivaui/viva/update/internal/winpayload"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	helperFlag   = "--viva-internal-update-helper"
	helperPrefix = "viva-update-helper-"
	cleanupKey   = "VIVA_UPDATE_FINISHED_HELPER"
)

type helperJob struct {
	Installer, Payload, Version string
	Args                        []string
}

// Run a private copy before application startup. The installed executable
// must be free to move, including when NSIS replaces it. No separate binary
// needs to be built, shipped or signed.
func init() {
	if len(os.Args) == 2 && os.Args[1] == helperFlag {
		self, err := os.Executable()
		if err == nil && isHelper(self) {
			if err := runHelper(self); err != nil {
				// After quit there is no caller to receive a failure.
				if f, e := os.CreateTemp("", "viva-update-error-*.log"); e == nil {
					fmt.Fprintln(f, err)
					f.Close()
				}
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	// Windows locks a running image. Let the relaunched application remove
	// the helper after its two-second startup check finishes.
	if base := os.Getenv(cleanupKey); base != "" {
		os.Unsetenv(cleanupKey)
		if filepath.Base(base) == base && strings.HasPrefix(base, helperPrefix) {
			go removeHelper(filepath.Join(os.TempDir(), base, "helper.exe"))
		}
	}
}

func isHelper(path string) bool {
	dir := filepath.Dir(path)
	return filepath.Base(path) == "helper.exe" && strings.HasPrefix(filepath.Base(dir), helperPrefix) &&
		strings.EqualFold(filepath.Dir(dir), filepath.Clean(os.TempDir()))
}

func removeHelper(path string) {
	for range 100 {
		if err := os.Remove(path); err == nil || os.IsNotExist(err) {
			_ = os.Remove(filepath.Dir(path))
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func startHelper(job helperJob, executable string) (result error) {
	// Keep the copied image away from unrelated DLLs in the temp directory.
	dir, err := os.MkdirTemp("", helperPrefix)
	if err != nil {
		return err
	}
	defer func() {
		if result != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	name := filepath.Join(dir, "helper.exe")
	if err := copyRegularFile(executable, name, 0700); err != nil {
		return err
	}

	// Use private pipes instead of exposing update paths and arguments in
	// the command line. Don't quit until the child holds the parent handle.
	cmd := exec.Command(name, helperFlag)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer ready.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		if err := json.NewEncoder(input).Encode(job); err != nil {
			done <- err
			return
		}
		var response string
		if err := json.NewDecoder(ready).Decode(&response); err != nil {
			done <- err
			return
		}
		if response != "" {
			done <- errors.New(response)
			return
		}
		done <- nil
	}()
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		err = errors.New("update helper did not become ready")
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func runHelper(self string) (result error) {
	ready := false
	defer func() {
		if !ready && result != nil {
			_ = json.NewEncoder(os.Stdout).Encode(result.Error())
		}
	}()
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(os.Getppid()))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(parent)
	// The target is always the actual parent image, never a caller-supplied
	// destination. Only accept a job from the same build.
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(parent, 0, &buf[0], &n); err != nil {
		return err
	}
	exe := windows.UTF16ToString(buf[:n])
	original, err := fileSHA256(exe)
	if err != nil {
		return err
	}
	copyHash, err := fileSHA256(self)
	if err != nil {
		return err
	}
	if original != copyHash {
		return errors.New("update helper does not match parent")
	}
	var job helperJob
	if err := json.NewDecoder(os.Stdin).Decode(&job); err != nil {
		return err
	}
	if (job.Payload == "") == (job.Installer == "") {
		return errors.New("invalid update job")
	}
	if job.Payload != "" {
		if !strings.EqualFold(filepath.Dir(job.Payload), filepath.Clean(os.TempDir())) || !strings.HasPrefix(filepath.Base(job.Payload), "viva-update-payload-") {
			return errors.New("invalid staging directory")
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(""); err != nil {
		return err
	}
	ready = true
	return job.run(exe, self, parent)
}

func (job helperJob) run(exe, self string, parent windows.Handle) error {
	if job.Payload != "" {
		defer os.RemoveAll(job.Payload)
	}
	status, err := windows.WaitForSingleObject(parent, 60000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("waiting for parent: %w", windows.ERROR_TIMEOUT)
	}
	launch := func() error {
		cmd := exec.Command(exe, job.Args...)
		cmd.Env = append(os.Environ(), cleanupKey+"="+filepath.Base(filepath.Dir(self)))
		if err := cmd.Start(); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			return err
		case <-time.After(2 * time.Second):
			return nil
		}
	}
	if job.Installer != "" {
		err := exec.Command(job.Installer, "/S").Run()
		return errors.Join(err, launch())
	}
	dir := filepath.Dir(exe)
	if err := winpayload.Replace(job.Payload, dir, filepath.Base(exe), launch); err != nil {
		return err
	}
	registerVersion(dir, strings.TrimLeft(job.Version, "vV"))
	return nil
}

// Update only existing entries belonging to this installation. Registry
// permissions and missing entries must never undo a successful update.
func registerVersion(dir, version string) {
	if version == "" {
		return
	}
	var size int64
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && strings.HasPrefix(e.Name(), ".viva-update-") {
			return filepath.SkipDir
		}
		if e.Type().IsRegular() {
			info, err := e.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	if err != nil {
		return
	}
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		root, err := registry.OpenKey(hive, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.READ)
		if err != nil {
			continue
		}
		names, _ := root.ReadSubKeyNames(-1)
		for _, name := range names {
			key, err := registry.OpenKey(root, name, registry.QUERY_VALUE|registry.SET_VALUE)
			if err != nil {
				continue
			}
			location, _, err := key.GetStringValue("InstallLocation")
			if err == nil && strings.EqualFold(filepath.Clean(location), filepath.Clean(dir)) {
				_ = key.SetStringValue("DisplayVersion", version)
				_ = key.SetDWordValue("EstimatedSize", uint32((size+1023)/1024))
			}
			key.Close()
		}
		root.Close()
	}
}
