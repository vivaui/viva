//go:build darwin || linux

package capi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func openOverlayLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(overlayClientPath)
	if err != nil {
		t.Fatalf("open overlay client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func overlaySym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("overlay client symbol %s: %v", name, err)
	}
	return sym
}

func overlayCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(overlaySym(t, lib, name), instance, a, b)
}

func overlayMount(t *testing.T, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount overlay client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func overlayStat(t *testing.T, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(overlayCall(t, lib, "viva_overlay_stat", instance, uint64(which), 0))
}

func overlayProbe(t *testing.T, lib library, instance uintptr, which uint32) capi.Status {
	t.Helper()
	return capi.Status(overlayCall(t, lib, "viva_overlay_probe_status", instance, uint64(which), 0))
}

func overlayGlobal(t *testing.T, lib library, which uint32) int {
	t.Helper()
	return int(overlayCall(t, lib, "viva_overlay_global", 0, uint64(which), 0))
}

func openOverlayDriver(t *testing.T, view func()) (*app.Driver, *ui.Page) {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver, page
}

func overlayLabel(driver *app.Driver, layer uint16) string {
	var out []string
	for _, l := range driver.Snapshot().Labels {
		if l.Layer == layer {
			out = append(out, l.Value)
		}
	}
	return strings.Join(out, "")
}

func centered(hit gfx.Hit) gfx.Point {
	return gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
}

func overlayClickLabel(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	hit := hitOf(t, driver.Snapshot(), label)
	if err := driver.Click(centered(hit).X, centered(hit).Y); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func overlayClickOutside(t *testing.T, driver *app.Driver) {
	t.Helper()
	if err := driver.Click(4, 4); err != nil {
		t.Fatalf("click outside: %v", err)
	}
}

func TestOverlayToolWindowMenuTooltipAndFocus(t *testing.T) {
	lib := openOverlayLibrary(t)
	slot := overlayMount(t, lib)
	driver, page := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()

	snap := driver.Snapshot()
	tools := hitOf(t, snap, "Tools")
	if tools.ID.IsZero() {
		t.Fatalf("Tools button has no identity")
	}
	// The tooltip is attached to the keyed button and appears above it.
	if err := driver.Move(tools.Bounds.X+tools.Bounds.Width/2, tools.Bounds.Y+tools.Bounds.Height/2); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after move: %v", err)
	}
	if got := overlayLabel(driver, ui.TooltipLayer); got != "Tool actions tip" {
		t.Fatalf("tooltip = %q, want %q", got, "Tool actions tip")
	}
	var tipBounds gfx.Rect
	foundTip := false
	for _, l := range driver.Snapshot().Labels {
		if l.Layer == ui.TooltipLayer && l.Value == "Tool actions tip" {
			tipBounds, foundTip = l.Bounds, true
		}
	}
	if !foundTip {
		t.Fatal("tooltip label missing")
	}
	if tipBounds.Y+tipBounds.Height > tools.Bounds.Y+0.5 {
		t.Fatalf("tooltip at %v is not above Tools at %v", tipBounds, tools.Bounds)
	}
	if err := driver.Move(4, 4); err != nil {
		t.Fatalf("Move away: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after leave: %v", err)
	}
	if got := overlayLabel(driver, ui.TooltipLayer); got != "" {
		t.Fatalf("tooltip after leaving = %q", got)
	}

	// Opening the menu and choosing an item closes it and returns focus.
	overlayClickLabel(t, driver, "Tools")
	if !page.Overlay() {
		t.Fatal("opening the menu did not make the page an overlay")
	}
	if got := overlayStat(t, lib, instance, 0); got&1 == 0 {
		t.Fatalf("menu state after open = %#x, want open", got)
	}
	if got := overlayStat(t, lib, instance, 8); got < 1 {
		t.Fatalf("menu rows callback runs = %d, want at least 1", got)
	}
	menuHit := hitOf(t, driver.Snapshot(), "Rename")
	if menuHit.Bounds.Y < tools.Bounds.Y+tools.Bounds.Height {
		t.Fatalf("menu at %v is not below Tools at %v", menuHit.Bounds, tools.Bounds)
	}
	// Disable Copy through the menu row flags; clicking it chooses nothing.
	if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 0, 8); st != 0 {
		t.Fatalf("set disabled-copy probe: %s", capi.Status(st))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint disabled copy: %v", err)
	}
	overlayClickLabel(t, driver, "Copy")
	if got := overlayStat(t, lib, instance, 4); got != 0 {
		t.Fatalf("disabled Copy chosen: %d", got)
	}
	if got := overlayStat(t, lib, instance, 0); got&1 == 0 {
		t.Fatalf("menu closed after clicking disabled item: %#x", got)
	}
	overlayClickLabel(t, driver, "Delete")
	if got := overlayStat(t, lib, instance, 5); got != 1 {
		t.Fatalf("Delete clicks = %d, want 1", got)
	}
	if got := overlayStat(t, lib, instance, 0); got&1 != 0 {
		t.Fatalf("menu state after choosing = %#x, want closed", got)
	}
	if page.Overlay() {
		t.Fatal("page still an overlay after choosing a menu item")
	}
	if hasLabel(driver.Snapshot(), "Delete") {
		t.Fatal("menu rows still painted after choosing an item")
	}
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Tools" {
		t.Fatalf("focus after choosing went to %q, want Tools", got)
	}

	// Escape closes without choosing and returns focus to the button.
	overlayClickLabel(t, driver, "Tools")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatalf("Escape: %v", err)
	}
	if got := overlayStat(t, lib, instance, 0); got&1 != 0 {
		t.Fatalf("menu state after Escape = %#x, want closed", got)
	}
	if got := overlayStat(t, lib, instance, 5); got != 1 {
		t.Fatalf("Escape chose an item: Delete clicks = %d", got)
	}
	if hasLabel(driver.Snapshot(), "Rename") {
		t.Fatal("menu still painted after Escape")
	}
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatalf("Advance after Escape: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Tools" {
		t.Fatalf("focus after Escape went to %q, want Tools", got)
	}

	// A press outside closes the menu too.
	overlayClickLabel(t, driver, "Tools")
	if !hasLabel(driver.Snapshot(), "Rename") {
		t.Fatal("menu did not reopen")
	}
	overlayClickOutside(t, driver)
	if got := overlayStat(t, lib, instance, 0); got&1 != 0 {
		t.Fatalf("menu state after outside press = %#x, want closed", got)
	}
	if hasLabel(driver.Snapshot(), "Rename") {
		t.Fatal("menu still painted after outside press")
	}
	if page.Overlay() {
		t.Fatal("page still an overlay after menu closed outside")
	}

	// A submenu opens from its parent row and chooses an item.
	overlayClickLabel(t, driver, "Tools")
	overlayClickLabel(t, driver, "Move to")
	if !hasLabel(driver.Snapshot(), "Right") {
		t.Fatalf("submenu rows missing; labels: %v", labels(driver.Snapshot()))
	}
	overlayClickLabel(t, driver, "Right")
	if got := overlayStat(t, lib, instance, 7); got != 1 {
		t.Fatalf("submenu Right clicks = %d, want 1", got)
	}
	if got := overlayStat(t, lib, instance, 0); got&1 != 0 {
		t.Fatalf("menu state after submenu choice = %#x", got)
	}

	// A context menu opens on the secondary press on its target.
	surface := hitOf(t, driver.Snapshot(), "Surface")
	if err := driver.ClickButton(centered(surface).X, centered(surface).Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatalf("secondary click: %v", err)
	}
	if !hasLabel(driver.Snapshot(), "Connect") {
		t.Fatalf("context menu did not open; labels: %v", labels(driver.Snapshot()))
	}
	overlayClickLabel(t, driver, "Connect")
	if got := overlayStat(t, lib, instance, 9); got != 1 {
		t.Fatalf("context Connect clicks = %d, want 1", got)
	}
	if hasLabel(driver.Snapshot(), "Connect") {
		t.Fatal("context menu still painted after choosing Connect")
	}
}

func TestOverlayPopoverAndDialogCloseAndReturnFocus(t *testing.T) {
	lib := openOverlayLibrary(t)
	slot := overlayMount(t, lib)
	driver, page := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()

	// Popover: opens from Panel, keeps open on an inside click, closes on
	// Escape and returns focus to Panel.
	overlayClickLabel(t, driver, "Panel")
	if got := overlayStat(t, lib, instance, 1); got&1 == 0 {
		t.Fatalf("popover state after open = %#x", got)
	}
	if !hasLabel(driver.Snapshot(), "Panel action") {
		t.Fatalf("popover body missing; labels: %v", labels(driver.Snapshot()))
	}
	if !page.Overlay() {
		t.Fatal("page not an overlay while popover is open")
	}
	overlayClickLabel(t, driver, "Panel action")
	if got := overlayStat(t, lib, instance, 10); got != 1 {
		t.Fatalf("panel action clicks = %d, want 1", got)
	}
	if got := overlayStat(t, lib, instance, 1); got&1 == 0 {
		t.Fatalf("popover closed after an inside click: %#x", got)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatalf("Escape popover: %v", err)
	}
	if got := overlayStat(t, lib, instance, 1); got&1 != 0 {
		t.Fatalf("popover state after Escape = %#x, want closed", got)
	}
	if got := overlayStat(t, lib, instance, 15); got < 1 {
		t.Fatalf("popover dismissal count = %d, want at least 1", got)
	}
	if hasLabel(driver.Snapshot(), "Panel action") {
		t.Fatal("popover still painted after Escape")
	}
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Panel" {
		t.Fatalf("focus after popover Escape = %q, want Panel", got)
	}

	overlayClickLabel(t, driver, "Panel")
	if !hasLabel(driver.Snapshot(), "Panel action") {
		t.Fatal("popover did not reopen")
	}
	overlayClickOutside(t, driver)
	if got := overlayStat(t, lib, instance, 1); got&1 != 0 {
		t.Fatalf("popover state after outside press = %#x, want closed", got)
	}
	if hasLabel(driver.Snapshot(), "Panel action") {
		t.Fatal("popover still painted after outside press")
	}
	if page.Overlay() {
		t.Fatal("page still an overlay after popover closed outside")
	}

	// Dialog: opens with focus on its first body control, closes on Escape
	// and returns focus to Dialog.
	overlayClickLabel(t, driver, "Dialog")
	if got := overlayStat(t, lib, instance, 2); got&1 == 0 {
		t.Fatalf("dialog state after open = %#x", got)
	}
	if !hasLabel(driver.Snapshot(), "Editor") || !hasLabel(driver.Snapshot(), "Dialog action") {
		t.Fatalf("dialog body missing; labels: %v", labels(driver.Snapshot()))
	}
	if got := focusedLabel(driver.Snapshot()); got != "Dialog action" {
		t.Fatalf("dialog opened with focus on %q, want Dialog action", got)
	}
	overlayClickLabel(t, driver, "Dialog action")
	if got := overlayStat(t, lib, instance, 11); got != 1 {
		t.Fatalf("dialog action clicks = %d, want 1", got)
	}
	overlayClickLabel(t, driver, "Footer action")
	if got := overlayStat(t, lib, instance, 12); got != 1 {
		t.Fatalf("footer action clicks = %d, want 1", got)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatalf("Escape dialog: %v", err)
	}
	if got := overlayStat(t, lib, instance, 2); got&1 != 0 {
		t.Fatalf("dialog state after Escape = %#x, want closed", got)
	}
	if got := overlayStat(t, lib, instance, 16); got < 1 {
		t.Fatalf("dialog dismissal count = %d, want at least 1", got)
	}
	if hasLabel(driver.Snapshot(), "Dialog action") {
		t.Fatal("dialog still painted after Escape")
	}
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatalf("Advance dialog: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Dialog" {
		t.Fatalf("focus after dialog Escape = %q, want Dialog", got)
	}

	// A press on the scrim also closes the dialog.
	overlayClickLabel(t, driver, "Dialog")
	if !hasLabel(driver.Snapshot(), "Dialog action") {
		t.Fatal("dialog did not reopen")
	}
	overlayClickOutside(t, driver)
	if got := overlayStat(t, lib, instance, 2); got&1 != 0 {
		t.Fatalf("dialog state after scrim press = %#x, want closed", got)
	}
	if hasLabel(driver.Snapshot(), "Dialog action") {
		t.Fatal("dialog still painted after scrim press")
	}
	if page.Overlay() {
		t.Fatal("page still an overlay after dialog closed")
	}
}

func TestOverlayRejectsInvalidArgsStaleCtxAndDisabledCallbacks(t *testing.T) {
	lib := openOverlayLibrary(t)
	slot := overlayMount(t, lib)
	driver, page := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()

	// Run every invalid-argument probe inside a draw.
	if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 1, 0); st != 0 {
		t.Fatalf("set probe scene: %s", capi.Status(st))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint probes: %v", err)
	}
	for i := uint32(0); i <= 17; i++ {
		if got := overlayProbe(t, lib, instance, i); got != capi.StatusInvalidArg {
			t.Fatalf("probe %d status = %s, want INVALID_ARG", i, got)
		}
	}
	if got := overlayProbe(t, lib, instance, 18); got != capi.StatusStaleCtx {
		t.Fatalf("stale generation control = %s, want STALE_CTX", got)
	}

	// A ctx kept from the last draw is stale after the draw returned, and
	// after the slot is invalidated and drawn again.
	for which := uint32(0); which <= 5; which++ {
		if got := capi.Status(overlayCall(t, lib, "viva_overlay_replay", instance, uint64(which), 0)); got != capi.StatusStaleCtx {
			t.Fatalf("stale ctx replay %d = %s, want STALE_CTX", which, got)
		}
	}
	if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 0, 0); st != 0 {
		t.Fatalf("back to scene 0: %s", capi.Status(st))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint scene 0: %v", err)
	}
	for which := uint32(0); which <= 5; which++ {
		if got := capi.Status(overlayCall(t, lib, "viva_overlay_replay", instance, uint64(which), 0)); got != capi.StatusStaleCtx {
			t.Fatalf("stale ctx replay %d after redraw = %s, want STALE_CTX", which, got)
		}
	}

	// Open the menu, then disable the slot: the overlay is gone and no
	// callback reaches the plugin again.
	overlayClickLabel(t, driver, "Tools")
	if !hasLabel(driver.Snapshot(), "Rename") {
		t.Fatal("menu did not open before disable")
	}
	baseMenuRows := overlayGlobal(t, lib, 0)
	baseContextRows := overlayGlobal(t, lib, 1)
	basePopoverBody := overlayGlobal(t, lib, 2)
	baseDialogBody := overlayGlobal(t, lib, 3)
	baseDialogFooter := overlayGlobal(t, lib, 4)
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if hasLabel(driver.Snapshot(), "Rename") || hasLabel(driver.Snapshot(), "Tools") {
		t.Fatalf("overlay or controls still painted after disable: %v", labels(driver.Snapshot()))
	}
	if page.Overlay() {
		t.Fatal("page still an overlay after disabling the plugin")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatalf("Escape after disable: %v", err)
	}
	_ = driver.Click(50, 50)
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after events post-disable: %v", err)
	}
	for which, base := range map[uint32]int{
		0: baseMenuRows, 1: baseContextRows, 2: basePopoverBody, 3: baseDialogBody, 4: baseDialogFooter,
	} {
		if got := overlayGlobal(t, lib, which); got != base {
			t.Fatalf("callback %d ran after disable: %d -> %d", which, base, got)
		}
	}
}

// TestOverlayPathIsolatesFormState verifies that form controls inside Popover
// body, Dialog body and Dialog footer use distinct scope paths from the outer
// container and from each other, even when every control uses the same local
// key (0), for both matching and differing input kinds.
func TestOverlayPathIsolatesFormState(t *testing.T) {
	for _, tc := range []struct {
		name  string
		probe uint64
	}{
		{name: "same_kind", probe: 0},
		{name: "mixed_textarea_outer", probe: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := openOverlayLibrary(t)
			slot := overlayMount(t, lib)
			instance := slot.InstancePointer()
			if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 2, tc.probe); st != 0 {
				t.Fatalf("set scene 2: %s", capi.Status(st))
			}
			// Open dialog first and test outer vs dialog body vs dialog footer.
			if st := overlayCall(t, lib, "viva_overlay_set_open", instance, 2, 1); st != 0 {
				t.Fatalf("open dialog: %s", capi.Status(st))
			}
			driver, _ := openOverlayDriver(t, func() {
				ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.Draw() })
			})
			if err := driver.Paint(); err != nil {
				t.Fatalf("initial paint: %v", err)
			}
			snap := driver.Snapshot()
			for _, want := range []string{"outer:OUTER", "body:BODY", "footer:FOOTER"} {
				if !hasLabel(snap, want) {
					t.Fatalf("initial dialog overlay labels missing %q: %v (active=%v lastErr=%v)", want, labels(snap), slot.Active(), capi.LastError())
				}
			}
			bodyHit := hitOf(t, snap, "Dialog body field")
			if err := driver.Click(centered(bodyHit).X, centered(bodyHit).Y); err != nil {
				t.Fatalf("click dialog body field: %v", err)
			}
			if err := driver.Type("X"); err != nil {
				t.Fatalf("type in dialog body: %v", err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatalf("paint after dialog body type: %v", err)
			}
			snap = driver.Snapshot()
			if !hasLabel(snap, "body:BODYX") || !hasLabel(snap, "outer:OUTER") || !hasLabel(snap, "footer:FOOTER") {
				t.Fatalf("dialog body edit leaked across scopes: %v", labels(snap))
			}

			footerHit := hitOf(t, snap, "Dialog footer field")
			if err := driver.Click(centered(footerHit).X, centered(footerHit).Y); err != nil {
				t.Fatalf("click dialog footer field: %v", err)
			}
			if err := driver.Type("Y"); err != nil {
				t.Fatalf("type in dialog footer: %v", err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatalf("paint after dialog footer type: %v", err)
			}
			snap = driver.Snapshot()
			if !hasLabel(snap, "footer:FOOTERY") || !hasLabel(snap, "body:BODYX") || !hasLabel(snap, "outer:OUTER") || !hasLabel(snap, "outer1:OUTER1") {
				t.Fatalf("dialog footer edit leaked across scopes: %v", labels(snap))
			}

			// Close dialog, open popover, verify popover body is isolated from outer too.
			if st := overlayCall(t, lib, "viva_overlay_set_open", instance, 2, 0); st != 0 {
				t.Fatalf("close dialog: %s", capi.Status(st))
			}
			if st := overlayCall(t, lib, "viva_overlay_set_open", instance, 1, 1); st != 0 {
				t.Fatalf("open popover: %s", capi.Status(st))
			}
			if err := driver.Paint(); err != nil {
				t.Fatalf("paint popover: %v", err)
			}
			snap = driver.Snapshot()
			if !hasLabel(snap, "pop:POP") || !hasLabel(snap, "outer:OUTER") {
				t.Fatalf("popover initial labels missing: %v", labels(snap))
			}
			popHit := hitOf(t, snap, "Popover field")
			if err := driver.Click(centered(popHit).X, centered(popHit).Y); err != nil {
				t.Fatalf("click popover field: %v", err)
			}
			if err := driver.Type("Z"); err != nil {
				t.Fatalf("type in popover: %v", err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatalf("paint after popover type: %v", err)
			}
			snap = driver.Snapshot()
			if !hasLabel(snap, "pop:POPZ") || !hasLabel(snap, "outer:OUTER") {
				t.Fatalf("popover body edit leaked to outer field: %v", labels(snap))
			}
		})
	}

	// Verify dialog body and dialog footer do not share a form cell even when
	// both use the exact same local key (0) under the same dialog key (3).
	t.Run("dialog_body_vs_footer_same_key", func(t *testing.T) {
		lib := openOverlayLibrary(t)
		slot := overlayMount(t, lib)
		instance := slot.InstancePointer()
		if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 2, 2); st != 0 {
			t.Fatalf("set scene 2 probe 2: %s", capi.Status(st))
		}
		if st := overlayCall(t, lib, "viva_overlay_set_open", instance, 2, 1); st != 0 {
			t.Fatalf("open dialog: %s", capi.Status(st))
		}
		driver, _ := openOverlayDriver(t, func() {
			ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.Draw() })
		})
		if err := driver.Paint(); err != nil {
			t.Fatalf("initial paint: %v", err)
		}
		bodyHit := hitOf(t, driver.Snapshot(), "Dialog body field")
		if err := driver.Click(centered(bodyHit).X, centered(bodyHit).Y); err != nil {
			t.Fatalf("click dialog body field: %v", err)
		}
		if err := driver.Type("!"); err != nil {
			t.Fatalf("type in dialog body: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("paint after body type: %v", err)
		}
		if !hasLabel(driver.Snapshot(), "body:BODY!") {
			t.Fatalf("dialog body did not update: %v", labels(driver.Snapshot()))
		}
		// Switch the same dialog key (3) to declare footer with key 0 instead of body.
		if st := overlayCall(t, lib, "viva_overlay_set_scene", instance, 2, 3); st != 0 {
			t.Fatalf("set scene 2 probe 3: %s", capi.Status(st))
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("paint footer-only dialog: %v", err)
		}
		snap := driver.Snapshot()
		if !hasLabel(snap, "footer:FOOTER") || hasLabel(snap, "footer:BODY!") {
			t.Fatalf("dialog footer reused dialog body's form cell: %v", labels(snap))
		}
	})
}
