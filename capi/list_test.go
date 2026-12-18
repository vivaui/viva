//go:build darwin || linux

package capi_test

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const listNoFail = ^uint32(0)

func openListLibrary(t testing.TB) library {
	t.Helper()
	if listClientPath == "" {
		t.Fatal("list client library was not built")
	}
	lib, err := openLibrary(listClientPath)
	if err != nil {
		t.Fatalf("open list client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func listSym(t testing.TB, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("list client symbol %s: %v", name, err)
	}
	return sym
}

func listCall(t testing.TB, lib library, name string, instance uintptr, args ...uintptr) int32 {
	t.Helper()
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, instance)
	all = append(all, args...)
	r1, _, _ := purego.SyscallN(listSym(t, lib, name), all...)
	return int32(r1)
}

func listMount(t testing.TB, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount list client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func listConfigure(t testing.TB, lib library, instance uintptr, rows, height, failAt, flags uint32) {
	t.Helper()
	got := listCall(t, lib, "viva_list_client_configure", instance,
		uintptr(rows), uintptr(height), uintptr(failAt), uintptr(flags))
	if got != 0 {
		t.Fatalf("configure list client: %s", capi.Status(got))
	}
}

func listStat(t testing.TB, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(listCall(t, lib, "viva_list_client_stat", instance, uintptr(which)))
}

func listGlobal(t testing.TB, lib library, which uint32) int {
	t.Helper()
	return int(listCall(t, lib, "viva_list_client_global", 0, uintptr(which)))
}

func listProbe(t testing.TB, lib library, instance uintptr, mask uint32) {
	t.Helper()
	if got := listCall(t, lib, "viva_list_client_probe_mask", instance, uintptr(mask)); got != 0 {
		t.Fatalf("probe mask: %s", capi.Status(got))
	}
}

func listProbeStatus(t testing.TB, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(listCall(t, lib, "viva_list_client_probe_status", instance, uintptr(which)))
}

func listResetStats(t testing.TB, lib library, instance uintptr) {
	t.Helper()
	if got := listCall(t, lib, "viva_list_client_reset_stats", instance); got != 0 {
		t.Fatalf("reset list stats: %s", capi.Status(got))
	}
}

func listSetSlowRow(t testing.TB, lib library, instance uintptr, row, millis uint32) {
	t.Helper()
	if got := listCall(t, lib, "viva_list_client_slow_row", instance, uintptr(row), uintptr(millis)); got != 0 {
		t.Fatalf("slow row: %s", capi.Status(got))
	}
}

func listEntered(t testing.TB, lib library, instance uintptr) bool {
	t.Helper()
	return listCall(t, lib, "viva_list_client_entered", instance) != 0
}

func listRedraw(t testing.TB, slot *capi.Instance, driver *app.Driver) {
	t.Helper()
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
}

func listRowIndex(label string) (int, bool) {
	if !strings.HasPrefix(label, "Row ") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(label, "Row "))
	if err != nil {
		return 0, false
	}
	return n, true
}

func listRows(snap app.Snapshot) []int {
	seen := map[int]bool{}
	var out []int
	for _, h := range snap.Hits {
		if h.IsLabel || h.Backdrop || h.Bounds.Width <= 0 || h.Bounds.Height <= 0 {
			continue
		}
		if n, ok := listRowIndex(h.Label); ok && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func listTop(snap app.Snapshot) int {
	rows := listRows(snap)
	if len(rows) == 0 {
		return -1
	}
	return rows[0]
}

func listHas(snap app.Snapshot, row int) bool {
	for _, n := range listRows(snap) {
		if n == row {
			return true
		}
	}
	return false
}

// TestListVirtualizesFixedViewportAndRestoresScroll covers the roadmap
// acceptance for a host-owned virtualized List: the plugin gives only the row
// count and estimate; the host calls the borrowed row callback only for the
// visible range plus prefetch, with stable row keys, at 1k, 100k and 1M rows;
// scrolling moves the viewport and clicks hit the visible row; and the scroll
// position survives a redraw and a disable/enable cycle.
func TestListVirtualizesFixedViewportAndRestoresScroll(t *testing.T) {
	lib := openListLibrary(t)
	slot := listMount(t, lib)
	instance := slot.InstancePointer()
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	// 1k, 100k and 1M rows in the same fixed viewport must declare the same
	// bounded number of rows.
	var baseCalls int
	for _, rows := range []uint32{1000, 100000, 1000000} {
		listConfigure(t, lib, instance, rows, 32, listNoFail, 0)
		listResetStats(t, lib, instance)
		listRedraw(t, slot, driver)
		snap := driver.Snapshot()
		visible := listRows(snap)
		if len(visible) == 0 {
			t.Fatalf("rows=%d: nothing visible", rows)
		}
		if !listHas(snap, 0) {
			t.Fatalf("rows=%d: row 0 not visible at offset 0: %v", rows, visible)
		}
		calls := listStat(t, lib, instance, 1)
		if calls <= 0 || calls > 40 {
			t.Fatalf("rows=%d: row callbacks = %d, want (0, 40]", rows, calls)
		}
		if baseCalls == 0 {
			baseCalls = calls
		} else if diff := calls - baseCalls; diff < -2 || diff > 2 {
			t.Fatalf("rows=%d: row callbacks = %d, want within 2 of %d", rows, calls, baseCalls)
		}
		first, last := listStat(t, lib, instance, 2), listStat(t, lib, instance, 3)
		if first != 0 {
			t.Fatalf("rows=%d: first callback row = %d, want 0", rows, first)
		}
		if last < visible[len(visible)-1] || last >= int(rows) {
			t.Fatalf("rows=%d: last callback row = %d, visible max = %d", rows, last, visible[len(visible)-1])
		}
		if got := listStat(t, lib, instance, 4); got != 0 {
			t.Fatalf("rows=%d: row key mismatches = %d", rows, got)
		}
		if got := listStat(t, lib, instance, 5); got != 0 {
			t.Fatalf("rows=%d: borrowed user corrupted = %d", rows, got)
		}
		if got := listStat(t, lib, instance, 6); got != 0 {
			t.Fatalf("rows=%d: outstanding row allocations = %d", rows, got)
		}
		if got := listStat(t, lib, instance, 8); got != 0 {
			t.Fatalf("rows=%d: declaration status = %s, want OK", rows, capi.Status(got))
		}
		if got := listGlobal(t, lib, 9); got != 0 {
			t.Fatalf("rows=%d: borrowed row callback called outside viva_list %d times", rows, got)
		}
	}

	// Scroll the million-row list: the host must redeclare only the newly
	// visible range, bounded by the viewport, and show rows deep in the list.
	firstVisible := listRows(driver.Snapshot())[0]
	hit := hitOf(t, driver.Snapshot(), fmt.Sprintf("Row %d", firstVisible))
	if err := driver.Scroll(gfx.ScrollEvent{
		X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2,
		DeltaY: 32 * 500, Precise: true,
	}); err != nil {
		t.Fatalf("Scroll list: %v", err)
	}
	snap := driver.Snapshot()
	top := listTop(snap)
	if top <= 100 {
		t.Fatalf("after scrolling 500 rows the top visible row is %d: %v", top, listRows(snap))
	}
	if listHas(snap, 0) {
		t.Fatalf("row 0 remains visible after scrolling: %v", listRows(snap))
	}
	if calls := listStat(t, lib, instance, 1); calls <= 0 || calls > 80 {
		t.Fatalf("row callbacks after scroll = %d, want bounded redeclaration", calls)
	}
	if got := listStat(t, lib, instance, 6); got != 0 {
		t.Fatalf("outstanding row allocations after scroll = %d", got)
	}
	if got := listStat(t, lib, instance, 4); got != 0 {
		t.Fatalf("row key mismatch after scroll = %d", got)
	}

	// Click a visible row: the hit and focus land on that row's control.
	targetRow := top + 2
	targetLabel := fmt.Sprintf("Row %d", targetRow)
	rowHit := hitOf(t, snap, targetLabel)
	if err := driver.Click(rowHit.Bounds.X+rowHit.Bounds.Width/2, rowHit.Bounds.Y+rowHit.Bounds.Height/2); err != nil {
		t.Fatalf("Click %s: %v", targetLabel, err)
	}
	snap = driver.Snapshot()
	if got := focusedLabel(snap); got != targetLabel {
		t.Fatalf("focused label = %q, want %q", got, targetLabel)
	}
	access := accessNodeByLabel(t, driver.Accessibility(), targetLabel)
	if !access.Focused {
		t.Fatalf("%s not focused in accessibility tree", targetLabel)
	}

	// Redrawing keeps the scroll position and focus.
	topBefore := listTop(driver.Snapshot())
	listRedraw(t, slot, driver)
	if got := listTop(driver.Snapshot()); got != topBefore {
		t.Fatalf("top row after redraw = %d, want %d", got, topBefore)
	}
	if got := focusedLabel(driver.Snapshot()); got != targetLabel {
		t.Fatalf("focused label after redraw = %q, want %q", got, targetLabel)
	}

	// A disable/enable cycle keeps the host's ListState and restores the
	// viewport where the user left it.
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if rows := listRows(driver.Snapshot()); len(rows) != 0 {
		t.Fatalf("disabled list still painted rows: %v", rows)
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	instance = slot.InstancePointer()
	listConfigure(t, lib, instance, 1000000, 32, listNoFail, 0)
	listResetStats(t, lib, instance)
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after enable: %v", err)
	}
	// The list state may need the same paint to settle after being restored.
	snap = driver.Snapshot()
	if got := listTop(snap); got != topBefore {
		t.Fatalf("top row after enable = %d, want %d (visible %v)", got, topBefore, listRows(snap))
	}
	if got := listTop(driver.Snapshot()); got != topBefore {
		t.Fatalf("top row after second paint = %d, want %d", got, topBefore)
	}
	if got := listStat(t, lib, instance, 1); got <= 0 || got > 80 {
		t.Fatalf("row callbacks after enable = %d, want bounded", got)
	}
	if got := listStat(t, lib, instance, 6); got != 0 {
		t.Fatalf("outstanding row allocations after enable = %d", got)
	}
}

// TestListValidationEvictionAndLifetime checks argument/size limits, early
// exit cleanup (pending key, failing row), allocation failure, stale context
// rejection and close idempotency for the new List operation.
func TestListValidationEvictionAndLifetime(t *testing.T) {
	lib := openListLibrary(t)
	slot := listMount(t, lib)
	instance := slot.InstancePointer()
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	// Invalid arguments are rejected before any declaration and leave the
	// pending layout/style consumed; the valid declaration still runs.
	listConfigure(t, lib, instance, 20, 32, listNoFail, 0)
	listProbe(t, lib, instance, 0x3fff)
	listResetStats(t, lib, instance)
	listRedraw(t, slot, driver)
	want := []capi.Status{
		capi.StatusInvalidArg, capi.StatusInvalidArg, capi.StatusInvalidArg,
		capi.StatusInvalidArg, capi.StatusInvalidArg, capi.StatusLimit,
		capi.StatusInvalidArg, capi.StatusInvalidArg,
		capi.StatusInvalidArg, capi.StatusInvalidArg, capi.StatusInvalidArg,
		capi.StatusInvalidArg, capi.StatusInvalidArg, capi.StatusOK,
	}
	for i, w := range want {
		if got := listProbeStatus(t, lib, instance, uint32(i)); got != int(w) {
			t.Fatalf("probe %d status = %s, want %s", i, capi.Status(got), w)
		}
	}
	if got := listStat(t, lib, instance, 8); got != 0 {
		t.Fatalf("valid declaration alongside probes = %s, want OK", capi.Status(got))
	}
	if listStat(t, lib, instance, 1) == 0 {
		t.Fatal("valid declaration did not run row callbacks alongside probes")
	}
	listProbe(t, lib, instance, 0)

	// The last draw's context is stale once the draw returned; no row
	// callback runs and no declaration happens.
	calls := listStat(t, lib, instance, 1)
	if got := listCall(t, lib, "viva_list_client_stale_call", instance); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("stale ctx call = %s, want STALE_CTX", capi.Status(got))
	}
	if got := listCall(t, lib, "viva_list_client_zero_ctx_call", instance); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("zero ctx call = %s, want STALE_CTX", capi.Status(got))
	}
	if got := listStat(t, lib, instance, 1); got != calls {
		t.Fatalf("stale calls ran row callbacks: %d -> %d", calls, got)
	}

	// A row callback failure ends the declaration at that row: callbacks
	// after it do not run, the borrowed user allocation is released, and the
	// slot drains to retained.
	listConfigure(t, lib, instance, 50, 32, 3, 0)
	listResetStats(t, lib, instance)
	listRedraw(t, slot, driver)
	if slot.Active() {
		t.Fatal("slot still active after a failing row callback")
	}
	if got := listGlobal(t, lib, 1); got != 4 {
		t.Fatalf("global row callbacks after failing row = %d, want 4 (rows 0..3)", got)
	}
	if got := listGlobal(t, lib, 6); got != 0 {
		t.Fatalf("outstanding row allocations after failing row = %d", got)
	}
	if got := listGlobal(t, lib, 5); got != 0 {
		t.Fatalf("borrowed row user corrupted after failure = %d", got)
	}
	if got := listGlobal(t, lib, 8); got != int(capi.StatusCallback) {
		t.Fatalf("global last status = %s, want CALLBACK", capi.Status(got))
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable after row failure: %v", err)
	}
	instance = slot.InstancePointer()
	listConfigure(t, lib, instance, 10, 32, listNoFail, 0)
	listResetStats(t, lib, instance)
	listRedraw(t, slot, driver)
	if !listHas(driver.Snapshot(), 0) {
		t.Fatal("re-enabled list did not declare rows")
	}
	if got := listStat(t, lib, instance, 6); got != 0 {
		t.Fatalf("outstanding row allocations after recovery = %d", got)
	}

	// A pending key left by a row callback is rejected at the callback
	// boundary and stops the declaration after that row.
	listConfigure(t, lib, instance, 50, 32, listNoFail, 2) // LIST_FLAG_PENDING_KEY
	listResetStats(t, lib, instance)
	listRedraw(t, slot, driver)
	if slot.Active() {
		t.Fatal("slot still active after leaked pending key")
	}
	if got := listGlobal(t, lib, 1); got != 1 {
		t.Fatalf("global row callbacks after pending key = %d, want 1", got)
	}
	if got := listGlobal(t, lib, 8); got != int(capi.StatusInvalidArg) {
		t.Fatalf("global last status after pending key = %s, want INVALID_ARG", capi.Status(got))
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable after pending key: %v", err)
	}
	instance = slot.InstancePointer()

	// A pending tooltip or draw left by a row callback is rejected at the same
	// boundary and cleared, so it cannot leak into the next row or host element.
	for _, tc := range []struct {
		name  string
		flags uint32
	}{
		{"pending tooltip", 8}, // LIST_FLAG_PENDING_TOOLTIP
		{"pending draw", 16},   // LIST_FLAG_PENDING_DRAW
	} {
		listConfigure(t, lib, instance, 50, 32, listNoFail, tc.flags)
		listResetStats(t, lib, instance)
		listRedraw(t, slot, driver)
		if slot.Active() {
			t.Fatalf("slot still active after leaked %s", tc.name)
		}
		if got := listGlobal(t, lib, 1); got != 1 {
			t.Fatalf("global row callbacks after %s = %d, want 1", tc.name, got)
		}
		if got := listGlobal(t, lib, 8); got != int(capi.StatusInvalidArg) {
			t.Fatalf("global last status after %s = %s, want INVALID_ARG", tc.name, capi.Status(got))
		}
		if err := slot.Enable(); err != nil {
			t.Fatalf("Enable after %s: %v", tc.name, err)
		}
		instance = slot.InstancePointer()
	}
	listConfigure(t, lib, instance, 10, 32, listNoFail, 0)
	listRedraw(t, slot, driver)

	// Simulated allocation failure before the declaration reaches the host:
	// no row callback runs, no host lease or scope leaks, and the slot drains.
	listConfigure(t, lib, instance, 50, 32, listNoFail, 1) // LIST_FLAG_FORCE_ALLOC_FAIL
	listResetStats(t, lib, instance)
	beforeList := capi.Stats().List
	listRedraw(t, slot, driver)
	if slot.Active() {
		t.Fatal("slot still active after allocation failure")
	}
	if got := listGlobal(t, lib, 1); got != 0 {
		t.Fatalf("row callbacks after allocation failure = %d, want 0", got)
	}
	if got := listGlobal(t, lib, 7); got != 1 {
		t.Fatalf("allocation failures = %d, want 1", got)
	}
	if got := listGlobal(t, lib, 6); got != 0 {
		t.Fatalf("outstanding row allocations after failure = %d", got)
	}
	if got := listGlobal(t, lib, 8); got != int(capi.StatusInternal) {
		t.Fatalf("global last status after allocation failure = %s, want INTERNAL", capi.Status(got))
	}
	if got := listGlobal(t, lib, 9); got != 0 {
		t.Fatalf("borrowed row callback called outside viva_list %d times", got)
	}
	if got := capi.Stats().List; got != beforeList {
		t.Fatalf("host List declarations after failed draw = %d, want %d", got, beforeList)
	}
	if st := capi.Stats(); st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after failed draw: scopes=%d leases=%d", st.ActiveScopes, st.Leases)
	}

	// Close is idempotent and leaves nothing active.
	if err := slot.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if slot.Active() || slot.State() != capi.StateRetained {
		t.Fatalf("slot after Close: active=%v state=%s", slot.Active(), slot.State())
	}
	if err := slot.Enable(); err == nil {
		t.Fatal("Enable succeeded after Close")
	}
	if st := capi.Stats(); st.ActiveInstances != 0 || st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after closing list slot: instances=%d scopes=%d leases=%d",
			st.ActiveInstances, st.ActiveScopes, st.Leases)
	}
}

// TestListDisableDrainsInFlightRowCallback checks that Disable waits for the
// borrowed row callback already running, stops any further callbacks, and
// only then destroys the plugin instance.
func TestListDisableDrainsInFlightRowCallback(t *testing.T) {
	lib := openListLibrary(t)
	slot := listMount(t, lib)
	instance := slot.InstancePointer()
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	listConfigure(t, lib, instance, 100, 32, listNoFail, 0)
	listRedraw(t, slot, driver)
	listResetStats(t, lib, instance)
	listSetSlowRow(t, lib, instance, 0, 120)
	slot.Invalidate()

	done := make(chan error, 1)
	go func() { done <- driver.Paint() }()
	// Wait until the row callback is actually running, then disable from a
	// second goroutine: Disable must wait for the in-flight callback to return
	// and must not let another row callback start.
	deadline := time.Now().Add(2 * time.Second)
	for !listEntered(t, lib, instance) {
		select {
		case err := <-done:
			t.Fatalf("Paint finished before the slow row callback started: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("row callback did not start")
		}
		time.Sleep(time.Millisecond)
	}
	disabled := make(chan error, 1)
	go func() { disabled <- slot.Disable() }()
	if err := <-done; err != nil {
		t.Fatalf("Paint with slow row: %v", err)
	}
	if err := <-disabled; err != nil {
		t.Fatalf("Disable during row callback: %v", err)
	}
	if slot.Active() {
		t.Fatal("slot active after drained Disable")
	}
	if got := listGlobal(t, lib, 1); got != 1 {
		t.Fatalf("row callbacks after drained Disable = %d, want 1", got)
	}
	if got := listGlobal(t, lib, 6); got != 0 {
		t.Fatalf("outstanding row allocations after drained Disable = %d", got)
	}
	if got := listGlobal(t, lib, 9); got != 0 {
		t.Fatalf("borrowed row callback called outside viva_list %d times", got)
	}
	if st := capi.Stats(); st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after drained Disable: scopes=%d leases=%d", st.ActiveScopes, st.Leases)
	}
}

// Ensure sorting helpers remain used if row lists grow.
func init() { _ = sort.Ints }

// TestListPathIsolatesFormState verifies that form controls declared with the
// same local key (1) across two sibling Lists and across rows within each List
// map to distinct host form cells and edit independently.
func TestListPathIsolatesFormState(t *testing.T) {
	lib := openListLibrary(t)
	slot := listMount(t, lib)
	instance := slot.InstancePointer()
	listConfigure(t, lib, instance, 2, 64, listNoFail, 64)
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(8).Gap(8).Children(func() { slot.Draw() })
	})
	snap := driver.Snapshot()
	for _, want := range []string{"l0r0:L0R0", "l0r1:L0R1", "l1r0:L1R0", "l1r1:L1R1"} {
		if !hasLabel(snap, want) {
			t.Fatalf("initial two-list form labels missing %q: %v", want, labels(snap))
		}
	}
	h := hitOf(t, snap, "L0R0 input")
	if err := driver.Click(h.Bounds.X+h.Bounds.Width/2, h.Bounds.Y+h.Bounds.Height/2); err != nil {
		t.Fatalf("click L0R0 input: %v", err)
	}
	if err := driver.Type("X"); err != nil {
		t.Fatalf("type L0R0: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after L0R0 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "l0r0:L0R0X") || !hasLabel(snap, "l0r1:L0R1") || !hasLabel(snap, "l1r0:L1R0") || !hasLabel(snap, "l1r1:L1R1") {
		t.Fatalf("L0R0 edit leaked across list/row scopes: %v", labels(snap))
	}
}
