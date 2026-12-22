package windows

import (
	"fmt"
	"testing"
	"unsafe"
)

func TestSaveDialogOverwriteConfirmation(t *testing.T) {
	for _, checkbox := range []bool{false, true} {
		for _, caller := range []bool{false, true} {
			t.Run(fmt.Sprintf("checkbox=%t/caller=%t", checkbox, caller), func(t *testing.T) {
				err := withSTA(func() error {
					dialog, err := createFileDialog(&saveDialogClass, &saveDialogInterface)
					if err != nil {
						return err
					}
					defer release(&dialog)
					if checkbox {
						custom, err := addSaveDialogCheckbox(dialog, "Include notes", true)
						if err != nil {
							return err
						}
						defer release(&custom)
					}
					var before, after uint32
					if err := hresult(comCall1(dialog, 10, uintptr(unsafe.Pointer(&before)))); err != nil {
						return err
					}
					if err := configureSaveFileDialog(dialog, SaveFileOptions{ApplicationHandlesOverwrite: caller}); err != nil {
						return err
					}
					if err := hresult(comCall1(dialog, 10, uintptr(unsafe.Pointer(&after)))); err != nil {
						return err
					}
					want := before | forceFileSystem | pathMustExist | noChangeDirectory | overwritePrompt
					if caller {
						want &^= overwritePrompt
					}
					if after != want {
						return fmt.Errorf("initial flags %#x, configured %#x, want %#x", before, after, want)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
