//go:build darwin || linux

package capi_test

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The purego build's test-only loader: dlopen/dlsym through purego, so the
// whole path is Go with no C compiled in. Package capi never loads anything.
func init() {
	openLibrary = func(path string) (library, error) {
		handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return library{}, fmt.Errorf("dlopen %s: %w", path, err)
		}
		symbol := func(name string) (uintptr, error) {
			sym, err := purego.Dlsym(handle, name)
			if err != nil {
				return 0, fmt.Errorf("dlsym %s: %w", name, err)
			}
			return sym, nil
		}
		sym, err := symbol("viva_plugin_open")
		if err != nil {
			_ = purego.Dlclose(handle)
			return library{}, err
		}
		return library{entry: sym, symbol: symbol, close: func() { _ = purego.Dlclose(handle) }}, nil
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
