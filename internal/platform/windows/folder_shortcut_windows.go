package windows

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var iidPersistFile = guid{0x0000010b, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

// LocalFolderShortcut reads the stored path only. Resolve could search for
// a moved target or contact a network share.
func LocalFolderShortcut(path string) (string, bool) {
	if !strings.EqualFold(filepath.Ext(path), ".lnk") {
		return "", false
	}
	path = filepath.Clean(path)
	if !localShortcutPath(path, false) {
		return "", false
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	var target string
	err = withShellLinkFile(func(link, file uintptr) error {
		if err := hresult(comCall2(file, 5 /* Load */, uintptr(unsafe.Pointer(name)), 0 /* STGM_READ */)); err != nil {
			return err
		}
		var raw [32768]uint16
		status := comCall4(link, 3 /* GetPath */, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), 0, 4 /* SLGP_RAWPATH */)
		if status == 0 { // S_FALSE means no file-system path.
			target = filepath.Clean(syscall.UTF16ToString(raw[:]))
		}
		return hresult(status)
	})
	if err != nil || !localShortcutPath(target, true) {
		return "", false
	}
	return target, true
}

// Check the drive before touching the file system, then each component
// before descending into it. A junction in a local path can lead to a share.
func localShortcutPath(path string, directory bool) bool {
	if len(path) < 3 || path[1] != ':' || path[2] != filepath.Separator || !utf8.ValidString(path) {
		return false
	}
	if c := path[0]; !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
		return false
	}
	root, err := syscall.UTF16PtrFromString(path[:3])
	if err != nil {
		return false
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK, windows.DRIVE_CDROM:
	default:
		return false
	}
	for end := 3; end <= len(path); end++ {
		if end != len(path) && path[end] != filepath.Separator {
			continue
		}
		part, err := syscall.UTF16PtrFromString(path[:end])
		if err != nil {
			return false
		}
		attr, err := windows.GetFileAttributes(part)
		if err != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
		if end == len(path) {
			return (attr&windows.FILE_ATTRIBUTE_DIRECTORY != 0) == directory
		}
	}
	return false
}

func withShellLinkFile(use func(link, file uintptr) error) error {
	return withSTA(func() error {
		link, err := createShellLink()
		if err != nil {
			return err
		}
		defer release(&link)
		var file uintptr
		if err := hresult(comCall2(link, 0 /* QueryInterface */, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file)))); err != nil {
			return err
		}
		defer release(&file)
		return use(link, file)
	})
}
