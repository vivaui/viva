package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// A menu opened by a trigger is a dropdown, not a context menu, and its rows stay
// the theme's control height whatever RowHeight asks for.
//
// Two halves of the same gap:
//
//   - ui/menu_paint.go's rowExtent reads GetRowSize() only inside `if m.GetContext()`
//     (the context menu), and its dropdown branch calls
//     components.DropdownMenuItemHeight, which has no row height at all.
//   - the dropdown branch of the painter never hands a row height to
//     components.DropdownMenuOptions, which has no field to carry one — even though
//     the menuSurfaceOptions underneath it has read `rowHeight` all along
//     (components/dropdown_menu.go: itemHeight / menuItemHeight).
//
// This is the same request TestContextMenuRowHeightOptionPacksItemsDenser makes of
// a context menu, one menu kind over, which is why it is a fair thing to ask for.
func TestDropdownMenuTakesTheRowHeight(t *testing.T) {
	open := true
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			more := ui.Button("More")
			ui.Menu(more, &open, func(Items *ui.MenuItems) {
				Items.RowHeight(24)
				Items.Item("One")
				Items.Item("Two")
			})
		})
	})
	one, two := d.hit("One").Bounds, d.hit("Two").Bounds
	if one.Height != 24 {
		t.Fatalf("row is %v high, want the 24 RowHeight asked for (a dropdown row keeps the theme's height)", one.Height)
	}
	if got := two.Y - one.Y; got != 24 {
		t.Fatalf("rows are %v apart, want 24", got)
	}
}

// FontSize sets the text of a menu's rows and of the menus opened from it, whatever the
// theme's body size is.
func TestMenuFontSizeReachesItsSubmenus(t *testing.T) {
	d := openPage(t, func() {
		target := ui.Row().Size(100, 40).Hit(ui.ID(), "Target")
		ui.ContextMenu(target, func(items *ui.MenuItems) {
			items.FontSize(11)
			items.Item("Rename")
			items.Sub("More", func(items *ui.MenuItems) { items.Item("Duplicate") })
		})
	})
	d.secondaryClick("Target")
	d.click("More")
	found := 0
	for _, text := range d.driver.Snapshot().Texts {
		if text.Value == "Rename" || text.Value == "Duplicate" {
			found++
			if text.Style.Size != 11 {
				t.Errorf("%s is %v high, want 11", text.Value, text.Style.Size)
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d of the two rows", found)
	}
}
