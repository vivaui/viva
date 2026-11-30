//go:build !android

package linux

import (
	"slices"
	"testing"
	"unsafe"
)

func TestSensitiveClipboardAdvertisesPasswordManagerHintSkipsManagerAndClearsByGeneration(t *testing.T) {
	recorder := &selectionRecorder{masks: map[uint32]uint32{}, incrAtom: 77}
	currentOwner := uint32(2)
	api := recorder.api()
	api.selectionOwnerReply = func(uintptr, xcbSelectionOwnerCookie, *unsafe.Pointer) *xcbSelectionOwnerReply {
		return &xcbSelectionOwnerReply{Owner: currentOwner}
	}
	converted := 0
	api.convertSelection = func(uintptr, uint32, uint32, uint32, uint32, uint32) xcbVoidCookie {
		converted++
		return xcbVoidCookie{}
	}

	win := &window{
		api: api, connection: 1, id: 2,
		clipboardAtom: 10, utf8Atom: 11, textAtom: 12, targetsAtom: 13,
		uriListAtom: 15, gnomeFilesAtom: 16, htmlAtom: 17, pngAtom: 18, passwordHintAtom: 19,
	}
	previousWindow, previousHooks := activeWindow.Load(), shellHooks.Load()
	activeWindow.Store(win)
	shellHooks.Store(nil)
	t.Cleanup(func() {
		activeWindow.Store(previousWindow)
		shellHooks.Store(previousHooks)
	})

	clearFn, err := SetSensitiveClipboardText("s3cret-linux-中")
	if err != nil {
		t.Fatal(err)
	}
	if !win.ownsClipboard || !win.clipboardSecret || win.clipboard != "s3cret-linux-中" {
		t.Fatalf("window clipboard state: owned=%v secret=%v text=%q", win.ownsClipboard, win.clipboardSecret, win.clipboard)
	}

	request := func(target uint32) propertyWrite {
		t.Helper()
		before := len(recorder.writes)
		if err := win.handleSelectionRequest(&xcbSelectionRequestEvent{Requestor: 3, Selection: 10, Target: target, Property: 14}); err != nil {
			t.Fatal(err)
		}
		if len(recorder.writes) != before+1 {
			t.Fatalf("target %d produced %d writes, want 1", target, len(recorder.writes)-before)
		}
		return recorder.writes[before]
	}

	targetsWrite := request(win.targetsAtom)
	var offered []uint32
	for offset := 0; offset+4 <= len(targetsWrite.data); offset += 4 {
		offered = append(offered, uint32(targetsWrite.data[offset])|uint32(targetsWrite.data[offset+1])<<8|uint32(targetsWrite.data[offset+2])<<16|uint32(targetsWrite.data[offset+3])<<24)
	}
	if !slices.Contains(offered, win.passwordHintAtom) {
		t.Fatalf("TARGETS = %v, want passwordHintAtom %d included", offered, win.passwordHintAtom)
	}
	hintWrite := request(win.passwordHintAtom)
	if hintWrite.kind != win.passwordHintAtom || string(hintWrite.data) != "secret" {
		t.Fatalf("x-kde-passwordManagerHint = kind %d data %q, want %d / \"secret\"", hintWrite.kind, hintWrite.data, win.passwordHintAtom)
	}
	if utf8Write := request(win.utf8Atom); string(utf8Write.data) != "s3cret-linux-中" {
		t.Fatalf("UTF8_STRING = %q", utf8Write.data)
	}

	// Closing a window holding a sensitive secret must not hand it to CLIPBOARD_MANAGER.
	win.saveClipboardToManager()
	if converted != 0 {
		t.Fatalf("saveClipboardToManager converted %d selections for a secret clipboard, want 0", converted)
	}

	// Unchanged ownership and generation: clear releases CLIPBOARD and reports true.
	recorder.ownerCalls = nil
	cleared, err := clearFn()
	if err != nil || !cleared {
		t.Fatalf("clear unchanged: cleared=%v err=%v, want true, nil", cleared, err)
	}
	if win.ownsClipboard || win.clipboardSecret || win.clipboard != "" {
		t.Fatalf("after clear: owned=%v secret=%v text=%q", win.ownsClipboard, win.clipboardSecret, win.clipboard)
	}
	if len(recorder.ownerCalls) != 1 || recorder.ownerCalls[0] != [2]uint32{xcbAtomNone, win.clipboardAtom} {
		t.Fatalf("owner calls on clear = %v, want release to xcbAtomNone", recorder.ownerCalls)
	}

	// Replaced by a plain copy in the same window: hint disappears and stale clear does nothing.
	clearFn2, err := SetSensitiveClipboardText("ephemeral-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetClipboardText("plain text"); err != nil {
		t.Fatal(err)
	}
	if win.clipboardSecret {
		t.Fatal("SetClipboardText left clipboardSecret set")
	}
	targetsWrite = request(win.targetsAtom)
	offered = nil
	for offset := 0; offset+4 <= len(targetsWrite.data); offset += 4 {
		offered = append(offered, uint32(targetsWrite.data[offset])|uint32(targetsWrite.data[offset+1])<<8|uint32(targetsWrite.data[offset+2])<<16|uint32(targetsWrite.data[offset+3])<<24)
	}
	if slices.Contains(offered, win.passwordHintAtom) {
		t.Fatalf("TARGETS still advertises x-kde-passwordManagerHint after plain copy: %v", offered)
	}
	cleared, err = clearFn2()
	if err != nil || cleared || win.clipboard != "plain text" || !win.ownsClipboard {
		t.Fatalf("stale clear after plain copy: cleared=%v err=%v text=%q owned=%v", cleared, err, win.clipboard, win.ownsClipboard)
	}

	// Replaced by another X11 client taking CLIPBOARD ownership: clear reports false without reclaiming/releasing.
	clearFn3, err := SetSensitiveClipboardText("ephemeral-2")
	if err != nil {
		t.Fatal(err)
	}
	currentOwner = 99
	recorder.ownerCalls = nil
	cleared, err = clearFn3()
	if err != nil || cleared || len(recorder.ownerCalls) != 0 {
		t.Fatalf("clear after external owner: cleared=%v err=%v ownerCalls=%v", cleared, err, recorder.ownerCalls)
	}
}

func TestSetSensitiveClipboardTextRejectsInvalidInputBeforeClaiming(t *testing.T) {
	previous := shellHooks.Load()
	t.Cleanup(func() { shellHooks.Store(previous) })
	calls := 0
	shellHooks.Store(&desktopHooks{
		setSensitiveClipboardText: func(string) (func() (bool, error), error) {
			calls++
			return func() (bool, error) { return true, nil }, nil
		},
	})
	for _, bad := range []string{"", "a\x00b", "bad\xff"} {
		if _, err := SetSensitiveClipboardText(bad); err == nil {
			t.Fatalf("SetSensitiveClipboardText(%q) succeeded, want error", bad)
		}
	}
	if calls != 0 {
		t.Fatalf("invalid inputs invoked desktop hook %d times, want 0", calls)
	}
}
