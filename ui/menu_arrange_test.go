package ui_test

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/ui"
)

// Arrange shows the rows of a body where the arrangement puts them, and choosing one
// there chooses it in the body.
func TestMenuArrange(t *testing.T) {
	open, flat, stays := true, false, false
	var chosen []string
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			more := ui.Button("More")
			ui.Menu(more, &open, func(menu *ui.MenuItems) {
				menu.Arrange(func(rows *ui.MenuItems) {
					if rows.Item("Open").Clicked() {
						chosen = append(chosen, "open")
					}
					rows.Separator()
					rows.Sub("Copy", func(copies *ui.MenuItems) {
						if copies.Item("Name").Clicked() {
							chosen = append(chosen, "name")
						}
						if copies.Item("Path").Clicked() {
							chosen = append(chosen, "path")
						}
					})
					if rows.Item("Keep").Checked(stays).Toggled() {
						stays = !stays
					}
				}, func(entries []ui.MenuEntry) []ui.MenuEntry {
					if !flat {
						return entries
					}
					var out []ui.MenuEntry
					for _, entry := range entries {
						for _, sub := range entry.Items {
							sub.Label = entry.Label + " " + sub.Label
							out = append(out, sub)
						}
						if entry.Items == nil && !entry.Separator {
							out = append(out, entry)
						}
					}
					slices.Reverse(out)
					return out
				})
				if menu.Item("Full").Toggled() {
					flat = !flat
				}
			})
		})
	})
	if !d.has("Open") || !d.has("Copy") || d.has("Copy Name") {
		t.Fatal("the rows are not as the body has them")
	}
	d.click("Full")
	if !open || !d.has("Copy Name") || d.has("Copy") {
		t.Fatalf("open=%v: the rows were not arranged anew", open)
	}
	if path, first := d.hit("Copy Path").Bounds, d.hit("Open").Bounds; path.Y > first.Y {
		t.Fatalf("Copy Path at %v is not before Open at %v", path, first)
	}
	d.click("Keep")
	if !stays || !open {
		t.Fatalf("stays=%v open=%v: a setting is toggled with the menu open", stays, open)
	}
	d.click("Copy Path")
	if !slices.Equal(chosen, []string{"path"}) || open {
		t.Fatalf("chosen %v, open %v", chosen, open)
	}
}
