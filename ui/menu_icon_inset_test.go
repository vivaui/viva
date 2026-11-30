package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A menu that shows an icon on one row keeps the icon's room on its rows without
// one, its submenu triggers, checkboxes and labels too, so that every label starts
// at one edge; a menu with no icon keeps its labels at the row's edge.
func TestMenuRowsWithoutAnIconKeepTheIconsRoom(t *testing.T) {
	for _, context := range []bool{false, true} {
		name := "dropdown"
		if context {
			name = "context"
		}
		t.Run(name, func(t *testing.T) {
			icons := true
			open := false
			d := openPage(t, func(c ui.C) {
				anchor := ui.Button(c, "More")
				if anchor.Clicked() {
					open = true
				}
				body := func(menu *ui.MenuItems) {
					menu.Label("Group")
					item := menu.Item("Cut")
					if icons {
						item = item.Icon(testIcon)
					}
					item.Clicked()
					menu.Item("Paste").Clicked()
					menu.Item("Wrap").Checked(true).Clicked()
					menu.Sub("Copy special", func(sub *ui.MenuItems) {
						sub.Item("Copy path").Clicked()
					})
				}
				if context {
					ui.ContextMenuAt(c, anchor, &open, gfx.Point{X: 40, Y: 80}, body)
				} else {
					ui.Menu(c, anchor, &open, body)
				}
			})
			d.click("More")
			left := func(label string) float32 {
				t.Helper()
				texts := d.textsNamed(label)
				if len(texts) != 1 {
					t.Fatalf("%q is painted %d times, want once", label, len(texts))
				}
				return texts[0].X - d.hit("Paste").Bounds.X
			}
			cut := left("Cut")
			for _, label := range []string{"Group", "Paste", "Wrap", "Copy special"} {
				if got := left(label); got != cut {
					t.Fatalf("%q starts %v into its row and the icon row's label %v", label, got, cut)
				}
			}

			icons = false
			d.repaint()
			plain := left("Paste")
			if plain >= cut {
				t.Fatalf("with no icon in the menu, the label starts %v into its row, want less than the %v an icon takes", plain, cut)
			}
			if got := left("Cut"); got != plain {
				t.Fatalf("with no icon in the menu, Cut starts at %v and Paste at %v", got, plain)
			}
		})
	}
}
