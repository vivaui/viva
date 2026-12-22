//go:build linux && !android

package linux

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// MoveToTrash moves an item into the freedesktop trash
// (https://specifications.freedesktop.org/trash-spec/latest/) and returns where
// it now is. An item on the home volume goes to $XDG_DATA_HOME/Trash; one on
// another volume to that volume's $topdir/.Trash/$uid when the administrator
// prepared it, else $topdir/.Trash-$uid. The info file is written before the
// move, so a file manager can always put it back; nothing is copied across
// volumes, and a volume that cannot take a trash returns ErrUnsupported with
// the item untouched.
func MoveToTrash(path string) (string, error) {
	var item syscall.Stat_t
	if err := syscall.Lstat(path, &item); err != nil {
		return "", &os.PathError{Op: "lstat", Path: path, Err: err}
	}
	trash, top, err := trashFor(path, uint64(item.Dev))
	if err != nil {
		return "", err
	}
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(trash, sub), 0o700); err != nil {
			return "", fmt.Errorf("%w: prepare trash %s: %v", ErrUnsupported, trash, err)
		}
	}
	// The path recorded is absolute for the home trash and relative to the
	// volume's top directory for a volume trash, as the specification asks.
	recorded := path
	if top != "" {
		if rel, err := filepath.Rel(top, path); err == nil {
			recorded = rel
		}
	}
	info := "[Trash Info]\nPath=" + (&url.URL{Path: recorded}).EscapedPath() +
		"\nDeletionDate=" + time.Now().Format("2006-01-02T15:04:05") + "\n"
	name, infoPath, err := claimTrashName(trash, filepath.Base(path), info)
	if err != nil {
		return "", err
	}
	destination := filepath.Join(trash, "files", name)
	if err := os.Rename(path, destination); err != nil {
		os.Remove(infoPath)
		if errors.Is(err, syscall.EXDEV) {
			return "", fmt.Errorf("%w: %s is on another volume than its trash", ErrUnsupported, path)
		}
		return "", err
	}
	return destination, nil
}

// trashFor picks the trash directory for an item on device dev, and the
// volume's top directory when it is not the home trash.
func trashFor(path string, dev uint64) (trash, top string, err error) {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("%w: no home directory for the trash", ErrUnsupported)
		}
		home = filepath.Join(userHome, ".local", "share")
	}
	homeTrash := filepath.Join(home, "Trash")
	if sameDevice(nearestExisting(homeTrash), dev) {
		return homeTrash, "", nil
	}
	top = volumeTop(path, dev)
	uid := strconv.Itoa(os.Getuid())
	// $topdir/.Trash, made by an administrator: a real directory (not a link)
	// with the sticky bit, in which each user has a directory of their own.
	shared := filepath.Join(top, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		return filepath.Join(shared, uid), top, nil
	}
	own := filepath.Join(top, ".Trash-"+uid)
	if info, err := os.Lstat(own); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return "", "", fmt.Errorf("%w: %s is not a trash directory", ErrUnsupported, own)
	}
	return own, top, nil
}

func sameDevice(path string, dev uint64) bool {
	var st syscall.Stat_t
	return syscall.Stat(path, &st) == nil && uint64(st.Dev) == dev
}

// nearestExisting is path or its nearest existing ancestor, whose device the
// trash would be created on.
func nearestExisting(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}

// volumeTop is the outermost directory above path still on device dev: the
// mount point the item lives under.
func volumeTop(path string, dev uint64) string {
	dir := filepath.Dir(path)
	for {
		parent := filepath.Dir(dir)
		if parent == dir || !sameDevice(parent, dev) {
			return dir
		}
		dir = parent
	}
}

// claimTrashName writes the info file under the first free name, "name",
// "name.2", ... (before an extension), creating it exclusively so two
// processes never take the same name.
func claimTrashName(trash, base, info string) (name, infoPath string, err error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem, ext = base, ""
	}
	for i := 1; i < 10000; i++ {
		name = base
		if i > 1 {
			name = stem + "." + strconv.Itoa(i) + ext
		}
		if _, err := os.Lstat(filepath.Join(trash, "files", name)); err == nil {
			continue
		}
		infoPath = filepath.Join(trash, "info", name+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		_, werr := f.WriteString(info)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			os.Remove(infoPath)
			return "", "", errors.Join(werr, cerr)
		}
		return name, infoPath, nil
	}
	return "", "", fmt.Errorf("linux: no free name in the trash for %s", base)
}
