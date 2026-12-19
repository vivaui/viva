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

func TestFormsSettingsPageParity(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if got := formsCall(t, lib, "viva_forms_set_scene", instance, 2, 0); got != 0 {
		t.Fatalf("set_scene: %s", capi.Status(got))
	}
	cDriver := openFormsDriver(t, newFormsColumn(slot))

	var display, bio ui.Field
	display.SetText("Ada")
	bio.SetText("Hello")
	enabled := true
	autoSave := false
	appearance := 1
	interval := 2
	theme := 1
	goSubmit, goSubmitted, goCancel := 0, 0, 0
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
				field := ui.TextField(&display, "Display name", "Your name")
				if field.Submitted() {
					goSubmitted++
				}
				field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
					if event.Release || event.Text != "" || event.Modifiers != 0 {
						return gfx.EventResult{}
					}
					if event.Key == gfx.KeyEnter {
						goSubmit++
					}
					if event.Key == gfx.KeyEscape {
						goCancel++
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					return gfx.EventResult{}
				})
				ui.TextArea(&bio, "Bio", "Say hi")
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
				ui.Combobox(&theme, []int{1, 2, 3}, labelAt(comboLabels), "Theme").Placeholder("Pick theme")
			}).Grow(1)
		})
	})

	compare := func(step string) {
		t.Helper()
		cState := formsParityObserve(t, cDriver)
		goState := formsParityObserve(t, goDriver)
		if fmt.Sprint(cState) != fmt.Sprint(goState) {
			t.Fatalf("settings parity after %s:\n C  %+v\n Go %+v", step, cState, goState)
		}
	}
	key := func(step string, code gfx.Key, mods gfx.Modifiers) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			if err := driver.Key(code, mods); err != nil {
				t.Fatalf("%s Key: %v", step, err)
			}
		}
		compare(step)
	}
	typeText := func(step, text string) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			if err := driver.Type(text); err != nil {
				t.Fatalf("%s Type: %v", step, err)
			}
		}
		compare(step)
	}
	compose := func(step, text string) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			if err := driver.Compose(text); err != nil {
				t.Fatalf("%s Compose: %v", step, err)
			}
		}
		compare(step)
	}
	click := func(step, label string) {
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
	checkC := func(step string) {
		t.Helper()
		if got := formsText(t, lib, instance, 0); got != display.Text() {
			t.Fatalf("display: C=%q Go=%q", got, display.Text())
		}
		if got := formsText(t, lib, instance, 1); got != bio.Text() {
			t.Fatalf("bio: C=%q (C len=%d) Go=%q", got, formsField(t, lib, instance, 1, 6), bio.Text())
		}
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

	compare("initial")
	checkC("initial")

	// Tab moves focus from the first field through every control on the page.
	key("tab to display", gfx.KeyTab, 0)
	if got := focusedLabel(cDriver.Snapshot()); got != "Display name" {
		t.Fatalf("focus after first tab = %q", got)
	}
	typeText("type display", "!")
	if got := formsText(t, lib, instance, 0); got != "Ada!" {
		t.Fatalf("display after type = %q, want Ada!", got)
	}

	// Headless IME: marked preedit with Chinese characters stays visible text
	// and reports composing; ending composition commits it. Real candidate
	// windows and platform input contexts still need a physical device.
	compose("compose 你好", "你好")
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateComposing == 0 {
		t.Fatalf("display flags during composition = %#x, want composing", got)
	}
	if got := formsText(t, lib, instance, 0); got != "Ada!你好" || got != display.Text() {
		t.Fatalf("display during composition: C=%q Go=%q", got, display.Text())
	}
	compose("end composition", "")
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateComposing != 0 {
		t.Fatalf("display flags after composition = %#x, still composing", got)
	}
	checkC("after composition")

	key("tab to bio", gfx.KeyTab, 0)
	if got := focusedLabel(cDriver.Snapshot()); got != "Bio" {
		t.Fatalf("focus after tab to bio = %q", got)
	}
	typeText("type bio", "!")

	key("tab to checkbox", gfx.KeyTab, 0)
	if got := focusedLabel(cDriver.Snapshot()); got != "Enable sync" {
		t.Fatalf("focus after tab to checkbox = %q", got)
	}
	key("space checkbox", gfx.KeySpace, 0)
	checkC("checkbox off")

	key("tab to switch", gfx.KeyTab, 0)
	if got := focusedLabel(cDriver.Snapshot()); got != "Auto save" {
		t.Fatalf("focus after tab to switch = %q", got)
	}
	key("space switch", gfx.KeySpace, 0)
	checkC("switch on")

	key("tab to radio", gfx.KeyTab, 0)
	key("radio next", gfx.KeyRight, 0)
	checkC("radio next")

	key("tab to select", gfx.KeyTab, 0)
	click("select open", "Interval")
	click("select pick", "Monthly")
	checkC("select pick")

	key("tab to combobox", gfx.KeyTab, 0)
	click("combobox open", "Theme")
	click("combobox pick", "Always dark")
	checkC("combobox pick")

	click("focus display", "Display name")
	key("enter submit", gfx.KeyEnter, 0)
	if formsStat(t, lib, instance, 0) != goSubmit || goSubmit != 1 {
		t.Fatalf("submit callbacks: C=%d Go=%d, want 1", formsStat(t, lib, instance, 0), goSubmit)
	}
	if formsStat(t, lib, instance, 14) != 1 || goSubmitted < 1 {
		t.Fatalf("Submitted state: C saw=%d Go=%d, want at least 1", formsStat(t, lib, instance, 14), goSubmitted)
	}
	key("escape cancel", gfx.KeyEscape, 0)
	if formsStat(t, lib, instance, 3) != goCancel || goCancel != 1 {
		t.Fatalf("cancel callbacks: C=%d Go=%d, want 1", formsStat(t, lib, instance, 3), goCancel)
	}
	checkC("final")
}
