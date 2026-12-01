//go:build linux && !android

package linux

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

func TestRequestAttentionAddsTheDemandsAttentionState(t *testing.T) {
	var words [5]uint32
	var destination, mask uint32
	win := &window{
		api: &xcbAPI{
			sendEvent: func(_ uintptr, _ uint8, target, eventMask uint32, data *byte) xcbVoidCookie {
				destination, mask = target, eventMask
				message := (*xcbClientEvent)(unsafe.Pointer(data))
				for index := range words {
					words[index] = binary.LittleEndian.Uint32(message.Data[index*4:])
				}
				return xcbVoidCookie{}
			},
			flush: func(uintptr) int32 { return 0 },
		},
		connection: 1,
		screen:     &xcbScreen{Root: 7},
		frame: frameState{
			stateAtom:        10,
			demandsAttention: 20,
		},
	}
	window := &nativeWindow{state: &linuxWindowState{win: win}}
	if err := window.RequestAttention(); err != nil {
		t.Fatal(err)
	}
	// EWMH 5.7: data.l[0] is the action, l[1] the property, l[3] the source
	// indication. The root window and the substructure mask are the protocol's.
	if destination != 7 || mask != xcbEventSubstructureRedirect|xcbEventSubstructureNotify {
		t.Fatalf("message went to root=%d mask=%#x", destination, mask)
	}
	if words != [5]uint32{netWMStateAdd, 20, 0, sourceApp, 0} {
		t.Fatalf("attention message = %v, want _NET_WM_STATE_DEMANDS_ATTENTION added", words)
	}
	if !win.attentionRequested.Load() {
		t.Fatal("the window did not remember that it asked for attention")
	}
}
