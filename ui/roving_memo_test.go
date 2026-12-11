package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoChoiceKeysActivateTheChosenOption(t *testing.T) {
	value := "One"
	view := func() {
		ui.MemoOn(value, func() {
			ui.Choice(&value, []string{"One", "Two", "Three"}, nil).
				DisabledOptions([]bool{false, true, false})
		})
	}
	d := openPage(t, view)
	for range 3 {
		d.repaint()
	}
	d.click("One")
	d.key(gfx.KeyRight)
	if value != "Three" || d.Focused() != "Three" {
		t.Fatal("the retained choice did not activate the next enabled option")
	}
	d.key(gfx.KeyRight)
	if value != "One" {
		t.Fatal("the choice lost wraparound")
	}
}

func TestMemoTabsKeepKeyboardActivationAndCheckParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			value := "One"
			view := func() {
				ui.MemoOn(value, func() { ui.Tabs(&value, []string{"One", "Two"}, nil) })
			}
			d := openPageWith(t, ui.PageConfig{View: view, MemoCheck: check}, app.Config{})
			for range 3 {
				d.repaint()
			}
			d.click("One")
			d.key(gfx.KeyRight)
			if value != "Two" || d.Focused() != "Two" {
				t.Fatal("the cached tab did not activate with Right")
			}
			d.key(gfx.KeyHome)
			if value != "One" {
				t.Fatal("the cached tabs lost Home")
			}
		})
	}
}

// An inherited Disabled is not part of a Memo's value: the engine declares a
// part whose ancestor became disabled again as it does for one that became
// hovered, which is what the check mode has nothing to compare.
func TestMemoInputObservesDisabledAncestors(t *testing.T) {
	for _, check := range []bool{false} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			disabled, runs := false, 0
			state := ui.SliderState{Value: 20}
			view := func() {
				ui.Column().Children(func() {
					ui.Memo(func() {
						runs++
						ui.Slider(&state).Width(200).Label("Volume")
					})
				}).Disabled(disabled)
			}
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			for range 3 {
				mp.draw(view)
			}
			disabled = true
			before := runs
			mp.draw(view)
			if runs <= before {
				t.Fatal("an inherited disabled change replayed stale input")
			}
			for _, hit := range mp.Surface.Hits() {
				if hit.Role == gfx.RoleSlider && !hit.Disabled {
					t.Fatal("the cached slider stayed enabled below a disabled parent")
				}
			}
			if result := mp.page.Key(gfx.KeyEvent{Target: state.ID, Key: gfx.KeyRight}); result.Handled {
				t.Fatal("the disabled ancestor left the slider's keys enabled")
			}
		})
	}
}
