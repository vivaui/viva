//go:build darwin || linux

package capi_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func openInteractLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(interactClientPath)
	if err != nil {
		t.Fatalf("open interaction client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func interactSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("interaction client symbol %s: %v", name, err)
	}
	return sym
}

func interactCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(interactSym(t, lib, name), instance, a, b)
}

func interactMount(t *testing.T, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount interaction client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func interactStat(t *testing.T, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(interactCall(t, lib, "viva_interact_stat", instance, uint64(which), 0))
}

func interactState(t *testing.T, lib library, instance uintptr, which uint32) uint32 {
	t.Helper()
	return uint32(interactCall(t, lib, "viva_interact_state", instance, uint64(which), 0))
}

func openInteractDriver(t *testing.T, view func()) (*app.Driver, *ui.Page) {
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

func TestInteractKeyFocusKeyboardStateAndRole(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, page := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	stat := func(which uint32) int { return interactStat(t, lib, 0, which) }

	snap := driver.Snapshot()
	hitA := hitOf(t, snap, "Interact A")
	hitB := hitOf(t, snap, "Interact B")
	if hitA.ID.IsZero() || hitB.ID.IsZero() || hitA.ID == hitB.ID {
		t.Fatalf("control identities: A=%v B=%v", hitA.ID, hitB.ID)
	}

	nodes := driver.Accessibility()
	nodeA := accessNodeByLabel(t, nodes, "Interact A")
	nodeB := accessNodeByLabel(t, nodes, "Interact B")
	if nodeA.Role != gfx.RoleButton || nodeB.Role != gfx.RoleSlider {
		t.Fatalf("roles: A=%v B=%v", nodeA.Role, nodeB.Role)
	}
	if !nodeA.Focusable || !nodeB.Focusable {
		t.Fatalf("controls must be focusable: A=%+v B=%+v", nodeA, nodeB)
	}

	if got := interactState(t, lib, instance, 0); got != 0 {
		t.Fatalf("initial state A = %#x, want 0", got)
	}
	centerA := gfx.Point{X: hitA.Bounds.X + hitA.Bounds.Width/2, Y: hitA.Bounds.Y + hitA.Bounds.Height/2}

	if err := driver.Move(centerA.X, centerA.Y); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after move: %v", err)
	}
	if got := interactState(t, lib, instance, 0); got&uint32(capiStateHovered) == 0 {
		t.Fatalf("state A after hover = %#x, want hovered", got)
	}

	if err := driver.Press(centerA.X, centerA.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after press: %v", err)
	}
	if got := interactState(t, lib, instance, 0); got&(uint32(capiStateHovered)|uint32(capiStatePressed)) !=
		uint32(capiStateHovered)|uint32(capiStatePressed) {
		t.Fatalf("state A after press = %#x, want hovered|pressed", got)
	}

	if err := driver.Release(centerA.X, centerA.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after release: %v", err)
	}
	if got := interactState(t, lib, instance, 0); got&uint32(capiStatePressed) != 0 {
		t.Fatalf("state A after release = %#x, still pressed", got)
	}
	if got := interactState(t, lib, instance, 0); got&uint32(capiStateFocused) == 0 {
		t.Fatalf("state A after click = %#x, want focused", got)
	}
	if stat(0) != 1 || stat(1) != 0 || stat(2) != 11 || stat(3) != 1 || stat(4) != 1 || stat(19) != 0 {
		t.Fatalf("focus after click: gained=%d lost=%d key=%d owner=%d gen=%d bad=%d",
			stat(0), stat(1), stat(2), stat(3), stat(4), stat(19))
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Interact A"); !node.Focused {
		t.Fatalf("accessibility A not focused after click: %+v", node)
	}

	// An unhandled Tab leaves focus traversal alone and moves to B.
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatalf("Key Tab: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Tab: %v", err)
	}
	if stat(5) != 1 || stat(6) != int(gfx.KeyTab) || stat(7) != 0 || stat(10) != 1 || stat(11) != 1 {
		t.Fatalf("key callback after Tab: events=%d code=%d mods=%d owner=%d gen=%d",
			stat(5), stat(6), stat(7), stat(10), stat(11))
	}
	if stat(0) != 2 || stat(1) != 1 || stat(2) != 12 {
		t.Fatalf("focus after Tab: gained=%d lost=%d last=%d", stat(0), stat(1), stat(2))
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Interact B"); !node.Focused {
		t.Fatalf("accessibility B not focused after Tab: %+v", node)
	}
	if got := interactState(t, lib, instance, 1); got&uint32(capiStateFocused) == 0 {
		t.Fatalf("state B after Tab = %#x, want focused", got)
	}

	// A handled key stays with the control and does not move focus.
	if got := interactCall(t, lib, "viva_interact_set_key_mode", instance, 1, 0); got != 0 {
		t.Fatalf("set key mode: %s", capi.Status(got))
	}
	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatalf("Key Shift+Tab: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after handled Tab: %v", err)
	}
	if stat(5) != 2 || stat(6) != int(gfx.KeyTab) || stat(7) != int(gfx.ModifierShift) {
		t.Fatalf("handled Tab callback: events=%d code=%d mods=%d", stat(5), stat(6), stat(7))
	}
	if stat(0) != 2 || stat(1) != 1 {
		t.Fatalf("handled Tab moved focus: gained=%d lost=%d", stat(0), stat(1))
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Interact B"); !node.Focused {
		t.Fatalf("accessibility B lost focus after handled Tab: %+v", node)
	}

	// Printable text reaches the same callback as Key=0 and Text. Route the
	// event through the page's key path with the control's hit as target.
	result, ok := page.RouteKey(gfx.KeyEvent{
		Key:       gfx.KeyUnknown,
		Modifiers: gfx.ModifierShift,
		Target:    hitB.ID,
		Text:      "x",
	})
	if !ok || !result.Handled {
		t.Fatalf("text RouteKey: ok=%v handled=%v", ok, result.Handled)
	}
	if stat(5) != 3 || stat(6) != 0 || stat(7) != int(gfx.ModifierShift) || stat(8) != 1 || stat(9) != 'x' {
		t.Fatalf("text callback: events=%d code=%d mods=%d len=%d first=%d",
			stat(5), stat(6), stat(7), stat(8), stat(9))
	}

	// A focus or control registration quoting the previous generation is
	// refused and declares nothing.
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 1, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint with stale probe: %v", err)
	}
	staleFocus := interactStat(t, lib, instance, 16)
	staleControl := interactStat(t, lib, instance, 17)
	if staleFocus != int(capi.StatusStaleCtx) || staleControl != int(capi.StatusStaleCtx) {
		t.Fatalf("stale probe: focus=%s control=%s", capi.Status(staleFocus), capi.Status(staleControl))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 0, 0); got != 0 {
		t.Fatalf("clear probe: %s", capi.Status(got))
	}

	// Disabling unloads the plugin: no focus or key callback reaches it again.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if stat(0) != 0 || stat(1) != 0 || stat(5) != 0 {
		t.Fatalf("callbacks after disable: gained=%d lost=%d keys=%d", stat(0), stat(1), stat(5))
	}
}

const (
	capiStateHovered      = 1 << 0
	capiStatePressed      = 1 << 1
	capiStateFocused      = 1 << 2
	capiStateFocusVisible = 1 << 3
	capiStateDisabled     = 1 << 4
)

// TestInteractPointerScrollCursorAndKeyFlags covers the extended input surface
// of VIVA_OP_CONTROL_EX and VIVA_OP_KEY: pointer phases with coordinates and
// modifiers, wheel deltas and precise flags, the declared cursor shape and the
// key repeat/release/AltGr flags with typed text.
func TestInteractPointerScrollCursorAndKeyFlags(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, page := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	stat := func(which uint32) int { return interactStat(t, lib, 0, which) }

	snap := driver.Snapshot()
	hitA := hitOf(t, snap, "Interact A")
	hitB := hitOf(t, snap, "Interact B")
	centerA := gfx.Point{X: hitA.Bounds.X + hitA.Bounds.Width/2, Y: hitA.Bounds.Y + hitA.Bounds.Height/2}

	// Pointer move over A reaches on_pointer with window coordinates.
	if err := driver.Move(centerA.X, centerA.Y); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after move: %v", err)
	}
	if stat(26) == 0 || stat(27) != 2 || stat(28) != 0 || stat(38) != 1 || stat(39) != 1 || stat(40) != 0 {
		t.Fatalf("pointer move: events=%d kind=%d button=%d owner=%d gen=%d bad=%d",
			stat(26), stat(27), stat(28), stat(38), stat(39), stat(40))
	}
	if got, want := stat(34), int(centerA.X*1000); got < want-2000 || got > want+2000 {
		t.Fatalf("pointer move x = %d, want ~%d", got, want)
	}
	if stat(32) != 0 || stat(33) != 0 {
		t.Fatalf("pointer move device=%d id=%d, want mouse 0/0", stat(32), stat(33))
	}
	if stat(36) <= 0 || stat(37) <= 0 {
		t.Fatalf("pointer viewport = %dx%d, want positive", stat(36), stat(37))
	}

	// Press and release report the button, click count and captured flag.
	if err := driver.Press(centerA.X, centerA.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after press: %v", err)
	}
	if stat(27) != 1 || stat(28) != 1 || stat(31) != 1 {
		t.Fatalf("pointer down: kind=%d button=%d clicks=%d, want 1/1/1", stat(27), stat(28), stat(31))
	}
	// A move during the press is captured and stays with the pressed control.
	if err := driver.Move(centerA.X+8, centerA.Y+4); err != nil {
		t.Fatalf("Move during press: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after captured move: %v", err)
	}
	if stat(27) != 2 || stat(30)&1 == 0 {
		t.Fatalf("captured move: kind=%d flags=%#x, want move with captured", stat(27), stat(30))
	}
	if err := driver.Release(centerA.X+8, centerA.Y+4, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after release: %v", err)
	}
	if stat(27) != 3 || stat(28) != 1 || stat(30)&1 == 0 {
		t.Fatalf("pointer up: kind=%d button=%d flags=%#x, want 3/1 captured", stat(27), stat(28), stat(30))
	}

	// Wheel over A reaches on_scroll with the precise delta.
	if err := driver.Scroll(gfx.ScrollEvent{X: centerA.X, Y: centerA.Y, DeltaY: 12.5, DeltaX: -3.25, Precise: true, Modifiers: gfx.ModifierShift}); err != nil {
		t.Fatalf("Scroll: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after scroll: %v", err)
	}
	if stat(41) == 0 || stat(42) != 0 || stat(44)&1 == 0 || stat(48) != 1 || stat(49) != 1 || stat(50) != 0 {
		t.Fatalf("scroll: events=%d phase=%d flags=%d owner=%d gen=%d bad=%d",
			stat(41), stat(42), stat(44), stat(48), stat(49), stat(50))
	}
	if got := stat(46); got < 12400 || got > 12600 {
		t.Fatalf("scroll delta_y = %d milli, want ~12500", got)
	}
	if got := stat(45); got < -3300 || got > -3200 {
		t.Fatalf("scroll delta_x = %d milli, want ~-3250", got)
	}
	if stat(43) != int(gfx.ModifierShift) {
		t.Fatalf("scroll modifiers = %d, want shift", stat(43))
	}

	// The declared cursor shape shows on the control's hit.
	if got := interactCall(t, lib, "viva_interact_set_cursor", instance, uint64(capiCursorText), 0); got != 0 {
		t.Fatalf("set cursor: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after cursor: %v", err)
	}
	if hit := hitOf(t, driver.Snapshot(), "Interact A"); hit.Cursor != gfx.PointerCursorText {
		t.Fatalf("control cursor = %v, want text", hit.Cursor)
	}

	// Key repeat, AltGr and typed text pass through to the callback.
	if got := interactCall(t, lib, "viva_interact_set_key_mode", instance, 1, 0); got != 0 {
		t.Fatalf("set key mode: %s", capi.Status(got))
	}
	result, ok := page.RouteKey(gfx.KeyEvent{
		Key:       gfx.KeyUnknown,
		Modifiers: gfx.ModifierAlt,
		Target:    hitB.ID,
		Repeat:    true,
		AltGr:     true,
		Text:      "e",
		Typed:     "€",
	})
	if !ok || !result.Handled {
		t.Fatalf("typed RouteKey: ok=%v handled=%v", ok, result.Handled)
	}
	if stat(51) != 1|4 {
		t.Fatalf("key flags = %#x, want repeat|altgr", stat(51))
	}
	if stat(52) != 3 || stat(53) != 0xE2 {
		t.Fatalf("key typed = len %d first %#x, want 3 bytes of €", stat(52), stat(53))
	}

	// A release event carries the release flag.
	if result, ok := page.RouteKey(gfx.KeyEvent{
		Key:     gfx.KeyTab,
		Target:  hitB.ID,
		Release: true,
	}); !ok || !result.Handled {
		t.Fatalf("release RouteKey: ok=%v handled=%v", ok, result.Handled)
	}
	if stat(51)&2 == 0 {
		t.Fatalf("key release flags = %#x, want release", stat(51))
	}

	// Disabling the slot stops pointer and scroll callbacks as well.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	_ = driver.Move(centerA.X, centerA.Y)
	_ = driver.Scroll(gfx.ScrollEvent{X: centerA.X, Y: centerA.Y, DeltaY: 5, Precise: true})
	if stat(26) != 0 || stat(41) != 0 {
		t.Fatalf("callbacks after disable: pointer=%d scroll=%d", stat(26), stat(41))
	}
}

const capiCursorText = 1

// TestInteractPaintTexture covers painting a plugin-owned GPU texture through
// VIVA_OP_PAINT_TEXTURE, including the rejected argument cases.
func TestInteractPaintTexture(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set scene: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 1|16, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	before := capi.Stats().PaintTexture
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	extra := func(which uint32) int {
		return int(interactCall(t, lib, "viva_interact_extra", instance, uint64(which), 0))
	}
	ok := int(capi.StatusOK)
	invalid := int(capi.StatusInvalidArg)
	if extra(34) != ok {
		t.Fatalf("paint texture = %s, want OK", capi.Status(extra(34)))
	}
	for _, which := range []uint32{35, 36, 37, 38, 39, 40} {
		if extra(which) != invalid {
			t.Fatalf("invalid paint texture probe %d = %s, want INVALID_ARG", which, capi.Status(extra(which)))
		}
	}
	if stats := capi.Stats(); stats.PaintTexture <= before {
		t.Fatalf("paint texture counter did not advance: before=%d after=%d", before, stats.PaintTexture)
	}
}

// Reading the timestamp from VivaPaintInfoEx must not schedule another paint.
func TestInteractStaticPaintEx(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 1, 0); got != 0 {
		t.Fatal(capi.Status(got))
	}
	driver, _ := openInteractDriver(t, func() { ui.Column().Fill().Children(slot.View) })
	for frame, want := range []int32{1, 2, 2} {
		if frame == 1 {
			slot.Invalidate()
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if got := interactCall(t, lib, "viva_interact_paint_ext", instance, 16, 0); got != want {
			t.Fatalf("frame %d: paint callbacks = %d, want %d", frame, got, want)
		}
	}
}

// TestInteractPaintExtPrimitives covers the paint-phase additions: mono cell
// measurement, the theme snapshot, balanced clip/unclip, multi-run fixed-pitch
// text with an identity, frame scheduling and the paint info clock/dark flags.
func TestInteractPaintExtPrimitives(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set scene: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 1, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	ext := func(which uint32) int {
		return int(interactCall(t, lib, "viva_interact_paint_ext", instance, uint64(which), 0))
	}
	ok := int(capi.StatusOK)
	invalid := int(capi.StatusInvalidArg)
	wrongPhase := int(capi.StatusWrongPhase)

	if ext(16) < 1 || ext(17) != 0 {
		t.Fatalf("paint calls=%d bad=%d, want at least one clean paint", ext(16), ext(17))
	}
	if ext(0) != ok || ext(19) <= 0 || ext(20) <= 0 {
		t.Fatalf("mono cell: status=%d width=%d height=%d", ext(0), ext(19), ext(20))
	}
	if ext(1) != invalid {
		t.Fatalf("mono cell with reserved: %d, want INVALID_ARG", ext(1))
	}
	if ext(2) != ok {
		t.Fatalf("theme: %d, want OK", ext(2))
	}
	if ext(3) != invalid {
		t.Fatalf("theme with short args: %d, want INVALID_ARG", ext(3))
	}
	bg, fg, primary := uint32(ext(22)), uint32(ext(23)), uint32(ext(24))
	if ext(21)&int(capiThemeDark) != 0 {
		t.Fatalf("theme flags = %#x, want light default", ext(21))
	}
	if bg == fg || bg&0xff != 0xff || fg&0xff != 0xff || primary&0xff != 0xff {
		t.Fatalf("theme colors: bg=%08x fg=%08x primary=%08x", bg, fg, primary)
	}
	if ext(4) != ok || ext(5) != ok || ext(6) != ok || ext(7) != ok {
		t.Fatalf("balanced clip/unclip: %d %d %d %d, want all OK", ext(4), ext(5), ext(6), ext(7))
	}
	if ext(8) != invalid || ext(9) != invalid {
		t.Fatalf("unmatched unclip: %d %d, want INVALID_ARG", ext(8), ext(9))
	}
	if ext(10) != invalid {
		t.Fatalf("clip with oversized radius: %d, want INVALID_ARG", ext(10))
	}
	if ext(11) != ok {
		t.Fatalf("text runs: %d, want OK", ext(11))
	}
	if ext(12) != invalid {
		t.Fatalf("text runs not covering the text: %d, want INVALID_ARG", ext(12))
	}
	if ext(13) != ok {
		t.Fatalf("request frame in: %d, want OK", ext(13))
	}
	if ext(14) != invalid {
		t.Fatalf("negative frame delay: %d, want INVALID_ARG", ext(14))
	}
	if ext(15) != wrongPhase {
		t.Fatalf("declaration op during paint: %d, want WRONG_PHASE", ext(15))
	}
	flags := ext(18)
	if flags&int(capiPaintFlagDark) != 0 {
		t.Fatalf("paint info flags = %#x, want light theme", flags)
	}
	if flags&^int(capiPaintFlagMaskAll) != 0 {
		t.Fatalf("paint info flags = %#x, unknown bits set", flags)
	}
	if ext(25) != 1 {
		t.Fatalf("paint info now_ns is negative")
	}
}

// TestInteractTextMeasureAndKeymap covers the text measurement operations
// (paint phase: width, caret, hit, selection, wrap) and the keymap operations
// (declaration phase: chord from key and pointer, parse, valid, label, name,
// keycaps).
func TestInteractTextMeasureAndKeymap(t *testing.T) {
	const (
		capiKeycodeTab       = 1
		capiKeycodeShiftLeft = 28
		capiModifierShift    = 1
		capiModifierControl  = 2
		capiModifierAlt      = 4
		capiModifierMeta     = 8
		capiPointerPrimary   = 1
		capiPointerMiddle    = 3
	)
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set scene: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 9, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	extra := func(which uint32) int {
		return int(interactCall(t, lib, "viva_interact_extra", instance, uint64(which), 0))
	}
	ok := int(capi.StatusOK)
	invalid := int(capi.StatusInvalidArg)
	limit := int(capi.StatusLimit)

	// Text measurement during paint.
	if extra(0) != ok || extra(2) != ok {
		t.Fatalf("text width status: full=%d ab=%d, want OK", extra(0), extra(2))
	}
	full, ab := extra(1), extra(3)
	if full <= ab || ab <= 0 {
		t.Fatalf("text widths (milli): full=%d ab=%d, want 0 < ab < full", full, ab)
	}
	if extra(4) != ok || extra(6) != ok {
		t.Fatalf("text caret status: %d %d, want OK", extra(4), extra(6))
	}
	if extra(5) != ab {
		t.Fatalf("caret at offset 2 = %d, want width of \"ab\" %d", extra(5), ab)
	}
	if extra(7) != full {
		t.Fatalf("caret at end = %d, want full width %d", extra(7), full)
	}
	if extra(8) != invalid {
		t.Fatalf("negative caret offset = %d, want INVALID_ARG", extra(8))
	}
	if extra(9) != ok || extra(10) != 5 || extra(11) != full {
		t.Fatalf("hit far right: status=%d offset=%d x=%d, want OK 5 %d", extra(9), extra(10), extra(11), full)
	}
	if extra(12) != ok || extra(13) != 0 || extra(14) != 0 {
		t.Fatalf("hit at 0: status=%d offset=%d x=%d, want OK 0 0", extra(12), extra(13), extra(14))
	}
	if extra(15) != limit || extra(16) != 1 {
		t.Fatalf("selection size probe: status=%d count=%d, want LIMIT 1", extra(15), extra(16))
	}
	if extra(17) != ok || extra(18) != 1 || extra(19) != 0 || extra(20) != ab {
		t.Fatalf("selection: status=%d count=%d x=%d width=%d, want OK 1 0 %d",
			extra(17), extra(18), extra(19), extra(20), ab)
	}
	if extra(21) != invalid {
		t.Fatalf("selection capacity 200 = %d, want INVALID_ARG", extra(21))
	}
	if extra(22) != limit || extra(23) != 1 || extra(24) != 20 {
		t.Fatalf("wrap size probe: status=%d count=%d bytes=%d, want LIMIT 1 20", extra(22), extra(23), extra(24))
	}
	if extra(25) != ok || extra(26) != 1 || extra(27) != 20 || extra(28) != 16 || extra(29) != 1 {
		t.Fatalf("wrap: status=%d count=%d bytes=%d len=%d match=%d, want OK 1 20 16 1",
			extra(25), extra(26), extra(27), extra(28), extra(29))
	}
	if extra(30) != invalid {
		t.Fatalf("wrap max_lines 0 = %d, want INVALID_ARG", extra(30))
	}
	if extra(31) != invalid {
		t.Fatalf("wrap width 0 = %d, want INVALID_ARG", extra(31))
	}
	if extra(32) != invalid || extra(33) != invalid {
		t.Fatalf("text width reserved/out NULL: %d %d, want INVALID_ARG INVALID_ARG", extra(32), extra(33))
	}

	// Keymap during declaration.
	if extra(34) != ok || extra(35) != 1 || extra(36) != capiKeycodeTab || extra(37) != capiModifierControl {
		t.Fatalf("from_key ctrl+tab: status=%d ok=%d key=%d modifiers=%d, want OK 1 %d %d",
			extra(34), extra(35), extra(36), extra(37), capiKeycodeTab, capiModifierControl)
	}
	if extra(38) != ok || extra(39) != 1 || extra(40) != 'p' || extra(41) != capiModifierShift|capiModifierMeta {
		t.Fatalf("from_key shift+cmd+p: status=%d ok=%d char=%d modifiers=%d", extra(38), extra(39), extra(40), extra(41))
	}
	if extra(42) != ok || extra(43) != 0 {
		t.Fatalf("from_key shift alone: status=%d ok=%d, want OK 0", extra(42), extra(43))
	}
	if extra(44) != invalid {
		t.Fatalf("from_key unknown modifier = %d, want INVALID_ARG", extra(44))
	}
	if extra(45) != ok || extra(46) != 1 || extra(47) != capiPointerMiddle || extra(48) != capiModifierAlt {
		t.Fatalf("from_pointer alt+middle: status=%d ok=%d button=%d modifiers=%d",
			extra(45), extra(46), extra(47), extra(48))
	}
	if extra(49) != ok || extra(50) != 0 {
		t.Fatalf("from_pointer primary: status=%d ok=%d, want OK 0", extra(49), extra(50))
	}
	if extra(51) != ok || extra(52) != 1 || extra(53) != capiKeycodeTab || extra(54) != capiModifierControl {
		t.Fatalf("parse ctrl+tab: status=%d ok=%d key=%d modifiers=%d", extra(51), extra(52), extra(53), extra(54))
	}
	if extra(55) != ok || extra(56) != 0 {
		t.Fatalf("parse nope: status=%d ok=%d, want OK 0", extra(55), extra(56))
	}
	if extra(57) != ok || extra(58) != 1 {
		t.Fatalf("valid ctrl+tab: status=%d valid=%d, want OK 1", extra(57), extra(58))
	}
	if extra(59) != ok || extra(60) != 0 {
		t.Fatalf("valid zero chord: status=%d valid=%d, want OK 0", extra(59), extra(60))
	}
	if extra(61) != ok || extra(62) != 1 || extra(63) != 12 || extra(64) != 8 || extra(65) != 1 {
		t.Fatalf("label ctrl+tab: status=%d count=%d bytes=%d len=%d match=%d, want OK 1 12 8 1",
			extra(61), extra(62), extra(63), extra(64), extra(65))
	}
	if extra(66) != ok || extra(67) != 3 || extra(68) <= 0 || extra(69) <= 0 {
		t.Fatalf("keycaps cmd+shift+p: status=%d count=%d bytes=%d first=%d",
			extra(66), extra(67), extra(68), extra(69))
	}
	if extra(70) != ok || extra(71) != 1 || extra(72) != 8 || extra(73) != 1 {
		t.Fatalf("name p: status=%d count=%d bytes=%d match=%d, want OK 1 8 1",
			extra(70), extra(71), extra(72), extra(73))
	}
	if extra(74) != ok || extra(75) != 0 {
		t.Fatalf("label of invalid chord: status=%d count=%d, want OK 0", extra(74), extra(75))
	}
	if extra(76) != invalid {
		t.Fatalf("chord result too small = %d, want INVALID_ARG", extra(76))
	}
	if extra(77) != invalid {
		t.Fatalf("chord char_code 300 = %d, want INVALID_ARG", extra(77))
	}
}

// testClipboardPNG returns a small valid PNG for clipboard image tests.
func testClipboardPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(20 * x), G: uint8(40 * y), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// TestInteractClipboardImage covers VIVA_OP_CLIPBOARD_IMAGE: the size probe
// when the buffer is missing or too small, the copy into a sufficient buffer,
// and an empty clipboard.
func TestInteractClipboardImage(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set scene: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 4, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	ext := func(which uint32) int {
		return int(interactCall(t, lib, "viva_interact_paint_ext", instance, uint64(which), 0))
	}
	ok := int(capi.StatusOK)
	limit := int(capi.StatusLimit)

	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	if ext(26) != ok || ext(27) != 0 || ext(28) != 0 || ext(31) != 0 {
		t.Fatalf("empty clipboard: status=%s len=%d flags=%d match=%d",
			capi.Status(ext(26)), ext(27), ext(28), ext(31))
	}

	payload := testClipboardPNG(t)
	if err := driver.SetClipboardImage(payload); err != nil {
		t.Fatalf("SetClipboardImage: %v", err)
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint with image: %v", err)
	}
	if ext(26) != limit || ext(27) != len(payload) || ext(28)&1 == 0 {
		t.Fatalf("size probe: status=%s len=%d flags=%d, want LIMIT/%d/present",
			capi.Status(ext(26)), ext(27), ext(28), len(payload))
	}
	if ext(29) != limit {
		t.Fatalf("small buffer: status=%s, want LIMIT", capi.Status(ext(29)))
	}
	if ext(30) != ok || ext(31) != 1 {
		t.Fatalf("copy: status=%s match=%d, want OK and matching bytes", capi.Status(ext(30)), ext(31))
	}
}

const (
	capiTextEventInsert            = 1
	capiTextEventSetMarked         = 2
	capiTextEventUnmark            = 3
	capiTextEventCommand           = 4
	capiTextEventSetSelection      = 5
	capiTextEventPaste             = 6
	capiTextEventPasteNoText       = 7
	capiTextEventCancelComposition = 8
	capiTextCommandDeleteBackward  = 1
	capiPasteNoText                = 1
)

// TestInteractTextInputIMEAndPaste covers the text-service protocol of
// VIVA_OP_CONTROL_EX: preedit (marked text), commit, explicit cancellation, a
// normalized editing command, paste interception and a paste without text.
func TestInteractTextInputIMEAndPaste(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	if got := interactCall(t, lib, "viva_interact_set_scene", instance, 2, 0); got != 0 {
		t.Fatalf("set scene: %s", capi.Status(got))
	}
	text := func(which uint32) int {
		return int(interactCall(t, lib, "viva_interact_text", instance, uint64(which), 0))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}

	snap := driver.Snapshot()
	hitText := hitOf(t, snap, "Interact Text")
	hitField := hitOf(t, snap, "Interact Field")
	if hitText.ID.IsZero() || hitField.ID.IsZero() || hitText.ID == hitField.ID {
		t.Fatalf("text hits: terminal=%v field=%v", hitText.ID, hitField.ID)
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Interact Text"); !node.Focusable || node.Role != gfx.RoleTextField {
		t.Fatalf("text control accessibility node = %+v, want a focusable text role", node)
	}

	center := gfx.Point{X: hitText.Bounds.X + hitText.Bounds.Width/2, Y: hitText.Bounds.Y + hitText.Bounds.Height/2}
	if err := driver.Click(center.X, center.Y); err != nil {
		t.Fatalf("Click terminal: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after click: %v", err)
	}

	// Preedit: the input method composes "nihao"; the host hands the state in
	// and the plugin returns the updated editor state.
	if err := driver.Compose("nihao"); err != nil {
		t.Fatalf("Compose nihao: %v", err)
	}
	if text(32) != 0 {
		t.Fatal("terminal preedit reached field user")
	}
	if text(0) != 1 || text(1) != capiTextEventSetMarked || text(4) != 5 || text(5) != 'n' {
		t.Fatalf("preedit: events=%d kind=%d textlen=%d first=%d", text(0), text(1), text(4), text(5))
	}
	if text(8) != 5 || text(9) != 5 {
		t.Fatalf("preedit marked selection = %d..%d, want 5..5", text(8), text(9))
	}
	if text(12) != 1 || text(13) != 1 || text(14) != 0 {
		t.Fatalf("preedit callback: owner=%d gen=%d bad=%d", text(12), text(13), text(14))
	}
	if text(24) != 5 || text(25) != 'n' || text(31)&1 == 0 {
		t.Fatalf("preedit state value len=%d first=%d flags=%#x, want 5/'n' composing", text(24), text(25), text(31))
	}

	// A second preedit update sees the previous state on entry.
	if err := driver.Compose("ni"); err != nil {
		t.Fatalf("Compose ni: %v", err)
	}
	if text(19) != 5 || text(20) != 'n' {
		t.Fatalf("preedit state in len=%d first=%d, want 5/'n'", text(19), text(20))
	}
	if text(24) != 2 || text(25) != 'n' {
		t.Fatalf("preedit update value len=%d, want 2", text(24))
	}

	// Commit: the input method commits "你好", replacing the preedit.
	if err := driver.Type("你好"); err != nil {
		t.Fatalf("Type commit: %v", err)
	}
	if text(0) != 3 || text(1) != capiTextEventInsert || text(4) != 6 || text(19) != 2 || text(20) != 'n' {
		t.Fatalf("commit: events=%d kind=%d len=%d state_in=%d/%d",
			text(0), text(1), text(4), text(19), text(20))
	}
	if text(24) != 6 || text(29) != 2 || text(30) != 2 {
		t.Fatalf("commit state: value len=%d selection=%d..%d, want 6/2..2", text(24), text(29), text(30))
	}
	if text(31)&1 != 0 {
		t.Fatalf("commit state flags = %#x, still composing", text(31))
	}
	for probe := 100; probe <= 107; probe++ {
		if got := interactCall(t, lib, "viva_interact_set_probe", instance, uint64(probe), 0); got != 0 {
			t.Fatal(got)
		}
		if err := driver.Type("x"); err != nil {
			t.Fatal(err)
		}
		if editor := driver.Snapshot().Editor; editor == nil || editor.Value != "你好" || editor.Selection != [2]int{2, 2} || editor.Composing {
			t.Fatalf("probe %d changed editor: %+v", probe, editor)
		}
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 0, 0); got != 0 {
		t.Fatal(got)
	}

	// Explicit cancellation restores the empty value and clears composing.
	if err := driver.Compose("hao"); err != nil {
		t.Fatalf("Compose hao: %v", err)
	}
	if text(24) != 3 {
		t.Fatalf("second preedit value len=%d, want 3", text(24))
	}
	if err := driver.CancelComposition(); err != nil {
		t.Fatalf("CancelComposition: %v", err)
	}
	if text(1) != capiTextEventCancelComposition || text(19) != 3 || text(20) != 'h' {
		t.Fatalf("cancel: kind=%d state_in=%d/%d", text(1), text(19), text(20))
	}
	if text(24) != 0 || text(31)&1 != 0 {
		t.Fatalf("cancel value len=%d flags=%#x, want 0 and not composing", text(24), text(31))
	}

	// An empty composition ends the composition without committing.
	if err := driver.Compose("a"); err != nil {
		t.Fatalf("Compose a: %v", err)
	}
	if err := driver.Compose(""); err != nil {
		t.Fatalf("Compose empty: %v", err)
	}
	if text(1) != capiTextEventUnmark {
		t.Fatalf("empty compose kind=%d, want unmark", text(1))
	}

	if err := driver.CancelComposition(); err != nil {
		t.Fatalf("CancelComposition after unmark: %v", err)
	}
	if text(24) != 0 {
		t.Fatalf("cancel after unmark value len=%d, want 0", text(24))
	}

	// A paste with text reaches on_paste first; returning 0 lets the editor
	// take it, so the text event follows.
	driver.SetClipboard("pasted text")
	if _, err := driver.ShortcutChord(gfx.ModifierMeta, 'v'); err != nil {
		t.Fatalf("paste shortcut: %v", err)
	}
	if text(15) != 1 || text(17) != 11 || text(18) != 'p' || text(16) != 0 {
		t.Fatalf("paste offer: events=%d len=%d first=%d flags=%d", text(15), text(17), text(18), text(16))
	}
	if text(21) != 1 || text(22) != 1 || text(23) != 0 {
		t.Fatalf("paste callback: owner=%d gen=%d bad=%d", text(21), text(22), text(23))
	}
	if text(1) != capiTextEventPaste || text(4) != 11 || text(24) != 11 || text(25) != 'p' {
		t.Fatalf("paste event: kind=%d len=%d value len=%d first=%d", text(1), text(4), text(24), text(25))
	}

	// Returning nonzero takes the paste: the editor sees no event.
	if got := interactCall(t, lib, "viva_interact_set_paste_take", instance, 1, 0); got != 0 {
		t.Fatalf("set paste take: %s", capi.Status(got))
	}
	eventsBefore := text(0)
	driver.SetClipboard("skip me")
	if _, err := driver.ShortcutChord(gfx.ModifierMeta, 'v'); err != nil {
		t.Fatalf("taken paste shortcut: %v", err)
	}
	if text(15) != 2 || text(17) != 7 || text(18) != 's' || text(0) != eventsBefore {
		t.Fatalf("taken paste: offers=%d len=%d first=%d events=%d (want %d)",
			text(15), text(17), text(18), text(0), eventsBefore)
	}

	// A paste asked for while the clipboard holds no text carries the no-text
	// flag so a terminal can take an image instead.
	driver.SetClipboard("")
	if _, err := driver.ShortcutChord(gfx.ModifierMeta, 'v'); err != nil {
		t.Fatalf("no-text paste shortcut: %v", err)
	}
	if text(15) != 3 || text(16)&capiPasteNoText == 0 || text(17) != 0 {
		t.Fatalf("no-text paste: offers=%d flags=%#x len=%d", text(15), text(16), text(17))
	}

	if text(33) != 0 {
		t.Fatal("terminal paste reached field user")
	}
	// The text field takes normalized editing commands as text events.
	fieldCenter := gfx.Point{X: hitField.Bounds.X + hitField.Bounds.Width/2, Y: hitField.Bounds.Y + hitField.Bounds.Height/2}
	if err := driver.Click(fieldCenter.X, fieldCenter.Y); err != nil {
		t.Fatalf("Click field: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after field click: %v", err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatalf("Key Backspace: %v", err)
	}
	if text(1) != capiTextEventCommand || text(2) != capiTextCommandDeleteBackward {
		t.Fatalf("command: kind=%d command=%d, want command/delete-backward", text(1), text(2))
	}

	if text(19) != 0 || text(32) != 1 {
		t.Fatalf("field inherited terminal state: len=%d user=%d", text(19), text(32))
	}
	if err := driver.Compose("é"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("好"); err != nil {
		t.Fatal(err)
	}
	if text(19) != 2 || text(32) != 1 {
		t.Fatal("field lost its preedit")
	}
	driver.SetClipboard("field")
	if _, err := driver.ShortcutChord(gfx.ModifierMeta, 'v'); err != nil {
		t.Fatal(err)
	}
	if text(33) != 1 {
		t.Fatal("field paste reached terminal user")
	}
	if err := driver.Click(center.X, center.Y); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("!"); err != nil {
		t.Fatal(err)
	}
	if text(19) != 11 || text(20) != 'p' || text(32) != 0 {
		t.Fatalf("terminal lost pasted text: len=%d user=%d", text(19), text(32))
	}

	// A text callback on a non-text role, an unknown text flag and a nonzero
	// reserved field are refused.
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 2, 0); got != 0 {
		t.Fatalf("set probe: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint with text probe: %v", err)
	}
	invalid := int(capi.StatusInvalidArg)
	if text(34) != invalid {
		t.Fatalf("CONTROL_EX with legacy argument size: %s", capi.Status(text(34)))
	}
	if text(26) != invalid || text(27) != invalid || text(28) != invalid {
		t.Fatalf("text probes: role=%s flags=%s reserved=%s, want all INVALID_ARG",
			capi.Status(text(26)), capi.Status(text(27)), capi.Status(text(28)))
	}
	if got := interactCall(t, lib, "viva_interact_set_probe", instance, 0, 0); got != 0 {
		t.Fatalf("clear probe: %s", capi.Status(got))
	}

	// Disabling the slot stops text and paste callbacks as well.
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	before := text(0)
	_ = driver.Type("x")
	if text(0) != before {
		t.Fatalf("text callback after disable: %d -> %d", before, text(0))
	}
}

const (
	capiThemeDark        = 1 << 0
	capiPaintFlagDark    = 1 << 2
	capiPaintFlagMaskAll = (1 << 3) - 1
)

func TestInteractStableKeysIsolatedAcrossInstances(t *testing.T) {
	lib := openInteractLibrary(t)
	slotA := interactMount(t, lib)
	slotB := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			slotA.View()
			slotB.View()
		})
	})

	collect := func() (map[string]gfx.ID, map[string]gfx.ID) {
		snap := driver.Snapshot()
		idsA := map[string]gfx.ID{}
		idsB := map[string]gfx.ID{}
		for _, hit := range snap.Hits {
			if hit.IsLabel || hit.Backdrop {
				continue
			}
			switch hit.Label {
			case "Interact A", "Interact B":
				if _, exists := idsA[hit.Label]; !exists {
					idsA[hit.Label] = hit.ID
				} else if _, exists := idsB[hit.Label]; !exists {
					idsB[hit.Label] = hit.ID
				} else {
					t.Fatalf("more than two hits for %q", hit.Label)
				}
			}
		}
		return idsA, idsB
	}

	a1, b1 := collect()
	for _, label := range []string{"Interact A", "Interact B"} {
		if a1[label].IsZero() || b1[label].IsZero() {
			t.Fatalf("missing %q hits: first=%v second=%v (all: %v)", label, a1[label], b1[label], labels(driver.Snapshot()))
		}
		if a1[label] == b1[label] {
			t.Fatalf("%q shares identity across two plugin instances: %v", label, a1[label])
		}
	}

	// Redrawing an instance (moving its Memo revision) keeps its explicit
	// string-keyed controls at the same identities.
	slotA.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after invalidate: %v", err)
	}
	a2, b2 := collect()
	for _, label := range []string{"Interact A", "Interact B"} {
		if a2[label] != a1[label] || b2[label] != b1[label] {
			t.Fatalf("%q identities moved across repaint: A %v->%v B %v->%v",
				label, a1[label], a2[label], b1[label], b2[label])
		}
	}
}

const (
	interactDeferLog          = 0
	interactDeferCancelTarget = 1
	interactDeferReschedule   = 2
	interactDeferSelfCancel   = 3
)

func interactDeferPacked(mode, target, next uint32) uint64 {
	return uint64(mode&0xff) | uint64(target&0xff)<<8 | uint64(next&0xff)<<16
}

func interactConfigureDeferred(t *testing.T, lib library, instance uintptr, slot, mode, target, next uint32) {
	t.Helper()
	got := interactCall(t, lib, "viva_interact_set_deferred_user", instance, uint64(slot),
		interactDeferPacked(mode, target, next))
	if got != 0 {
		t.Fatalf("configure deferred slot %d: %s", slot, capi.Status(got))
	}
}

func interactScheduleDeferred(t *testing.T, lib library, instance uintptr, slot uint32) {
	t.Helper()
	got := interactCall(t, lib, "viva_interact_after_user", instance, uint64(slot), 0)
	if got != 0 {
		t.Fatalf("schedule deferred slot %d: %s", slot, capi.Status(got))
	}
}

func interactDeferredOrder(t *testing.T, lib library) []int {
	t.Helper()
	n := interactStat(t, lib, 0, 21)
	if n < 0 {
		t.Fatalf("deferred order length = %d", n)
	}
	order := make([]int, n)
	for i := range order {
		order[i] = int(interactCall(t, lib, "viva_interact_order_at", 0, uint64(i), 0))
	}
	return order
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestInteractDeferredCancelInSameBatchSkipsTarget reproduces the deferred
// cancellation bug through the real C client: callback 0 cancels callback 1
// and immediately releases its user; callback 1 must not run and touch it.
func TestInteractDeferredCancelInSameBatchSkipsTarget(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	_ = driver.Snapshot()
	if got := interactCall(t, lib, "viva_interact_reset_stats", 0, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	interactConfigureDeferred(t, lib, instance, 0, interactDeferCancelTarget, 1, 0)
	interactConfigureDeferred(t, lib, instance, 1, interactDeferLog, 0, 0)
	interactConfigureDeferred(t, lib, instance, 2, interactDeferLog, 0, 0)
	interactScheduleDeferred(t, lib, instance, 0)
	interactScheduleDeferred(t, lib, instance, 1)
	interactScheduleDeferred(t, lib, instance, 2)

	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	order := interactDeferredOrder(t, lib)
	if !equalInts(order, []int{0, 2}) {
		t.Fatalf("same-batch callback order = %v, want [0 2] (cancelled callback 1 ran)", order)
	}
	if got := interactStat(t, lib, 0, 20); got != 0 {
		t.Fatalf("cancelled callback touched released user %d time(s)", got)
	}
	if got := interactStat(t, lib, 0, 22); got != 0 {
		t.Fatalf("cancel status inside callback = %s, want OK", capi.Status(got))
	}
	if got := interactStat(t, lib, 0, 12); got != 2 {
		t.Fatalf("deferred runs = %d, want 2", got)
	}
	if got := interactStat(t, lib, 0, 25); got != 0 {
		t.Fatalf("deferred harness error = %d", got)
	}
}

// TestInteractDeferredOrderReentryAndDuplicateCancel preserves token order,
// defers callbacks scheduled during a drain to the next batch, allows a
// callback to cancel itself, and counts repeated cancels once.
func TestInteractDeferredOrderReentryAndDuplicateCancel(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	_ = driver.Snapshot()
	if got := interactCall(t, lib, "viva_interact_reset_stats", 0, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	interactConfigureDeferred(t, lib, instance, 2, interactDeferLog, 0, 0)
	interactConfigureDeferred(t, lib, instance, 0, interactDeferReschedule, 0, 5)
	interactConfigureDeferred(t, lib, instance, 3, interactDeferSelfCancel, 0, 0)
	interactConfigureDeferred(t, lib, instance, 1, interactDeferLog, 0, 0)
	interactConfigureDeferred(t, lib, instance, 5, interactDeferLog, 0, 0)
	for _, slot := range []uint32{2, 0, 3, 1} {
		interactScheduleDeferred(t, lib, instance, slot)
	}

	if err := driver.Paint(); err != nil {
		t.Fatalf("first Paint: %v", err)
	}
	if order := interactDeferredOrder(t, lib); !equalInts(order, []int{2, 0, 3, 1}) {
		t.Fatalf("first batch order = %v, want [2 0 3 1]", order)
	}
	if got := interactStat(t, lib, 0, 23); got != 0 {
		t.Fatalf("reentrant schedule status = %s, want OK", capi.Status(got))
	}
	if got := interactStat(t, lib, 0, 24); got != 0 {
		t.Fatalf("self cancel status = %s, want OK", capi.Status(got))
	}
	if got := interactStat(t, lib, 0, 12); got != 4 {
		t.Fatalf("first batch runs = %d, want 4 (next batch must wait)", got)
	}

	if err := driver.Paint(); err != nil {
		t.Fatalf("second Paint: %v", err)
	}
	if order := interactDeferredOrder(t, lib); !equalInts(order, []int{2, 0, 3, 1, 5}) {
		t.Fatalf("after reentrant batch order = %v, want [2 0 3 1 5]", order)
	}
	if got := interactStat(t, lib, 0, 12); got != 5 {
		t.Fatalf("after reentrant batch runs = %d, want 5", got)
	}

	interactConfigureDeferred(t, lib, instance, 6, interactDeferLog, 0, 0)
	interactScheduleDeferred(t, lib, instance, 6)
	before := capi.Stats().AfterCancelled
	for i := 0; i < 2; i++ {
		if got := interactCall(t, lib, "viva_interact_cancel", instance, 6, 0); got != 0 {
			t.Fatalf("cancel #%d: %s", i+1, capi.Status(got))
		}
	}
	if after := capi.Stats().AfterCancelled; after != before+1 {
		t.Fatalf("AfterCancelled = %d after two cancels, want %d", after, before+1)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after cancel: %v", err)
	}
	if order := interactDeferredOrder(t, lib); !equalInts(order, []int{2, 0, 3, 1, 5}) {
		t.Fatalf("cancelled callback ran: order = %v", order)
	}
	if got := interactStat(t, lib, 0, 25); got != 0 {
		t.Fatalf("deferred harness error = %d", got)
	}
}

// TestInteractDeferredPendingIsBounded checks that one slot's pending deferred
// queue has a hard ceiling, rejects overflow with LIMIT without writing a
// token, and releases capacity again after a drain.
func TestInteractDeferredPendingIsBounded(t *testing.T) {
	const wantCap = 4096
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	_ = driver.Snapshot()
	if got := interactCall(t, lib, "viva_interact_reset_stats", 0, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	accepted := 0
	var overflow int32
	for i := 0; i < wantCap+64; i++ {
		st := interactCall(t, lib, "viva_interact_after", instance, 0, 0)
		if st == 0 {
			accepted++
			continue
		}
		overflow = st
		break
	}
	if accepted != wantCap {
		t.Fatalf("accepted deferred callbacks = %d, want cap %d", accepted, wantCap)
	}
	if overflow != int32(capi.StatusLimit) {
		t.Fatalf("overflow status = %s, want LIMIT", capi.Status(overflow))
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 0, 0); got != int32(capi.StatusLimit) {
		t.Fatalf("second overflow status = %s, want LIMIT", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint capped batch: %v", err)
	}
	if got := interactStat(t, lib, 0, 12); got != accepted {
		t.Fatalf("capped batch runs = %d, want %d", got, accepted)
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 0, 0); got != 0 {
		t.Fatalf("schedule after drain: %s", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after drain: %v", err)
	}
	if got := interactStat(t, lib, 0, 12); got != accepted+1 {
		t.Fatalf("runs after drain = %d, want %d", got, accepted+1)
	}
}

// TestInteractDeferredConcurrentCancelAndClose duplicates cancellation from
// several goroutines and closes the slot while other goroutines keep
// scheduling deferred callbacks. No callback may run after Close, no request
// may reach the unloaded plugin, and the host must stay race-free and live.
func TestInteractDeferredConcurrentCancelAndClose(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	generation := slot.Generation()
	_ = driver.Snapshot()

	if got := interactCall(t, lib, "viva_interact_reset_stats", 0, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	interactConfigureDeferred(t, lib, instance, 6, interactDeferLog, 0, 0)
	interactScheduleDeferred(t, lib, instance, 6)
	beforeCancel := capi.Stats().AfterCancelled
	cancelSym := interactSym(t, lib, "viva_interact_cancel")
	var cancelWG sync.WaitGroup
	var cancelFails atomic.Int64
	for i := 0; i < 8; i++ {
		cancelWG.Add(1)
		go func() {
			defer cancelWG.Done()
			if st := callPlugin(cancelSym, instance, 6, 0); st != 0 {
				cancelFails.Add(1)
			}
		}()
	}
	cancelWG.Wait()
	if cancelFails.Load() != 0 {
		t.Fatalf("concurrent duplicate cancels failed: %d", cancelFails.Load())
	}
	if got := capi.Stats().AfterCancelled; got != beforeCancel+1 {
		t.Fatalf("AfterCancelled = %d after concurrent cancels, want %d", got, beforeCancel+1)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after concurrent cancel: %v", err)
	}
	if order := interactDeferredOrder(t, lib); len(order) != 0 {
		t.Fatalf("concurrently cancelled callback ran: order = %v", order)
	}

	if got := interactCall(t, lib, "viva_interact_reset_stats", 0, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	savedAfter := interactSym(t, lib, "viva_interact_after_after_close")
	for i := 0; i < 256; i++ {
		if st := callPlugin(savedAfter, 0, uint64(generation), 0); st != 0 {
			t.Fatalf("prefill deferred %d: %s", i, capi.Status(st))
		}
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var accepted atomic.Int64
	var stale atomic.Int64
	var unexpected atomic.Int64
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch st := callPlugin(savedAfter, 0, uint64(generation), 0); st {
				case 0:
					accepted.Add(1)
				case int32(capi.StatusLimit):
				case int32(capi.StatusStaleCtx):
					stale.Add(1)
					return
				default:
					unexpected.Add(1)
					return
				}
			}
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for accepted.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if accepted.Load() == 0 {
		t.Fatal("concurrent schedulers never accepted a deferred callback before Close")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- slot.Close() }()
	paintErr := driver.Paint()
	var closeErr error
	select {
	case closeErr = <-closeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Close deadlocked while callbacks were draining")
	}
	close(stop)
	wg.Wait()
	if paintErr != nil {
		t.Fatalf("Paint during Close: %v", paintErr)
	}
	if closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}
	if unexpected.Load() != 0 {
		t.Fatalf("unexpected deferred status during Close: %d", unexpected.Load())
	}
	runsAfterClose := interactStat(t, lib, 0, 12)
	if got := callPlugin(savedAfter, 0, uint64(generation), 0); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("schedule after Close = %s, want STALE_CTX", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Close: %v", err)
	}
	if got := interactStat(t, lib, 0, 12); got != runsAfterClose {
		t.Fatalf("deferred callback ran after Close: runs %d -> %d", runsAfterClose, got)
	}
}

func TestInteractDeferredCancelledAndUnloaded(t *testing.T) {
	lib := openInteractLibrary(t)
	slot := interactMount(t, lib)
	driver, _ := openInteractDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	instance := slot.InstancePointer()
	generation := slot.Generation()
	stat := func(which uint32) int { return interactStat(t, lib, 0, which) }

	// Scheduled from outside a draw: token is returned and the callback runs
	// after the next draw, with the owner and generation it was given.
	if got := interactCall(t, lib, "viva_interact_after", instance, 0, 0); got != 0 {
		t.Fatalf("schedule deferred: %s", capi.Status(got))
	}
	if interactCall(t, lib, "viva_interact_has_token", instance, 0, 0) != 1 {
		t.Fatal("schedule deferred returned no token")
	}
	if stat(12) != 0 {
		t.Fatalf("deferred ran before paint: %d", stat(12))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint deferred: %v", err)
	}
	if stat(12) != 1 || stat(13) != 1 || stat(14) != 1 || stat(15) != 1 {
		t.Fatalf("deferred run: runs=%d owner=%d gen=%d token=%d",
			stat(12), stat(13), stat(14), stat(15))
	}

	// Cancelling is idempotent and a cancelled token never runs.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 1, 0); got != 0 {
		t.Fatalf("schedule cancellable: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_cancel", instance, 1, 0); got != 0 {
		t.Fatalf("cancel: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_cancel", instance, 1, 0); got != 0 {
		t.Fatalf("second cancel: %s", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after cancel: %v", err)
	}
	if stat(12) != 0 {
		t.Fatalf("cancelled deferred ran: %d", stat(12))
	}

	// Scheduled during the plugin's own draw: it runs at the end of that draw.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_set_draw_after", instance, 2, 0); got != 0 {
		t.Fatalf("set draw after: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint draw-after: %v", err)
	}
	if last := interactStat(t, lib, instance, 18); last != 0 || stat(12) != 1 {
		t.Fatalf("draw-after: status=%s runs=%d", capi.Status(last), stat(12))
	}

	// A stale generation is refused for schedule and cancel.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 3, generation+99); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("stale schedule status = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if interactCall(t, lib, "viva_interact_has_token", instance, 3, 0) != 0 {
		t.Fatal("stale schedule wrote a token")
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 4, 0); got != 0 {
		t.Fatalf("schedule for stale cancel: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_cancel", instance, 4, generation+99); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("stale cancel status = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if got := interactCall(t, lib, "viva_interact_cancel", instance, 4, 0); got != 0 {
		t.Fatalf("cancel after stale cancel: %s", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint stale cancel: %v", err)
	}
	if stat(12) != 0 {
		t.Fatalf("stale-cancelled deferred ran: %d", stat(12))
	}

	// Disabling cancels pending deferred callbacks before stop/destroy.
	if got := interactCall(t, lib, "viva_interact_reset_stats", instance, 0, 0); got != 0 {
		t.Fatalf("reset stats: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_after", instance, 5, 0); got != 0 {
		t.Fatalf("schedule before disable: %s", capi.Status(got))
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if stat(12) != 0 {
		t.Fatalf("deferred ran after disable: %d", stat(12))
	}

	// A fresh generation is a new instance; old generation requests are stale.
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	newInstance := slot.InstancePointer()
	newGeneration := slot.Generation()
	if newGeneration == generation {
		t.Fatalf("Enable kept generation %d", newGeneration)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after enable: %v", err)
	}
	if got := interactCall(t, lib, "viva_interact_reset_stats", newInstance, 0, 0); got != 0 {
		t.Fatalf("reset new stats: %s", capi.Status(got))
	}
	if got := interactCall(t, lib, "viva_interact_after", newInstance, 6, generation); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("old generation schedule = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if interactCall(t, lib, "viva_interact_has_token", newInstance, 6, 0) != 0 {
		t.Fatal("old generation schedule wrote a token")
	}
	if got := interactCall(t, lib, "viva_interact_cancel", newInstance, 5, generation); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("old generation cancel = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if got := interactCall(t, lib, "viva_interact_after", newInstance, 7, 0); got != 0 {
		t.Fatalf("new generation schedule: %s", capi.Status(got))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint new generation: %v", err)
	}
	if got := interactStat(t, lib, 0, 12); got != 1 {
		t.Fatalf("new generation deferred runs = %d, want 1", got)
	}
	if got := interactStat(t, lib, 0, 13); got != 1 {
		t.Fatalf("new generation deferred owner check = %d", got)
	}
	if got := interactStat(t, lib, 0, 14); got != 1 {
		t.Fatalf("new generation deferred gen check = %d", got)
	}

	// After Close the owner is gone from the registry and its call cannot even
	// schedule, let alone reach the unloaded plugin.
	if got := interactCall(t, lib, "viva_interact_reset_stats", newInstance, 0, 0); got != 0 {
		t.Fatalf("reset before close: %s", capi.Status(got))
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := interactCall(t, lib, "viva_interact_after_after_close", 0, 0, 0); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("schedule after close = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after close: %v", err)
	}
	if got := interactStat(t, lib, 0, 12); got != 0 {
		t.Fatalf("deferred ran after close: %d", got)
	}
}
