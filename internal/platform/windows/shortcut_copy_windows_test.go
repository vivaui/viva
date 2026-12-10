package windows

import (
	"testing"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

func TestWMCopyRoutesToShortcut(t *testing.T) {
	const testWindow uintptr = 0x51a001
	var got []platform.KeyEvent
	state := &windowState{
		config: platform.Config{
			OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
				got = append(got, event)
				return platform.Frame{}, true, nil
			},
		},
	}
	windowStates.Store(testWindow, state)
	defer windowStates.Delete(testWindow)

	if result := windowProc(testWindow, wmCopy, 0, 0); result != 0 {
		t.Fatalf("wmCopy returned %d, want 0", result)
	}
	if len(got) != 1 || got[0].Modifiers != input.ModifierControl || got[0].Text != "c" {
		t.Fatalf("wmCopy shortcut events = %+v, want single Ctrl+c", got)
	}
}

func TestQueuedKeyDownClearsShortcutOfferedBeforeWindowProc(t *testing.T) {
	const testWindow uintptr = 0x51a002
	shortcuts := 0
	state := &windowState{
		config: platform.Config{
			OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
				shortcuts++
				return platform.Frame{}, false, nil
			},
		},
	}
	windowStates.Store(testWindow, state)
	defer windowStates.Delete(testWindow)

	if handled := offerQueuedShortcut(&message{Window: testWindow, Kind: wmKeyDown, First: 'C'}); handled {
		t.Fatal("unmodified queued key was unexpectedly handled as a shortcut")
	}
	if !state.shortcutOffered {
		t.Fatal("offerQueuedShortcut did not mark shortcutOffered for the paired windowProc")
	}
	windowProc(testWindow, wmKeyDown, 'C', 0)
	if state.shortcutOffered {
		t.Fatal("windowProc did not clear shortcutOffered")
	}
	if shortcuts != 0 {
		t.Fatalf("shortcuts = %d, want 0", shortcuts)
	}
}
