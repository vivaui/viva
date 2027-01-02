//go:build capi_cgo && (darwin || linux || windows)

// Package cgoabi is the cgo trampoline for the experimental C ABI: one
// exported entry that C plugins call for every declaration, and typed helpers
// that call a plugin's C function pointers.
//
// It is a package of its own so that a build without the capi_cgo tag compiles
// and links no C at all: nothing imports this package unless that tag is set.
// The C half is abi.c next to this file, which is what the cgo import below
// brings in.
package cgoabi

import "unsafe"

/*
#include "abi.h"
*/
import "C"

// Dispatch is the shared host implementation, installed by package capi. It is
// a variable so this package does not import the package that imports it.
var Dispatch func(ctx uint64, op uint32, args, out unsafe.Pointer, callerThread int64) int32

// vivaDispatch receives calls from the const-correct C entry.
//
//export vivaDispatch
func vivaDispatch(ctx uint64, op uint32, args unsafe.Pointer, out unsafe.Pointer, callerThread int64) int32 {
	if Dispatch == nil {
		return 8 // VIVA_ERR_INTERNAL
	}
	return Dispatch(ctx, op, args, out, callerThread)
}

func CallOpen(fn uintptr, abi, owner, generation uint64, plugin, instanceOut *unsafe.Pointer) int32 {
	return int32(C.callOpen(C.uintptr_t(fn), C.uint64_t(abi), C.uint64_t(owner), C.uint64_t(generation), (**C.VivaPlugin)(unsafe.Pointer(plugin)), instanceOut))
}

func CallDraw(fn uintptr, ctx uint64, instance uintptr) int32 {
	return int32(C.callDraw(C.uintptr_t(fn), C.VivaCtx(ctx), C.uintptr_t(instance)))
}

func CallChildren(fn uintptr, ctx uint64, user uintptr) int32 {
	return int32(C.callChildren(C.uintptr_t(fn), C.VivaCtx(ctx), C.uintptr_t(user)))
}

func CallLifecycle(fn, instance uintptr) int32 {
	return int32(C.callLifecycle(C.uintptr_t(fn), C.uintptr_t(instance)))
}

func CallListRow(fn uintptr, ctx uint64, user uintptr, row, key uint32) int32 {
	return int32(C.callListRow(C.uintptr_t(fn), C.VivaCtx(ctx), C.uintptr_t(user), C.uint32_t(row), C.uint32_t(key)))
}

func CallPaint(fn uintptr, ctx, owner, generation uint64, info unsafe.Pointer, user uintptr) int32 {
	return int32(C.callPaint(C.uintptr_t(fn), C.VivaCtx(ctx), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaPaintInfo)(info), C.uintptr_t(user)))
}

func CallPaintEx(fn uintptr, ctx, owner, generation uint64, info unsafe.Pointer, user uintptr) int32 {
	return int32(C.callPaintEx(C.uintptr_t(fn), C.VivaCtx(ctx), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaPaintInfoEx)(info), C.uintptr_t(user)))
}

func CallLayout(fn uintptr, ctx, owner, generation uint64, info unsafe.Pointer, user uintptr) int32 {
	return int32(C.callLayout(C.uintptr_t(fn), C.VivaCtx(ctx), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaLayoutInfo)(info), C.uintptr_t(user)))
}

func CallKey(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callKey(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaKeyEvent)(event), C.uintptr_t(user)))
}

func CallKeyEx(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callKeyEx(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaKeyEventEx)(event), C.uintptr_t(user)))
}

func CallPointer(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callPointer(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaPointerEvent)(event), C.uintptr_t(user)))
}

func CallScroll(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callScroll(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaScrollEvent)(event), C.uintptr_t(user)))
}

func CallText(fn uintptr, owner, generation uint64, event, state unsafe.Pointer, user uintptr) int32 {
	return int32(C.callText(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaTextEvent)(event), (*C.VivaTextState)(state), C.uintptr_t(user)))
}

func CallPaste(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callPaste(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaPasteEvent)(event), C.uintptr_t(user)))
}

func CallFocus(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) {
	C.callFocus(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaFocusEvent)(event), C.uintptr_t(user))
}

func CallEdit(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) {
	C.callEdit(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaEditEvent)(event), C.uintptr_t(user))
}

func CallDragAccept(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) int32 {
	return int32(C.callDragAccept(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaDragEvent)(event), C.uintptr_t(user)))
}

func CallDragDrop(fn uintptr, owner, generation uint64, event unsafe.Pointer, user uintptr) {
	C.callDragDrop(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), (*C.VivaDragEvent)(event), C.uintptr_t(user))
}

func CallDeferred(fn uintptr, owner, generation, token uint64, user uintptr) {
	C.callDeferred(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), C.uint64_t(token), C.uintptr_t(user))
}

func CallAnimate(fn uintptr, owner, generation, elapsed, duration uint64, user uintptr) {
	C.callAnimate(C.uintptr_t(fn), C.uint64_t(owner), C.uint64_t(generation), C.uint64_t(elapsed), C.uint64_t(duration), C.uintptr_t(user))
}
