//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestGridCallbackBudgets(t *testing.T) {
	inst := &Instance{gridOwner: gridOwnerBit | 7}
	inst.active.Store(true)
	theme := ui.LightTheme()
	p := &paintScope{inst: inst, canvas: new(gfx.Canvas), theme: &theme, thread: 7, opacity: 1}
	ctx := registerPaintScope(p)
	defer unregisterPaintScope(p)
	// strC mirrors a C address as uintptr; keep this test's buffer immobile.
	data := []byte("ab")
	var pins runtime.Pinner
	pins.Pin(&data[0])
	defer pins.Unpin()
	text := strC{Data: uintptr(unsafe.Pointer(&data[0])), Len: 2}
	run := gridRunC{Column: gridMaxColumns - 2, Bytes: 2, Cells: 2}
	line := gridLineC{Width: 800000, Height: 16, Runs: &run, RunCount: 1, Text: text}
	lines := [2]gridLineC{line, line}
	lines[0].Item = 9
	a := paintGridArgsC{Size: abiSizeVivaPaintGridArgs, LineCount: 2, Lines: &lines[0], CellWidth: 10, MonoFace: monoClassic}
	call := func(want int32) {
		t.Helper()
		if got := dispatchThread(ctx, opPaintGrid, unsafe.Pointer(&a), nil, 7); got != want {
			t.Fatalf("grid status %s, want %s", Status(got), Status(want))
		}
	}
	if got := dispatchThread(ctx, opPaintGrid, nil, nil, 8); got != statusWrongThread {
		t.Fatalf("foreign grid call: %s", Status(got))
	}
	p.textBytes = maxTextBytes - 3
	call(statusLimit)
	p.textBytes--
	p.gridRuns = gridMaxRuns - 1
	call(statusLimit)
	p.gridRuns--
	p.gridLines = gridMaxLines - 1
	call(statusLimit)
	p.gridLines--
	p.ops = maxPaintOpsPerCallback - 1
	call(statusLimit)
	p.ops = maxPaintOpsPerCallback - 3
	lines[1].RunCount = 0
	call(statusInvalidArg)
	lines[1] = line
	if len(p.canvas.Texts()) != 0 || len(p.canvas.AllTextRuns()) != 0 || len(p.gridItems) != 0 {
		t.Fatal("rejected batch committed a prefix")
	}
	call(statusOK)
	if p.ops != maxPaintOpsPerCallback || p.gridRuns != gridMaxRuns || p.gridLines != gridMaxLines || p.textBytes != maxTextBytes {
		t.Fatalf("charged ops/runs/lines/bytes = %d/%d/%d/%d", p.ops, p.gridRuns, p.gridLines, p.textBytes)
	}
	data[0] = '!'
	run.Cells = 1
	texts := p.canvas.Texts()
	if len(texts) != 2 || texts[0].Value != "ab" || texts[0].CellWidth != 10 || texts[0].Style.Size != theme.Metrics.FontSizeM ||
		texts[0].Style.MonoFace != gfx.MonoClassic || p.canvas.TextRuns(texts[0])[0].Cells != 2 {
		t.Fatalf("wrong grid snapshot: %+v", texts)
	}
	if _, code := p.readText(unsafe.Pointer(&text)); code != statusLimit {
		t.Fatal("grid bytes did not count against the shared text budget")
	}
}

func TestGridOwnerNamespace(t *testing.T) {
	theme := ui.LightTheme()
	inst := &Instance{gridOwner: gridOwnerBit | 7}
	inst.active.Store(true)
	p := &paintScope{inst: inst, canvas: new(gfx.Canvas), theme: &theme, opacity: 1}
	ctx := registerPaintScope(p)
	defer unregisterPaintScope(p)
	var text strC
	var pins runtime.Pinner
	pins.Pin(&text)
	defer pins.Unpin()
	a := paintTextRunsArgsC{Size: abiSizeVivaPaintTextRunsArgs, Text: uintptr(unsafe.Pointer(&text)), IdentityItem: 1}
	for _, owner := range []uint32{7, inst.gridOwner} {
		a.IdentityOwner = owner
		if code := apiPaintTextRuns(ctx, unsafe.Pointer(&a), 1); code != statusOK {
			t.Fatal(Status(code))
		}
	}
	texts := p.canvas.Texts()
	if len(texts) != 2 || texts[0].Identity != (gfx.TextIdentity{Owner: 7, Item: 1}) || !texts[1].Identity.IsZero() {
		t.Fatalf("legacy owner escaped its namespace: %+v", texts)
	}
}
