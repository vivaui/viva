//go:build darwin || linux || windows

package capi

import (
	"math"
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

func TestIconCommandCacheReusesStableSliceAndHitsGfxCache(t *testing.T) {
	inst := new(Instance)
	s := &scope{inst: inst}

	cmds := []pathCommandC{
		{Kind: iconCommandMove, X: 2, Y: 12},
		{Kind: iconCommandLine, X: 9, Y: 19},
		{Kind: iconCommandLine, X: 22, Y: 5},
	}
	var pinner runtime.Pinner
	pinner.Pin(&cmds[0])
	defer pinner.Unpin()
	args := iconArgsC{
		Size:         abiSizeVivaIconArgs,
		ViewBox:      24,
		ViewHeight:   24,
		Stroke:       2,
		Cap:          uint32(gfx.CapRound),
		Join:         uint32(gfx.JoinRound),
		CommandCount: uint32(len(cmds)),
		Commands:     uintptr(unsafe.Pointer(&cmds[0])),
	}
	ptr := unsafe.Pointer(&args)

	first, code := readIconArgs(ptr, s)
	if code != statusOK || len(first.commands) != 3 {
		t.Fatalf("first readIconArgs: code=%d len=%d", code, len(first.commands))
	}
	s.finishIconCache()

	// Next draw reuses the published cache and gets the exact same backing array.
	s2 := &scope{inst: inst, iconCache: inst.iconCache.Swap(nil)}
	second, code := readIconArgs(ptr, s2)
	if code != statusOK || len(second.commands) != 3 {
		t.Fatalf("second readIconArgs: code=%d len=%d", code, len(second.commands))
	}
	if &first.commands[0] != &second.commands[0] {
		t.Fatal("repeated identical icon allocated a new command slice instead of reusing cached slice")
	}

	// Steady-state cache hits must allocate zero Go heap objects.
	allocs := testing.AllocsPerRun(20, func() {
		s2.iconCommands = 0
		got, st := readIconArgs(ptr, s2)
		if st != statusOK || &got.commands[0] != &first.commands[0] {
			t.Fatalf("cache hit mismatch: st=%d", st)
		}
	})
	if allocs != 0 {
		t.Fatalf("cached readIconArgs allocated %.1f allocs/run, want 0", allocs)
	}

	// Drawing the returned gfx.Icon on a gfx.Canvas must hit gfx's pointer-keyed
	// icon cache across frames (0 allocations on steady-state DrawIcon).
	var canvas gfx.Canvas
	bounds := gfx.Rect{X: 4, Y: 4, Width: 20, Height: 20}
	icon := gfx.Icon{
		ViewBox:    second.viewBox,
		ViewHeight: second.viewH,
		Stroke:     second.stroke,
		Cap:        gfx.StrokeCap(second.cap),
		Join:       gfx.StrokeJoin(second.join),
		Commands:   second.commands,
	}
	tint := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	canvas.DrawIcon(icon, bounds, tint)
	canvas.Reset()
	canvas.DrawIcon(icon, bounds, tint)
	gfxAllocs := testing.AllocsPerRun(20, func() {
		canvas.Reset()
		s2.iconCommands = 0
		got, st := readIconArgs(ptr, s2)
		if st != statusOK {
			t.Fatalf("readIconArgs: %d", st)
		}
		canvas.DrawIcon(gfx.Icon{
			ViewBox:    got.viewBox,
			ViewHeight: got.viewH,
			Stroke:     got.stroke,
			Cap:        gfx.StrokeCap(got.cap),
			Join:       gfx.StrokeJoin(got.join),
			Commands:   got.commands,
		}, bounds, tint)
	})
	if gfxAllocs != 0 {
		t.Fatalf("cached icon DrawIcon allocated %.1f allocs/run, want 0 (gfx icon cache miss)", gfxAllocs)
	}

	// Mutating the plugin's borrowed buffer must not alter the cached slice,
	// and must produce a fresh validated slice for the new geometry.
	cmds[0].X = 6
	changed, code := readIconArgs(ptr, s2)
	if code != statusOK || len(changed.commands) != 3 {
		t.Fatalf("changed readIconArgs: code=%d", code)
	}
	if first.commands[0].Point.X != 2 {
		t.Fatalf("mutating plugin buffer corrupted cached slice: X=%v", first.commands[0].Point.X)
	}
	if changed.commands[0].Point.X != 6 || &changed.commands[0] == &first.commands[0] {
		t.Fatal("modified icon commands did not produce a distinct slice")
	}

	// Changing metadata (e.g. stroke) produces a distinct cache entry.
	args.Stroke = 3
	diffStroke, code := readIconArgs(ptr, s2)
	if code != statusOK || &diffStroke.commands[0] == &changed.commands[0] {
		t.Fatal("different stroke metadata reused previous slice")
	}

	// Invalid command payloads are rejected and never cached.
	cmds[0].X = float32(math.NaN())
	beforeTotal := s2.iconCache.total
	if _, code := readIconArgs(ptr, s2); code != statusInvalidArg {
		t.Fatalf("NaN icon command: code=%d, want INVALID_ARG", code)
	}
	if s2.iconCache.total != beforeTotal {
		t.Fatal("invalid icon was added to cache")
	}

	// Bounded cache eviction keeps total <= maxCachedIcons.
	cmds[0].X = 1
	for i := 0; i < maxCachedIcons+16; i++ {
		s2.iconCommands = 0
		cmds[0].Y = float32(i)
		if _, code := readIconArgs(ptr, s2); code != statusOK {
			t.Fatalf("bounded fill %d: code=%d", i, code)
		}
	}
	if s2.iconCache.total > maxCachedIcons {
		t.Fatalf("icon cache grew past bound: %d > %d", s2.iconCache.total, maxCachedIcons)
	}
}
