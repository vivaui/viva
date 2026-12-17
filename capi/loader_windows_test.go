//go:build windows

package capi_test

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

// The purego build's test-only loader on Windows: LoadLibrary/GetProcAddress,
// since purego's Dlopen is Unix-only. Calling a plugin's C function pointers
// goes through purego.SyscallN, the same call path the package itself uses on
// Windows.
func init() {
	openLibrary = func(path string) (library, error) {
		handle, err := windows.LoadLibrary(path)
		if err != nil {
			return library{}, fmt.Errorf("LoadLibrary %s: %w", path, err)
		}
		symbol := func(name string) (uintptr, error) {
			addr, err := windows.GetProcAddress(handle, name)
			if err != nil {
				return 0, fmt.Errorf("GetProcAddress %s: %w", name, err)
			}
			return addr, nil
		}
		sym, err := symbol("viva_plugin_open")
		if err != nil {
			_ = windows.FreeLibrary(handle)
			return library{}, err
		}
		return library{entry: sym, symbol: symbol, close: func() { _ = windows.FreeLibrary(handle) }}, nil
	}
	callPlugin = func(fn, instance uintptr, a, b uint64) int32 {
		r1, _, _ := purego.SyscallN(fn, instance, uintptr(a), uintptr(b))
		return int32(r1)
	}
	callPlugin64 = func(fn, instance uintptr, a, b uint64) uint64 {
		r1, _, _ := purego.SyscallN(fn, instance, uintptr(a), uintptr(b))
		return uint64(r1)
	}
	callPluginString = func(fn, instance uintptr, text string, a uint64) int32 {
		buf := append([]byte(text), 0)
		var pins runtime.Pinner
		pins.Pin(&buf[0])
		defer pins.Unpin()
		r1, _, _ := purego.SyscallN(fn, instance, uintptr(unsafe.Pointer(&buf[0])), uintptr(a))
		runtime.KeepAlive(buf)
		return int32(r1)
	}
}
