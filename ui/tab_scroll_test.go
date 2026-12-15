package ui_test

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Tab moves through every control of a scrolled list, including the ones out of
// view, and the area scrolls each one it reaches into view; Shift+Tab goes back
// the same way. A plain loop, a Memo per row and a Lazy Each behave alike.
func TestTabWalksAScrolledListAndBringsEachControlIntoView(t *testing.T) {
	forms := map[string]func(items []lazyItem){
		"plain": func(items []lazyItem) {
			for i := range items {
				ui.KeyInt(i)
				ui.Button(items[i].Label).Height(30)
			}
		},
		"memo": func(items []lazyItem) {
			for i := range items {
				label := items[i].Label
				ui.KeyInt(i)
				ui.MemoOn(label, func() { ui.Button(label).Height(30) })
			}
		},
	}
	for name, declare := range forms {
		t.Run(name, func(t *testing.T) { checkTabWalk(t, false, declare) })
	}
	t.Run("lazy each", func(t *testing.T) { checkTabWalk(t, true, nil) })
}

func checkTabWalk(t *testing.T, lazy bool, declare func([]lazyItem)) {
	items := lazyItems(200)
	var area ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			scroll := ui.Scroll()
			if lazy {
				scroll = scroll.Lazy()
			}
			area = scroll.Size(300, 300).Children(func() {
				if lazy {
					ui.Each(items, lazyKey, func(it lazyItem) { ui.Button(it.Label).Height(30) })
					return
				}
				declare(items)
			})
		})
	}
	d := openPage(t, view)
	start := d.hit("Item 0")
	if err := d.driver.Click(start.Bounds.X+5, start.Bounds.Y+5); err != nil {
		t.Fatal(err)
	}
	focusedLabel := func() string {
		snapshot := d.driver.Snapshot()
		for _, hit := range snapshot.Hits {
			if hit.ID == snapshot.Focused {
				return hit.Label
			}
		}
		return ""
	}
	inView := func() bool {
		snapshot := d.driver.Snapshot()
		for _, hit := range snapshot.Hits {
			if hit.ID == snapshot.Focused {
				return !hit.Offscreen && hit.Bounds.Height >= 29
			}
		}
		return false
	}
	for k := 1; k <= 40; k++ {
		if err := d.driver.Key(gfx.KeyTab, 0); err != nil {
			t.Fatal(err)
		}
		if got, want := focusedLabel(), "Item "+strconv.Itoa(k); got != want {
			t.Fatalf("Tab %d focused %q, want %q", k, got, want)
		}
		if !inView() {
			t.Fatalf("Tab %d left %q out of view (offset %v)", k, focusedLabel(), area.ScrollState().Offset)
		}
	}
	for k := 39; k >= 30; k-- {
		if err := d.driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
			t.Fatal(err)
		}
		if got, want := focusedLabel(), "Item "+strconv.Itoa(k); got != want {
			t.Fatalf("Shift+Tab focused %q, want %q", got, want)
		}
		if !inView() {
			t.Fatalf("Shift+Tab left %q out of view", focusedLabel())
		}
	}
	// A wheel takes the view away from the focus, and the focus does not pull it back.
	area.ScrollState().ScrollTo(0)
	d.repaint()
	if area.ScrollState().Offset != 0 {
		t.Fatalf("the view went back to the focus after the user scrolled away: offset %v", area.ScrollState().Offset)
	}
}

// A control whose focused part the area scrolled past what a paint may still
// reach keeps the focus: a Choice's option, a tab, a page of a pagination and
// the menu half of a split button are named apart from their element, so the
// element must not be culled for being away, or the focus is dropped and Tab
// starts over from the first control of the page. Tab then goes on from it to
// the control after it, as it does from a button scrolled away.
func TestAControlScrolledFarOutOfViewKeepsTheFocusOnItsPart(t *testing.T) {
	var names gfx.Tree
	parts := names.Feature("tab-scroll-parts")
	ids := func() (gfx.ID, gfx.ID) { return parts.At(0), parts.At(1) }
	cases := []struct {
		name, part string
		declare    func(value *int)
	}{
		{"choice", "Option 1", func(value *int) {
			ui.Choice(value, []int{0, 1, 2}, func(v int) string { return "Option " + strconv.Itoa(v) }).Height(30)
		}},
		{"tabs", "Option 1", func(value *int) {
			ui.Tabs(value, []int{0, 1, 2}, func(v int) string { return "Option " + strconv.Itoa(v) }).Height(30)
		}},
		{"pagination", "Option 1", func(*int) {
			first, second := ids()
			ui.Pagination([]ui.PaginationItem{
				{ID: first, Label: "Option 0", Kind: ui.PaginationPage},
				{ID: second, Label: "Option 1", Kind: ui.PaginationPage},
			}).Height(30)
		}},
		{"split button", "Option 1", func(*int) {
			first, second := ids()
			ui.SplitButton(ui.SplitButtonSpec{PrimaryID: first, MenuID: second, Label: "Run", MenuLabel: "Option 1"}).Height(30)
		}},
		{"button", "Option 1", func(*int) { ui.Button("Option 1").Height(30) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			value := 1
			var area ui.Box
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.Button("Before").Height(30)
					area = ui.Scroll().Size(300, 300).Children(func() {
						c.declare(&value)
						for i := range 40 {
							ui.KeyInt(i)
							ui.Button("Item " + strconv.Itoa(i)).Height(30)
						}
					})
				})
			}
			d := openPage(t, view)
			start := d.hit(c.part)
			if err := d.driver.Click(start.Bounds.X+start.Bounds.Width-4, start.Bounds.Y+5); err != nil {
				t.Fatal(err)
			}
			focused := func() (gfx.Hit, bool) {
				snapshot := d.driver.Snapshot()
				for _, hit := range snapshot.Hits {
					if hit.ID == snapshot.Focused && !snapshot.Focused.IsZero() {
						return hit, true
					}
				}
				return gfx.Hit{}, false
			}
			if hit, _ := focused(); hit.ID != start.ID {
				t.Fatalf("the click focused %q", hit.Label)
			}
			// Past the 32 pixels a paint may reach above the view, with the
			// button right after the control still within them.
			area.ScrollState().ScrollTo(80)
			d.repaint()
			hit, ok := focused()
			if !ok || hit.ID != start.ID || !hit.Offscreen {
				t.Fatalf("scrolling the control away left the focus on %q (offscreen %v, focused %v)", hit.Label, hit.Offscreen, ok)
			}
			if err := d.driver.Key(gfx.KeyTab, 0); err != nil {
				t.Fatal(err)
			}
			if hit, _ := focused(); hit.Label != "Item 0" || hit.Offscreen || hit.Bounds.Height < 29 {
				t.Fatalf("Tab from the scrolled-away control focused %q (offscreen %v), want Item 0 in view", hit.Label, hit.Offscreen)
			}
		})
	}
}
