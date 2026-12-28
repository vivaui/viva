//go:build windows

package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

func TestShortcutTextNormalizesWindowsVirtualKeys(t *testing.T) {
	for key, want := range map[uintptr]string{'A': "a", 'Z': "z", '0': "0", '9': "9", 0x70: ""} {
		if got := shortcutText(key); got != want {
			t.Fatalf("shortcutText(%d) = %q, want %q", key, got, want)
		}
	}
}

func TestChordKeyTextKeepsLettersAndDigitsLayoutIndependent(t *testing.T) {
	for key, want := range map[uintptr]string{'A': "a", '9': "9", 0x70: "", 0x20: ""} {
		if got := chordKeyText(key, 0, false); got != want {
			t.Fatalf("chordKeyText(%#x) = %q, want %q", key, got, want)
		}
	}
}

// TestChordKeyTextNamesPunctuationKeys checks the OEM keys under a layout whose
// characters are known, the US one and the Chinese one that types the same.
func TestChordKeyTextNamesPunctuationKeys(t *testing.T) {
	layout, _, _ := getKeyboardLayout.Call(0)
	if language := layout & 0xffff; language != 0x0409 && language != 0x0804 {
		t.Skipf("keyboard layout %#x is not US-like", language)
	}
	for _, test := range []struct {
		vk, scan uintptr
		shift    bool
		want     string
	}{
		{0xbc, 0x33, false, ","}, {0xbc, 0x33, true, "<"},
		{0xbb, 0x0d, false, "="}, {0xbb, 0x0d, true, "+"},
		{0xbd, 0x0c, false, "-"}, {0xbf, 0x35, false, "/"},
	} {
		if got := chordKeyText(test.vk, test.scan<<16, test.shift); got != test.want {
			t.Errorf("chordKeyText(%#x, shift %v) = %q, want %q", test.vk, test.shift, got, test.want)
		}
	}
}

func TestCtrlCShortcutCarriesConsoleRecord(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var original, keys [256]byte
	if ok, _, err := getKeyboardState.Call(uintptr(unsafe.Pointer(&original[0]))); ok == 0 {
		t.Fatal(err)
	}
	setState := user.NewProc("SetKeyboardState")
	defer setState.Call(uintptr(unsafe.Pointer(&original[0])))
	keys[0x11], keys[0xa2], keys['C'] = 0x80, 0x80, 0x80
	if ok, _, err := setState.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
		t.Fatal(err)
	}
	state := windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true, KeyReleases: true}}
	var got platform.KeyEvent
	state.config.OnShortcut = func(e platform.KeyEvent) (platform.Frame, bool, error) { got = e; return platform.Frame{}, true, nil }
	for _, flags := range []uintptr{0x2e<<16 | 1, 1<<30 | 0x2e<<16 | 3} {
		if !state.offerShortcut('C', flags, modifiers()) {
			t.Fatal("Ctrl+C not handled")
		}
		w := got.Win32
		if got.Text != "c" || got.Modifiers != input.ModifierControl || got.Code != 0x2e || got.Repeat != (flags>>30 != 0) ||
			w.VirtualKey != 'C' || w.ScanCode != 0x2e || w.Unicode != 3 || w.ControlState != 8 || w.Repeat != uint16(flags) {
			t.Fatalf("Ctrl+C flags=%#x: %+v", flags, got)
		}
	}
}

func TestConsoleControlStateFromKeyboardSnapshot(t *testing.T) {
	for _, tc := range []struct {
		vk   byte
		want uint16
	}{
		{0xa5, 1}, {0xa4, 2}, {0xa3, 4}, {0xa2, 8}, {0x10, 16},
		{0x90, 32}, {0x91, 64}, {0x14, 128},
	} {
		var keys [256]byte
		keys[tc.vk] = 0x80
		if tc.want >= 32 {
			keys[tc.vk] = 1
		}
		if got := win32ControlState(1<<24, &keys); got != tc.want|0x100 {
			t.Errorf("vk=%#x: state=%#x, want %#x", tc.vk, got, tc.want|0x100)
		}
		keys[tc.vk] ^= 0x81
		if got := win32ControlState(0, &keys); got != 0 {
			t.Errorf("vk=%#x: wrong bit set state=%#x", tc.vk, got)
		}
	}
}

func BenchmarkHandledTerminalShortcut(b *testing.B) {
	state := windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true, KeyReleases: true}}
	state.config.OnShortcut = func(platform.KeyEvent) (platform.Frame, bool, error) { return platform.Frame{}, true, nil }
	b.ReportAllocs()
	for b.Loop() {
		if !state.offerShortcut('C', 0x2e<<16|1, input.ModifierControl) {
			b.Fatal("shortcut declined")
		}
	}
}
