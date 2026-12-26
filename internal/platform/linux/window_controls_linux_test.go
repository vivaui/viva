//go:build !android

package linux

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestEdgesMapToXMoveResizeDirections(t *testing.T) {
	// _NET_WM_MOVERESIZE: 0 top left, 1 top, 2 top right, 3 right, 4 bottom
	// right, 5 bottom, 6 bottom left, 7 left.
	for want, edge := range []platform.WindowEdge{
		platform.EdgeTopLeft, platform.EdgeTop, platform.EdgeTopRight, platform.EdgeRight,
		platform.EdgeBottomRight, platform.EdgeBottom, platform.EdgeBottomLeft, platform.EdgeLeft,
	} {
		if got := moveResizeDirection(edge); got != uint32(want) {
			t.Errorf("edge %d = direction %d, want %d", edge, got, want)
		}
	}
}

func TestMaximizeButtonSetsBothDirections(t *testing.T) {
	var words [5]uint32
	win := &window{
		api: &xcbAPI{
			sendEvent: func(_ uintptr, _ uint8, _, _ uint32, data *byte) xcbVoidCookie {
				message := (*xcbClientEvent)(unsafe.Pointer(data))
				for index := range words {
					words[index] = binary.LittleEndian.Uint32(message.Data[index*4:])
				}
				return xcbVoidCookie{}
			},
			flush: func(uintptr) int32 { return 0 },
		},
		screen: &xcbScreen{Root: 1},
		frame: frameState{
			stateAtom:           10,
			maximizedVertical:   20,
			maximizedHorizontal: 30,
		},
	}

	// EWMH 5.7: data.l[0] is the action (0 remove, 1 add), l[1] and l[2] are
	// the properties it applies to, l[3] is the source indication (1 for a
	// normal application). The literals are the protocol's, not this package's.
	win.toggleMaximize()
	if words != [5]uint32{1, 20, 30, 1, 0} {
		t.Fatalf("maximize message = %v, want both directions added", words)
	}

	win.frame.maximized = true
	win.toggleMaximize()
	if words != [5]uint32{0, 20, 30, 1, 0} {
		t.Fatalf("restore message = %v, want both directions removed", words)
	}
}

func TestADoubleClickNeedsTwoClosePressesInTime(t *testing.T) {
	var win window
	press := func(time uint32, x, y int16) bool {
		return win.doubleClick(&xcbInputEvent{Time: time, EventX: x, EventY: y})
	}
	if press(1000, 100, 10) {
		t.Fatal("the first press is not a double click")
	}
	if !press(1200, 102, 11) {
		t.Fatal("two close presses did not make a double click")
	}
	if press(1300, 102, 11) {
		t.Fatal("a third press right after a double click made another")
	}
	if press(2000, 100, 10) || press(2600, 100, 10) {
		t.Fatal("presses far apart in time made a double click")
	}
	if press(3500, 100, 10) || press(3600, 300, 10) {
		t.Fatal("presses far apart in space made a double click")
	}
}

func TestDragSlopScalesWithDisplay(t *testing.T) {
	var win window
	if slop := win.dragSlop(); slop != 4 {
		t.Fatalf("dragSlop at 1x = %d, want 4", slop)
	}
	if slop := win.doubleClickSlop(); slop != 4 {
		t.Fatalf("doubleClickSlop at 1x = %d, want 4", slop)
	}

	win.storeScale(1.25)
	if slop := win.dragSlop(); slop != 5 {
		t.Fatalf("dragSlop at 1.25x = %d, want 5", slop)
	}
	if slop := win.doubleClickSlop(); slop != 5 {
		t.Fatalf("doubleClickSlop at 1.25x = %d, want 5", slop)
	}

	win.storeScale(2)
	if slop := win.dragSlop(); slop != 8 {
		t.Fatalf("dragSlop at 2x = %d, want 8", slop)
	}
	if slop := win.doubleClickSlop(); slop != 8 {
		t.Fatalf("doubleClickSlop at 2x = %d, want 8", slop)
	}
}

func TestTitlebarDoubleClickSlopTolerantToJitter(t *testing.T) {
	var win window
	win.storeScale(2)
	press := func(time uint32, x, y int16) bool {
		return win.doubleClick(&xcbInputEvent{Time: time, EventX: x, EventY: y})
	}
	if press(1000, 100, 10) {
		t.Fatal("the first press is not a double click")
	}
	// At 2x scale, slop is 8px. A 5px jitter between clicks is tolerated.
	if !press(1200, 105, 13) {
		t.Fatal("two presses with small cursor jitter should make a double click on HiDPI")
	}
}

// A window that opens maximized asks before it is mapped, and records the request
// so a ConfigureNotify that arrives before the manager's property does not make the
// frame report its floating bounds as the maximized one.
func TestOpeningMaximizedAsksForBothDirectionsBeforeMapping(t *testing.T) {
	var mode, kind, items uint32
	var property uint32
	var values []uint32
	win := &window{
		connection: 1, id: 2,
		api: &xcbAPI{
			changeProperty: func(_ uintptr, m uint8, _ uint32, p, k uint32, _ uint8, n uint32, data unsafe.Pointer) xcbVoidCookie {
				mode, property, kind, items = uint32(m), p, k, n
				values = append([]uint32(nil), unsafe.Slice((*uint32)(data), n)...)
				return xcbVoidCookie{}
			},
		},
		frame: frameState{
			stateAtom:           10,
			maximizedVertical:   20,
			maximizedHorizontal: 30,
		},
	}
	win.requestInitialMaximized()
	if mode != xcbPropertyReplace || property != 10 || kind != xcbAtomAtom || items != 2 {
		t.Fatalf("initial request = mode %d property %d kind %d items %d", mode, property, kind, items)
	}
	if len(values) != 2 || values[0] != 20 || values[1] != 30 {
		t.Fatalf("initial state = %v, want both directions", values)
	}
	if !win.frame.maximizePending || !win.frame.maximizeTarget {
		t.Fatalf("initial request pending=%t target=%t, want it recorded as asked for",
			win.frame.maximizePending, win.frame.maximizeTarget)
	}
}

func TestPropertyChangedIgnoresMaximizeClearWhileHidden(t *testing.T) {
	var events []bool
	reply := xcbPropertyReply{Format: 32}
	win := &window{
		id: 2,
		api: &xcbAPI{
			getProperty: func(uintptr, uint8, uint32, uint32, uint32, uint32, uint32) xcbPropertyCookie {
				return xcbPropertyCookie{}
			},
			getPropertyReply: func(uintptr, xcbPropertyCookie, *unsafe.Pointer) *xcbPropertyReply { return &reply },
			getPropertyLength: func(*xcbPropertyReply) int32 {
				return 0
			},
			free: func(unsafe.Pointer) {},
		},
		frame: frameState{
			stateAtom:           10,
			maximizedVertical:   20,
			maximizedHorizontal: 30,
			maximized:           true,
			restoreMaximized:    true,
		},
		maximizeHandler: func(maximized bool) { events = append(events, maximized) },
	}

	changed, notified, err := win.propertyChanged(&xcbPropertyEvent{Window: 2, Atom: 10})
	if err != nil {
		t.Fatalf("propertyChanged error: %v", err)
	}
	if changed || notified || !win.frame.maximized || len(events) != 0 {
		t.Fatalf("hidden clear changed=%t notified=%t maximized=%t events=%v, want preserved",
			changed, notified, win.frame.maximized, events)
	}
}

func TestSyncMaximizedIgnoresMaximizeClearWhileHidden(t *testing.T) {
	var events []bool
	reply := xcbPropertyReply{Format: 32}
	win := &window{
		id: 2,
		api: &xcbAPI{
			getProperty: func(uintptr, uint8, uint32, uint32, uint32, uint32, uint32) xcbPropertyCookie {
				return xcbPropertyCookie{}
			},
			getPropertyReply:  func(uintptr, xcbPropertyCookie, *unsafe.Pointer) *xcbPropertyReply { return &reply },
			getPropertyLength: func(*xcbPropertyReply) int32 { return 0 },
			free:              func(unsafe.Pointer) {},
		},
		frame: frameState{
			stateAtom:           10,
			maximizedVertical:   20,
			maximizedHorizontal: 30,
			maximized:           true,
			restoreMaximized:    true,
		},
		maximizeHandler: func(maximized bool) { events = append(events, maximized) },
	}
	state := &linuxWindowState{win: win}

	changed, notified, err := state.syncMaximized()
	if err != nil {
		t.Fatalf("syncMaximized error: %v", err)
	}
	if changed || notified || !win.frame.maximized || len(events) != 0 {
		t.Fatalf("hidden syncMaximized changed=%t notified=%t maximized=%t events=%v, want preserved",
			changed, notified, win.frame.maximized, events)
	}
}

func TestCommandHideAndShowRestoresMaximizedState(t *testing.T) {
	var sent [][5]uint32
	unmaps, maps := 0, 0
	api := &xcbAPI{
		unmapWindow: func(uintptr, uint32) xcbVoidCookie { unmaps++; return xcbVoidCookie{} },
		mapWindow:   func(uintptr, uint32) xcbVoidCookie { maps++; return xcbVoidCookie{} },
		changeProperty: func(uintptr, uint8, uint32, uint32, uint32, uint8, uint32, unsafe.Pointer) xcbVoidCookie {
			return xcbVoidCookie{}
		},
		internAtom: func(uintptr, uint8, uint16, *byte) xcbAtomCookie {
			return xcbAtomCookie{}
		},
		internAtomReply: func(uintptr, xcbAtomCookie, *unsafe.Pointer) *xcbAtomReply {
			return &xcbAtomReply{Atom: 40}
		},
		getProperty: func(uintptr, uint8, uint32, uint32, uint32, uint32, uint32) xcbPropertyCookie {
			return xcbPropertyCookie{}
		},
		getPropertyReply: func(uintptr, xcbPropertyCookie, *unsafe.Pointer) *xcbPropertyReply {
			return nil
		},
		free: func(unsafe.Pointer) {},
		sendEvent: func(_ uintptr, _ uint8, _, _ uint32, data *byte) xcbVoidCookie {
			message := (*xcbClientEvent)(unsafe.Pointer(data))
			var words [5]uint32
			for index := range words {
				words[index] = binary.LittleEndian.Uint32(message.Data[index*4:])
			}
			sent = append(sent, words)
			return xcbVoidCookie{}
		},
		flush: func(uintptr) int32 { return 0 },
	}
	win := &window{
		id:      2,
		screen:  &xcbScreen{Root: 1},
		api:     api,
		tracker: &scaleTracker{api: api},
		frame: frameState{
			stateAtom:           10,
			maximizedVertical:   20,
			maximizedHorizontal: 30,
			maximized:           true,
		},
	}
	state := &linuxWindowState{
		win:         win,
		application: &linuxApplication{},
	}

	if err := state.command(commandHide, nil); err != nil {
		t.Fatalf("first commandHide error: %v", err)
	}
	if !state.hidden || !win.frame.restoreMaximized || unmaps != 1 {
		t.Fatalf("after first hide: hidden=%t restoreMaximized=%t unmaps=%d", state.hidden, win.frame.restoreMaximized, unmaps)
	}

	// Simulate WM clearing maximized while hidden; a repeated hide must keep the snapshot.
	win.frame.maximized = false
	if err := state.command(commandHide, nil); err != nil {
		t.Fatalf("second commandHide error: %v", err)
	}
	if !win.frame.restoreMaximized || unmaps != 2 {
		t.Fatalf("after second hide: restoreMaximized=%t unmaps=%d, want true and 2", win.frame.restoreMaximized, unmaps)
	}

	if err := state.command(commandShow, nil); err != nil {
		t.Fatalf("commandShow error: %v", err)
	}
	if state.hidden || win.frame.restoreMaximized || maps != 1 {
		t.Fatalf("after show: hidden=%t restoreMaximized=%t maps=%d", state.hidden, win.frame.restoreMaximized, maps)
	}
	if !win.frame.maximizePending || !win.frame.maximizeTarget {
		t.Fatalf("after show: maximizePending=%t maximizeTarget=%t, want both true",
			win.frame.maximizePending, win.frame.maximizeTarget)
	}
	want := [5]uint32{netWMStateAdd, 20, 30, sourceApp, 0}
	found := false
	for _, words := range sent {
		if words == want {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("sent messages = %v, want %v", sent, want)
	}
}
