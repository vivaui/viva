package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	menuOpen   bool
	dialogOpen bool
	status     string
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		actions := ui.Button("Actions").Outline()
		if actions.Clicked() {
			m.menuOpen = !m.menuOpen
		}
		ui.Text(m.status).Muted()

		// A popover hangs off its anchor while menuOpen is true. A press outside it
		// or Escape closes it, and the press goes on to what is under the pointer;
		// the focus goes back to the anchor.
		ui.Popover(actions, &m.menuOpen, ui.PopoverSpec{Width: 180, Align: ui.Start}, func() {
			if ui.Button("New file").Ghost().Clicked() {
				m.menuOpen, m.status = false, "Created"
			}
			if ui.Button("Delete…").Ghost().Color(ui.PageTheme().Danger).Clicked() {
				m.menuOpen, m.dialogOpen = false, true
			}
		})

		// A modal dims the page and keeps the keyboard while dialogOpen is true:
		// Escape, a press on the dim and the close button set it to false.
		ui.Modal(&m.dialogOpen, "Delete file?", ui.ModalSpec{Description: "This cannot be undone.", Width: 400}, nil, func() {
			if ui.Button("Cancel").Outline().Clicked() {
				m.dialogOpen = false
			}
			if ui.Button("Delete").Destructive().Clicked() {
				m.dialogOpen, m.status = false, "Deleted"
			}
		})
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Overlays", Width: 640, Height: 360}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
