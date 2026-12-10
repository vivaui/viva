package windows

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var addRecentDocument = shell.NewProc("SHAddToRecentDocs")
var parseShellPath = shell.NewProc("SHParseDisplayName")

// AddRecentDocument asks the shell to add a path to the current AppUserModelID's
// history. The shell's privacy policy can suppress history without an error.
func AddRecentDocument(path string) error {
	if err := addRecentDocument.Find(); err != nil {
		return fmt.Errorf("windows: recent document service: %w", err)
	}
	identity, err := currentApplicationID()
	if err != nil {
		return err
	}
	return noteRecentDocument(path, identity, func(kind uintptr, data unsafe.Pointer) {
		addRecentDocument.Call(kind, uintptr(data))
	})
}

// notify is the one Shell write. Keeping it separate lets native ABI tests
// inspect live file identifiers without adding anything to the user's history.
func noteRecentDocument(path, identity string, notify func(uintptr, unsafe.Pointer)) error {
	value, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if identity == "" {
		notify(3 /* SHARD_PATHW */, unsafe.Pointer(value))
		runtime.KeepAlive(value)
		return nil
	}
	applicationID, err := syscall.UTF16PtrFromString(identity)
	if err != nil {
		return err
	}
	return withSTA(func() error {
		var pidl uintptr
		status, _, _ := parseShellPath.Call(uintptr(unsafe.Pointer(value)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0)
		if err := hresult(status); err != nil {
			return fmt.Errorf("windows: identify recent document: %w", err)
		}
		defer taskMemoryFree.Call(pidl)
		info := struct {
			PIDL  uintptr
			AppID *uint16
		}{pidl, applicationID}
		// An explicit process AppID must be supplied with each explicit recent
		// call, otherwise the shell can associate the file with a different app.
		notify(5 /* SHARD_APPIDINFOIDLIST */, unsafe.Pointer(&info))
		runtime.KeepAlive(applicationID)
		return nil
	})
}
