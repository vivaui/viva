//go:build linux && vivagtk

package linux

import (
	"errors"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// File-list writes are an optional GTK capability. Their absence must reach
// callers as the Linux unsupported sentinel, without disabling plain text or
// falling through to an X11 clipboard on a GTK-owned display connection.
func TestGTKClipboardFileWriteReportsUnsupportedWithoutASetter(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	previousClipboards, previousHooks := clipboards, shellHooks.Load()
	t.Cleanup(func() {
		clipboards = previousClipboards
		shellHooks.Store(previousHooks)
	})
	textWrites := 0
	clipboards = gtkClipboards{
		ok: true, clipboard: 17,
		setText: func(board uintptr, value *byte, length int32) {
			if board != 17 || value == nil || length != 5 {
				t.Fatalf("unexpected text clipboard call: board=%d length=%d", board, length)
			}
			textWrites++
		},
	}
	application := &gtkApplication{mainThread: syscall.Gettid()}
	application.installHooks()
	paths := []string{"/tmp/copied file.txt"}
	if err := SetClipboardFiles(paths); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GTK without file-list writes returned %v, want ErrUnsupported", err)
	}
	if err := SetClipboardText("hello"); err != nil || textWrites != 1 {
		t.Fatalf("optional file support broke text writes: error=%v writes=%d", err, textWrites)
	}
}

func TestGTKClipboardFileWriteServesBothFileFormats(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	previousClipboards, previousHooks := clipboards, shellHooks.Load()
	t.Cleanup(func() {
		clipboards = previousClipboards
		shellHooks.Store(previousHooks)
	})

	const (
		board          = 17
		uriSelection   = 31
		gnomeSelection = 32
		textSelection  = 33
	)
	atoms := map[string]uintptr{
		"text/uri-list": 1, "x-special/gnome-copied-files": 2,
		"UTF8_STRING": 3, "text/plain;charset=utf-8": 4,
	}
	var get, generation uintptr
	var reject bool
	var received string
	clipboards = gtkClipboards{
		ok: true, clipboard: board,
		atomIntern: func(name *byte, _ int32) uintptr {
			return atoms[goString(uintptr(unsafe.Pointer(name)))]
		},
		setWithData: func(clipboard, targets uintptr, count uint32, getCB, clearCB, data uintptr) int32 {
			if clipboard != board || targets == 0 || count != 4 || getCB == 0 || clearCB == 0 {
				t.Error("GTK did not receive the file and text targets with their callbacks")
			}
			if reject {
				return 0
			}
			get, generation = getCB, data
			return 1
		},
		selectionGet: func(selection uintptr) uintptr {
			switch selection {
			case uriSelection:
				return atoms["text/uri-list"]
			case gnomeSelection:
				return atoms["x-special/gnome-copied-files"]
			case textSelection:
				return atoms["text/plain;charset=utf-8"]
			default:
				t.Errorf("received selection pointer %d from the GTK callback", selection)
				return 0
			}
		},
		selectionSet: func(selection, kind uintptr, format int32, data *byte, length int32) {
			if format != 8 || kind != clipboards.selectionGet(selection) {
				t.Error("clipboard payload was written in the wrong format")
			}
			received = string(unsafe.Slice(data, int(length)))
		},
	}
	application := &gtkApplication{mainThread: syscall.Gettid()}
	application.installHooks()

	if err := SetClipboardFiles([]string{"/tmp/copied file.txt", "/tmp/第二个.txt"}); err != nil {
		t.Fatal(err)
	}
	check := func(selection uintptr, want string) {
		t.Helper()
		received = ""
		purego.SyscallN(get, board, selection, 0, generation)
		if received != want {
			t.Errorf("clipboard payload = %q, want %q", received, want)
		}
	}
	check(uriSelection, "file:///tmp/copied%20file.txt\r\nfile:///tmp/%E7%AC%AC%E4%BA%8C%E4%B8%AA.txt\r\n")
	wantGnome := "copy\nfile:///tmp/copied%20file.txt\nfile:///tmp/%E7%AC%AC%E4%BA%8C%E4%B8%AA.txt"
	check(gnomeSelection, wantGnome)
	check(textSelection, "copied file.txt\n第二个.txt")

	reject = true
	if err := SetClipboardFiles([]string{"/tmp/other"}); err == nil {
		t.Fatal("file copy succeeded after GTK refused ownership")
	}
	check(gnomeSelection, wantGnome)
}
