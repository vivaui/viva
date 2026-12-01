//go:build linux && vivagtk

package linux

import (
	"errors"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestGTKClipboardSensitiveWriteAndConditionalClear(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	previousClipboards, previousHooks := clipboards, shellHooks.Load()
	t.Cleanup(func() {
		clipboards = previousClipboards
		shellHooks.Store(previousHooks)
	})

	clearedCalls := 0
	textWrites := 0
	nextAtom := uintptr(10)
	atoms := map[string]uintptr{}
	clipboards = gtkClipboards{
		ok: true, clipboard: 17,
		setText: func(board uintptr, value *byte, length int32) { textWrites++ },
		clear:   func(board uintptr) { clearedCalls++ },
		atomIntern: func(name *byte, _ int32) uintptr {
			key := goString(uintptr(unsafe.Pointer(name)))
			if id, ok := atoms[key]; ok {
				return id
			}
			nextAtom++
			atoms[key] = nextAtom
			return nextAtom
		},
	}
	application := &gtkApplication{mainThread: syscall.Gettid()}
	application.installHooks()

	if SupportsSensitiveClipboard() {
		t.Fatal("GTK without set_with_data reports sensitive clipboard support")
	}
	if _, err := SetSensitiveClipboardText("secret"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GTK without set_with_data = %v, want ErrUnsupported", err)
	}

	var setDataCount int32
	clipboards.setWithData = func(clipboard, targets uintptr, count int32, get, clearFn, data uintptr) int32 {
		if clipboard != 17 || targets == 0 || get == 0 || clearFn == 0 {
			t.Fatalf("unexpected set_with_data args: clipboard=%d targets=%d", clipboard, targets)
		}
		setDataCount = count
		return 1
	}
	clipboards.selectionGet = func(uintptr) uintptr { return 1 }
	clipboards.selectionSet = func(data, kind uintptr, format int32, bytes *byte, length int32) int32 { return 1 }
	application.installHooks()
	if !SupportsSensitiveClipboard() {
		t.Fatal("GTK with set_with_data reports no sensitive clipboard support")
	}

	clearFn, err := SetSensitiveClipboardText("s3cret-gtk")
	if err != nil {
		t.Fatal(err)
	}
	if setDataCount != 5 {
		t.Fatalf("target count = %d, want 5 (text flavours + x-kde-passwordManagerHint)", setDataCount)
	}
	hintAtom := atoms["x-kde-passwordManagerHint"]
	if hintAtom == 0 || string(application.clipboardBytes[hintAtom]) != "secret" {
		t.Fatalf("x-kde-passwordManagerHint = %q, want \"secret\"", application.clipboardBytes[hintAtom])
	}

	// Unchanged: clear empties GTK clipboard and reports true.
	cleared, err := clearFn()
	if err != nil || !cleared || clearedCalls != 1 {
		t.Fatalf("clear unchanged: cleared=%v err=%v calls=%d", cleared, err, clearedCalls)
	}

	// Replaced by a plain copy: clear skips clearing and reports false.
	clearFn2, err := SetSensitiveClipboardText("ephemeral")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetClipboardText("later text"); err != nil || textWrites != 1 {
		t.Fatalf("SetClipboardText: err=%v writes=%d", err, textWrites)
	}
	cleared, err = clearFn2()
	if err != nil || cleared || clearedCalls != 1 {
		t.Fatalf("clear after replacement: cleared=%v err=%v calls=%d", cleared, err, clearedCalls)
	}
}
