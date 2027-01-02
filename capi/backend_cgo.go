//go:build capi_cgo && (darwin || linux || windows)

package capi

import (
	"unsafe"

	"github.com/vivaui/viva/capi/internal/cgoabi"
)

// The opt-in build: -tags capi_cgo compiles the host's call entry as an
// exported C function instead of a purego callback. The plugin sees the same
// viva.h and the same behaviour; only the way C reaches Go differs.
type cgoBackend struct{}

func (cgoBackend) Name() string { return "cgo" }

// CallbackCount is 0: the entry is a linked C function, not a Go callback
// created at run time.
func (cgoBackend) CallbackCount() int64 { return 0 }

func init() {
	cgoabi.Dispatch = dispatchThread
	active = cgoBackend{}
}

func callOpen(fn uintptr, abi, owner, generation uint64, plugin, instanceOut *unsafe.Pointer) int32 {
	return cgoabi.CallOpen(fn, abi, owner, generation, plugin, instanceOut)
}

func callDraw(fn uintptr, ctx uint64, instance uintptr) int32 {
	return cgoabi.CallDraw(fn, ctx, instance)
}

func callChildren(fn uintptr, ctx uint64, user uintptr) int32 {
	return cgoabi.CallChildren(fn, ctx, user)
}

func callLifecycle(fn, instance uintptr) int32 {
	return cgoabi.CallLifecycle(fn, instance)
}

func callListRow(fn uintptr, ctx uint64, user uintptr, row, key uint32) int32 {
	return cgoabi.CallListRow(fn, ctx, user, row, key)
}

func callPaint(fn uintptr, ctx, owner, generation uint64, info *paintInfoC, user uintptr) int32 {
	return cgoabi.CallPaint(fn, ctx, owner, generation, unsafe.Pointer(info), user)
}

func callPaintEx(fn uintptr, ctx, owner, generation uint64, info *paintInfoExC, user uintptr) int32 {
	return cgoabi.CallPaintEx(fn, ctx, owner, generation, unsafe.Pointer(info), user)
}

func callLayout(fn uintptr, ctx, owner, generation uint64, info *layoutInfoC, user uintptr) int32 {
	return cgoabi.CallLayout(fn, ctx, owner, generation, unsafe.Pointer(info), user)
}

func callKey(fn uintptr, owner, generation uint64, event *keyEventC, user uintptr) int32 {
	return cgoabi.CallKey(fn, owner, generation, unsafe.Pointer(event), user)
}

func callKeyEx(fn uintptr, owner, generation uint64, event *keyEventExC, user uintptr) int32 {
	return cgoabi.CallKeyEx(fn, owner, generation, unsafe.Pointer(event), user)
}

func callPointer(fn uintptr, owner, generation uint64, event *pointerEventC, user uintptr) int32 {
	return cgoabi.CallPointer(fn, owner, generation, unsafe.Pointer(event), user)
}

func callScroll(fn uintptr, owner, generation uint64, event *scrollEventC, user uintptr) int32 {
	return cgoabi.CallScroll(fn, owner, generation, unsafe.Pointer(event), user)
}

func callText(fn uintptr, owner, generation uint64, event *textEventC, state *textStateC, user uintptr) int32 {
	return cgoabi.CallText(fn, owner, generation, unsafe.Pointer(event), unsafe.Pointer(state), user)
}

func callPaste(fn uintptr, owner, generation uint64, event *pasteEventC, user uintptr) int32 {
	return cgoabi.CallPaste(fn, owner, generation, unsafe.Pointer(event), user)
}

func callFocus(fn uintptr, owner, generation uint64, event *focusEventC, user uintptr) {
	cgoabi.CallFocus(fn, owner, generation, unsafe.Pointer(event), user)
}

func callEdit(fn uintptr, owner, generation uint64, event *editEventC, user uintptr) {
	cgoabi.CallEdit(fn, owner, generation, unsafe.Pointer(event), user)
}

func callDragAccept(fn uintptr, owner, generation uint64, event *dragEventC, user uintptr) int32 {
	return cgoabi.CallDragAccept(fn, owner, generation, unsafe.Pointer(event), user)
}

func callDragDrop(fn uintptr, owner, generation uint64, event *dragEventC, user uintptr) {
	cgoabi.CallDragDrop(fn, owner, generation, unsafe.Pointer(event), user)
}

func callDeferred(fn uintptr, owner, generation, token uint64, user uintptr) {
	cgoabi.CallDeferred(fn, owner, generation, token, user)
}

func callAnimateCallback(fn uintptr, owner, generation, elapsed, duration uint64, user uintptr) {
	cgoabi.CallAnimate(fn, owner, generation, elapsed, duration, user)
}
