package windows

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestFileDialogInitialDirectory(t *testing.T) {
	directory := t.TempDir()
	err := withSTA(func() error {
		dialog, err := createFileDialog(&openDialogClass, &openDialogInterface)
		if err != nil {
			return err
		}
		defer release(&dialog)
		if err := setFileDialogDirectory(dialog, directory); err != nil {
			return err
		}
		var item uintptr
		if err := hresult(comCall1(dialog, 13, uintptr(unsafe.Pointer(&item)))); err != nil {
			return err
		}
		defer release(&item)
		got, err := shellItemPath(item)
		if err != nil {
			return err
		}
		// The temporary directory may be named in its 8.3 short form (RUNNER~1) while
		// the shell reports the long one: they are the same folder when the file
		// system says so, whatever the spelling.
		gotInfo, err := os.Stat(got)
		if err != nil {
			return err
		}
		wantInfo, err := os.Stat(directory)
		if err != nil {
			return err
		}
		if !os.SameFile(gotInfo, wantInfo) {
			return fmt.Errorf("dialog folder = %q; want %q", got, directory)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFileDialogInitialDirectoryFallsBackToExistingAncestor(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "gone", "deeper")
	err := withSTA(func() error {
		dialog, err := createFileDialog(&openDialogClass, &openDialogInterface)
		if err != nil {
			return err
		}
		defer release(&dialog)
		if err := setFileDialogDirectory(dialog, missing); err != nil {
			return fmt.Errorf("missing initial directory failed the pick: %w", err)
		}
		var item uintptr
		if err := hresult(comCall1(dialog, 13, uintptr(unsafe.Pointer(&item)))); err != nil {
			return fmt.Errorf("dialog has no folder: %w", err)
		}
		defer release(&item)
		got, err := shellItemPath(item)
		if err != nil {
			return err
		}
		gotInfo, err := os.Stat(got)
		if err != nil {
			return err
		}
		wantInfo, err := os.Stat(base)
		if err != nil {
			return err
		}
		if !os.SameFile(gotInfo, wantInfo) {
			return fmt.Errorf("dialog folder = %q; want nearest existing ancestor %q", got, base)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFileDialogSkipsFileInitialDirectory(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := withSTA(func() error {
		dialog, err := createFileDialog(&openDialogClass, &openDialogInterface)
		if err != nil {
			return err
		}
		defer release(&dialog)
		if err := setFileDialogDirectory(dialog, file); err != nil {
			return err
		}
		var item uintptr
		if err := hresult(comCall1(dialog, 13, uintptr(unsafe.Pointer(&item)))); err != nil {
			return err
		}
		defer release(&item)
		got, err := shellItemPath(item)
		if err != nil {
			return err
		}
		wantInfo, err := os.Stat(base)
		if err != nil {
			return err
		}
		if info, err := os.Stat(got); err != nil || !os.SameFile(info, wantInfo) {
			return fmt.Errorf("dialog folder = %q; want containing folder %q (err %v)", got, base, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFileDialogIgnoresUnresolvableInitialDirectory(t *testing.T) {
	var missingDrive string
	for letter := 'Q'; letter <= 'Z'; letter++ {
		root := string(letter) + `:\`
		if _, err := os.Stat(root); err != nil {
			missingDrive = root
			break
		}
	}
	if missingDrive == "" {
		t.Skip("every drive letter is in use")
	}
	err := withSTA(func() error {
		dialog, err := createFileDialog(&openDialogClass, &openDialogInterface)
		if err != nil {
			return err
		}
		defer release(&dialog)
		if err := setFileDialogDirectory(dialog, filepath.Join(missingDrive, "folder")); err != nil {
			return fmt.Errorf("unresolvable initial directory failed the pick: %w", err)
		}
		// The dialog is still usable: its options can be read back.
		var flags uint32
		if err := hresult(comCall1(dialog, 10, uintptr(unsafe.Pointer(&flags)))); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDirectoryDialogSelectionMode(t *testing.T) {
	for _, multiple := range []bool{false, true} {
		err := withSTA(func() error {
			dialog, err := createFileDialog(&openDialogClass, &openDialogInterface)
			if err != nil {
				return err
			}
			defer release(&dialog)
			if err := configureDirectoryDialog(dialog, OpenDirectoryOptions{}, multiple); err != nil {
				return err
			}
			var flags uint32
			if err := hresult(comCall1(dialog, 10, uintptr(unsafe.Pointer(&flags)))); err != nil {
				return err
			}
			if flags&pickFolders == 0 || (flags&allowMultiSelect != 0) != multiple {
				return fmt.Errorf("directory dialog options %#x for multiple=%t", flags, multiple)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
