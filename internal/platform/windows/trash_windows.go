//go:build windows

package windows

import (
	"fmt"
	"syscall"
	"unsafe"
)

var fileOperation = shell.NewProc("SHFileOperationW")

const (
	foDelete           = 0x0003
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofNoConfirmMkdir  = 0x0200
	fofWantNukeWarning = 0x4000
)

// shFileOpStruct is SHFILEOPSTRUCTW with the natural alignment of the 64-bit
// targets Viva builds for.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// MoveToTrash sends an item to the Recycle Bin with FOF_ALLOWUNDO, the flag
// Explorer's Delete uses, so it can be restored. FOF_WANTNUKEWARNING makes the
// shell ask before it would delete permanently (a volume without a Recycle Bin,
// an item too large for it) instead of doing so silently.
func MoveToTrash(path string) error {
	name, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from := append(name, 0) // the list of names ends with an empty one
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofNoErrorUI | fofSilent | fofNoConfirmMkdir | fofWantNukeWarning,
	}
	status, _, _ := fileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if status != 0 {
		return fmt.Errorf("windows: move to Recycle Bin: shell error 0x%x", status)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("windows: move to Recycle Bin was cancelled")
	}
	return nil
}
