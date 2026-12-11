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

func TestPositionCoordinatesAccountForWMFrameExtents(t *testing.T) {
	gotX, gotY := positionCoordinates(200, -40, 1.5, int(windowframe.Margin(1.5)), [4]uint32{5, 7, 30, 9})
	if gotX != 292 || gotY != -93 {
		t.Fatalf("position = %d,%d, want content origin after frame offsets at 292,-93", gotX, gotY)
	}
}

func TestPositionScaleUsesDestinationMonitor(t *testing.T) {
	tracker := &scaleTracker{
		monitors: []monitorGeometry{
			{Name: "left", X: 0, Y: 0, Width: 1920, Height: 1080, WidthMM: 508, HeightMM: 286, Primary: true, valid: true},
			{Name: "right", X: 1920, Y: 0, Width: 1920, Height: 1080, WidthMM: 339, HeightMM: 191, valid: true},
		},
	}
	tracker.published.Store(&scaleInputs{})
	win := &window{width: 800, height: 600, tracker: tracker}
	win.storeScale(1)

	if got := win.positionScale(1600, 100); got != 1.5 {
		t.Fatalf("target position scale = %v, want 1.5", got)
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
