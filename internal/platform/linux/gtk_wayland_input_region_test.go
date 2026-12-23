//go:build linux && !android

package linux

import (
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestWaylandUpdateRegionsCommitsAndFlushes(t *testing.T) {
	const (
		proxyCompositor uintptr = 10
		proxyRegion     uintptr = 20
		proxyChild      uintptr = 30
		proxyViewport   uintptr = 40
		proxyDisplay    uintptr = 50
		proxyGDKWindow  uintptr = 60
		proxyGDKRegion  uintptr = 70
	)

	type wlOp struct {
		proxy  uintptr
		opcode uint32
		args   [4]wlArg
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
			var op wlOp
			op.proxy = proxy
			op.opcode = opcode
			if args != nil {
				slice := unsafe.Slice(args, 4)
				copy(op.args[:], slice)
			}
			ops = append(ops, op)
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
		s:         &wlSession{c: c, compositor: proxyCompositor, display: proxyDisplay},
		w:         w,
		child:     proxyChild,
		viewport:  proxyViewport,
		gdkWindow: proxyGDKWindow,
	}

	// First update while maximized: cuts out only the titlebar strip and commits + flushes.
	s.updateRegions(w, 800, 600)
	if flushes != 1 {
		t.Fatalf("flushes after initial update = %d, want 1", flushes)
	}
	if len(subtracts) != 1 {
		t.Fatalf("maximized subtracts = %v, want only titlebar strip", subtracts)
	}
	sawSetInput, sawCommit := false, false
	for _, op := range ops {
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
