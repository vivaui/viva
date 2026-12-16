//go:build linux && vivagtk

package linux

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

// The text another client copied is what ClipboardText returns on a GTK window, whichever display
// GTK opened. GitHub issue 589: on a Wayland session GTK's own read answered NULL for every
// external owner, ClipboardText returned "" with no error, and Paste did nothing, while the
// X11 selection held the text.
//
// The copy is made by a separate process, so the owner is never this process's own offer. The
// owner is a GTK client that either copies plain text ("gtk": every text target GTK offers) or
// offers nothing but text/plain;charset=utf-8 ("mime": what a browser's copy can look like).
// VIVA_TEST_GTK_CLIPBOARD_OWNER selects it.
func TestGTKClipboardReadsExternalCopyNative(t *testing.T) {
	backend := os.Getenv("VIVA_TEST_GTK_CLIPBOARD_READ")
	if backend != "x11" && backend != "wayland" {
		t.Skip("requires a private GTK display")
	}
	mode := os.Getenv("VIVA_TEST_GTK_CLIPBOARD_OWNER")
	if mode != "gtk" && mode != "mime" {
		t.Fatalf("VIVA_TEST_GTK_CLIPBOARD_OWNER = %q, want gtk or mime", mode)
	}
	const copied = "copied by another client: 你好, clipboard"
	owner := exec.Command("python3", "-c", clipboardOwnerScript, copied, mode)
	owner.Env = os.Environ()
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	owner.Stderr = os.Stderr
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = owner.Process.Kill()
		_ = owner.Wait()
	})
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		ready <- strings.TrimSpace(line)
	}()
	select {
	case line := <-ready:
		if line != "ready" {
			t.Fatalf("the clipboard owner reported %q", line)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the clipboard owner did not take the clipboard")
	}

	result := make(chan [2]string, 1)
	err = RunGTKApplication(func(app platform.Application) error {
		if _, err := app.OpenWindow(platform.Config{Title: "Clipboard read test", Width: 200, Height: 120}); err != nil {
			return err
		}
		if gtkRunning.Load().wayland != (backend == "wayland") {
			t.Errorf("GTK did not select the %s display", backend)
		}
		go func() {
			// The window must be focused for a Wayland client to be sent the selection, and
			// focus arrives after the first frames.
			var value string
			var readErr error
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				value, readErr = ClipboardText()
				if readErr != nil || value != "" {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			errText := ""
			if readErr != nil {
				errText = readErr.Error()
			}
			result <- [2]string{value, errText}
			app.Quit()
		}()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := <-result
	if got[1] != "" {
		t.Fatalf("ClipboardText failed: %s", got[1])
	}
	if got[0] != copied {
		t.Fatalf("ClipboardText = %q, want the text another client copied, %q", got[0], copied)
	}
}

// clipboardOwnerScript is a GTK client that copies argv[1] and keeps the clipboard until killed.
// PyGObject hides gtk_clipboard_set_with_data, the call a client uses to offer chosen targets, so
// the "mime" owner makes it through ctypes.
const clipboardOwnerScript = `
import ctypes
import sys
import gi
gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
from gi.repository import Gdk, GLib, Gtk

text, mode = sys.argv[1], sys.argv[2]
window = Gtk.Window(title="clipboard owner")
window.set_default_size(100, 60)
window.show_all()
board = Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)

gtk = ctypes.CDLL("libgtk-3.so.0")
gdk = ctypes.CDLL("libgdk-3.so.0")

class Target(ctypes.Structure):
    _fields_ = [("target", ctypes.c_char_p), ("flags", ctypes.c_uint), ("info", ctypes.c_uint)]

GET = ctypes.CFUNCTYPE(None, ctypes.c_void_p, ctypes.c_void_p, ctypes.c_uint, ctypes.c_void_p)
CLEAR = ctypes.CFUNCTYPE(None, ctypes.c_void_p, ctypes.c_void_p)
gtk.gtk_selection_data_set.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_int]
gtk.gtk_selection_data_get_target.restype = ctypes.c_void_p
gtk.gtk_selection_data_get_target.argtypes = [ctypes.c_void_p]
gtk.gtk_clipboard_get.restype = ctypes.c_void_p
gdk.gdk_atom_intern.restype = ctypes.c_void_p
gdk.gdk_atom_intern.argtypes = [ctypes.c_char_p, ctypes.c_int]
gtk.gtk_clipboard_set_with_data.argtypes = [ctypes.c_void_p, ctypes.POINTER(Target), ctypes.c_uint, GET, CLEAR, ctypes.c_void_p]
gtk.gtk_clipboard_set_with_data.restype = ctypes.c_int

MIME = b"text/plain;charset=utf-8"
data = text.encode()

@GET
def get(clipboard, selection, info, owner):
    gtk.gtk_selection_data_set(selection, gtk.gtk_selection_data_get_target(selection), 8, data, len(data))

@CLEAR
def clear(clipboard, owner):
    pass

targets = (Target * 1)(Target(MIME, 0, 0))

def copy():
    if mode == "mime":
        clipboard = gtk.gtk_clipboard_get(gdk.gdk_atom_intern(b"CLIPBOARD", 0))
        if not gtk.gtk_clipboard_set_with_data(clipboard, targets, 1, get, clear, None):
            print("set_with_data failed", flush=True)
            return False
    else:
        board.set_text(text, -1)
        board.store()
    print("ready", flush=True)
    return False

GLib.timeout_add(800, copy)
Gtk.main()
`
