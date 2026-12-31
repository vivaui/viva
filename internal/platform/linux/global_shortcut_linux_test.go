package linux

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestGlobalShortcutUsesUnshiftedPunctuation(t *testing.T) {
	// The French AZERTY semicolon key has period at level two. A second
	// group can offer period unshifted, and AltGr brackets are not base keys.
	keymap := &xcbKeymap{
		first: 8, last: 9, perKeycode: 8,
		keysyms: []uint32{
			';', '.', 0, 0, '[', 0, 0, 0,
			':', '/', '.', '>', 0, 0, 0, 0,
		},
	}
	for _, tc := range []struct {
		symbol uint32
		want   uint8
	}{{';', 8}, {'.', 9}, {'/', 0}, {'[', 0}} {
		if got := shortcutKeycode(keymap, tc.symbol); got != tc.want {
			t.Errorf("keycode for %q = %d, want %d", rune(tc.symbol), got, tc.want)
		}
	}
	keymap.keysyms[10] = 0
	if got := shortcutKeycode(keymap, '.'); got != 0 {
		t.Fatalf("shifted-only period resolved to keycode %d", got)
	}
}

func TestGlobalShortcutRepeatPairsDoNotRetrigger(t *testing.T) {
	var state shortcutKeyState
	if !state.event(xcbKeyPress, 1) || state.event(xcbKeyPress, 2) {
		t.Fatal("detectable auto-repeat retriggered the chord")
	}
	state.event(xcbKeyRelease, 3)
	if state.event(xcbKeyPress, 3) {
		t.Fatal("core X auto-repeat pair retriggered the chord")
	}
	state.event(xcbKeyRelease, 4)
	if !state.event(xcbKeyPress, 5) {
		t.Fatal("fresh key press was suppressed")
	}
}

func TestNativeX11GlobalShortcut(t *testing.T) {
	if os.Getenv("VIVA_NATIVE_GLOBAL_SHORTCUT_TEST") != "1" {
		t.Skip("requires an isolated X11 display")
	}
	const modifiers = gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierShift
	presses := make(chan struct{}, 1)
	stop, err := RegisterGlobalShortcut(modifiers, 'g', func() { presses <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if duplicate, err := RegisterGlobalShortcut(modifiers, 'g', func() {}); err == nil {
		duplicate()
		t.Fatal("X11 accepted a conflicting grab")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Fatal("isolated display check needs xdotool")
	}
	press := func(chords ...string) {
		t.Helper()
		if out, err := exec.Command("xdotool", append([]string{"key"}, chords...)...).CombinedOutput(); err != nil {
			t.Fatalf("trigger on Xvfb: %v: %s", err, out)
		}
		select {
		case <-presses:
		case <-time.After(2 * time.Second):
			t.Fatal("X11 hotkey did not dispatch")
		}
	}
	press("ctrl+alt+shift+g")
	press("Caps_Lock", "ctrl+alt+shift+g")
	stop()
	stop()
	again, err := RegisterGlobalShortcut(modifiers, 'g', func() {})
	if err != nil {
		t.Fatalf("stop did not release the grab: %v", err)
	}
	again()
}
