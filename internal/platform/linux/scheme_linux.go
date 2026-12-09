//go:build linux && !android

package linux

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// schemeLookupTimeout bounds an xdg-mime process; it normally answers at once.
const schemeLookupTimeout = 5 * time.Second

// SchemeHandlerAvailable reports whether an application is registered for a URL
// scheme such as "vscode": the desktop entry xdg-mime names for the scheme's
// x-scheme-handler MIME type. Without xdg-mime the answer is unknown, reported as
// ErrUnsupported.
func SchemeHandlerAvailable(scheme string) (bool, error) {
	entry, err := queryDefaultEntry(scheme)
	if err != nil {
		return false, err
	}
	return entry != "", nil
}

// DefaultSchemeHandler reports the desktop entry xdg-mime routes scheme to and
// whether it starts this program.
func DefaultSchemeHandler(scheme string) (handler string, thisApp bool, err error) {
	entry, err := queryDefaultEntry(scheme)
	if err != nil {
		return "", false, err
	}
	if entry == "" {
		return "", false, nil
	}
	return entry, desktopEntryIsThisApp(entry), nil
}

// ClaimSchemeHandler makes this program's desktop entry the scheme's handler.
func ClaimSchemeHandler(scheme string) error {
	entry, err := ownDesktopEntry()
	if err != nil {
		return err
	}
	return setDefaultEntry(entry, scheme)
}

// ReleaseSchemeHandler puts previous back when it names another application, or
// reports that Linux offers no way to simply clear the handler.
func ReleaseSchemeHandler(scheme, previous string) error {
	if previous != "" && !desktopEntryIsThisApp(previous) {
		return setDefaultEntry(previous, scheme)
	}
	return unsupported("Linux cannot remove a URL scheme handler; set another application as the default")
}

func queryDefaultEntry(scheme string) (string, error) {
	path, err := exec.LookPath("xdg-mime")
	if err != nil {
		return "", unsupported("looking up a URL scheme handler requires xdg-mime")
	}
	ctx, cancel := context.WithTimeout(context.Background(), schemeLookupTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "query", "default", "x-scheme-handler/"+scheme).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(strings.TrimSpace(string(exit.Stderr))) == 0 {
			return "", nil // an unset scheme on some xdg-mime versions exits non-zero with no message
		}
		return "", fmt.Errorf("linux: look up URL scheme handler with xdg-mime: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func setDefaultEntry(entry, scheme string) error {
	path, err := exec.LookPath("xdg-mime")
	if err != nil {
		return unsupported("setting a URL scheme handler requires xdg-mime")
	}
	ctx, cancel := context.WithTimeout(context.Background(), schemeLookupTimeout)
	defer cancel()
	if output, err := exec.CommandContext(ctx, path, "default", entry, "x-scheme-handler/"+scheme).CombinedOutput(); err != nil {
		return fmt.Errorf("linux: set URL scheme handler with xdg-mime: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// ownDesktopEntry names the desktop entry whose Exec starts this program, so a
// claim points the scheme at the entry the package installed.
func ownDesktopEntry() (string, error) {
	want, err := executableName()
	if err != nil {
		return "", err
	}
	for _, dir := range applicationDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".desktop") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			if execMentions(data, want) {
				return name, nil
			}
		}
	}
	return "", unsupported("no desktop entry starts this program; install it from its package so a scheme can point at it")
}

// desktopEntryIsThisApp reports whether the named desktop entry starts this
// program.
func desktopEntryIsThisApp(entry string) bool {
	want, err := executableName()
	if err != nil {
		return false
	}
	for _, dir := range applicationDirs() {
		data, err := os.ReadFile(filepath.Join(dir, entry))
		if err != nil {
			continue
		}
		if execMentions(data, want) {
			return true
		}
	}
	return false
}

func executableName() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Base(exe), nil
}

func execMentions(data []byte, name string) bool {
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Exec=") && strings.Contains(line, name) {
			return true
		}
	}
	return false
}

// applicationDirs are the directories the XDG data directories keep desktop
// entries in.
func applicationDirs() []string {
	var dirs []string
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	dirs = append(dirs, filepath.Join(home, "applications"))
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range strings.Split(dataDirs, ":") {
		if dir != "" {
			dirs = append(dirs, filepath.Join(dir, "applications"))
		}
	}
	return dirs
}
