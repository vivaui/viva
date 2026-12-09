//go:build windows

package windows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var assocQueryString = systemDLL("shlwapi.dll").NewProc("AssocQueryStringW")

const (
	assocfIsProtocol = 0x00001000 // pszAssoc names a URL protocol, not a file extension
	assocStrCommand  = 1          // ASSOCSTR_COMMAND: the open verb's command line
	assocStrExe      = 2          // ASSOCSTR_EXECUTABLE: the handler program

	hresultNoAssociation = 0x80070483 // HRESULT_FROM_WIN32(ERROR_NO_ASSOCIATION)
	hresultMoreData      = 0x80070ea4 // HRESULT_FROM_WIN32(ERROR_MORE_DATA)
	hresultNoBuffer      = 0x8007007a // HRESULT_FROM_WIN32(ERROR_INSUFFICIENT_BUFFER)
)

// SchemeHandlerAvailable reports whether an application is registered for a URL
// scheme such as "vscode", as ShellExecute would route it.
func SchemeHandlerAvailable(scheme string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(scheme)
	if err != nil {
		return false, err
	}
	var command [1024]uint16
	length := uint32(len(command))
	result, _, _ := assocQueryString.Call(assocfIsProtocol, assocStrCommand,
		uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&command[0])), uintptr(unsafe.Pointer(&length)))
	switch uint32(result) {
	case 0, 1, hresultMoreData, hresultNoBuffer: // S_OK, S_FALSE, or a command too long for the buffer
		return true, nil
	case hresultNoAssociation:
		return false, nil
	}
	return false, fmt.Errorf("windows: look up URL scheme handler: HRESULT 0x%08x", uint32(result))
}

// DefaultSchemeHandler reports the executable the system routes scheme to and
// whether it is this program.
func DefaultSchemeHandler(scheme string) (handler string, thisApp bool, err error) {
	name, err := syscall.UTF16PtrFromString(scheme)
	if err != nil {
		return "", false, err
	}
	var path [1024]uint16
	length := uint32(len(path))
	result, _, _ := assocQueryString.Call(assocfIsProtocol, assocStrExe,
		uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&length)))
	switch uint32(result) {
	case 0, 1, hresultMoreData, hresultNoBuffer:
		handler = syscall.UTF16ToString(path[:])
		if handler == "" {
			return "", false, nil
		}
		return handler, sameExecutable(handler), nil
	case hresultNoAssociation:
		return "", false, nil
	}
	return "", false, fmt.Errorf("windows: look up URL scheme handler: HRESULT 0x%08x", uint32(result))
}

// ClaimSchemeHandler makes this program the scheme's handler for the current
// user, writing the per-user association Windows reads first.
func ClaimSchemeHandler(scheme string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeSchemeCommand(scheme, exe)
}

// ReleaseSchemeHandler puts previous back when it names another program, or
// removes this program's per-user registration.
func ReleaseSchemeHandler(scheme, previous string) error {
	if previous != "" && !sameExecutable(previous) {
		return writeSchemeCommand(scheme, previous)
	}
	handler, thisApp, err := DefaultSchemeHandler(scheme)
	if err != nil {
		return err
	}
	if !thisApp && handler != "" {
		return nil // another program owns it now; nothing of ours to release
	}
	return deleteKeyTree(registry.CURRENT_USER, `Software\Classes\`+scheme)
}

// writeSchemeCommand registers exe as the scheme's handler under HKCU.
func writeSchemeCommand(scheme, exe string) error {
	base, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+scheme, registry.SET_VALUE)
	if err != nil {
		return err
	}
	base.SetStringValue("", "URL:"+scheme)
	base.SetStringValue("URL Protocol", "")
	base.Close()
	command, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+scheme+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer command.Close()
	return command.SetStringValue("", `"`+exe+`" "%1"`)
}

// deleteKeyTree removes a registry key and its subkeys; RegDeleteKey alone
// refuses a key that still has children.
func deleteKeyTree(root registry.Key, path string) error {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.READ)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	names, err := key.ReadSubKeyNames(-1)
	key.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := deleteKeyTree(root, path+`\`+name); err != nil {
			return err
		}
	}
	return registry.DeleteKey(root, path)
}

// sameExecutable reports whether path names this running program.
func sameExecutable(path string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if path == "" || exe == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(path), filepath.Clean(exe))
}
