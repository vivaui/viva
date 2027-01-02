package linux

import (
	"os"
	"testing"
)

// A window that owns the clipboard answers from what it holds: asking the X
// server would need the event loop that is calling here.
func TestClipboardHTMLAnswersFromTheOwnWindow(t *testing.T) {
	recorder := &selectionRecorder{masks: map[uint32]uint32{}, incrAtom: 77}
	win := &window{api: recorder.api(), connection: 1, id: 2, clipboardAtom: 10, utf8Atom: 11, textAtom: 12, targetsAtom: 13, htmlAtom: 17, uriListAtom: 15, gnomeFilesAtom: 16}
	previousWindow, previousHooks := activeWindow.Load(), shellHooks.Load()
	activeWindow.Store(win)
	shellHooks.Store(nil)
	t.Cleanup(func() {
		activeWindow.Store(previousWindow)
		shellHooks.Store(previousHooks)
	})
	if err := SetClipboardHTML("<b>加粗</b>", "加粗"); err != nil {
		t.Fatal(err)
	}
	if html, err := ClipboardHTML(); err != nil || html != "<b>加粗</b>" {
		t.Fatalf("html = %q, %v", html, err)
	}
	if err := SetClipboardText("plain"); err != nil {
		t.Fatal(err)
	}
	if html, err := ClipboardHTML(); err != nil || html != "" {
		t.Fatalf("after a plain copy: html = %q, %v", html, err)
	}
}

// TestClipboardHTMLFromAnotherClient reads what another X11 client owns. It
// needs a display whose clipboard already offers VIVA_X11_CLIPBOARD_HTML, empty
// for one that offers plain text only:
//
//	printf '<b>x</b>' | xclip -selection clipboard -t text/html
//	VIVA_X11_CLIPBOARD_HTML='<b>x</b>' go test ./internal/platform/linux -run FromAnotherClient
func TestClipboardHTMLFromAnotherClient(t *testing.T) {
	want, set := os.LookupEnv("VIVA_X11_CLIPBOARD_HTML")
	if !set {
		t.Skip("set VIVA_X11_CLIPBOARD_HTML to what the clipboard of DISPLAY offers")
	}
	if html, err := ClipboardHTML(); err != nil || html != want {
		t.Fatalf("html = %q, %v, want %q", html, err, want)
	}
}
