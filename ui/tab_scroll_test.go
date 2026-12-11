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
