//go:build !android

package linux

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform/windowframe"
)

func TestSetPositionCommandUsesLogicalContentOrigin(t *testing.T) {
	var gotX, gotY int32
	var gotMask uint16
	flushed := false
	win := &window{
		id:     7,
		margin: windowframe.Margin(1.5),
		api: &xcbAPI{
			configureWindow: func(_ uintptr, window uint32, mask uint16, values *uint32) xcbVoidCookie {
				if window != 7 {
					t.Fatalf("configured window = %d, want 7", window)
				}
				gotMask = mask
				pos := unsafe.Slice(values, 2)
				gotX, gotY = int32(pos[0]), int32(pos[1])
				return xcbVoidCookie{}
			},
			flush: func(uintptr) int32 {
				flushed = true
				return 1
			},
		},
	}
	win.storeScale(1.5)
	state := &linuxWindowState{win: win}
	data := make([]byte, 12)
	binary.LittleEndian.PutUint32(data[0:4], commandSetPosition)
	binary.LittleEndian.PutUint32(data[4:8], uint32(int32(200)))
	negY := int32(-40)
	binary.LittleEndian.PutUint32(data[8:12], uint32(negY))
	if err := state.command(commandSetPosition, data); err != nil {
		t.Fatal(err)
	}
	margin := int32(windowframe.Margin(1.5))
	if want := int32(300) - margin; gotX != want {
		t.Fatalf("configured x = %d, want %d", gotX, want)
	}
	if want := int32(-60) - margin; gotY != want {
		t.Fatalf("configured y = %d, want %d", gotY, want)
	}
	if want := uint16(xcbConfigWindowX | xcbConfigWindowY); gotMask != want {
		t.Fatalf("configure mask = %#x, want %#x", gotMask, want)
	}
	if !flushed {
		t.Fatal("position request was not flushed")
	}
}

func TestSetPositionCommandIgnoresMinimizedAndMaximizedWindows(t *testing.T) {
	configured := false
	win := &window{
		id:        7,
		minimized: true,
		api: &xcbAPI{
			configureWindow: func(uintptr, uint32, uint16, *uint32) xcbVoidCookie {
				configured = true
				return xcbVoidCookie{}
			},
		},
	}
	state := &linuxWindowState{win: win}
	data := make([]byte, 12)
	binary.LittleEndian.PutUint32(data[0:4], commandSetPosition)
	binary.LittleEndian.PutUint32(data[4:8], 100)
	binary.LittleEndian.PutUint32(data[8:12], 120)
	if err := state.command(commandSetPosition, data); err != nil {
		t.Fatal(err)
	}
	if configured {
		t.Fatal("minimized window was moved")
	}
	win.minimized = false
	win.frame.maximized = true
	if err := state.command(commandSetPosition, data); err != nil {
		t.Fatal(err)
	}
	if configured {
		t.Fatal("maximized window was moved")
	}
}
