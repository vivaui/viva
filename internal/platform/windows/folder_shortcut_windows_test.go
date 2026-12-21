package windows

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func saveFolderShortcut(t *testing.T, name, target string) {
	t.Helper()
	path, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	dest, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	err = withShellLinkFile(func(link, file uintptr) error {
		if err := hresult(comCall1(link, 20 /* SetPath */, uintptr(unsafe.Pointer(path)))); err != nil {
			return err
		}
		return hresult(comCall2(file, 6 /* Save */, uintptr(unsafe.Pointer(dest)), 1))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDesktopLocalFolderShortcut(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "文件 folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "Folder.LNK")
	saveFolderShortcut(t, link, folder)
	got, ok := LocalFolderShortcut(link)
	if !ok {
		t.Fatal("could not read the folder shortcut")
	}
	assertDesktopFileIdentity(t, got, folder)
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if got, ok := LocalFolderShortcut(link); ok || got != "" {
		t.Fatalf("stale link returned %q, %v", got, ok)
	}
}

func TestDesktopLocalFolderShortcutRejectsFiles(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "fake.lnk")
	if err := os.WriteFile(plain, []byte(dir), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "file.lnk")
	saveFolderShortcut(t, link, plain)
	other := filepath.Join(dir, "wrong.txt")
	saveFolderShortcut(t, other, dir)
	for _, name := range []string{plain, link, other, filepath.Join(dir, "missing.lnk")} {
		if got, ok := LocalFolderShortcut(name); ok || got != "" {
			t.Errorf("%q returned %q, %v", name, got, ok)
		}
	}
}

func TestDesktopLocalFolderShortcutRequiresLocalDrive(t *testing.T) {
	for _, path := range []string{`\\`, `\\server\share\file.lnk`, `\\?\C:\folder`, `\\.\C:\folder`, `1:\folder`, `C:relative`, "relative"} {
		if localShortcutPath(path, true) || localShortcutPath(path, false) {
			t.Errorf("accepted %q", path)
		}
	}
}
