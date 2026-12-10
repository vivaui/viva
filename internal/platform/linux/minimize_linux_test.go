//go:build !android

package linux

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

func TestDesktopMinimizeIsPostedBeforeTheX11ManagerRequest(t *testing.T) {
	var properties []titleProperty
	win := newTitleTestWindow(t, &properties)
	win.screen = &xcbScreen{Root: 99}
	win.frame.changeStateAtom = 77
	var messages []xcbClientEvent
	var targets []uint32
	win.api.sendEvent = func(_ uintptr, _ uint8, target uint32, _ uint32, data *byte) xcbVoidCookie {
		messages = append(messages, *(*xcbClientEvent)(unsafe.Pointer(data)))
		targets = append(targets, target)
		return xcbVoidCookie{}
	}
	window := &nativeWindow{state: &linuxWindowState{win: win}}
	if err := window.Minimize(); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || targets[0] != win.id || binary.LittleEndian.Uint32(messages[0].Data[:4]) != commandMinimize {
		t.Fatalf("queued minimize=%+v targets=%v", messages, targets)
	}
	if err := window.state.command(commandMinimize, nil); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || targets[1] != 99 || messages[1].Type != 77 || binary.LittleEndian.Uint32(messages[1].Data[:4]) != iconicState {
		t.Fatalf("manager minimize=%+v targets=%v", messages, targets)
	}
}
