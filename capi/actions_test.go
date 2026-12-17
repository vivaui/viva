//go:build darwin || linux

package capi_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var actionsPayload = []byte{'a', 'l', 'p', 'h', 'a', 0, 0xff, 'b', 'y', 't', 'e', 's', 0x80}

const (
	actionsFlagNoShortcut   = 1
	actionsFlagRejectDrop   = 2
	actionsFlagEmptyPayload = 4
	actionsFlagNullPayload  = 8
)

func openActionsLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(actionsClientPath)
	if err != nil {
		t.Fatalf("open actions client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func actionsSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("actions client symbol %s: %v", name, err)
	}
	return sym
}

func actionsCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(actionsSym(t, lib, name), instance, a, b)
}

func actionsMount(t *testing.T, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount actions client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func actionsStat(t *testing.T, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(actionsCall(t, lib, "viva_actions_stat", instance, uint64(which), 0))
}

func actionsGlobal(t *testing.T, lib library, which uint32) int {
	t.Helper()
	return int(actionsCall(t, lib, "viva_actions_global", 0, uint64(which), 0))
}

func actionsProbe(t *testing.T, lib library, instance uintptr, which uint32) capi.Status {
	t.Helper()
	return capi.Status(actionsCall(t, lib, "viva_actions_probe_status", instance, uint64(which), 0))
}

func actionsLastByte(t *testing.T, lib library, instance uintptr, index int) byte {
	t.Helper()
	v := int(actionsCall(t, lib, "viva_actions_last_byte", instance, uint64(index), 0))
	if v < 0 || v > 255 {
		t.Fatalf("last_byte(%d) = %d", index, v)
	}
	return byte(v)
}

func setActionsScene(t *testing.T, lib library, instance uintptr, scene, flags uint32) {
	t.Helper()
	if st := capi.Status(actionsCall(t, lib, "viva_actions_set_scene", instance, uint64(scene), uint64(flags))); st != capi.StatusOK {
		t.Fatalf("set scene %d flags %d: %s", scene, flags, st)
	}
}

func TestActionsShortcutRegistrationConflictAndRevocation(t *testing.T) {
	lib := openActionsLibrary(t)
	slotA := actionsMount(t, lib)
	slotB := actionsMount(t, lib)
	driver, _ := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			slotA.View()
			slotB.View()
		})
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("initial Paint: %v", err)
	}
	a := slotA.InstancePointer()
	b := slotB.InstancePointer()

	// A declared Primary+S first and keeps it; B's declaration of the same
	// chord is refused with VIVA_ERR_LIMIT and registers nothing.
	if got := actionsStat(t, lib, a, 0); got != int(capi.StatusOK) {
		t.Fatalf("first slot shortcut status = %s, want OK", capi.Status(got))
	}
	if got := actionsStat(t, lib, b, 0); got != int(capi.StatusLimit) {
		t.Fatalf("conflicting slot shortcut status = %s, want LIMIT", capi.Status(got))
	}
	baseGlobal := actionsGlobal(t, lib, 0)
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Primary+S = handled %v, err %v; want handled", handled, err)
	}
	if got := actionsStat(t, lib, a, 1); got != 1 {
		t.Fatalf("first slot triggers = %d, want 1", got)
	}
	if got := actionsStat(t, lib, b, 1); got != 0 {
		t.Fatalf("conflicting slot triggers = %d, want 0", got)
	}
	if got := actionsGlobal(t, lib, 0) - baseGlobal; got != 1 {
		t.Fatalf("global shortcut triggers delta = %d, want 1", got)
	}

	// A paint that stops declaring the chord releases it: B can then claim it.
	setActionsScene(t, lib, a, 0, actionsFlagNoShortcut)
	slotA.Invalidate()
	slotB.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after dropping A's shortcut: %v", err)
	}
	if got := actionsStat(t, lib, b, 0); got != int(capi.StatusOK) {
		t.Fatalf("B shortcut status after A stopped declaring it = %s, want OK", capi.Status(got))
	}
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Primary+S after handover = handled %v, err %v; want handled", handled, err)
	}
	if got := actionsStat(t, lib, a, 1); got != 1 {
		t.Fatalf("A triggers after handover = %d, want 1", got)
	}
	if got := actionsStat(t, lib, b, 1); got != 1 {
		t.Fatalf("B triggers after handover = %d, want 1", got)
	}

	// Disabling B clears its registration and its claim. No late shortcut
	// callback reaches it, and A may declare the chord again.
	if err := slotB.Disable(); err != nil {
		t.Fatalf("Disable B: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disabling B: %v", err)
	}
	baseGlobal = actionsGlobal(t, lib, 0)
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || handled {
		t.Fatalf("Primary+S with only A silent = handled %v, err %v; want unhandled", handled, err)
	}
	if got := actionsGlobal(t, lib, 0) - baseGlobal; got != 0 {
		t.Fatalf("shortcut callback ran after B was disabled: delta %d", got)
	}
	setActionsScene(t, lib, a, 0, 0)
	slotA.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after A re-declares: %v", err)
	}
	if got := actionsStat(t, lib, a, 0); got != int(capi.StatusOK) {
		t.Fatalf("A shortcut status after B disabled = %s, want OK", capi.Status(got))
	}
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Primary+S with A re-declared = handled %v, err %v; want handled", handled, err)
	}
	if got := actionsStat(t, lib, a, 1); got != 2 {
		t.Fatalf("A triggers after re-declaring = %d, want 2", got)
	}

	// Enable B again: A still holds the chord, so B gets LIMIT. Disabling A
	// must clear its claim, letting B take the chord after its next draw.
	if err := slotB.Enable(); err != nil {
		t.Fatalf("Enable B: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after enabling B: %v", err)
	}
	b = slotB.InstancePointer()
	if got := actionsStat(t, lib, b, 0); got != int(capi.StatusLimit) {
		t.Fatalf("re-enabled B shortcut status = %s, want LIMIT", capi.Status(got))
	}
	baseGlobal = actionsGlobal(t, lib, 0)
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Primary+S with A holding and B back = handled %v, err %v; want handled", handled, err)
	}
	if got := actionsStat(t, lib, a, 1); got != 3 {
		t.Fatalf("A triggers after B re-enabled = %d, want 3", got)
	}
	if got := actionsStat(t, lib, b, 1); got != 0 {
		t.Fatalf("B triggers while A holds the chord = %d, want 0", got)
	}
	if got := actionsGlobal(t, lib, 0) - baseGlobal; got != 1 {
		t.Fatalf("global shortcut triggers delta with A holding = %d, want 1", got)
	}
	if err := slotA.Disable(); err != nil {
		t.Fatalf("Disable A: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disabling A: %v", err)
	}
	slotB.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after B redraws: %v", err)
	}
	if got := actionsStat(t, lib, b, 0); got != int(capi.StatusOK) {
		t.Fatalf("B shortcut status after A disabled = %s, want OK", capi.Status(got))
	}
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Primary+S after A disabled = handled %v, err %v; want handled", handled, err)
	}
	if got := actionsStat(t, lib, b, 1); got != 1 {
		t.Fatalf("B triggers after A disabled = %d, want 1", got)
	}

	// Disabling B again leaves no shortcut at all: the chord is unhandled and
	// no callback runs.
	if err := slotB.Disable(); err != nil {
		t.Fatalf("Disable B again: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disabling B again: %v", err)
	}
	baseGlobal = actionsGlobal(t, lib, 0)
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || handled {
		t.Fatalf("Primary+S with every slot silent = handled %v, err %v; want unhandled", handled, err)
	}
	if got := actionsGlobal(t, lib, 0) - baseGlobal; got != 0 {
		t.Fatalf("shortcut callback ran after all slots disabled: delta %d", got)
	}
}

func TestActionsDragSourceAndDropTargetHostPayload(t *testing.T) {
	lib := openActionsLibrary(t)
	slot := actionsMount(t, lib)
	driver, _ := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("initial Paint: %v", err)
	}
	instance := slot.InstancePointer()
	if got := actionsStat(t, lib, instance, 8); got != int(capi.StatusOK) {
		t.Fatalf("drag source declaration = %s, want OK", capi.Status(got))
	}
	if got := actionsStat(t, lib, instance, 9); got != int(capi.StatusOK) {
		t.Fatalf("drop target declaration = %s, want OK", capi.Status(got))
	}

	drag := func() {
		t.Helper()
		snap := driver.Snapshot()
		src := centered(hitOf(t, snap, "Drag source"))
		dst := centered(hitOf(t, snap, "Drop target"))
		if err := driver.Press(src.X, src.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Press source: %v", err)
		}
		if err := driver.Move(src.X+8, src.Y+2); err != nil {
			t.Fatalf("Move to start drag: %v", err)
		}
		if err := driver.Move(dst.X, dst.Y); err != nil {
			t.Fatalf("Move over target: %v", err)
		}
		if err := driver.Release(dst.X, dst.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Release target: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint after drag: %v", err)
		}
	}

	// The source payload is binary and the plugin zeroed its buffer right
	// after declaring it; receiving the original bytes at accept and drop
	// proves the host copied them into its own storage.
	drag()
	if got := actionsStat(t, lib, instance, 2); got < 1 {
		t.Fatalf("accept calls = %d, want at least 1", got)
	}
	if got := actionsStat(t, lib, instance, 3); got != 1 {
		t.Fatalf("drop calls = %d, want 1", got)
	}
	if got := actionsStat(t, lib, instance, 4); got != 101 {
		t.Fatalf("drop source id = %d, want 101", got)
	}
	if got := actionsStat(t, lib, instance, 5); got != 201 {
		t.Fatalf("drop target id = %d, want 201", got)
	}
	if got := actionsStat(t, lib, instance, 6); got != len(actionsPayload) {
		t.Fatalf("drop data len = %d, want %d", got, len(actionsPayload))
	}
	if got := actionsStat(t, lib, instance, 11); got != 0 {
		t.Fatalf("accept callback bad events = %d, want 0", got)
	}
	if got := actionsStat(t, lib, instance, 12); got != 0 {
		t.Fatalf("drop callback bad events = %d, want 0", got)
	}
	if got := actionsStat(t, lib, instance, 13); got != 0 {
		t.Fatalf("drop data mismatches = %d, want 0", got)
	}
	for i, want := range actionsPayload {
		if got := actionsLastByte(t, lib, instance, i); got != want {
			t.Fatalf("drop data[%d] = %#x, want %#x", i, got, want)
		}
	}

	// When accept refuses, the drag never drops and no drop callback runs.
	setActionsScene(t, lib, instance, 0, actionsFlagRejectDrop)
	baseAccept := actionsStat(t, lib, instance, 2)
	baseReject := actionsStat(t, lib, instance, 7)
	baseDrop := actionsStat(t, lib, instance, 3)
	baseGlobalAccept := actionsGlobal(t, lib, 1)
	baseGlobalDrop := actionsGlobal(t, lib, 2)
	drag()
	if got := actionsStat(t, lib, instance, 2); got <= baseAccept {
		t.Fatalf("accept calls after rejected drag = %d, want > %d", got, baseAccept)
	}
	if got := actionsStat(t, lib, instance, 7); got <= baseReject {
		t.Fatalf("accept rejects = %d, want > %d", got, baseReject)
	}
	if got := actionsStat(t, lib, instance, 3); got != baseDrop {
		t.Fatalf("drop calls after rejected drag = %d, want %d", got, baseDrop)
	}
	if got := actionsGlobal(t, lib, 1); got <= baseGlobalAccept {
		t.Fatalf("global accept calls = %d, want > %d", got, baseGlobalAccept)
	}
	if got := actionsGlobal(t, lib, 2); got != baseGlobalDrop {
		t.Fatalf("global drop calls after rejected drag = %d, want %d", got, baseGlobalDrop)
	}
	setActionsScene(t, lib, instance, 0, 0)

	// Disabling the slot mid-drag must not deliver drop (or any later
	// callback) to the destroyed plugin.
	snap := driver.Snapshot()
	src := centered(hitOf(t, snap, "Drag source"))
	dst := centered(hitOf(t, snap, "Drop target"))
	if err := driver.Press(src.X, src.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press source before disable: %v", err)
	}
	if err := driver.Move(src.X+8, src.Y+2); err != nil {
		t.Fatalf("Move before disable: %v", err)
	}
	if err := driver.Move(dst.X, dst.Y); err != nil {
		t.Fatalf("Move over target before disable: %v", err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable mid-drag: %v", err)
	}
	baseGlobalAccept = actionsGlobal(t, lib, 1)
	baseGlobalDrop = actionsGlobal(t, lib, 2)
	if err := driver.Release(dst.X, dst.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release after disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disabled drag: %v", err)
	}
	if got := actionsGlobal(t, lib, 1); got != baseGlobalAccept {
		t.Fatalf("accept callback after disable: %d -> %d", baseGlobalAccept, got)
	}
	if got := actionsGlobal(t, lib, 2); got != baseGlobalDrop {
		t.Fatalf("drop callback after disable: %d -> %d", baseGlobalDrop, got)
	}
}

func TestActionsEmptyDragPayloadAndDisabledCallbacks(t *testing.T) {
	lib := openActionsLibrary(t)
	slot := actionsMount(t, lib)
	driver, _ := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("initial Paint: %v", err)
	}
	instance := slot.InstancePointer()

	drag := func() {
		t.Helper()
		snap := driver.Snapshot()
		src := centered(hitOf(t, snap, "Drag source"))
		dst := centered(hitOf(t, snap, "Drop target"))
		if err := driver.Press(src.X, src.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Press source: %v", err)
		}
		if err := driver.Move(src.X+8, src.Y+2); err != nil {
			t.Fatalf("Move to start drag: %v", err)
		}
		if err := driver.Move(dst.X, dst.Y); err != nil {
			t.Fatalf("Move over target: %v", err)
		}
		if err := driver.Release(dst.X, dst.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Release target: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint after drag: %v", err)
		}
	}

	// An empty payload is valid both as a VivaBytes with len 0 and as a NULL
	// VivaBytes pointer. Callbacks still run, observe len 0 and a NULL data
	// pointer, and must not dereference the payload.
	for _, tc := range []struct {
		name string
		flag int
	}{
		{name: "zero-length span", flag: actionsFlagEmptyPayload},
		{name: "NULL payload", flag: actionsFlagNullPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setActionsScene(t, lib, instance, 0, uint32(tc.flag))
			slot.Invalidate()
			if err := driver.Paint(); err != nil {
				t.Fatalf("Paint with %s payload: %v", tc.name, err)
			}
			if got := actionsStat(t, lib, instance, 8); got != int(capi.StatusOK) {
				t.Fatalf("drag source declaration = %s, want OK", capi.Status(got))
			}
			baseAccept := actionsStat(t, lib, instance, 2)
			baseDrop := actionsStat(t, lib, instance, 3)
			drag()
			if got := actionsStat(t, lib, instance, 2); got <= baseAccept {
				t.Fatalf("accept calls = %d, want > %d", got, baseAccept)
			}
			if got := actionsStat(t, lib, instance, 3); got != baseDrop+1 {
				t.Fatalf("drop calls = %d, want %d", got, baseDrop+1)
			}
			if got := actionsStat(t, lib, instance, 4); got != 101 {
				t.Fatalf("drop source id = %d, want 101", got)
			}
			if got := actionsStat(t, lib, instance, 5); got != 201 {
				t.Fatalf("drop target id = %d, want 201", got)
			}
			if got := actionsStat(t, lib, instance, 6); got != 0 {
				t.Fatalf("drop data len = %d, want 0", got)
			}
			for _, which := range []uint32{11, 12, 13} {
				if got := actionsStat(t, lib, instance, which); got != 0 {
					t.Fatalf("callback error counter %d = %d, want 0", which, got)
				}
			}
		})
	}

	// Disabling the slot mid-drag with an empty payload must also stop every
	// later accept/drop callback, with no late callback from the background.
	setActionsScene(t, lib, instance, 0, actionsFlagEmptyPayload)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint before disabled empty drag: %v", err)
	}
	snap := driver.Snapshot()
	src := centered(hitOf(t, snap, "Drag source"))
	dst := centered(hitOf(t, snap, "Drop target"))
	if err := driver.Press(src.X, src.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press source before disable: %v", err)
	}
	if err := driver.Move(src.X+8, src.Y+2); err != nil {
		t.Fatalf("Move before disable: %v", err)
	}
	if err := driver.Move(dst.X, dst.Y); err != nil {
		t.Fatalf("Move over target before disable: %v", err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable mid-drag: %v", err)
	}
	baseAccept := actionsGlobal(t, lib, 1)
	baseDrop := actionsGlobal(t, lib, 2)
	if err := driver.Release(dst.X, dst.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release after disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disabled empty drag: %v", err)
	}
	if got := actionsGlobal(t, lib, 1); got != baseAccept {
		t.Fatalf("accept callback after disable: %d -> %d", baseAccept, got)
	}
	if got := actionsGlobal(t, lib, 2); got != baseDrop {
		t.Fatalf("drop callback after disable: %d -> %d", baseDrop, got)
	}
}

func TestActionsRejectsInvalidArgsStaleCtxAndDisabledCallbacks(t *testing.T) {
	lib := openActionsLibrary(t)
	slot := actionsMount(t, lib)
	instance := slot.InstancePointer()
	setActionsScene(t, lib, instance, 1, 0)
	driver, _ := openOverlayDriver(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("initial probe Paint: %v", err)
	}

	want := []capi.Status{
		0:  capi.StatusInvalidArg, // shortcut NULL args
		1:  capi.StatusInvalidArg, // shortcut truncated args
		2:  capi.StatusInvalidArg, // shortcut unknown flags
		3:  capi.StatusInvalidArg, // shortcut unknown modifier bits
		4:  capi.StatusInvalidArg, // shortcut unknown chord name
		5:  capi.StatusInvalidArg, // shortcut NULL out
		6:  capi.StatusInvalidArg, // shortcut NULL chord
		7:  capi.StatusStaleCtx,   // shortcut previous generation
		8:  capi.StatusInvalidArg, // shortcut oversized args
		9:  capi.StatusInvalidArg, // drag source id 0
		10: capi.StatusInvalidArg, // drag source unknown anchor
		11: capi.StatusInvalidArg, // drag source truncated args
		12: capi.StatusInvalidArg, // drag source unknown flags
		13: capi.StatusInvalidArg, // drag source nonzero VivaBytes reserved
		14: capi.StatusLimit,      // drag source payload over budget
		15: capi.StatusStaleCtx,   // drag source previous generation
		16: capi.StatusInvalidArg, // drag source oversized args
		17: capi.StatusInvalidArg, // drop target id 0
		18: capi.StatusInvalidArg, // drop target NULL on_drop
		19: capi.StatusInvalidArg, // drop target unknown anchor
		20: capi.StatusInvalidArg, // drop target truncated args
		21: capi.StatusInvalidArg, // drop target unknown flags
		22: capi.StatusStaleCtx,   // drop target previous generation
		23: capi.StatusInvalidArg, // drop target oversized args
		24: capi.StatusOK,         // valid non-primary shortcut
		25: capi.StatusLimit,      // same chord twice in one paint
		26: capi.StatusInvalidArg, // payload span with len>0 and NULL data
	}
	for i, w := range want {
		if got := actionsProbe(t, lib, instance, uint32(i)); got != w {
			t.Fatalf("probe %d status = %s, want %s", i, got, w)
		}
	}

	// A ctx kept from the last draw is stale once the draw returned, and stays
	// stale after the slot is invalidated and drawn again.
	for which := uint64(0); which <= 2; which++ {
		if st := capi.Status(actionsCall(t, lib, "viva_actions_replay", instance, which, 0)); st != capi.StatusStaleCtx {
			t.Fatalf("stale ctx replay %d = %s, want STALE_CTX", which, st)
		}
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("probe repaint: %v", err)
	}
	for which := uint64(0); which <= 2; which++ {
		if st := capi.Status(actionsCall(t, lib, "viva_actions_replay", instance, which, 0)); st != capi.StatusStaleCtx {
			t.Fatalf("stale ctx replay %d after repaint = %s, want STALE_CTX", which, st)
		}
	}
	for i, w := range want {
		if got := actionsProbe(t, lib, instance, uint32(i)); got != w {
			t.Fatalf("probe %d after repaint = %s, want %s", i, got, w)
		}
	}

	// Back to the normal scene, then disable: no draw and no callback runs.
	setActionsScene(t, lib, instance, 0, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("normal repaint: %v", err)
	}
	if got := actionsStat(t, lib, instance, 8); got != int(capi.StatusOK) {
		t.Fatalf("normal drag source declaration = %s, want OK", capi.Status(got))
	}
	baseDraw := actionsGlobal(t, lib, 3)
	baseShortcut := actionsGlobal(t, lib, 0)
	baseAccept := actionsGlobal(t, lib, 1)
	baseDrop := actionsGlobal(t, lib, 2)
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if handled, err := driver.ShortcutChord(ui.Primary, 's'); err != nil || handled {
		t.Fatalf("Primary+S after disable = handled %v, err %v; want unhandled", handled, err)
	}
	if err := driver.Click(10, 10); err != nil {
		t.Fatalf("Click after disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after events post-disable: %v", err)
	}
	for which, base := range map[uint32]int{
		0: baseShortcut, 1: baseAccept, 2: baseDrop, 3: baseDraw,
	} {
		if got := actionsGlobal(t, lib, which); got != base {
			t.Fatalf("global %d changed after disable: %d -> %d", which, base, got)
		}
	}
}

// TestActionsMatchGoReferenceScene declares the same tool-window actions
// scene in C and in native Go: a page-wide Primary+S shortcut and a button
// drag source over a button drop target. The controls must land at the same
// bounds, the key must act, and both drags must accept and drop once.
func TestActionsMatchGoReferenceScene(t *testing.T) {
	lib := openActionsLibrary(t)
	slot := actionsMount(t, lib)
	cDriver, _ := openOverlayDriver(t, func() { slot.View() })
	if err := cDriver.Paint(); err != nil {
		t.Fatalf("C Paint: %v", err)
	}
	instance := slot.InstancePointer()

	var state ui.DragState
	saves, accepts, drops := 0, 0, 0
	goDriver := openPage(t, func() {
		ui.Column().Grow(1).Gap(8).Children(func() {
			if ui.Shortcut(ui.Primary, "s") {
				saves++
			}
			src := ui.Button("Drag source")
			dst := ui.Button("Drop target")
			src.DragSource(&state)
			dst.DropTarget(&state,
				func(source, target gfx.ID) bool { accepts++; return true },
				func(source, target gfx.ID) { drops++ })
		})
	})

	for _, label := range []string{"Drag source", "Drop target"} {
		ch := hitOf(t, cDriver.Snapshot(), label)
		gh := hitOf(t, goDriver.Snapshot(), label)
		if d := abs32(ch.Bounds.X-gh.Bounds.X) + abs32(ch.Bounds.Y-gh.Bounds.Y) +
			abs32(ch.Bounds.Width-gh.Bounds.Width) + abs32(ch.Bounds.Height-gh.Bounds.Height); d > 0.01 {
			t.Fatalf("%s bounds C %v and Go %v differ by %v", label, ch.Bounds, gh.Bounds, d)
		}
	}

	if handled, err := goDriver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("Go Primary+S = handled %v, err %v", handled, err)
	}
	if saves != 1 {
		t.Fatalf("Go shortcut saves = %d, want 1", saves)
	}
	if handled, err := cDriver.ShortcutChord(ui.Primary, 's'); err != nil || !handled {
		t.Fatalf("C Primary+S = handled %v, err %v", handled, err)
	}
	if got := actionsStat(t, lib, instance, 1); got != 1 {
		t.Fatalf("C shortcut triggers = %d, want 1", got)
	}

	dragWith := func(driver *app.Driver) {
		t.Helper()
		snap := driver.Snapshot()
		src := centered(hitOf(t, snap, "Drag source"))
		dst := centered(hitOf(t, snap, "Drop target"))
		if err := driver.Press(src.X, src.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Press: %v", err)
		}
		if err := driver.Move(src.X+8, src.Y+2); err != nil {
			t.Fatalf("Move start: %v", err)
		}
		if err := driver.Move(dst.X, dst.Y); err != nil {
			t.Fatalf("Move target: %v", err)
		}
		if err := driver.Release(dst.X, dst.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatalf("Release: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint: %v", err)
		}
	}
	dragWith(goDriver)
	if accepts < 1 || drops != 1 {
		t.Fatalf("Go drag accepts=%d drops=%d, want >=1/1", accepts, drops)
	}
	dragWith(cDriver)
	if got := actionsStat(t, lib, instance, 2); got != accepts {
		t.Fatalf("C accept calls = %d, Go = %d", got, accepts)
	}
	if got := actionsStat(t, lib, instance, 3); got != drops {
		t.Fatalf("C drop calls = %d, Go = %d", got, drops)
	}
	if got := actionsStat(t, lib, instance, 11); got != 0 {
		t.Fatalf("C accept bad events = %d", got)
	}
	if got := actionsStat(t, lib, instance, 12); got != 0 {
		t.Fatalf("C drop bad events = %d", got)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
