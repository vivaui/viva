//go:build linux

package linux

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestWaylandUpdateRegionsCommitsAndFlushes(t *testing.T) {
	const (
		proxyCompositor    uintptr = 10
		proxyRegion        uintptr = 20
		proxyChild         uintptr = 30
		proxyContent       uintptr = 35
		proxyViewport      uintptr = 40
		proxyChildViewport uintptr = 45
		proxyDisplay       uintptr = 50
		proxyGDKWindow     uintptr = 60
		proxyGDKRegion     uintptr = 70
	)

	type wlOp struct {
		proxy  uintptr
		opcode uint32
	}
	var ops []wlOp
	var flushes int
	var subtracts [][4]int32

	c := &wlClient{
		core: map[string]uintptr{"wl_region": 99},
		version: func(proxy uintptr) uint32 {
			return 4
		},
		marshal: func(proxy uintptr, opcode uint32, iface uintptr, version uint32, flags uint32, args *wlArg) uintptr {
			// The payload length varies by request. Only routing and ordering
			// are observed here; the region geometry is checked below.
			ops = append(ops, wlOp{proxy: proxy, opcode: opcode})
			if proxy == proxyCompositor && opcode == 1 {
				return proxyRegion
			}
			return 0
		},
		flush: func(display uintptr) int32 {
			if display != proxyDisplay {
				t.Errorf("flushed display = %d, want %d", display, proxyDisplay)
			}
			flushes++
			return 0
		},
	}

	g := &gtkLibrary{
		cairoRegionRect: func(rect *[4]int32) uintptr {
			return proxyGDKRegion
		},
		cairoRegionUnion: func(region uintptr, rect *[4]int32) int32 {
			return 0
		},
		cairoRegionSubtract: func(region uintptr, rect *[4]int32) int32 {
			subtracts = append(subtracts, *rect)
			return 0
		},
		gdkWindowInputShape: func(window, region uintptr, x, y int32) {},
		cairoRegionDestroy:  func(region uintptr) {},
	}

	w := &gtkWindow{
		g:         g,
		scale:     1,
		maximized: true,
		config: platform.Config{
			WindowMode:     platform.WindowCustomTitlebar,
			TitlebarHeight: 36,
		},
	}
	s := &waylandSurface{
		s:             &wlSession{c: c, compositor: proxyCompositor, display: proxyDisplay},
		w:             w,
		child:         proxyChild,
		content:       proxyContent,
		viewport:      proxyViewport,
		childViewport: proxyChildViewport,
		gdkWindow:     proxyGDKWindow,
	}

	// First update while maximized: cuts out only the titlebar strip and commits + flushes.
	s.updateRegions(w, 800, 600)
	if flushes != 1 {
		t.Fatalf("flushes after initial update = %d, want 1", flushes)
	}
	if len(subtracts) != 1 {
		t.Fatalf("maximized subtracts = %v, want only titlebar strip", subtracts)
	}
	sawSetInput, sawCommit, sawContentViewport, sawChildViewport, sawContentCommit := false, false, false, false, false
	for _, op := range ops {
		if op.proxy == proxyViewport && op.opcode == 2 {
			sawContentViewport = true
		}
		if op.proxy == proxyChildViewport && op.opcode == 2 {
			sawChildViewport = true
		}
		if op.proxy == proxyContent && op.opcode == 6 {
			sawContentCommit = true
		}
		if op.proxy == proxyChild && op.opcode == 5 {
			sawSetInput = true
		}
		if op.proxy == proxyChild && op.opcode == 6 {
			if !sawSetInput {
				t.Fatal("wl_surface.commit sent before set_input_region")
			}
			sawCommit = true
		}
	}
	if !sawSetInput || !sawCommit {
		t.Fatalf("expected set_input_region and commit on child surface; ops=%+v", ops)
	}
	if !sawContentViewport || !sawChildViewport || !sawContentCommit {
		t.Fatalf("expected viewport updates on both surfaces and content commit; ops=%+v", ops)
	}

	// Calling again with identical geometry and state should be a no-op.
	ops = nil
	subtracts = nil
	s.updateRegions(w, 800, 600)
	if len(ops) != 0 || flushes != 1 {
		t.Fatalf("expected no-op on unchanged region; ops=%+v flushes=%d", ops, flushes)
	}

	// Unmaximizing with regionsDirty restores the 6px left/right/bottom resize borders and commits.
	w.maximized = false
	w.regionsDirty = true
	s.updateRegions(w, 800, 600)
	if flushes != 2 {
		t.Fatalf("flushes after unmaximize = %d, want 2", flushes)
	}
	if len(subtracts) != 4 {
		t.Fatalf("unmaximized subtracts = %v, want titlebar strip + 3 resize borders", subtracts)
	}
	sawSetInput, sawCommit = false, false
	for _, op := range ops {
		if op.proxy == proxyChild && op.opcode == 5 {
			sawSetInput = true
		}
		if op.proxy == proxyChild && op.opcode == 6 {
			if !sawSetInput {
				t.Fatal("wl_surface.commit sent before set_input_region after unmaximize")
			}
			sawCommit = true
		}
	}
	if !sawSetInput || !sawCommit {
		t.Fatalf("expected set_input_region and commit after unmaximize; ops=%+v", ops)
	}
}

func TestWaylandContentSurfaceSeparatesRenderingFromGDKScale(t *testing.T) {
	for _, scale := range []int{1, 2, 3, 4, 5, 6, 8, 10, 12} {
		if childBufferSide%scale != 0 {
			t.Fatalf("childBufferSide=%d is not divisible by integer buffer_scale=%d", childBufferSide, scale)
		}
	}

	const (
		proxyCompositor uintptr = 10
		proxyRegion     uintptr = 20
		proxyChild      uintptr = 30
		proxyContent    uintptr = 35
		proxyDisplay    uintptr = 50
		proxyBuffer     uintptr = 80
	)
	type wlOp struct {
		proxy  uintptr
		opcode uint32
	}
	var ops []wlOp
	c := &wlClient{
		core:    map[string]uintptr{"wl_region": 99},
		version: func(proxy uintptr) uint32 { return 4 },
		marshal: func(proxy uintptr, opcode uint32, iface uintptr, version uint32, flags uint32, args *wlArg) uintptr {
			ops = append(ops, wlOp{proxy: proxy, opcode: opcode})
			if proxy == proxyCompositor && opcode == 1 {
				return proxyRegion
			}
			return 0
		},
		flush: func(display uintptr) int32 { return 0 },
	}
	s := &waylandSurface{
		s:       &wlSession{c: c, compositor: proxyCompositor, display: proxyDisplay},
		child:   proxyChild,
		content: proxyContent,
	}

	// Content surface must declare an empty input region so pointer picking hits s.child.
	s.setEmptyInputRegion(s.content)
	if len(ops) != 4 || ops[0] != (wlOp{proxyCompositor, 1}) || ops[1] != (wlOp{proxyContent, 5}) || ops[2] != (wlOp{proxyRegion, 0}) || ops[3] != (wlOp{proxyContent, 6}) {
		t.Fatalf("unexpected empty input region ops: %+v", ops)
	}

	// Releasing the static child buffer must not re-trigger deferred content presentation.
	childBuf := &wlBuffer{s: s, busy: true, static: true}
	s.childBuffer = childBuf
	s.deferred = true
	childBuf.released()
	if childBuf.busy || !s.deferred {
		t.Fatalf("static child buffer release altered deferred state: busy=%v deferred=%v", childBuf.busy, s.deferred)
	}

	// ensureChildBuffer attaches once while ready and leaves s.content untouched.
	ops = nil
	s.childBuffer = &wlBuffer{s: s, buffer: proxyBuffer, width: childBufferSide, height: childBufferSide, static: true}
	if s.ensureChildBuffer() {
		t.Fatal("ensureChildBuffer attached before childReady was true")
	}
	s.childReady = true
	if !s.ensureChildBuffer() {
		t.Fatal("ensureChildBuffer did not attach when ready")
	}
	if s.ensureChildBuffer() {
		t.Fatal("ensureChildBuffer attached twice")
	}
	for _, op := range ops {
		if op.proxy == proxyContent {
			t.Fatalf("ensureChildBuffer mutated content surface: %+v", ops)
		}
	}
	if !s.childBuffer.busy || len(ops) != 2 || ops[0] != (wlOp{proxyChild, 1}) || ops[1] != (wlOp{proxyChild, 9}) {
		t.Fatalf("unexpected ensureChildBuffer ops: %+v", ops)
	}
}
