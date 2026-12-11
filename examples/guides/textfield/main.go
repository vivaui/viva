package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	name  string
	saved string
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		// m.name is the text: the field writes what is typed into it, and shows
		// what the program puts there. Typing, the caret, selection, the clipboard
		// and input methods need nothing more; the page keeps the field's editor.
		ui.TextField(&m.name, "Name", "Your name").Width(320)
		if ui.Button("Save").Clicked() {
			m.saved = m.name
		}
		if m.saved != "" {
			ui.Text("Saved " + m.saved).Muted()
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Form", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
