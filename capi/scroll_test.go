//go:build darwin || linux

package capi_test

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func openScrollLibrary(t *testing.T) library {
	t.Helper()
	if scrollClientPath == "" {
		t.Fatal("scroll client library was not built")
	}
	lib, err := openLibrary(scrollClientPath)
	if err != nil {
		t.Fatalf("open scroll client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func scrollSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("scroll client symbol %s: %v", name, err)
	}
	return sym
}

func scrollCall(t *testing.T, lib library, name string, instance uintptr, args ...uintptr) int32 {
	t.Helper()
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, instance)
	all = append(all, args...)
	r1, _, _ := purego.SyscallN(scrollSym(t, lib, name), all...)
	return int32(r1)
}

func scrollCall2(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return scrollCall(t, lib, name, instance, uintptr(a), uintptr(b))
}

func scrollMount(t *testing.T, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount scroll client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func scrollStateBits(t *testing.T, lib library, instance uintptr, which uint32) uint32 {
	t.Helper()
	return uint32(scrollCall2(t, lib, "viva_scroll_state", instance, uint64(which), 0))
}

func scrollStateF(t *testing.T, lib library, instance uintptr, which uint32) float32 {
	t.Helper()
	return math.Float32frombits(scrollStateBits(t, lib, instance, which))
}

func scrollStat(t *testing.T, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(scrollCall2(t, lib, "viva_scroll_stat", instance, uint64(which), 0))
}

func scrollRedraw(t *testing.T, slot *capi.Instance, driver *app.Driver) {
	t.Helper()
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
}

func scrollConfigure(t *testing.T, lib library, instance uintptr, rows, height, direction, flags uint32) {
	t.Helper()
	got := scrollCall(t, lib, "viva_scroll_configure", instance,
		uintptr(rows), uintptr(height), uintptr(direction), uintptr(flags))
	if got != 0 {
		t.Fatalf("configure scroll client: %s", capi.Status(got))
	}
}

func scrollHasLabel(snap app.Snapshot, want string) bool {
	for _, h := range snap.Hits {
		if h.Label == want && h.Bounds.Width > 0 && h.Bounds.Height > 0 {
			return true
		}
	}
	return false
}

func scrollRowLabels(snap app.Snapshot) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range snap.Hits {
		if strings.HasPrefix(h.Label, "Row ") && h.Bounds.Width > 0 && h.Bounds.Height > 0 {
			if !seen[h.Label] {
				seen[h.Label] = true
				out = append(out, h.Label)
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestScrollABIStateRestoreRevealAndLifecycles(t *testing.T) {
	lib := openScrollLibrary(t)
	slot := scrollMount(t, lib)
	instance := slot.InstancePointer()
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	snap := driver.Snapshot()
	if !scrollHasLabel(snap, "Row 0") || !scrollHasLabel(snap, "Row 1") {
		t.Fatalf("initial rows missing; labels: %v", scrollRowLabels(snap))
	}
	if scrollHasLabel(snap, "Row 50") {
		t.Fatalf("row 50 should not be painted in the initial viewport: %v", scrollRowLabels(snap))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 2); got != 0 {
		t.Fatalf("viva_scroll status: %s", capi.Status(got))
	}
	if got := scrollStateF(t, lib, instance, 3); math.Abs(float64(got-2880)) > 0.5 {
		t.Fatalf("content height = %.2f, want 2880", got)
	}
	if got := scrollStateF(t, lib, instance, 4); got <= 0 || got > 420 {
		t.Fatalf("viewport height = %.2f, want (0, 420]", got)
	}
	if got := scrollStateF(t, lib, instance, 1); got != 0 {
		t.Fatalf("initial offset = %.2f, want 0", got)
	}

	// A wheel scroll moves the shared Scroll area and the next declaration
	// reads the offset the host observed.
	if err := driver.Scroll(gfx.ScrollEvent{X: 200, Y: 200, DeltaY: 240, Precise: true}); err != nil {
		t.Fatalf("Scroll: %v", err)
	}
	if got := scrollRowLabels(driver.Snapshot()); len(got) == 0 || got[0] == "Row 0" {
		t.Fatalf("wheel did not move visible rows: %v", got)
	}
	scrollRedraw(t, slot, driver)
	wheelOffset := scrollStateF(t, lib, instance, 1)
	if wheelOffset <= 0 {
		t.Fatalf("wheel offset = %.2f, want > 0", wheelOffset)
	}

	// Programmatic vertical scroll through VIVA_OP_SCROLL_TO.
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 1, 900, 0); got != 0 {
		t.Fatalf("request_to: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 3); got != 0 {
		t.Fatalf("scroll_to status: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-900)) > 1 {
		t.Fatalf("programmatic offset = %.2f, want 900", got)
	}
	if !scrollHasLabel(driver.Snapshot(), "Row 19") {
		t.Fatalf("row 19 not visible at offset 900: %v", scrollRowLabels(driver.Snapshot()))
	}

	// Gap in the declaration: hide the scroll, then declare it again. The host
	// restores the offset it kept under the area's stable identity.
	if got := scrollCall2(t, lib, "viva_scroll_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("hide scene: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollRowLabels(driver.Snapshot()); len(got) != 0 {
		t.Fatalf("hidden scene still paints rows: %v", got)
	}
	if got := scrollCall2(t, lib, "viva_scroll_set_scene", instance, 0, 0); got != 0 {
		t.Fatalf("show scene: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if flags := scrollStateBits(t, lib, instance, 0); flags&uint32(8) == 0 {
		t.Fatalf("restored flag not reported after a declaration gap: flags=%#x", flags)
	}
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-900)) > 1 {
		t.Fatalf("offset after gap = %.2f, want 900", got)
	}
	scrollRedraw(t, slot, driver)
	if flags := scrollStateBits(t, lib, instance, 0); flags&uint32(8) != 0 {
		t.Fatalf("restored flag lingered on a consecutive declaration: flags=%#x", flags)
	}
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-900)) > 1 {
		t.Fatalf("offset after gap redraw = %.2f, want 900", got)
	}

	// Scroll-to-key copies the stable string key and reveals the row inside the
	// Scroll area in the same paint.
	if got := scrollCall2(t, lib, "viva_scroll_request_key", instance, 1, 45); got != 0 {
		t.Fatalf("request_key: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 3); got != 0 {
		t.Fatalf("scroll_to_key status: %s", capi.Status(got))
	}
	if got := scrollStat(t, lib, instance, 4); got != 1 {
		t.Fatalf("scroll_to_key accepted = %d, want 1", got)
	}
	snap = driver.Snapshot()
	if !scrollHasLabel(snap, "Row 45") {
		t.Fatalf("row 45 not revealed: %v", scrollRowLabels(snap))
	}
	scrollRedraw(t, slot, driver)
	revealedOffset := scrollStateF(t, lib, instance, 1)
	if revealedOffset <= 900 {
		t.Fatalf("reveal offset = %.2f, want moved beyond 900", revealedOffset)
	}
	if revealedOffset < 45*48-420 || revealedOffset > 45*48 {
		t.Fatalf("reveal offset = %.2f, outside the range that shows row 45", revealedOffset)
	}
	hit := hitOf(t, snap, "Row 45")
	if hit.Role != gfx.RoleButton {
		t.Fatalf("Row 45 role = %v, want button", hit.Role)
	}
	if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("Click row 45: %v", err)
	}
	after := driver.Snapshot()
	access := accessNodeByLabel(t, driver.Accessibility(), "Row 45")
	if !access.Focused || after.Focused != hit.ID {
		t.Fatalf("Row 45 not focused after click: access.Focused=%v snapshot.Focused=%v hit=%v", access.Focused, after.Focused, hit.ID)
	}
	if access.Role != gfx.RoleButton {
		t.Fatalf("Row 45 accessible role = %v, want button", access.Role)
	}
	// Focus does not disturb the restored offset.
	scrollRedraw(t, slot, driver)
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-revealedOffset)) > 1 {
		t.Fatalf("offset after focus click = %.2f, want %.2f", got, revealedOffset)
	}

	// Jump to the end: the offset clamps to content - viewport and the state
	// flags report the end.
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 1, 999999, 0); got != 0 {
		t.Fatalf("request_to end: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	scrollRedraw(t, slot, driver)
	content, viewport := scrollStateF(t, lib, instance, 3), scrollStateF(t, lib, instance, 4)
	atEnd := scrollStateF(t, lib, instance, 1)
	if max := content - viewport; math.Abs(float64(atEnd-max)) > 1 {
		t.Fatalf("clamped offset = %.2f, want content-viewport %.2f", atEnd, max)
	}
	if flags := scrollStateBits(t, lib, instance, 0); flags&1 == 0 {
		t.Fatalf("at-end flag not reported at offset %.2f: flags=%#x", atEnd, flags)
	}

	// Leave the area at a known offset, then disable it. No callback reaches
	// the unloaded plugin, the old generation is stale, and enabling a fresh
	// instance restores the host-owned offset.
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 1, 777, 0); got != 0 {
		t.Fatalf("request_to before disable: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	scrollRedraw(t, slot, driver)
	saved := scrollStateF(t, lib, instance, 1)
	if math.Abs(float64(saved-777)) > 1 {
		t.Fatalf("saved offset = %.2f, want 777", saved)
	}
	oldGen := slot.Generation()
	oldInstance := instance
	drawsBefore := scrollStat(t, lib, oldInstance, 0)
	rowsBefore := scrollStat(t, lib, oldInstance, 1)
	if got := scrollCall2(t, lib, "viva_scroll_stale_ctx_call", instance, 0, 0); got != 2 {
		t.Fatalf("stale ctx call = %s, want STALE_CTX", capi.Status(got))
	}
	if got := scrollCall2(t, lib, "viva_scroll_no_ctx_call", instance, 0, 0); got != 2 {
		t.Fatalf("no ctx call = %s, want STALE_CTX", capi.Status(got))
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if scrollHasLabel(driver.Snapshot(), "Row 0") {
		t.Fatal("disabled slot still paints rows")
	}
	// The plugin instance is destroyed with the disabled slot, so only the
	// client's global counters and exports that do not touch instance memory
	// are observed here.
	if got := scrollStat(t, lib, 0, 0); got != drawsBefore {
		t.Fatalf("disabled slot draw callbacks = %d, want %d", got, drawsBefore)
	}
	if got := scrollStat(t, lib, 0, 1); got != rowsBefore {
		t.Fatalf("disabled slot row callbacks = %d, want %d", got, rowsBefore)
	}
	if got := scrollCall2(t, lib, "viva_scroll_redraw_with", 0, oldGen, 0); got != 2 {
		t.Fatalf("old generation redraw while disabled = %s, want STALE_CTX", capi.Status(got))
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after enable: %v", err)
	}
	instance = slot.InstancePointer()
	if got := scrollStat(t, lib, instance, 14); got != 1 {
		t.Fatalf("host did not report a restored offset after re-enable: restored_seen=%d flags=%#x", got, scrollStateBits(t, lib, instance, 0))
	}
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-saved)) > 1 {
		t.Fatalf("offset after re-enable = %.2f, want %.2f", got, saved)
	}
	if got := scrollCall2(t, lib, "viva_scroll_redraw_with", instance, oldGen, 0); got != 2 {
		t.Fatalf("old generation redraw after enable = %s, want STALE_CTX", capi.Status(got))
	}
	if got := scrollCall2(t, lib, "viva_scroll_redraw_with", instance, slot.Generation(), 0); got != 0 {
		t.Fatalf("current generation redraw = %s, want OK", capi.Status(got))
	}
	if got := scrollCall2(t, lib, "viva_scroll_no_ctx_call", instance, 0, 0); got != 2 {
		t.Fatalf("no ctx after enable = %s, want STALE_CTX", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStateF(t, lib, instance, 1); math.Abs(float64(got-saved)) > 1 {
		t.Fatalf("offset after re-enable redraw = %.2f, want %.2f", got, saved)
	}
	if flags := scrollStateBits(t, lib, instance, 0); flags&uint32(8) != 0 {
		t.Fatalf("restored flag lingered after re-enable redraw: flags=%#x", flags)
	}
}

func TestScrollSidewaysAndArgumentValidation(t *testing.T) {
	lib := openScrollLibrary(t)
	slot := scrollMount(t, lib)
	instance := slot.InstancePointer()
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	// Sideways scroll area with content wider than the viewport.
	scrollConfigure(t, lib, instance, 30, 40, 1, 0)
	if got := scrollCall2(t, lib, "viva_scroll_set_row_width", instance, 1200, 0); got != 0 {
		t.Fatalf("set_row_width: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	scrollRedraw(t, slot, driver)
	contentWidth, viewportWidth := scrollStateF(t, lib, instance, 5), scrollStateF(t, lib, instance, 6)
	if contentWidth < 1199 || viewportWidth <= 0 || contentWidth <= viewportWidth {
		t.Fatalf("sideways widths content=%.2f viewport=%.2f, want 1200 > viewport", contentWidth, viewportWidth)
	}
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 2, 0, 500); got != 0 {
		t.Fatalf("request_to x: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 3); got != 0 {
		t.Fatalf("scroll_to x status: %s", capi.Status(got))
	}
	if got := scrollStateF(t, lib, instance, 2); math.Abs(float64(got-500)) > 1 {
		t.Fatalf("horizontal offset = %.2f, want 500", got)
	}
	if got := scrollStateF(t, lib, instance, 1); got != 0 {
		t.Fatalf("vertical offset after x scroll = %.2f, want 0", got)
	}
	// Both axes in one request.
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 3, 120, 300); got != 0 {
		t.Fatalf("request_to both: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	scrollRedraw(t, slot, driver)
	if y, x := scrollStateF(t, lib, instance, 1), scrollStateF(t, lib, instance, 2); math.Abs(float64(y-120)) > 1 || math.Abs(float64(x-300)) > 1 {
		t.Fatalf("offsets after both axes = (%.2f, %.2f), want (120, 300)", y, x)
	}

	// Invalid and truncated arguments are refused before any declaration,
	// including a size-mismatched output struct.
	scrollConfigure(t, lib, instance, 12, 40, 0, 0)
	if got := scrollCall2(t, lib, "viva_scroll_set_row_width", instance, 0, 0); got != 0 {
		t.Fatalf("clear row_width: %s", capi.Status(got))
	}
	if got := scrollCall2(t, lib, "viva_scroll_set_probe", instance, 63, 0); got != 0 {
		t.Fatalf("set_probe: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	for i, name := range []string{
		"truncated scroll args", "invalid direction", "invalid flags",
		"offset_x on vertical", "size-mismatched out", "bad scroll_to",
		"unknown scroll_to_key area", "null scroll_to_key target",
	} {
		if got := scrollStat(t, lib, instance, uint32(5+i)); got != 1 {
			t.Fatalf("%s status = %s, want INVALID_ARG", name, capi.Status(got))
		}
	}
	if got := scrollStat(t, lib, instance, 15); got != 4 {
		t.Fatalf("oversized scroll_to_key target status = %s, want LIMIT", capi.Status(got))
	}
	if got := scrollStat(t, lib, instance, 1); got == 0 {
		t.Fatal("valid scroll declaration did not run alongside probes")
	}
	if got := scrollCall2(t, lib, "viva_scroll_set_probe", instance, 0, 0); got != 0 {
		t.Fatalf("clear probe: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 2); got != 0 {
		t.Fatalf("valid declaration after probes status: %s", capi.Status(got))
	}
	if got := scrollCall2(t, lib, "viva_scroll_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("hide: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	// Scroll-to operations need a Scroll area declared in this draw.
	if got := scrollCall(t, lib, "viva_scroll_request_to", instance, 1, 10, 0); got != 0 {
		t.Fatalf("queue scroll_to: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, driver)
	if got := scrollStat(t, lib, instance, 3); got != 1 {
		t.Fatalf("scroll_to without an area status = %s, want INVALID_ARG", capi.Status(got))
	}
}

type rowGeometry struct {
	label  string
	bounds gfx.Rect
	role   gfx.Role
}

func rowHits(snap app.Snapshot) map[string]rowGeometry {
	out := map[string]rowGeometry{}
	for _, h := range snap.Hits {
		if strings.HasPrefix(h.Label, "Row ") && !h.IsLabel && !h.Backdrop &&
			h.Bounds.Width > 0 && h.Bounds.Height > 0 {
			out[h.Label] = rowGeometry{label: h.Label, bounds: h.Bounds, role: h.Role}
		}
	}
	return out
}

func rowAccess(nodes []app.AccessNode) map[string]app.AccessNode {
	out := map[string]app.AccessNode{}
	for _, n := range nodes {
		if strings.HasPrefix(n.Label, "Row ") && n.Bounds.Width > 0 && n.Bounds.Height > 0 {
			out[n.Label] = n
		}
	}
	return out
}

func compareRowMaps(t *testing.T, stage string, want, got map[string]rowGeometry) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("%s: no rows in reference snapshot", stage)
	}
	if len(want) != len(got) {
		t.Fatalf("%s: visible row count native=%d plugin=%d (native=%v plugin=%v)", stage, len(want), len(got), mapKeys(want), mapKeys(got))
	}
	for label, w := range want {
		g, ok := got[label]
		if !ok {
			t.Fatalf("%s: plugin missing row %q; plugin rows: %v", stage, label, mapKeys(got))
		}
		if w.role != g.role {
			t.Fatalf("%s: %s role native=%v plugin=%v", stage, label, w.role, g.role)
		}
		if math.Abs(float64(w.bounds.X-g.bounds.X)) > 0.01 || math.Abs(float64(w.bounds.Y-g.bounds.Y)) > 0.01 ||
			math.Abs(float64(w.bounds.Width-g.bounds.Width)) > 0.01 || math.Abs(float64(w.bounds.Height-g.bounds.Height)) > 0.01 {
			t.Fatalf("%s: %s bounds native=%+v plugin=%+v", stage, label, w.bounds, g.bounds)
		}
	}
}

func mapKeys(m map[string]rowGeometry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func compareAccess(t *testing.T, stage string, native []app.AccessNode, plugin []app.AccessNode) {
	t.Helper()
	nm, pm := rowAccess(native), rowAccess(plugin)
	if len(nm) == 0 || len(nm) != len(pm) {
		t.Fatalf("%s: accessible rows native=%d plugin=%d native=%v plugin=%v", stage, len(nm), len(pm), nm, pm)
	}
	for label, n := range nm {
		p, ok := pm[label]
		if !ok {
			t.Fatalf("%s: plugin missing accessible %q", stage, label)
		}
		if n.Role != p.Role || n.Focused != p.Focused || n.Disabled != p.Disabled {
			t.Fatalf("%s: %s access native=%+v plugin=%+v", stage, label, n, p)
		}
		if math.Abs(float64(n.Bounds.X-p.Bounds.X)) > 0.01 || math.Abs(float64(n.Bounds.Y-p.Bounds.Y)) > 0.01 ||
			math.Abs(float64(n.Bounds.Width-p.Bounds.Width)) > 0.01 || math.Abs(float64(n.Bounds.Height-p.Bounds.Height)) > 0.01 {
			t.Fatalf("%s: %s access bounds native=%+v plugin=%+v", stage, label, n.Bounds, p.Bounds)
		}
	}
}

func nativeScrollRowsView(offset *float32, apply *bool) func() {
	return func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			box := ui.Scroll().Grow(1)
			if *apply && *offset > 0 {
				box.ScrollState().ScrollTo(*offset)
				*apply = false
			}
			box.Children(func() {
				for i := 0; i < 60; i++ {
					i := i
					ui.Key(fmt.Sprintf("row-%d", i))
					ui.Row().Height(48).Children(func() {
						ui.Control(fmt.Sprintf("Row %d", i), &ui.Handlers{Role: gfx.RoleButton}).Size(200, 32)
					})
				}
			})
		})
	}
}

func TestScrollMatchesNativeGoLayoutHitFocusAndAccessibility(t *testing.T) {
	lib := openScrollLibrary(t)
	slot := scrollMount(t, lib)
	instance := slot.InstancePointer()
	pluginDriver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	var nativeOffset float32
	applyNative := false
	nativeDriver, _ := openInteractDriver(t, nativeScrollRowsView(&nativeOffset, &applyNative))

	compare := func(stage string) (app.Snapshot, app.Snapshot) {
		t.Helper()
		p := pluginDriver.Snapshot()
		n := nativeDriver.Snapshot()
		compareRowMaps(t, stage, rowHits(n), rowHits(p))
		compareAccess(t, stage, nativeDriver.Accessibility(), pluginDriver.Accessibility())
		return n, p
	}

	compare("initial")

	// Same wheel on both: the plugin's host-owned Scroll area moves like the
	// native Go Scroll area, with identical visible row geometry.
	for _, d := range []float32{240, 337} {
		if err := pluginDriver.Scroll(gfx.ScrollEvent{X: 200, Y: 200, DeltaY: d, Precise: true}); err != nil {
			t.Fatalf("plugin Scroll: %v", err)
		}
		if err := nativeDriver.Scroll(gfx.ScrollEvent{X: 200, Y: 200, DeltaY: d, Precise: true}); err != nil {
			t.Fatalf("native Scroll: %v", err)
		}
	}
	_, pluginSnap := compare("after wheel")
	scrollRedraw(t, slot, pluginDriver)
	nativeOffset = scrollStateF(t, lib, instance, 1)
	if nativeOffset <= 0 {
		t.Fatalf("wheel offset = %.2f, want > 0", nativeOffset)
	}

	// Reveal row 30 through the host's scroll-to-key. At the resulting offset
	// the native Go Scroll area built with the same offset has the same layout,
	// hits and accessibility nodes, and a click focuses the same row in both.
	if got := scrollCall2(t, lib, "viva_scroll_request_key", instance, 1, 30); got != 0 {
		t.Fatalf("request_key: %s", capi.Status(got))
	}
	scrollRedraw(t, slot, pluginDriver)
	scrollRedraw(t, slot, pluginDriver)
	revealOffset := scrollStateF(t, lib, instance, 1)
	if revealOffset <= 0 {
		t.Fatalf("reveal offset = %.2f, want > 0", revealOffset)
	}
	nativeOffset = revealOffset
	applyNative = true
	if err := nativeDriver.Paint(); err != nil {
		t.Fatalf("native Paint at reveal offset: %v", err)
	}
	_, pluginSnap = compare("after scroll-to-key")

	hitPlugin := hitOf(t, pluginSnap, "Row 30")
	hitNative := hitOf(t, nativeDriver.Snapshot(), "Row 30")
	for _, h := range []gfx.Hit{hitPlugin, hitNative} {
		_ = h
	}
	if err := pluginDriver.Click(hitPlugin.Bounds.X+hitPlugin.Bounds.Width/2, hitPlugin.Bounds.Y+hitPlugin.Bounds.Height/2); err != nil {
		t.Fatalf("plugin click row 30: %v", err)
	}
	if err := nativeDriver.Click(hitNative.Bounds.X+hitNative.Bounds.Width/2, hitNative.Bounds.Y+hitNative.Bounds.Height/2); err != nil {
		t.Fatalf("native click row 30: %v", err)
	}
	_, pluginSnap = compare("after focusing row 30")
	if pluginSnap.Focused.IsZero() {
		t.Fatal("plugin row 30 click did not focus a control")
	}
	if !accessNodeByLabel(t, pluginDriver.Accessibility(), "Row 30").Focused {
		t.Fatal("plugin Row 30 is not focused in accessibility nodes")
	}
	if !accessNodeByLabel(t, nativeDriver.Accessibility(), "Row 30").Focused {
		t.Fatal("native Row 30 is not focused in accessibility nodes")
	}
}

// TestScrollPathIsolatesFormState verifies that a root form control and form
// controls inside two sibling Scroll areas using the same local key (1) map to
// distinct host form cells and edit independently.
func TestScrollPathIsolatesFormState(t *testing.T) {
	lib := openScrollLibrary(t)
	slot := scrollMount(t, lib)
	instance := slot.InstancePointer()
	if got := scrollCall2(t, lib, "viva_scroll_set_scene", instance, 3, 0); got != 0 {
		t.Fatalf("set scene 3: %s", capi.Status(got))
	}
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.Draw() })
	})
	snap := driver.Snapshot()
	for _, want := range []string{"root:ROOT", "s1:S1", "s2:S2"} {
		if !hasLabel(snap, want) {
			t.Fatalf("initial scroll form labels missing %q: %v", want, labels(snap))
		}
	}
	s1 := hitOf(t, snap, "Scroll 1 input")
	if err := driver.Click(s1.Bounds.X+s1.Bounds.Width/2, s1.Bounds.Y+s1.Bounds.Height/2); err != nil {
		t.Fatalf("click scroll 1 input: %v", err)
	}
	if err := driver.Type("A"); err != nil {
		t.Fatalf("type scroll 1: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after scroll 1 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "s1:S1A") || !hasLabel(snap, "root:ROOT") || !hasLabel(snap, "s2:S2") {
		t.Fatalf("scroll 1 edit corrupted sibling scopes: %v", labels(snap))
	}

	root := hitOf(t, snap, "Root input")
	if err := driver.Click(root.Bounds.X+root.Bounds.Width/2, root.Bounds.Y+root.Bounds.Height/2); err != nil {
		t.Fatalf("click root input: %v", err)
	}
	if err := driver.Type("R"); err != nil {
		t.Fatalf("type root: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after root edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "root:ROOTR") || !hasLabel(snap, "s1:S1A") || !hasLabel(snap, "s2:S2") {
		t.Fatalf("root edit corrupted scroll scopes: %v", labels(snap))
	}
}
