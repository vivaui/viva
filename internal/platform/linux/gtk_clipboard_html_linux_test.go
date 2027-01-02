//go:build linux && vivagtk

package linux

import (
	"errors"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// The rich pair is an optional GTK capability, like the file list: without
// gtk_clipboard_set_with_data its absence must reach callers as the Linux
// unsupported sentinel, and with it the pair goes through one call, without
// disabling plain text.
func TestGTKClipboardHTMLWriteReportsUnsupportedWithoutSetWithData(t *testing.T) {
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
		setText:    func(board uintptr, value *byte, length int32) { textWrites++ },
		atomIntern: func(*byte, int32) uintptr { return 1 },
	}
	application := &gtkApplication{mainThread: syscall.Gettid()}
	application.installHooks()
	if err := SetClipboardHTML("<b>bold</b>", "bold"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GTK without rich writes returned %v, want ErrUnsupported", err)
	}
	if err := SetClipboardText("hello"); err != nil || textWrites != 1 {
		t.Fatalf("optional rich support broke text writes: error=%v writes=%d", err, textWrites)
	}
	htmlWrites := 0
	clipboards.setWithData = func(clipboard, targets uintptr, count uint32, get, clear, data uintptr) int32 {
		if clipboard != 17 || targets == 0 || count != 2 || get == 0 || clear == 0 {
			t.Fatalf("unexpected set_with_data call: clipboard=%d targets=%d count=%d", clipboard, targets, count)
		}
		htmlWrites++
		return 1
	}
	clipboards.selectionGet = func(uintptr) uintptr { return 1 }
	clipboards.selectionSet = func(data, kind uintptr, format int32, bytes *byte, length int32) {}
	if err := SetClipboardHTML("<b>bold</b>", "bold"); err != nil || htmlWrites != 1 {
		t.Fatalf("GTK with rich writes returned error=%v writes=%d", err, htmlWrites)
	}
	if err := SetClipboardText("hello again"); err != nil || textWrites != 2 {
		t.Fatalf("rich writes broke text writes: error=%v writes=%d", err, textWrites)
	}
}

func TestGTKClipboardHTMLRead(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	previousClipboards, previousHooks := clipboards, shellHooks.Load()
	t.Cleanup(func() {
		clipboards = previousClipboards
		shellHooks.Store(previousHooks)
	})
	target := ""
	clipboards = gtkClipboards{ok: true, clipboard: 17, atomIntern: func(name *byte, _ int32) uintptr {
		target = goString(uintptr(unsafe.Pointer(name)))
		return 5
	}}
	application := &gtkApplication{mainThread: syscall.Gettid()}
	application.installHooks()
	if _, err := ClipboardHTML(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GTK without contents reads returned %v, want ErrUnsupported", err)
	}
	page := []byte("<b>加粗</b>\x00")
	contents, freed := uintptr(0), 0
	clipboards.waitContents = func(clipboard, atom uintptr) uintptr {
		if clipboard != 17 || atom != 5 || target != "text/html" {
			t.Fatalf("asked clipboard %d for %q", clipboard, target)
		}
		return contents
	}
	clipboards.selectionData = func(uintptr) uintptr { return uintptr(unsafe.Pointer(&page[0])) }
	clipboards.selectionLength = func(uintptr) int32 { return int32(len(page)) }
	clipboards.selectionFree = func(uintptr) { freed++ }
	if html, err := ClipboardHTML(); err != nil || html != "" || freed != 0 {
		t.Fatalf("a clipboard without html gave %q, %v, freed %d", html, err, freed)
	}
	contents = 9
	if html, err := ClipboardHTML(); err != nil || html != "<b>加粗</b>" || freed != 1 {
		t.Fatalf("html = %q, %v, freed %d", html, err, freed)
	}
	runtime.KeepAlive(page)
}
