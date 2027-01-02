//go:build darwin || linux || windows

package capi

import (
	"errors"
	"unsafe"

	"github.com/vivaui/viva/app"
)

const maxClipboardBytes = 64 * 1024

func readClipboardArgs(s *scope, ptr unsafe.Pointer) (text string, code int32) {
	if ptr == nil {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaClipboardArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaClipboardArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaClipboardArgsText))
	if textPtr == nil {
		return "", statusOK
	}
	return readStr(textPtr, s)
}

func apiClipboardSet(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	text, code := readClipboardArgs(s, argsPtr)
	if code != statusOK {
		return code
	}
	if len(text) > maxClipboardBytes {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	clipboard := s.page.Clipboard()
	if clipboard == nil {
		return statusNotActive
	}
	if err := clipboard.SetClipboardText(text); err != nil {
		return statusInternal
	}
	return statusOK
}

func apiClipboardGet(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if _, code = readClipboardArgs(s, argsPtr); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(out)
	if size < abiSizeVivaClipboardText || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	clipboard := s.page.Clipboard()
	if clipboard == nil {
		return statusNotActive
	}
	text, err := clipboard.ClipboardText()
	if err != nil {
		return statusInternal
	}
	if len(text) > maxClipboardBytes {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	valueSnapshot, code := s.borrows.snapshot(text)
	if code != statusOK {
		return code
	}
	valueOff := abiOffsetVivaClipboardTextValue
	*(*uintptr)(unsafe.Add(out, valueOff+abiOffsetVivaStrData)) = 0
	*(*uint32)(unsafe.Add(out, valueOff+abiOffsetVivaStrLen)) = 0
	*(*uint32)(unsafe.Add(out, valueOff+abiOffsetVivaStrReserved)) = 0
	if valueSnapshot != nil {
		*(*uintptr)(unsafe.Add(out, valueOff+abiOffsetVivaStrData)) = valueSnapshot.ptr()
		*(*uint32)(unsafe.Add(out, valueOff+abiOffsetVivaStrLen)) = valueSnapshot.length()
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardTextReserved)) = 0
	return statusOK
}

// apiClipboardImage copies the clipboard's image as PNG into the caller's
// buffer. A missing or too-small buffer reports the required size with
// VIVA_ERR_LIMIT so the plugin can allocate and retry.
func apiClipboardImage(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil || out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaClipboardImageArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaClipboardImageArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaClipboardImageArgsReserved2)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	outSize := *(*uint32)(out)
	if outSize < abiSizeVivaClipboardImage || outSize > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageFlags)) = 0
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageLength)) = 0
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageReserved)) = 0
	buffer := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaClipboardImageArgsBuffer))
	capacity := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaClipboardImageArgsCapacity))
	png, err := app.ClipboardImagePNG()
	if err != nil {
		if errors.Is(err, app.ErrNoImage) {
			return statusOK
		}
		if errors.Is(err, app.ErrTooLarge) {
			stats.rejectedLimit.Add(1)
			return statusLimit
		}
		return statusInternal
	}
	if len(png) == 0 {
		return statusOK
	}
	if len(png) > app.MaxClipboardImageBytes {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	if buffer == nil || uint64(capacity) < uint64(len(png)) {
		*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageFlags)) = clipboardImagePresent
		*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageLength)) = uint32(len(png))
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	copy(unsafe.Slice((*byte)(buffer), len(png)), png)
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageFlags)) = clipboardImagePresent
	*(*uint32)(unsafe.Add(out, abiOffsetVivaClipboardImageLength)) = uint32(len(png))
	return statusOK
}
