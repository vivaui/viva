//go:build darwin || linux || windows

package capi

import (
	"errors"
	"unsafe"
)

// backend reports metadata. Build tags select the typed call functions directly
// so callbacks do not need an interface dispatch on the hot path.
type backend interface {
	Name() string

	// CallbackCount is how many process-level callbacks this build created.
	CallbackCount() int64
}

var active backend

// Tests substitute these calls to observe teardown and panic cleanup.
var callAnimate = callAnimateCallback
var invokeLifecycle = callLifecycle

// BackendName reports the call path this build uses: "purego" by default,
// "cgo" when built with -tags capi_cgo.
func BackendName() string {
	if active == nil {
		return "none"
	}
	return active.Name()
}

// CallbackCount is the number of process-level callbacks the build created for
// the host's call entry. It is 1 for purego and 0 for cgo, whose entry is a
// linked trampoline. It never grows with the number of pages or plugins.
func CallbackCount() int64 {
	if active == nil {
		return 0
	}
	return active.CallbackCount()
}

// ABISizes reports sizeof(VivaBoxArgs), sizeof(VivaPlugin), sizeof(VivaStr) and
// sizeof(VivaRedrawArgs) as this build lays them out. The mirrors and their
// compile-time layout assertions are generated in abi_generated.go.
func ABISizes() ([4]uint32, error) {
	if active == nil {
		return [4]uint32{}, errors.New("capi: no backend linked")
	}
	return [4]uint32{
		uint32(unsafe.Sizeof(boxArgsC{})),
		uint32(unsafe.Sizeof(pluginTableC{})),
		uint32(unsafe.Sizeof(strC{})),
		uint32(unsafe.Sizeof(redrawArgsC{})),
	}, nil
}
