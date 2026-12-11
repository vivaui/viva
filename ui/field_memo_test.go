package ui_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func TestMemoFieldKeepsKeyPasteAndPlatformEditor(t *testing.T) {
	var value string
	runs, keys, pastes := 0, 0, 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.TextField(&value, "Name", "").Width(200).
				OnKey(func(event gfx.KeyEvent) gfx.EventResult {
					if event.Key == gfx.KeyDown {
						keys++
						return gfx.EventResult{Handled: true}
					}
					return gfx.EventResult{}
				}).
				OnPaste(func(value string) bool { pastes++; return value == "intercepted" })
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	if runs != 1 {
		t.Fatal("a stable text field did not cache its declaration")
	}
	var id gfx.ID
	for _, hit := range mp.Surface.Hits() {
		if hit.Role == gfx.RoleTextField {
			id = hit.ID
		}
	}
	input := mp.page.TextInput(app.TextInputContext{ID: id})
	if input == nil || input.Editor == nil || input.Paste == nil {
		t.Fatal("the cached field lost its platform editor or paste hook")
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyDown}); !result.Handled || keys != 1 {
		t.Fatal("the cached field lost its navigation-key hook")
	}
	if !input.Paste("intercepted") || pastes != 1 || value != "" {
		t.Fatal("the retained paste hook did not intercept the paste")
	}
	input.Editor.Insert("typed")
	mp.draw(view)
	if value != "typed" || runs != 2 {
		t.Fatal("editing the retained editor did not sync and declare the bound string")
	}
	mp.draw(view)
	before := runs
	mp.draw(view)
	if runs != before {
		t.Fatal("the settled field did not resume caching")
	}
}

func TestMemoFieldObservesProgrammaticTextAndSelection(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			var field ui.Field
			editor := text.NewEditor("alpha beta gamma")
			field.Bind(editor)
			view := func() {
				ui.Memo(func() { ui.TextField(&field, "Name", "").Width(200) })
			}
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			for range 3 {
				mp.draw(view)
			}
			field.SetText("changed")
			mp.draw(view)
			found := false
			for _, value := range mp.Surface.Texts() {
				found = found || value.Value == "changed"
			}
			if !found {
				t.Fatal("a programmatic field update replayed the old text")
			}
			field.Select(0, 3)
			mp.draw(view)
			editor.SetSelections([]text.Range{{Start: 0, End: 1}, {Start: 4, End: 5}}, 0)
			mp.draw(view)
			editor.SetSelections([]text.Range{{Start: 0, End: 1}, {Start: 5, End: 6}}, 0)
			mp.draw(view)
			fresh := newMemoPage()
			fresh.draw(view)
			assertScrollPaint(t, mp, fresh)
		})
	}
}

func TestMemoFieldEditMenuWorksAfterSkippedDeclarations(t *testing.T) {
	var field ui.Field
	field.SetText("hello world")
	runs := 0
	view := func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.Memo(func() {
				runs++
				ui.TextField(&field, "Name", "").Width(240).
					OnPaste(func(value string) bool { return value == "intercepted" })
			})
			ui.Button("Other")
		})
	}
	d := openCanvasMenus(t, view)
	for range 4 {
		d.repaint()
	}
	if runs != 1 {
		t.Fatal("the edit-menu registration prevented the field from caching")
	}
	d.secondaryClick("Name")
	d.click("Select All")
	if got := d.Focused(); got != "Name" {
		t.Fatalf("the edit menu returned focus to %q", got)
	}
	d.secondaryClick("Name")
	d.click("Copy")
	if d.driver.Clipboard() != "hello world" {
		t.Fatal("the retained edit menu lost Copy")
	}
	d.driver.SetClipboard("intercepted")
	d.secondaryClick("Name")
	d.click("Paste")
	if field.Text() != "hello world" {
		t.Fatal("the retained edit menu bypassed the paste hook")
	}
	d.driver.SetClipboard("a\r\nb\tc")
	d.secondaryClick("Name")
	d.click("Paste")
	if field.Text() != "a b c" {
		t.Fatal("single-line edit-menu paste lost newline folding")
	}
}

func TestMemoFieldCompositionEnterDoesNotSubmit(t *testing.T) {
	value, submitted := "", 0
	view := func() {
		ui.Memo(func() {
			if ui.TextField(&value, "Name", "").Width(240).Submitted() {
				submitted++
			}
		})
	}
	d := openPage(t, view)
	for range 4 {
		d.repaint()
	}
	d.click("Name")
	if err := d.driver.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	d.key(gfx.KeyEnter)
	if submitted != 0 || value != "ni" {
		t.Fatalf("composition Enter submitted=%d value=%q", submitted, value)
	}
	d.key(gfx.KeyEnter)
	if submitted != 1 {
		t.Fatal("Enter after composition did not submit the retained field")
	}
	d.repaint()
	if submitted != 1 {
		t.Fatal("the same Enter was submitted again on repaint")
	}
}

func TestMemoTextAreaKeepsWheelRoutingAndItsMovedPlacement(t *testing.T) {
	var field ui.Field
	field.SetText(strings.Repeat("line\n", 100))
	field.Select(0, 0)
	top, runs := float32(0), 0
	view := func() {
		ui.Column().Children(func() {
			ui.Slot().Height(top).Shrink(0)
			ui.Key("notes")
			ui.Memo(func() {
				runs++
				ui.TextArea(&field, "Notes", "").Width(200).Height(100)
			})
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	before := runs
	mp.draw(view)
	if runs != before {
		t.Fatal("the stable text area did not cache")
	}
	if result := mp.page.RouteWheel(gfx.ScrollEvent{X: 20, Y: 20, DeltaY: 60, Precise: true}); !result.Handled {
		t.Fatal("the retained text area lost its wheel route")
	}
	mp.draw(view)
	before = runs
	top = 30
	mp.draw(view)
	if runs <= before {
		t.Fatal("a moved text area replayed its stale native text placement")
	}
	for _, hit := range mp.Surface.Hits() {
		if hit.Role == gfx.RoleTextField && hit.Bounds.Y != 30 {
			t.Fatal("the moved text area's hit did not match its layout")
		}
	}
}

func TestMovedCachedFieldAnchorsItsKeyboardEditMenu(t *testing.T) {
	var field ui.Field
	top, runs := float32(0), 0
	view := func() {
		ui.Column().Children(func() {
			ui.Slot().Height(top).Shrink(0)
			ui.Key("name")
			ui.Memo(func() {
				runs++
				ui.TextField(&field, "Name", "").Width(200).Height(30)
			})
		})
	}
	mp := newMemoPageWith(ui.PageConfig{CanvasMenus: true})
	mp.page.Attach(&ui.Host{Clipboard: new(testClipboard)}) // the edit menu is the host's clipboard's
	for range 3 {
		mp.draw(view)
	}
	top = 30
	mp.draw(view)
	if runs != 1 {
		t.Fatal("an unchanged single-line field did not move through replay")
	}
	if result := mp.page.Key(gfx.KeyEvent{
		Target: field.ID, Key: gfx.KeyF10, Modifiers: gfx.ModifierShift,
	}); !result.Handled {
		t.Fatal("the moved field lost its keyboard edit-menu route")
	}
	mp.draw(view)
	found := false
	for _, hit := range mp.Surface.Hits() {
		if hit.Role == gfx.RoleMenuItem {
			found = true
			if hit.Bounds.Y < top+30 {
				t.Fatal("the edit menu opened at the field's obsolete position")
			}
		}
	}
	if !found {
		t.Fatal("the moved field did not publish its edit menu")
	}
}

func BenchmarkMemoTextFields(b *testing.B) {
	for _, n := range []int{1, 20, 200} {
		for _, cached := range []bool{false, true} {
			name := strconv.Itoa(n) + "/Declared"
			if cached {
				name = strconv.Itoa(n) + "/Memo"
			}
			b.Run(name, func(b *testing.B) {
				fields := make([]ui.Field, n)
				body := func() {
					ui.Column().Width(200).Children(func() {
						for i := range fields {
							ui.KeyInt(i)
							ui.TextField(&fields[i], "Name", "").Height(24)
						}
					})
				}
				view := body
				if cached {
					view = func() { ui.Memo(func() { body() }) }
				}
				mp := newMemoPage()
				for range 4 {
					mp.draw(view)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					mp.draw(view)
				}
			})
		}
	}
}
