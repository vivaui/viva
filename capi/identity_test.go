//go:build darwin || linux

package capi_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func openIdentityLibrary(t *testing.T) library {
	t.Helper()
	if identityClientPath == "" {
		t.Fatal("identity client library was not built")
	}
	lib, err := openLibrary(identityClientPath)
	if err != nil {
		t.Fatalf("open identity client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func identitySym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("identity client symbol %s: %v", name, err)
	}
	return sym
}

func identityCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(identitySym(t, lib, name), instance, a, b)
}

func identityMount(t *testing.T, lib library, scene, phase uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount identity client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	inst := slot.InstancePointer()
	if st := identityCall(t, lib, "viva_identity_set_scene", inst, uint64(scene), 0); st != 0 {
		t.Fatalf("set identity scene: %s", capi.Status(st))
	}
	if st := identityCall(t, lib, "viva_identity_set_phase", inst, uint64(phase), 0); st != 0 {
		t.Fatalf("set identity phase: %s", capi.Status(st))
	}
	identityCall(t, lib, "viva_identity_reset_stats", inst, 0, 0)
	return slot
}

func identitySetPhase(t *testing.T, lib library, slot *capi.Instance, phase uint32) {
	t.Helper()
	if st := identityCall(t, lib, "viva_identity_set_phase", slot.InstancePointer(), uint64(phase), 0); st != 0 {
		t.Fatalf("set identity phase: %s", capi.Status(st))
	}
}

func identityRepaint(t *testing.T, driver *app.Driver, slot *capi.Instance) {
	t.Helper()
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
}

func identityStatuses(t *testing.T, lib library, slot *capi.Instance) []int32 {
	t.Helper()
	inst := slot.InstancePointer()
	n := int(identityCall(t, lib, "viva_identity_status_count", inst, 0, 0))
	out := make([]int32, n)
	for i := range out {
		out[i] = identityCall(t, lib, "viva_identity_status", inst, uint64(i), 0)
	}
	return out
}

// identityStat reads one focus callback counter: gained, lost and key for tag.
func identityStat(t *testing.T, lib library, slot *capi.Instance, which uint32) int {
	t.Helper()
	return int(identityCall(t, lib, "viva_identity_stat", slot.InstancePointer(), uint64(which), 0))
}

func identityGained(t *testing.T, lib library, slot *capi.Instance, tag uint32) int {
	return identityStat(t, lib, slot, 1+tag*3)
}

func identityLost(t *testing.T, lib library, slot *capi.Instance, tag uint32) int {
	return identityStat(t, lib, slot, 2+tag*3)
}

func identityKey(t *testing.T, lib library, slot *capi.Instance, tag uint32) int {
	return identityStat(t, lib, slot, 3+tag*3)
}

func assertStatusesOK(t *testing.T, got []int32, want int) {
	t.Helper()
	if len(got) != want {
		t.Fatalf("recorded %d statuses, want %d: %v", len(got), want, got)
	}
	for i, st := range got {
		if st != int32(capi.StatusOK) {
			t.Fatalf("status[%d] = %s, want OK", i, capi.Status(st))
		}
	}
}

func hitByID(t *testing.T, snap app.Snapshot, id gfx.ID) gfx.Hit {
	t.Helper()
	for _, hit := range snap.Hits {
		if hit.ID == id {
			return hit
		}
	}
	t.Fatalf("no hit with id %s; hits: %v", snap.Tree.Text(id), labels(snap))
	return gfx.Hit{}
}

func loadIdentityDriver(t *testing.T, slot *capi.Instance) *app.Driver {
	t.Helper()
	return openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
}

// TestIdentityStringKeysNameFlowStackButtonVariant proves VIVA_OP_KEY names
// Flow, Stack and ButtonVariant with the string key: changing the numeric key
// or reordering leaves the names alone, while changing the string key moves
// them.
func TestIdentityStringKeysNameFlowStackButtonVariant(t *testing.T) {
	lib := openIdentityLibrary(t)
	slot := identityMount(t, lib, 0, 0)
	driver := loadIdentityDriver(t, slot)

	snap := driver.Snapshot()
	button := hitOf(t, snap, "Identity button")
	flowInner := hitOf(t, snap, "Flow inner")
	stackInner := hitOf(t, snap, "Stack inner")
	if button.ID.IsZero() || flowInner.ID.IsZero() || stackInner.ID.IsZero() {
		t.Fatalf("zero identity: button=%s flow=%s stack=%s",
			snap.Tree.Text(button.ID), snap.Tree.Text(flowInner.ID), snap.Tree.Text(stackInner.ID))
	}
	flowScope := parentScope(snap, flowInner)
	stackScope := parentScope(snap, stackInner)
	if flowScope == 0 || stackScope == 0 || flowScope == stackScope {
		t.Fatalf("container scopes: flow=%d stack=%d", flowScope, stackScope)
	}
	for name, scope := range map[string]gfx.Scope{"flow": flowScope, "stack": stackScope} {
		if path := snap.Tree.Path(scope); !strings.Contains(path, "~key/#") {
			t.Errorf("%s scope path = %q, want a key slot (~key/#n)", name, path)
		}
	}
	if path := scopePath(snap, button); !strings.HasSuffix(path, "~key") {
		t.Errorf("Identity button scope path = %q, want key-named (~key)", path)
	}

	// Changing the numeric keys while the string keys stay the same must keep
	// every identity: the string key is what names them.
	identitySetPhase(t, lib, slot, 2)
	identityRepaint(t, driver, slot)
	snap2 := driver.Snapshot()
	if got := hitOf(t, snap2, "Identity button").ID; got != button.ID {
		t.Errorf("button ID changed when only the numeric key changed")
	}
	if got := parentScope(snap2, hitOf(t, snap2, "Flow inner")); got != flowScope {
		t.Errorf("Flow scope changed when only the numeric key changed")
	}
	if got := parentScope(snap2, hitOf(t, snap2, "Stack inner")); got != stackScope {
		t.Errorf("Stack scope changed when only the numeric key changed")
	}

	// Reordering the three keyed elements must keep their identities.
	identitySetPhase(t, lib, slot, 1)
	identityRepaint(t, driver, slot)
	snap1 := driver.Snapshot()
	if got := hitOf(t, snap1, "Identity button").ID; got != button.ID {
		t.Errorf("button ID changed after reordering")
	}
	if got := parentScope(snap1, hitOf(t, snap1, "Flow inner")); got != flowScope {
		t.Errorf("Flow scope changed after reordering")
	}
	if got := parentScope(snap1, hitOf(t, snap1, "Stack inner")); got != stackScope {
		t.Errorf("Stack scope changed after reordering")
	}

	// Different string keys must name different elements.
	identitySetPhase(t, lib, slot, 3)
	identityRepaint(t, driver, slot)
	snap3 := driver.Snapshot()
	if got := hitOf(t, snap3, "Identity button").ID; got == button.ID {
		t.Errorf("button ID did not change with a different string key")
	}
	flowScope3 := parentScope(snap3, hitOf(t, snap3, "Flow inner"))
	stackScope3 := parentScope(snap3, hitOf(t, snap3, "Stack inner"))
	if flowScope3 == flowScope {
		t.Errorf("Flow scope did not change with a different string key")
	}
	if stackScope3 == stackScope {
		t.Errorf("Stack scope did not change with a different string key")
	}
	if flowScope3 == stackScope3 {
		t.Errorf("Flow and Stack share a scope with different string keys")
	}
}

// TestIdentityKeylessElementsDropPendingKey proves every keyless element
// consumes a pending VIVA_OP_KEY without naming anything and without leaking
// it to the next element.
func TestIdentityKeylessElementsDropPendingKey(t *testing.T) {
	lib := openIdentityLibrary(t)
	slot := identityMount(t, lib, 10, 0)
	driver := loadIdentityDriver(t, slot)

	// 7 pairs of (viva_key, keyless element) plus a trailing key and button.
	assertStatusesOK(t, identityStatuses(t, lib, slot), 16)
	snap := driver.Snapshot()
	if len(textsWithPrefix(snap, "Keyless text")) == 0 {
		t.Errorf("Keyless text was not declared")
	}
	tail := hitOf(t, snap, "Tail button")
	if path := scopePath(snap, tail); !strings.HasSuffix(path, "~key") {
		t.Errorf("Tail button scope path = %q, want it named by the trailing key", path)
	}
}

// TestIdentityKeylessElementsRejectPendingFocus proves every keyless element
// refuses a pending focus with VIVA_ERR_INVALID_ARG, consuming the focus and
// key so the next element is unaffected.
func TestIdentityKeylessElementsRejectPendingFocus(t *testing.T) {
	lib := openIdentityLibrary(t)
	slot := identityMount(t, lib, 11, 0)
	driver := loadIdentityDriver(t, slot)

	var want []int32
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < 7; i++ {
			want = append(want, int32(capi.StatusOK))
			if pass == 1 {
				want = append(want, int32(capi.StatusOK)) // viva_key
			}
			want = append(want, int32(capi.StatusInvalidArg))
		}
	}
	want = append(want, int32(capi.StatusOK), int32(capi.StatusOK), int32(capi.StatusOK)) // sink focus, key, button
	got := identityStatuses(t, lib, slot)
	if len(got) != len(want) {
		t.Fatalf("recorded %d statuses, want %d: %s", len(got), len(want), statusList(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("status[%d] = %s, want %s (all: %s)", i, capi.Status(got[i]), capi.Status(want[i]), statusList(got))
		}
	}

	snap := driver.Snapshot()
	if got := textsWithPrefix(snap, "Keyless"); len(got) != 0 {
		t.Errorf("a rejected keyless element was declared: %v", got)
	}
	sink := hitOf(t, snap, "Focus sink")
	if path := scopePath(snap, sink); !strings.HasSuffix(path, "~key") {
		t.Errorf("Focus sink scope path = %q, want key-named", path)
	}
	// Flush the focus callback raised by AutoFocus on the sink.
	identityRepaint(t, driver, slot)
	if got := identityStat(t, lib, slot, 0); got != 1 {
		t.Errorf("focus callbacks = %d, want 1", got)
	}
	if identityGained(t, lib, slot, 2) != 1 || identityLost(t, lib, slot, 2) != 0 || identityKey(t, lib, slot, 2) != 91 {
		t.Errorf("sink focus: gained=%d lost=%d key=%d, want 1 0 91",
			identityGained(t, lib, slot, 2), identityLost(t, lib, slot, 2), identityKey(t, lib, slot, 2))
	}
	for tag := uint32(0); tag < 2; tag++ {
		if identityGained(t, lib, slot, tag) != 0 || identityLost(t, lib, slot, tag) != 0 {
			t.Errorf("rejected keyless focus reported tag %d", tag)
		}
	}
	if identityStat(t, lib, slot, 13) != 1 || identityStat(t, lib, slot, 14) != 1 || identityStat(t, lib, slot, 15) != 0 {
		t.Errorf("focus owner=%d generation=%d bad=%d, want 1 1 0",
			identityStat(t, lib, slot, 13), identityStat(t, lib, slot, 14), identityStat(t, lib, slot, 15))
	}
}

func statusList(list []int32) string {
	parts := make([]string, len(list))
	for i, st := range list {
		parts[i] = capi.Status(st).String()
	}
	return strings.Join(parts, ",")
}

type focusTarget struct {
	name       string
	scene      uint32
	key        int
	role       gfx.Role
	focusLabel string
	text       string
	childLabel string
}

var focusTargets = []focusTarget{
	{name: "Flow", scene: 20, key: 21, role: gfx.RoleGroup, text: "Flow focus text", childLabel: "Flow focus child"},
	{name: "Stack", scene: 21, key: 22, role: gfx.RoleGroup, text: "Stack focus text", childLabel: "Stack focus child"},
	{name: "ButtonVariant", scene: 22, key: 23, role: gfx.RoleButton, focusLabel: "Focus button"},
}

// TestIdentityContainersAndButtonVariantReceiveFocus proves Flow, Stack and
// ButtonVariant accept a pending focus: AutoFocus reaches them, focus callbacks
// report gain and loss, and accessibility sees them focused and focusable.
func TestIdentityContainersAndButtonVariantReceiveFocus(t *testing.T) {
	lib := openIdentityLibrary(t)
	for _, tc := range focusTargets {
		t.Run(tc.name, func(t *testing.T) {
			slot := identityMount(t, lib, tc.scene, 0)
			driver := loadIdentityDriver(t, slot)
			assertStatusesOK(t, identityStatuses(t, lib, slot), 3)

			snap := driver.Snapshot()
			if snap.Focused.IsZero() {
				t.Fatalf("nothing is focused")
			}
			focused := hitByID(t, snap, snap.Focused)
			if focused.Role != tc.role || !focused.Focusable {
				t.Fatalf("focused hit role=%v focusable=%v, want role=%v focusable", focused.Role, focused.Focusable, tc.role)
			}
			if focused.Bounds.Width <= 0 || focused.Bounds.Height <= 0 {
				t.Fatalf("focused hit bounds = %+v", focused.Bounds)
			}
			if tc.focusLabel != "" && focused.Label != tc.focusLabel {
				t.Fatalf("focused hit label = %q, want %q", focused.Label, tc.focusLabel)
			}
			if tc.childLabel != "" {
				child := hitOf(t, snap, tc.childLabel)
				if child.Bounds.X < focused.Bounds.X || child.Bounds.Y < focused.Bounds.Y ||
					child.Bounds.X+child.Bounds.Width > focused.Bounds.X+focused.Bounds.Width ||
					child.Bounds.Y+child.Bounds.Height > focused.Bounds.Y+focused.Bounds.Height {
					t.Errorf("%s does not contain %s: %+v vs %+v", tc.name, tc.childLabel, focused.Bounds, child.Bounds)
				}
			}
			node := accessNodeByID(t, driver.Accessibility(), snap.Focused)
			if !node.Focused || !node.Focusable || node.Role != tc.role {
				t.Errorf("accessibility node: focused=%v focusable=%v role=%v, want true true %v",
					node.Focused, node.Focusable, node.Role, tc.role)
			}

			// Flush the focus-gained callback AutoFocus raised.
			identityRepaint(t, driver, slot)
			if identityGained(t, lib, slot, 0) != 1 || identityLost(t, lib, slot, 0) != 0 || identityKey(t, lib, slot, 0) != tc.key {
				t.Errorf("gained=%d lost=%d key=%d, want 1 0 %d",
					identityGained(t, lib, slot, 0), identityLost(t, lib, slot, 0), identityKey(t, lib, slot, 0), tc.key)
			}
			if identityStat(t, lib, slot, 13) != 1 || identityStat(t, lib, slot, 14) != 1 || identityStat(t, lib, slot, 15) != 0 {
				t.Errorf("focus owner=%d generation=%d bad=%d, want 1 1 0",
					identityStat(t, lib, slot, 13), identityStat(t, lib, slot, 14), identityStat(t, lib, slot, 15))
			}

			// A second control requesting focus moves it away; the moved-from
			// element hears the loss.
			identitySetPhase(t, lib, slot, 1)
			identityRepaint(t, driver, slot)
			assertStatusesOK(t, identityStatuses(t, lib, slot), 5)
			identityRepaint(t, driver, slot)
			snapMover := driver.Snapshot()
			mover := hitByID(t, snapMover, snapMover.Focused)
			if mover.Label != "Mover button" {
				t.Fatalf("focused label = %q, want Mover button", mover.Label)
			}
			if identityGained(t, lib, slot, 0) != 1 || identityLost(t, lib, slot, 0) != 1 {
				t.Errorf("target gained=%d lost=%d, want 1 1", identityGained(t, lib, slot, 0), identityLost(t, lib, slot, 0))
			}
			if identityGained(t, lib, slot, 1) != 1 || identityLost(t, lib, slot, 1) != 0 || identityKey(t, lib, slot, 1) != 51 {
				t.Errorf("mover gained=%d lost=%d key=%d, want 1 0 51",
					identityGained(t, lib, slot, 1), identityLost(t, lib, slot, 1), identityKey(t, lib, slot, 1))
			}
		})
	}
}

func accessNodeByID(t *testing.T, nodes []app.AccessNode, id gfx.ID) app.AccessNode {
	t.Helper()
	for _, node := range nodes {
		if node.ID == id {
			return node
		}
	}
	t.Fatalf("accessibility node %v missing; nodes: %+v", id, nodes)
	return app.AccessNode{}
}

func goFlowFocusScene() {
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		ui.Key("focus-flow")
		ui.Flow().Width(260).Height(80).Gap(4).
			HitWith(ui.ID(), "", gfx.HitOptions{Role: gfx.RoleGroup}).AutoFocus().Children(func() {
			ui.Text("Flow focus text")
			ui.Button("Flow focus child").Width(180).Height(26)
		})
	})
}

func goStackFocusScene() {
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		ui.Key("focus-stack")
		ui.Stack().Width(260).Height(80).Gap(4).
			HitWith(ui.ID(), "", gfx.HitOptions{Role: gfx.RoleGroup}).AutoFocus().Children(func() {
			ui.Text("Stack focus text")
			ui.Button("Stack focus child").Width(180).Height(26)
		})
	})
}

func goButtonFocusScene() {
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		ui.Key("focus-button")
		ui.Button("Focus button").Variant(ui.ButtonDefault).Width(180).Height(26).AutoFocus()
	})
}

// TestIdentityFocusMatchesGoReference declares the same focused elements in C
// and in Go (HitWith on a container before the focus call) and compares the
// focused hit, its role, and its layout.
func TestIdentityFocusMatchesGoReference(t *testing.T) {
	lib := openIdentityLibrary(t)
	goScenes := map[string]func(){
		"Flow":          goFlowFocusScene,
		"Stack":         goStackFocusScene,
		"ButtonVariant": goButtonFocusScene,
	}
	for _, tc := range focusTargets {
		t.Run(tc.name, func(t *testing.T) {
			slot := identityMount(t, lib, tc.scene, 0)
			cDriver := loadIdentityDriver(t, slot)
			goDriver := openPageView(t, goScenes[tc.name])
			cSnap, goSnap := cDriver.Snapshot(), goDriver.Snapshot()
			if cSnap.Focused.IsZero() || goSnap.Focused.IsZero() {
				t.Fatalf("focused: C=%v Go=%v", cSnap.Focused, goSnap.Focused)
			}
			cHit := hitByID(t, cSnap, cSnap.Focused)
			goHit := hitByID(t, goSnap, goSnap.Focused)
			if cHit.Role != goHit.Role || cHit.Focusable != goHit.Focusable {
				t.Errorf("focused hit: C role=%v focusable=%v, Go role=%v focusable=%v",
					cHit.Role, cHit.Focusable, goHit.Role, goHit.Focusable)
			}
			if !approxRect(cHit.Bounds, goHit.Bounds) {
				t.Errorf("focused bounds: C=%+v Go=%+v", cHit.Bounds, goHit.Bounds)
			}
			if tc.childLabel != "" {
				cChild := hitOf(t, cSnap, tc.childLabel)
				goChild := hitOf(t, goSnap, tc.childLabel)
				if !approxRect(cChild.Bounds, goChild.Bounds) {
					t.Errorf("%s bounds: C=%+v Go=%+v", tc.childLabel, cChild.Bounds, goChild.Bounds)
				}
			}
		})
	}
}
