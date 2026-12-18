//go:build darwin || linux

package capi_test

import (
	"sync/atomic"
	"testing"

	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/ui"
)

func openInvalidationLibrary(t *testing.T) library {
	t.Helper()
	if invalidationClientPath == "" {
		t.Fatal("invalidation client library was not built")
	}
	lib, err := openLibrary(invalidationClientPath)
	if err != nil {
		t.Fatalf("open invalidation client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func invalidationCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("invalidation client symbol %s: %v", name, err)
	}
	return callPlugin(sym, instance, a, b)
}

func invalidationMount(t *testing.T, lib library, scene uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount invalidation client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	inst := slot.InstancePointer()
	if st := invalidationCall(t, lib, "viva_inv_set_scene", inst, uint64(scene), 0); st != 0 {
		t.Fatalf("set scene: %s", capi.Status(st))
	}
	if st := invalidationCall(t, lib, "viva_inv_reset_stats", inst, 0, 0); st != 0 {
		t.Fatalf("reset stats: %s", capi.Status(st))
	}
	return slot
}

func invalidationStat(t *testing.T, lib library, slot *capi.Instance, which uint32) int {
	t.Helper()
	return int(invalidationCall(t, lib, "viva_inv_stat", slot.InstancePointer(), uint64(which), 0))
}

func invalidationStatuses(t *testing.T, lib library, slot *capi.Instance) []int32 {
	t.Helper()
	inst := slot.InstancePointer()
	n := int(invalidationCall(t, lib, "viva_inv_status_count", inst, 0, 0))
	out := make([]int32, n)
	for i := range out {
		out[i] = invalidationCall(t, lib, "viva_inv_status", inst, uint64(i), 0)
	}
	return out
}

func invalidationCounterDelta(before, after capi.Counters) (memo, miss, hit, child int64) {
	return after.Memo - before.Memo, after.MemoMiss - before.MemoMiss, after.MemoHit - before.MemoHit,
		after.ChildCallbacks - before.ChildCallbacks
}

// TestMemoContentVersionPartialInvalidation drives a plugin with two versioned
// subtrees and an unversioned sibling. A static frame declares nothing again;
// bumping one subtree's version and asking for a redraw re-declares only that
// subtree, and the sibling still updates when its own version moves.
func TestMemoContentVersionPartialInvalidation(t *testing.T) {
	lib := openInvalidationLibrary(t)
	slot := invalidationMount(t, lib, 0)
	inst := slot.InstancePointer()

	var wakes atomic.Int32
	slot.Wake = func() { wakes.Add(1) }
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			slot.View()
		})
	})

	// Initial paint declares every subtree once.
	if got := []int{
		invalidationStat(t, lib, slot, 0), // draw
		invalidationStat(t, lib, slot, 1), // memo A children
		invalidationStat(t, lib, slot, 2), // memo B children
		invalidationStat(t, lib, slot, 3), // plain sibling children
	}; got[0] != 1 || got[1] != 1 || got[2] != 1 || got[3] != 1 {
		t.Fatalf("initial paint counts draw/A/B/plain = %v, want [1 1 1 1]", got)
	}
	if snap := driver.Snapshot(); !hasLabel(snap, "Header") || !hasLabel(snap, "A version 7") ||
		!hasLabel(snap, "B version 8") || !hasLabel(snap, "Plain") {
		t.Fatalf("initial labels missing plugin content: %v", labels(snap))
	}

	// A host repaint with no accepted redraw keeps the whole slot: the plugin
	// draw and every subtree callback stay where they were.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if d, a, b, p := invalidationStat(t, lib, slot, 0), invalidationStat(t, lib, slot, 1),
		invalidationStat(t, lib, slot, 2), invalidationStat(t, lib, slot, 3); d != 1 || a != 1 || b != 1 || p != 1 {
		t.Fatalf("static repaint declared again: draw=%d A=%d B=%d plain=%d", d, a, b, p)
	}

	// The host invalidates the slot with no content-version change: the plugin
	// draw and its unversioned sibling declare again, both versioned subtrees
	// are cache hits and their children callbacks are not called.
	before := capi.Stats()
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after := capi.Stats()
	draw, a, b, p := invalidationStat(t, lib, slot, 0), invalidationStat(t, lib, slot, 1),
		invalidationStat(t, lib, slot, 2), invalidationStat(t, lib, slot, 3)
	if draw != 2 || a != 1 || b != 1 || p != 2 {
		t.Fatalf("static subtree redeclared on host invalidation: draw=%d A=%d B=%d plain=%d", draw, a, b, p)
	}
	memo, miss, hit, child := invalidationCounterDelta(before, after)
	if memo != 2 || miss != 0 || hit != 2 || child != 2 {
		t.Fatalf("static invalidation stats: memo=%d miss=%d hit=%d childCallbacks=%d, want 2/0/2/2",
			memo, miss, hit, child)
	}

	// Bumping only subtree A and requesting a redraw from the plugin: A misses
	// once, B is still a cache hit, and the plain sibling declares again.
	before = capi.Stats()
	wakes.Store(0)
	if st := invalidationCall(t, lib, "viva_inv_bump_a", inst, 2, 0); st != 0 {
		t.Fatalf("bump A: %s", capi.Status(st))
	}
	if wakes.Load() != 1 {
		t.Fatalf("plugin redraw request woke the host %d times, want 1", wakes.Load())
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after = capi.Stats()
	draw, a, b, p = invalidationStat(t, lib, slot, 0), invalidationStat(t, lib, slot, 1),
		invalidationStat(t, lib, slot, 2), invalidationStat(t, lib, slot, 3)
	if draw != 3 || a != 2 || b != 1 || p != 3 {
		t.Fatalf("partial invalidation of A: draw=%d A=%d B=%d plain=%d, want 3/2/1/3", draw, a, b, p)
	}
	memo, miss, hit, child = invalidationCounterDelta(before, after)
	if memo != 2 || miss != 1 || hit != 1 || child != 3 {
		t.Fatalf("partial invalidation stats: memo=%d miss=%d hit=%d childCallbacks=%d, want 2/1/1/3",
			memo, miss, hit, child)
	}
	snap := driver.Snapshot()
	if !hasLabel(snap, "A version 2") || !hasLabel(snap, "B version 8") {
		t.Fatalf("after A invalidation labels: %v", labels(snap))
	}

	// Bumping subtree B updates the sibling that was never invalidated.
	wakes.Store(0)
	if st := invalidationCall(t, lib, "viva_inv_bump_b", inst, 3, 0); st != 0 {
		t.Fatalf("bump B: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	draw, a, b, p = invalidationStat(t, lib, slot, 0), invalidationStat(t, lib, slot, 1),
		invalidationStat(t, lib, slot, 2), invalidationStat(t, lib, slot, 3)
	if draw != 4 || a != 2 || b != 2 || p != 4 {
		t.Fatalf("sibling update of B: draw=%d A=%d B=%d plain=%d, want 4/2/2/4", draw, a, b, p)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "A version 2") || !hasLabel(snap, "B version 3") {
		t.Fatalf("after B invalidation labels: %v", labels(snap))
	}

	// Disabling the slot stops the plugin: further paints declare nothing and
	// call no subtree callback again. The plugin instance is destroyed by
	// Disable, so the host counters are the record from here on.
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	before = capi.Stats()
	for i := 0; i < 2; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	after = capi.Stats()
	if memo, miss, hit, child := invalidationCounterDelta(before, after); memo != 0 || miss != 0 || hit != 0 || child != 0 {
		t.Fatalf("disabled paints touched memo counters: memo=%d miss=%d hit=%d child=%d", memo, miss, hit, child)
	}
	if draw := after.PluginDraw - before.PluginDraw; draw != 0 {
		t.Fatalf("disabled paints drew the plugin %d times, want 0", draw)
	}
	if snap := driver.Snapshot(); hasLabel(snap, "A version 2") || hasLabel(snap, "Header") {
		t.Fatalf("disabled slot still painted plugin content: %v", labels(snap))
	}
}

func goMemoScene() {
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		ui.Text("Header")
		ui.KeyInt(10)
		ui.MemoOn(uint64(7), func() {
			ui.Text("A version 7")
		}).Grow(0).Gap(4)
		ui.KeyInt(20)
		ui.MemoOn(uint64(8), func() {
			ui.Text("B version 8")
			ui.Button("B button")
		}).Grow(0).Gap(4)
		ui.KeyInt(30)
		ui.Column().Grow(0).Gap(4).Children(func() {
			ui.Text("Plain")
		})
	})
}

// TestMemoMatchesGoReference declares two versioned subtrees (one holding a
// button) and an unversioned Column sibling in C and compares labels, bounds
// and hits with the same scene built from ui.MemoOn in Go.
func TestMemoMatchesGoReference(t *testing.T) {
	lib := openInvalidationLibrary(t)
	slot := invalidationMount(t, lib, 0)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			slot.View()
		})
	})
	goDriver := openPageView(t, goMemoScene)
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if cSnap, goSnap := cDriver.Snapshot(), goDriver.Snapshot(); hitOf(t, cSnap, "B button").Bounds != hitOf(t, goSnap, "B button").Bounds {
		t.Fatalf("B button bounds: C=%v Go=%v", hitOf(t, cSnap, "B button").Bounds, hitOf(t, goSnap, "B button").Bounds)
	}
}

// TestMemoRejectsInvalidArgsAndScope covers truncated and out-of-range
// VIVA_OP_MEMO arguments, a children callback that leaves a pending key, the
// parent scope restored afterwards, and a context used after its draw returned.
func TestMemoRejectsInvalidArgsAndScope(t *testing.T) {
	lib := openInvalidationLibrary(t)
	slot := invalidationMount(t, lib, 2)
	inst := slot.InstancePointer()
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			slot.View()
		})
	})

	for _, tc := range []struct {
		which uint32
		name  string
	}{
		{6, "nil args"},
		{7, "truncated size"},
		{8, "oversized size"},
		{9, "negative grow"},
		{10, "NaN gap"},
	} {
		if got := invalidationStat(t, lib, slot, tc.which); got != int(capi.StatusInvalidArg) {
			t.Fatalf("%s status = %s, want %s", tc.name, capi.Status(int32(got)), capi.StatusInvalidArg)
		}
	}
	// The draw records the valid memo probe followed by the root column: both
	// were still declared after the invalid probes were refused.
	assertStatusesOK(t, invalidationStatuses(t, lib, slot), 2)
	if got := invalidationStat(t, lib, slot, 11); got != int(capi.StatusInvalidArg) {
		t.Fatalf("memo children leaving a pending key = %s, want %s", capi.Status(int32(got)), capi.StatusInvalidArg)
	}
	if got := invalidationStat(t, lib, slot, 12); got != int(capi.StatusOK) {
		t.Fatalf("sibling after failed memo children = %s, want OK", capi.Status(int32(got)))
	}
	if got := invalidationStat(t, lib, slot, 5); got != 1 {
		t.Fatalf("failing memo children ran %d times, want 1", got)
	}
	if snap := driver.Snapshot(); !hasLabel(snap, "After memo error") {
		t.Fatalf("parent scope was not restored after failed memo children: %v", labels(snap))
	}

	// Re-declaring the slot with the version unchanged reuses the declaration
	// from before and does not call the failing children callback again.
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := invalidationStat(t, lib, slot, 5); got != 1 {
		t.Fatalf("memo hit re-ran children: count %d, want 1", got)
	}
	if got := invalidationStat(t, lib, slot, 11); got != int(capi.StatusOK) {
		t.Fatalf("memo hit status = %s, want OK", capi.Status(int32(got)))
	}

	// Using the draw's context after it returned is refused as stale.
	if got := invalidationCall(t, lib, "viva_inv_stale_memo", inst, 0, 0); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("stale memo after draw = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if stat := invalidationStat(t, lib, slot, 13); stat != int(capi.StatusStaleCtx) {
		t.Fatalf("recorded stale memo status = %s, want %s", capi.Status(int32(stat)), capi.StatusStaleCtx)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}

	// Nothing reaches the plugin after disable.
	before := capi.Stats()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after := capi.Stats()
	if memo, miss, hit, child := invalidationCounterDelta(before, after); memo != 0 || miss != 0 || hit != 0 || child != 0 {
		t.Fatalf("disabled paint touched memo counters: memo=%d miss=%d hit=%d child=%d", memo, miss, hit, child)
	}
	if draw := after.PluginDraw - before.PluginDraw; draw != 0 {
		t.Fatalf("disabled paint drew the plugin %d times, want 0", draw)
	}
	if snap := driver.Snapshot(); hasLabel(snap, "After memo error") {
		t.Fatalf("disabled slot still painted plugin content: %v", labels(snap))
	}
}

// TestMemoViewCounterShowsReuse checks the host-visible counters on a plain
// holder scene: no device or plugin state leaks between paints.
func TestMemoViewCounterShowsReuse(t *testing.T) {
	lib := openInvalidationLibrary(t)
	slot := invalidationMount(t, lib, 0)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.View() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	before := capi.Stats()
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after := capi.Stats()
	memo, miss, hit, child := invalidationCounterDelta(before, after)
	if memo != 2 || miss != 0 || hit != 2 || child != 2 {
		t.Fatalf("host invalidation with unchanged versions: memo=%d miss=%d hit=%d child=%d", memo, miss, hit, child)
	}
}

// TestMemoConsumesTooltipAndAppliesDraw verifies that VIVA_OP_MEMO consumes
// pending TOOLTIP (rejecting it per container rules without leaking to a
// sibling or child) and attaches pending DRAW onto the memo box (including
// when children is empty).
func TestMemoConsumesTooltipAndAppliesDraw(t *testing.T) {
	lib := openInvalidationLibrary(t)
	slot := invalidationMount(t, lib, 3)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := capi.Status(invalidationStat(t, lib, slot, 14)); got != capi.StatusInvalidArg {
		t.Fatalf("tooltip before memo without children = %s, want INVALID_ARG", got)
	}
	if got := capi.Status(invalidationStat(t, lib, slot, 15)); got != capi.StatusInvalidArg {
		t.Fatalf("tooltip before memo with children = %s, want INVALID_ARG", got)
	}
	if got := invalidationStat(t, lib, slot, 18); got != 0 {
		t.Fatalf("memo child ran after rejected tooltip: %d times", got)
	}
	if got := capi.Status(invalidationStat(t, lib, slot, 16)); got != capi.StatusOK {
		t.Fatalf("draw before memo with empty children = %s, want OK", got)
	}
	if got := capi.Status(invalidationStat(t, lib, slot, 17)); got != capi.StatusOK {
		t.Fatalf("draw before memo with children = %s, want OK", got)
	}
	if got := invalidationStat(t, lib, slot, 19); got < 1 {
		t.Fatalf("empty memo draw callback ran %d times, want >= 1", got)
	}
	if got := invalidationStat(t, lib, slot, 20); got < 1 {
		t.Fatalf("non-empty memo draw callback ran %d times, want >= 1", got)
	}
	snap := driver.Snapshot()
	if !hasLabel(snap, "After tip nochild") {
		t.Fatalf("button after rejected tooltip memo missing: %v", labels(snap))
	}
	btn := hitOf(t, snap, "After tip nochild")
	if err := driver.Move(btn.Bounds.X+btn.Bounds.Width/2, btn.Bounds.Y+btn.Bounds.Height/2); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after hover: %v", err)
	}
	for _, l := range driver.Snapshot().Labels {
		if l.Layer == ui.TooltipLayer && l.Value != "" {
			t.Fatalf("rejected memo tooltip leaked onto following button: %q", l.Value)
		}
	}
}

// TestMemoPathIsolatesFormState verifies that a form control inside a
// VIVA_OP_MEMO subtree and a sibling form control with the same local key
// outside the memo keep independent host form cells (both same-kind and
// mixed TextField/TextArea).
func TestMemoPathIsolatesFormState(t *testing.T) {
	for _, tc := range []struct {
		name     string
		versionB uint64
	}{
		{name: "same_kind", versionB: 0},
		{name: "mixed_kind", versionB: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := openInvalidationLibrary(t)
			slot := invalidationMount(t, lib, 4)
			if st := invalidationCall(t, lib, "viva_inv_set_versions", slot.InstancePointer(), 1, tc.versionB); st != 0 {
				t.Fatalf("set versions: %s", capi.Status(st))
			}
			driver := openPageView(t, func() {
				ui.Column().Fill().Children(func() { slot.Draw() })
			})
			snap := driver.Snapshot()
			if !hasLabel(snap, "memo-in:INNER") || !hasLabel(snap, "memo-out:OUTER") {
				t.Fatalf("initial form values missing: %v", labels(snap))
			}
			inner := hitOf(t, snap, "Memo inner")
			if err := driver.Click(inner.Bounds.X+inner.Bounds.Width/2, inner.Bounds.Y+inner.Bounds.Height/2); err != nil {
				t.Fatalf("Click: %v", err)
			}
			if err := driver.Type("X"); err != nil {
				t.Fatalf("Type: %v", err)
			}
			// Bump memo version so the memo subtree redeclares and reads its updated state.
			if st := invalidationCall(t, lib, "viva_inv_set_versions", slot.InstancePointer(), 2, tc.versionB); st != 0 {
				t.Fatalf("bump version: %s", capi.Status(st))
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			snap = driver.Snapshot()
			if !hasLabel(snap, "memo-in:INNERX") {
				t.Fatalf("inner memo input did not receive edit: %v", labels(snap))
			}
			if !hasLabel(snap, "memo-out:OUTER") {
				t.Fatalf("outer input was corrupted by inner memo edit: %v", labels(snap))
			}
		})
	}
}
