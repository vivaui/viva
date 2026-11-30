//go:build windows

package windows

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// ErrElevationDeclined reports that the user dismissed the consent prompt, or
// that the system refused the request without one.
var ErrElevationDeclined = errors.New("windows: elevation was declined")

const (
	// seeMaskNoAsync makes ShellExecuteEx finish the launch before it returns,
	// so a caller's thread may end right after without losing the request.
	seeMaskNoAsync = 0x00000100
	swShowNormal   = 1
	errorCancelled = syscall.Errno(1223)
)

var shellExecuteEx = shell.NewProc("ShellExecuteExW")

// shellExecuteInfo is SHELLEXECUTEINFOW. Its fields keep the Win32 order and
// types, so the same Go layout is right on 32- and 64-bit targets.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   uintptr
	idList     uintptr
	class      *uint16
	keyClass   uintptr
	hotKey     uint32
	icon       uintptr
	process    uintptr
}

// Elevated reports whether this process runs with an administrator's elevated
// token. Where User Account Control is off, an administrator's every process
// does.
func Elevated() bool { return elevated() }

// StartElevated starts executable with arguments under the consent prompt that
// asks for administrator rights, and returns once the system has either started
// it or refused. The new process is not a child of this one: it keeps its own
// integrity level, which is why nothing of this process's input reaches it.
func StartElevated(executable string, arguments []string) error {
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, err := syscall.UTF16PtrFromString(executable)
	if err != nil {
		return err
	}
	var parameters *uint16
	if line := ComposeCommandLine(arguments); line != "" {
		if parameters, err = syscall.UTF16PtrFromString(line); err != nil {
			return err
		}
	}
	info := shellExecuteInfo{
		mask: seeMaskNoAsync, window: dialogOwner(),
		verb: verb, file: file, parameters: parameters, show: swShowNormal,
	}
	info.size = uint32(unsafe.Sizeof(info))
	started, _, callErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if started == 0 {
		if errors.Is(callErr, errorCancelled) {
			return ErrElevationDeclined
		}
		return windowsCallError(fmt.Sprintf("start %s elevated", executable), callErr)
	}
	return nil
}

// ComposeCommandLine joins arguments into the one string Windows hands a
// program, quoted so that the program's own parser reads back exactly them.
func ComposeCommandLine(arguments []string) string {
	var line []byte
	for index, argument := range arguments {
		if index > 0 {
			line = append(line, ' ')
		}
		line = append(line, syscall.EscapeArg(argument)...)
	}
	return string(line)
}
