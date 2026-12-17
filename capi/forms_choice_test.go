//go:build darwin || linux

package capi_test

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func formsSetChoice(t *testing.T, lib library, instance uintptr, slot uint32, value int32) {
	t.Helper()
	packed := uint64(uint32(value))
	if got := formsCall(t, lib, "viva_forms_set_choice", instance, packed, uint64(slot)); got != 0 {
		t.Fatalf("set_choice slot %d: %s", slot, capi.Status(got))
	}
}

func formsChoice(t *testing.T, lib library, instance uintptr, slot, sub uint32) int32 {
	t.Helper()
	return formsCallIndexed(t, lib, "viva_forms_choice", instance, slot, sub)
}

func formsCallIndexed(t *testing.T, lib library, name string, instance uintptr, a, b uint32) int32 {
	t.Helper()
	return int32(formsCall(t, lib, name, instance, uint64(a), uint64(b)))
}

func TestFormsChoiceControls(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if got := formsCall(t, lib, "viva_forms_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set_scene: %s", capi.Status(got))
	}
	driver := openFormsDriver(t, func() {
		column := newFormsColumn(slot)
		column()
	})

	for i, want := range []int32{1, 0, 1, 1, 0} {
		if got := formsChoice(t, lib, instance, uint32(i), 1); got != want {
			t.Fatalf("initial choice %d value = %d, want %d", i, got, want)
		}
		if formsChoice(t, lib, instance, uint32(i), 2) != 1 {
			t.Fatalf("choice %d not declared", i)
		}
	}
	if got := formsChoice(t, lib, instance, 0, 0); uint32(got)&choiceChecked == 0 {
		t.Fatalf("initial checkbox flags = %#x, want checked", got)
	}

	click := func(step, label string) {
		t.Helper()
		hit := hitOf(t, driver.Snapshot(), label)
		center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
		if err := driver.Click(center.X, center.Y); err != nil {
			t.Fatalf("%s Click: %v", step, err)
		}
	}

	click("checkbox", "Enable sync")
	if got := formsChoice(t, lib, instance, 0, 1); got != 0 {
		t.Fatalf("checkbox value after click = %d, want 0", got)
	}
	if formsChoice(t, lib, instance, 0, 3) != 1 {
		t.Fatalf("checkbox changed flag was never reported")
	}
	if got := formsChoice(t, lib, instance, 0, 0); uint32(got)&choiceChecked != 0 {
		t.Fatalf("checkbox flags after click = %#x, want unchecked", got)
	}

	click("switch", "Auto save")
	if got := formsChoice(t, lib, instance, 1, 1); got != 1 {
		t.Fatalf("switch value after click = %d, want 1", got)
	}

	click("radio", "System")
	if got := formsChoice(t, lib, instance, 2, 1); got != 2 {
		t.Fatalf("radio value after click = %d, want 2", got)
	}

	formsSetChoice(t, lib, instance, 2, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after set_choice: %v", err)
	}
	if got := formsChoice(t, lib, instance, 2, 1); got != 0 {
		t.Fatalf("radio value after program set = %d, want 0", got)
	}

	click("select open", "Interval")
	click("select option", "Monthly")
	if got := formsChoice(t, lib, instance, 3, 1); got != 2 {
		t.Fatalf("select value after pick = %d, want 2", got)
	}
	if formsChoice(t, lib, instance, 3, 3) != 1 {
		t.Fatalf("select changed flag was never reported")
	}

	click("combobox open", "Theme")
	click("combobox option", "Always dark")
	if got := formsChoice(t, lib, instance, 4, 1); got != 2 {
		t.Fatalf("combobox value after pick = %d, want 2", got)
	}
}

func TestFormsChoiceParityWithGoControls(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if got := formsCall(t, lib, "viva_forms_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set_scene: %s", capi.Status(got))
	}
	cDriver := openFormsDriver(t, newFormsColumn(slot))

	enabled := true
	autoSave := false
	appearance := 1
	interval := 2
	theme := 1
	radioLabels := []string{"Light", "Dark", "System"}
	selectLabels := []string{"Daily", "Weekly", "Monthly"}
	comboLabels := []string{"Follow system", "Always light", "Always dark"}
	labelAt := func(labels []string) func(int) string {
		return func(code int) string {
			if code < 1 || code > len(labels) {
				return ""
			}
			return labels[code-1]
		}
	}
	goDriver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			ui.Memo(func() {
				ui.Checkbox(&enabled, "Enable sync")
				ui.Switch(&autoSave, "Auto save")
				group := ui.RadioGroup().Label("Appearance")
				group.Children(func() {
					for i, label := range radioLabels {
						ui.Key(label)
						ui.Radio(&appearance, i, label)
					}
				})
				ui.Select(&interval, []int{1, 2, 3}, labelAt(selectLabels)).Label("Interval").Placeholder("Pick one")
				ui.Combobox(&theme, []int{1, 2, 3}, labelAt(comboLabels), "Theme").Placeholder("Pick one")
			}).Grow(1)
		})
	})

	compare := func(step string) {
		t.Helper()
		cState := formsParityObserve(t, cDriver)
		goState := formsParityObserve(t, goDriver)
		if fmt.Sprint(cState) != fmt.Sprint(goState) {
			t.Fatalf("choice parity after %s:\n C  %+v\n Go %+v", step, cState, goState)
		}
	}
	clickBoth := func(step, label string) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			hit := hitOf(t, driver.Snapshot(), label)
			center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
			if err := driver.Click(center.X, center.Y); err != nil {
				t.Fatalf("%s Click: %v", step, err)
			}
		}
		compare(step)
	}
	compare("initial")
	clickBoth("checkbox", "Enable sync")
	clickBoth("switch", "Auto save")
	clickBoth("radio", "System")
	clickBoth("select open", "Interval")
	clickBoth("select pick", "Monthly")
	clickBoth("combobox open", "Theme")
	clickBoth("combobox pick", "Always dark")

	formsSetChoice(t, lib, instance, 2, 0)
	appearance = 0
	slot.Invalidate()
	if err := cDriver.Paint(); err != nil {
		t.Fatalf("C Paint after program set: %v", err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatalf("Go Paint after program set: %v", err)
	}
	compare("program radio")

	if got := formsChoice(t, lib, instance, 0, 1); (got != 0) != enabled {
		t.Fatalf("checkbox: C=%d Go=%v", got, enabled)
	}
	if got := formsChoice(t, lib, instance, 1, 1); (got != 0) != autoSave {
		t.Fatalf("switch: C=%d Go=%v", got, autoSave)
	}
	if got := formsChoice(t, lib, instance, 2, 1); got != int32(appearance) {
		t.Fatalf("radio: C=%d Go=%d", got, appearance)
	}
	if got := formsChoice(t, lib, instance, 3, 1); got != int32(interval-1) {
		t.Fatalf("select: C=%d Go code=%d", got, interval)
	}
	if got := formsChoice(t, lib, instance, 4, 1); got != int32(theme-1) {
		t.Fatalf("combobox: C=%d Go code=%d", got, theme)
	}
}

func TestFormsChoiceRejectsBadArgs(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if got := formsCall(t, lib, "viva_forms_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set_scene: %s", capi.Status(got))
	}
	driver := openFormsDriver(t, newFormsColumn(slot))
	invalid := []uint32{2048, 4096, 16384, 32768, 65536, 131072, 262144, 524288}
	for _, probe := range invalid {
		formsCall(t, lib, "viva_forms_set_probe", instance, uint64(probe), 0)
		slot.Invalidate()
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint probe %d: %v", probe, err)
		}
		if got := formsStat(t, lib, instance, 11); got != int(capi.StatusInvalidArg) {
			t.Fatalf("probe %d status = %s, want invalid arg", probe, capi.Status(got))
		}
	}
	formsCall(t, lib, "viva_forms_set_probe", instance, 8192, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint stale probe: %v", err)
	}
	if got := formsStat(t, lib, instance, 11); got != int(capi.StatusStaleCtx) {
		t.Fatalf("stale generation status = %s, want stale ctx", capi.Status(got))
	}
}

func TestFormsChoiceKeyboardFocus(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if got := formsCall(t, lib, "viva_forms_set_scene", instance, 1, 0); got != 0 {
		t.Fatalf("set_scene: %s", capi.Status(got))
	}
	driver := openFormsDriver(t, newFormsColumn(slot))
	focusedSlot := func() int {
		for i := 0; i < 3; i++ {
			if uint32(formsChoice(t, lib, instance, uint32(i), 0))&choiceFocused != 0 {
				return i
			}
		}
		for _, node := range driver.Accessibility() {
			if !node.Focused || node.Role != gfx.RoleCombobox {
				continue
			}
			if node.Label == "Interval" {
				return 3
			}
			if node.Label == "Theme" {
				return 4
			}
		}
		return -1
	}
	step := func(name string, key gfx.Key, want int) {
		t.Helper()
		if err := driver.Key(key, 0); err != nil {
			t.Fatalf("%s Key: %v", name, err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("%s Paint: %v", name, err)
		}
		if got := focusedSlot(); got != want {
			t.Fatalf("focus after %s = slot %d, want %d", name, got, want)
		}
	}
	step("tab 1", gfx.KeyTab, 0)
	if got := formsChoice(t, lib, instance, 0, 1); got != 1 {
		t.Fatalf("checkbox value focused = %d, want 1", got)
	}
	if err := driver.Key(gfx.KeySpace, 0); err != nil {
		t.Fatalf("Space: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Space: %v", err)
	}
	if got := formsChoice(t, lib, instance, 0, 1); got != 0 {
		t.Fatalf("checkbox value after Space = %d, want 0", got)
	}
	step("tab 2", gfx.KeyTab, 1)
	step("tab 3", gfx.KeyTab, 2)
	step("tab 4", gfx.KeyTab, 3)
	step("tab 5", gfx.KeyTab, 4)
	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatalf("Shift+Tab: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Shift+Tab: %v", err)
	}
	if got := focusedSlot(); got != 3 {
		t.Fatalf("focus after Shift+Tab = slot %d, want 3", got)
	}
}

const choiceFocused = uint32(1 << 0)
