//go:build linux && !android

package linux

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

// sentMessage is one client message the window sent to the root window.
type sentMessage struct {
	kind uint32
	data [5]uint32
}

const (
	testStateAtom             = 10
	testFullscreenAtom        = 11
	testFullscreenMonitorAtom = 12
)

// spanTestWindow is a window whose server has the given monitors, in this order, and whose
// window is at (x, y) of the screen.
func spanTestWindow(infos []randrMonitorInfo, x, y int16, sent *[]sentMessage) *window {
	api := &xcbAPI{
		sendEvent: func(_ uintptr, _ uint8, _, _ uint32, data *byte) xcbVoidCookie {
			message := (*xcbClientEvent)(unsafe.Pointer(data))
			var words [5]uint32
			for index := range words {
				words[index] = binary.LittleEndian.Uint32(message.Data[index*4:])
			}
			*sent = append(*sent, sentMessage{kind: message.Type, data: words})
			return xcbVoidCookie{}
		},
		flush: func(uintptr) int32 { return 0 },
		free:  func(unsafe.Pointer) {},
		translateCoordinates: func(uintptr, uint32, uint32, int16, int16) xcbTranslateCookie {
			return xcbTranslateCookie{}
		},
		translateCoordinatesReply: func(uintptr, xcbTranslateCookie, *unsafe.Pointer) *xcbTranslateReply {
			return &xcbTranslateReply{DstX: x, DstY: y}
		},
	}
	randr := &randrAPI{
		getMonitors: func(uintptr, uint32, uint8) xcbVoidCookie { return xcbVoidCookie{} },
		monitorsRep: func(uintptr, xcbVoidCookie, *unsafe.Pointer) *randrMonitorsReply { return &randrMonitorsReply{} },
		iterator: func(*randrMonitorsReply) randrMonitorIterator {
			return randrMonitorIterator{Data: &infos[0], Rem: int32(len(infos))}
		},
		next: func(iterator *randrMonitorIterator) {
			iterator.Rem--
			iterator.Data = (*randrMonitorInfo)(unsafe.Add(unsafe.Pointer(iterator.Data), unsafe.Sizeof(randrMonitorInfo{})))
		},
	}
	screen := &xcbScreen{Root: 1, WidthPixels: 1920, HeightPixels: 1080}
	return &window{
		api: api, connection: 1, id: 2, screen: screen, width: 800, height: 600,
		tracker: &scaleTracker{api: api, connection: 1, screen: screen, randr: randr},
		frame:   frameState{stateAtom: testStateAtom, fullscreen: testFullscreenAtom, fullscreenMonitors: testFullscreenMonitorAtom},
	}
}

func threeMonitors() []randrMonitorInfo {
	return []randrMonitorInfo{
		{Primary: 1, X: 0, Y: 0, Width: 1920, Height: 1080},
		{X: 1920, Y: 100, Width: 1280, Height: 1024},
		{X: -1280, Y: 0, Width: 1280, Height: 800},
	}
}

func TestSpanningMonitorsNeverLeavesFullscreen(t *testing.T) {
	var sent []sentMessage
	win := spanTestWindow(threeMonitors(), 2000, 300, &sent) // the window is on monitor 1

	win.enterFullscreen(true)
	// top: monitor 0 (first with the highest top), bottom: 1 (lowest bottom edge), left: 2, right: 1.
	want := []sentMessage{
		{testFullscreenMonitorAtom, [5]uint32{0, 1, 2, 1, sourceApp}},
		{testStateAtom, [5]uint32{netWMStateAdd, testFullscreenAtom, 0, sourceApp, 0}},
	}
	if len(sent) != len(want) || sent[0] != want[0] || sent[1] != want[1] {
		t.Fatalf("spanning sent %v, want %v", sent, want)
	}
	if !win.spanning {
		t.Fatal("the window does not know it spans")
	}

	// One monitor again: the one the window was on, and no state is removed.
	sent = nil
	win.enterFullscreen(false)
	if win.spanning {
		t.Fatal("the window still thinks it spans")
	}
	want = []sentMessage{
		{testFullscreenMonitorAtom, [5]uint32{1, 1, 1, 1, sourceApp}},
		{testStateAtom, [5]uint32{netWMStateAdd, testFullscreenAtom, 0, sourceApp, 0}},
	}
	if len(sent) != len(want) || sent[0] != want[0] || sent[1] != want[1] {
		t.Fatalf("going back to one monitor sent %v, want %v", sent, want)
	}
	for _, message := range sent {
		if message.kind == testStateAtom && message.data[0] == netWMStateRemove {
			t.Fatal("the switch left fullscreen")
		}
	}
}

func TestLeavingFullscreenForgetsTheSpan(t *testing.T) {
	var sent []sentMessage
	win := spanTestWindow(threeMonitors(), 10, 10, &sent)

	win.enterFullscreen(false)
	win.exitFullscreen()
	for _, message := range sent {
		if message.kind == testFullscreenMonitorAtom {
			t.Fatalf("a window that never spanned sent monitors: %v", sent)
		}
	}

	sent = nil
	win.enterFullscreen(true)
	sent = nil
	win.exitFullscreen()
	if win.spanning {
		t.Fatal("leaving fullscreen kept the span")
	}
	if len(sent) != 2 || sent[0].kind != testStateAtom || sent[0].data[0] != netWMStateRemove ||
		sent[1] != (sentMessage{testFullscreenMonitorAtom, [5]uint32{0, 0, 0, 0, sourceApp}}) {
		t.Fatalf("leaving a span sent %v, want fullscreen removed and monitor 0 named", sent)
	}
}

func TestOneMonitorHasNothingToSpan(t *testing.T) {
	var sent []sentMessage
	win := spanTestWindow(threeMonitors()[:1], 10, 10, &sent)
	win.enterFullscreen(true)
	if win.spanning || len(sent) != 1 || sent[0].kind != testStateAtom {
		t.Fatalf("one monitor spanned or sent %v", sent)
	}
}

func TestTheWindowManagerLeavingFullscreenEndsTheSpan(t *testing.T) {
	var sent []sentMessage
	win := spanTestWindow(threeMonitors(), 10, 10, &sent)
	var states []bool
	win.fullscreenHandler = func(fullscreen bool) { states = append(states, fullscreen) }
	win.observeFullscreen(true)
	win.enterFullscreen(true)
	win.observeFullscreen(true) // the property is reported again as the monitors change
	if len(states) != 1 {
		t.Fatalf("a switch to all monitors reported %v", states)
	}
	win.observeFullscreen(false)
	if win.spanning || len(states) != 2 || states[1] {
		t.Fatalf("the window manager ending fullscreen left spanning=%v, reports %v", win.spanning, states)
	}
}
