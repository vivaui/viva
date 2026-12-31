package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var denseIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(4, 4), gfx.LineTo(20, 20),
}}

var denseLabels = [...]string{"Save", "Cancel", "Deploy", "Connect", "Open", "Rename", "Delete", "Refresh"}

// denseButtons is a page made of buttons, as a toolbar-heavy workbench is: every
// variant and size, with and without an icon, in a few rows of a table. It has no
// other control, so a change in what a button costs is the change in the page.
func denseButtons() {
	ui.Column().Fill().Pad(12).Gap(8).Children(func() {
		ui.Row().Gap(6).Children(func() {
			for i := 0; i < 8; i++ {
				ui.Button(denseLabels[i]).Small().Ghost().Icon(denseIcon)
			}
		})
		ui.Row().Gap(6).Children(func() {
			ui.Button("Default")
			ui.Button("Secondary").Secondary()
			ui.Button("Outline").Outline()
			ui.Button("Ghost").Ghost()
			ui.Button("Link").Link()
			ui.Button("Start").Link().PadX(6).TextStart()
			ui.Button("Start icon").Ghost().Icon(denseIcon).TextStart()
			ui.Button("Destructive").Danger()
			ui.Button("XSmall").XSmall()
			ui.Button("Large").Large()
			ui.Button("").IconOnly().Icon(denseIcon)
		})
		for r := 0; r < 40; r++ {
			ui.Row().FillWidth().Gap(6).Children(func() {
				ui.Text("row").Grow(1)
				ui.Button(denseLabels[r%len(denseLabels)]).Small().Outline()
				ui.Button("More").Small().Ghost().Icon(denseIcon)
			})
		}
	})
}

// BenchmarkPageButtons is the page-level cost of themed buttons: 8 + 9 + 80 of them.
func BenchmarkPageButtons(b *testing.B) {
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, denseButtons)
	}
}

func BenchmarkPageButtonsWithAccessibleNames(b *testing.B) {
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := func() {
		ui.Column().Children(func() {
			for range 100 {
				ui.Button("1/3").AccessibleName("Stop sending, 1 of 3 sent").Small()
			}
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}

// A steady page of buttons allocates nothing, whatever a button is made of.
func TestPageOfButtonsAllocatesNothing(t *testing.T) {
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	for range 3 {
		drawPage(page, canvas, denseButtons)
	}
	if allocs := testing.AllocsPerRun(50, func() { drawPage(page, canvas, denseButtons) }); allocs != 0 {
		t.Fatalf("a steady page of buttons allocates %v times", allocs)
	}
}
