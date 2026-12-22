package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MoveToTrash moves an existing local file or directory to the system's trash,
// from where the user can put it back, as the platform's own file manager does
// when it deletes: the macOS Trash, the Windows Recycle Bin, or the freedesktop
// trash of the user's home on Linux. It never deletes permanently; a platform or
// volume without a trash returns an error wrapping ErrUnsupported and leaves the
// item where it was.
//
// It returns where the item now is when the platform says (macOS and Linux), so
// an application can offer to undo the move, and an empty string otherwise. The
// path must be absolute and contain no NUL; a symbolic link is moved itself, not
// its target. Driver-backed runs record the request (Driver.LastTrashedPath) and
// move nothing. The call touches the disk and can wait for the system, so run it
// away from an interactive window thread.
func MoveToTrash(path string) (string, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return "", fmt.Errorf("app: trash path contains NUL")
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("app: %q is not an absolute path", path)
	}
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	if handled, err := driverMoveToTrash(path); handled {
		return "", err
	}
	return nativeMoveToTrash(path)
}
