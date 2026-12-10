package windows

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

var setAppUserModelID = shell.NewProc("SetCurrentProcessExplicitAppUserModelID")
var getAppUserModelID = shell.NewProc("GetCurrentProcessExplicitAppUserModelID")
var appUserModelOnce sync.Once

func currentApplicationID() (string, error) {
	if err := getAppUserModelID.Find(); err != nil {
		return "", err
	}
	var identity *uint16
	status, _, _ := getAppUserModelID.Call(uintptr(unsafe.Pointer(&identity)))
	if uint32(status) == 0x80004005 { // E_FAIL: no explicitly assigned process ID.
		return "", nil
	}
	if err := hresult(status); err != nil {
		return "", fmt.Errorf("windows: read application identity: %w", err)
	}
	defer taskMemoryFree.Call(uintptr(unsafe.Pointer(identity)))
	return wideString(uintptr(unsafe.Pointer(identity))), nil
}

// setApplicationIdentity names the process to the taskbar by the window class the
// application gave (platform.Config.Class), so its windows stay under one button
// and a pinned shortcut that carries the same name finds them. The first window
// decides; an application that gave no class keeps Windows' own grouping.
func setApplicationIdentity(class string) {
	appUserModelOnce.Do(func() {
		id := platform.AppUserModelID(class)
		if id == "" || setAppUserModelID.Find() != nil {
			return
		}
		if encoded, err := syscall.UTF16PtrFromString(id); err == nil {
			setAppUserModelID.Call(uintptr(unsafe.Pointer(encoded)))
		}
	})
}
