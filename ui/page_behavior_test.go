package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/window"
)

func TestCaptionClicksTheSwitch(t *testing.T) {
	var sync bool
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() { ui.Switch(&sync, "Sync over SSH") })
	})
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.IsLabel && hit.Label == "Sync over SSH" {
			if err := d.driver.Click(center(hit.Bounds)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !sync {
		t.Fatal("a click on the caption did not flip the switch")
	}
}

type host struct {
	Name    string
	handled bool
}

// Filtering the list keeps each checkbox's name on its host: the focused one stays
// with it, and the key that follows toggles the same host.
func TestFilterKeepsFocusOnTheSameRow(t *testing.T) {
	hosts := []host{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	hide := ""
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(4).Children(func() {
			for i := range hosts {
				if h := &hosts[i]; h.Name != hide {
					ui.Checkbox(&h.handled, h.Name)
				}
			}
		})
	})
	d.click("c")
	hide = "a"
	d.repaint()
	if d.Focused() != "c" {
		t.Fatalf("after the filter the focus is on %q, want c", d.Focused())
	}
	d.key(gfx.KeySpace)
	if hosts[2].handled || hosts[1].handled {
		t.Fatalf("Space toggled the wrong row: %+v", hosts)
	}
}

// A press held on a button whose place moves to another button (one was added
// above it) is not delivered: neither button runs.
func TestHeldButtonThatMovedIsNotClicked(t *testing.T) {
	labels := []string{"Alpha", "Beta"}
	clicked := map[string]int{}
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(4).Children(func() {
			for _, label := range labels {
				if ui.Button(label).Clicked() {
					clicked[label]++
				}
			}
		})
	})
	x, y := center(d.hit("Beta").Bounds)
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	labels = []string{"New", "Alpha", "Beta"}
	d.repaint()
	if err := d.driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if len(clicked) != 0 {
		t.Fatalf("a press that moved to another button clicked %v", clicked)
	}
}

// A button whose label changes with each click (a counter) keeps taking the keyboard.
func TestFocusedButtonWithChangingLabelKeepsClicking(t *testing.T) {
	count := 0
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			if ui.Button(strings.Repeat("|", count+1)).Clicked() {
				count++
			}
		})
	})
	d.click("|")
	d.key(gfx.KeyEnter)
	d.key(gfx.KeyEnter)
	if count != 3 {
		t.Fatalf("count = %d after a click and two Enters, want 3", count)
	}
}

func TestButtonAccessibleNameKeepsVisibleTextAndKeyboardAction(t *testing.T) {
	const progress = "1/3"
	const stopName = "Stop sending, 1 of 3 sent"
	var ids gfx.Tree
	id := ids.ID(ids.Feature("test-controls"), "progress-stop")
	name := stopName
	clicks := 0
	d := openPageWith(t, ui.PageConfig{Tree: &ids, View: func() {
		ui.Column().Children(func() {
			if ui.Button(progress).AccessibleName(name).Hit(id, progress).Clicked() {
				clicks++
			}
		})
	}}, app.Config{})

	snapshot := d.driver.Snapshot()
	if len(snapshot.Texts) != 1 || snapshot.Texts[0].Value != progress {
		t.Fatalf("painted text = %+v, want %q", snapshot.Texts, progress)
	}
	checkName := func(want string) {
		t.Helper()
		for _, node := range d.driver.Accessibility() {
			if node.ID == id && node.Role == gfx.RoleButton && node.Label == want && node.Focusable {
				return
			}
		}
		t.Fatalf("accessibility tree has no focusable button %q: %+v", want, d.driver.Accessibility())
	}
	checkName(stopName)
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != stopName {
		t.Fatalf("Tab focused %q, want %q", got, stopName)
	}
	name = ""
	d.repaint()
	checkName(progress)
	if got := d.Focused(); got != progress {
		t.Fatalf("focus after clearing the name = %q, want %q", got, progress)
	}
	d.key(gfx.KeyEnter)
	if clicks != 1 {
		t.Fatalf("Enter activated the button %d times, want 1", clicks)
	}
}

func TestDuplicateKeyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("two rows with one key did not panic")
		}
	}()
	drawPage(ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas(), func() {
		ui.Key("x")
		ui.Row()
		ui.Key("x")
		ui.Row()
	})
}

func TestReservedNamesPanic(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a part named with '~' did not panic")
		}
	}()
	drawPage(ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas(), func() {
		ui.Part("~k0")
		ui.Row()
	})
}

func TestDisabledAfterDeclarationIsNotWritten(t *testing.T) {
	var on bool
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() { ui.Checkbox(&on, "On").Disabled(true) })
	})
	if err := d.driver.Click(center(d.hit("On").Bounds)); err != nil {
		t.Fatal(err)
	}
	if on {
		t.Fatal("a disabled checkbox was written")
	}
}

func TestChangedReportsTheClickOnce(t *testing.T) {
	var on bool
	theme, changes := "light", 0
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			if ui.Checkbox(&on, "On").Changed() {
				changes++
			}
			if ui.Choice(&theme, []string{"light", "dark"}, nil).Changed() {
				changes += 10
			}
		})
	})
	d.click("On")
	d.click("dark")
	d.click("dark") // already chosen: no change
	d.repaint()
	if !on || theme != "dark" || changes != 11 {
		t.Fatalf("on=%v theme=%q changes=%d, want true, dark and 11", on, theme, changes)
	}
}

func TestFieldChangedReportsAnEditNotSetText(t *testing.T) {
	var query ui.Field
	edits := 0
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			if ui.TextField(&query, "Search", "").Changed() {
				edits++
			}
		})
	})
	d.click("Search")
	d.typeText("x")
	query.SetText("reset")
	d.repaint()
	if edits != 1 {
		t.Fatalf("edits = %d, want 1 (typing, not SetText)", edits)
	}
}

func TestConfigChainsAndKeepsTheRest(t *testing.T) {
	var tree gfx.Tree
	terminal := &window.TextInput{}
	baseScrolls := 0
	base := app.Config{
		Title: "kept", Tree: &tree,
		TextInput: func(window.TextInputContext) *window.TextInput { return terminal },
		OnScroll: func(gfx.ScrollEvent) gfx.EventResult {
			baseScrolls++
			return gfx.EventResult{Handled: true}
		},
	}
	var field ui.Field
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Pad(16).Children(func() { ui.TextField(&field, "Name", "") })
	}})
	config := desktop.Configure(page, base)
	if config.Tree != &tree || config.Title != "kept" {
		t.Fatal("Config did not adopt the base's tree and keep the title")
	}
	driver, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	var fieldID gfx.ID
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Name" {
			fieldID = hit.ID
		}
	}
	if input := config.TextInput(window.TextInputContext{ID: fieldID}); input == nil || input == terminal {
		t.Fatal("the page did not answer for its own field")
	}
	if input := config.TextInput(window.TextInputContext{ID: tree.ID(tree.Feature("terminal"), "pty")}); input != terminal {
		t.Fatal("a field the page does not own did not reach the base provider")
	}
	if config.OnScroll(gfx.ScrollEvent{DeltaY: 10}); baseScrolls != 1 {
		t.Fatalf("a scroll the page does not take reached the base %d times, want 1", baseScrolls)
	}
	other := ui.NewPage(ui.PageConfig{Tree: new(gfx.Tree), View: func() {}})
	defer func() {
		if recover() == nil {
			t.Fatal("a Config with another Tree did not panic")
		}
	}()
	desktop.Configure(other, base)
}

func TestHiddenFieldGivesNoEditor(t *testing.T) {
	var field ui.Field
	shown := true
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			if shown {
				ui.TextField(&field, "Name", "")
			}
		})
	})
	id := d.hit("Name").ID
	shown = false
	d.repaint()
	if input := d.page.TextInput(window.TextInputContext{ID: id}); input != nil {
		t.Fatal("a field the last paint did not declare still gives its editor")
	}
}

func TestSameFieldInTwoWindows(t *testing.T) {
	var shared ui.Field
	view := func() {
		ui.Column().Pad(16).Children(func() { ui.TextField(&shared, "Shared", "") })
	}
	first, second := openPage(t, view), openPage(t, view)
	first.click("Shared")
	first.typeText("a")
	second.click("Shared")
	second.typeText("b")
	if shared.Text() != "ab" {
		t.Fatalf("text = %q, want what both windows typed", shared.Text())
	}
}

func TestPopoverClosesByEscapeAnchorAndOutside(t *testing.T) {
	var open bool
	other := 0
	d := openPage(t, func() {
		ui.Row().Pad(16).Gap(8).Children(func() {
			more := ui.Button("More")
			if more.Clicked() {
				open = !open
			}
			if ui.Button("Other").Clicked() {
				other++
			}
			ui.Popover(more, &open, ui.PopoverSpec{Align: ui.Start}, func() { ui.Button("Rename") })
		})
	})
	d.click("More")
	d.click("Rename")
	d.key(gfx.KeyEscape)
	if open || d.Focused() != "More" {
		t.Fatalf("after Escape open=%v focus=%q, want closed with the trigger focused", open, d.Focused())
	}
	d.click("More")
	d.click("More")
	if open {
		t.Fatal("a press on the anchor closed the popover and opened it again")
	}
	d.click("More")
	d.click("Other")
	if open || other != 1 {
		t.Fatalf("a press outside: open=%v other=%d, want closed and the press passed on", open, other)
	}
}

func TestModalNeedsATitle(t *testing.T) {
	open := true
	defer func() {
		if recover() == nil {
			t.Fatal("a Modal without a title did not panic")
		}
	}()
	drawPage(ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas(), func() {
		ui.Modal(&open, "", ui.ModalSpec{}, func() {}, nil)
	})
}

func TestTabsAndSelectWriteTheirValue(t *testing.T) {
	tab, size := "General", ""
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.Tabs(&tab, []string{"General", "Keys"}, nil)
			ui.Select(&size, []string{"S", "M", "L"}, nil).Placeholder("Size")
		})
	})
	d.click("Keys")
	if tab != "Keys" {
		t.Fatalf("tab = %q", tab)
	}
	var trigger gfx.Hit
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCombobox {
			trigger = hit
		}
	}
	if err := d.driver.Click(center(trigger.Bounds)); err != nil {
		t.Fatal(err)
	}
	d.click("L")
	if size != "L" {
		t.Fatalf("size = %q", size)
	}
}

// Rows keyed by key come and go, and the Tree grows with the rows on screen at
// once, not with every key the page has seen.
func TestKeysKeepTheTreeBounded(t *testing.T) {
	var tree gfx.Tree
	canvas := benchCanvas()
	canvas.SetTree(&tree)
	page := ui.NewPage(ui.PageConfig{Tree: &tree, Theme: &pageTheme})
	n := 0
	view := func() {
		for i := range 10 {
			ui.KeyInt(n*10 + i)
			ui.Row().Children(func() { ui.Button("Open") })
		}
	}
	for n = range 50 {
		drawPage(page, canvas, view)
	}
	settled := tree.Len()
	for n = 50; n < 5_000; n++ {
		drawPage(page, canvas, view)
	}
	if tree.Len() != settled || settled > 100 {
		t.Fatalf("the tree has %d places, %d after 50 pages", tree.Len(), settled)
	}
}

// A native view is declared where its element is painted: inside a Modal it is on
// the dialog's layer, inside a scroll area it is cut to the area, and the page's
// popovers go over it.
func TestNativeViewTakesItsPlaceInThePage(t *testing.T) {
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	open, menu := true, true
	drawPage(page, canvas, func() {
		ui.Column().Fill().Children(func() {
			anchor := ui.Button("Menu")
			ui.Scroll().Height(100).Children(func() {
				ui.Slot().Height(300).FillWidth().NativeView(1)
			})
			ui.Popover(anchor, &menu, ui.PopoverSpec{Align: ui.Start}, func() { ui.Text("over the page") })
			ui.Modal(&open, "Preview", ui.ModalSpec{}, func() { ui.Slot().Size(100, 80).NativeView(2) }, nil)
		})
	})
	var inPage, inDialog gfx.NativeView
	for _, view := range canvas.NativeViews() {
		switch view.ID {
		case 1:
			inPage = view
		case 2:
			inDialog = view
		}
	}
	if !inPage.HasClip || inPage.ClipOf.Height > 100.5 {
		t.Errorf("the view in a scroll area is clipped to %+v", inPage.ClipOf)
	}
	if inDialog.Layer <= inPage.Layer {
		t.Errorf("the view in the dialog is on layer %d, the page's on %d", inDialog.Layer, inPage.Layer)
	}
	for _, text := range canvas.Texts() {
		if text.Value == "over the page" && text.Layer <= inPage.Layer {
			t.Errorf("the popover is on layer %d, not over the view on %d", text.Layer, inPage.Layer)
		}
	}
}

func TestDeclaringAfterEndPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "elements exist only while the page's view declares them") {
			t.Fatalf("declaring in a Draw callback: recover() = %v", r)
		}
	}()
	drawPage(ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas(), func() {
		ui.Slot().Size(10, 10).Draw(func(*ui.DrawContext) { ui.Text("late") })
	})
}

// A Switch's own recipe wins over the page's Styles.Switch, so one row can keep
// a control dressed as its old hand-painted switch was.
func TestSwitchUsesItsOwnRecipe(t *testing.T) {
	on := true
	ownLook := func(Palette gfx.Theme, state gfx.State, progress float32) components.SwitchLook {
		look := components.SwitchRecipe(Palette, state, progress)
		look.Track = gfx.RGB(1, 2, 3)
		return look
	}
	pageTheme := gfx.LightTheme()
	paint := func(withOwn bool) []gfx.Rectangle {
		var canvas gfx.Canvas
		page := ui.NewPage(ui.PageConfig{
			// A theme of its own: a page without one asks the system appearance,
			// which must not be asked off the main thread.
			Theme: &pageTheme,
			Styles: &ui.Styles{Switch: func(Palette gfx.Theme, state gfx.State, progress float32) components.SwitchLook {
				look := components.SwitchRecipe(Palette, state, progress)
				look.Track = gfx.RGB(9, 9, 9)
				return look
			}},
			View: func() {
				sw := ui.Switch(&on, "Go")
				if withOwn {
					sw.SwitchRecipe(ownLook)
				}
			},
		})
		page.Paint(&canvas, gfx.Size{Width: 200, Height: 100})
		return canvas.Rectangles()
	}
	has := func(rects []gfx.Rectangle, Color gfx.Color) bool {
		for _, r := range rects {
			if r.Color == Color {
				return true
			}
		}
		return false
	}
	if !has(paint(true), gfx.RGB(1, 2, 3)) {
		t.Fatal("a Switch did not paint with its own recipe")
	}
	if has(paint(false), gfx.RGB(1, 2, 3)) {
		t.Fatal("a Switch painted with another switch's recipe")
	}
}
