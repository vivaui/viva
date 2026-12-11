package main

import (
	"fmt"
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	clicks int
}

// page declares the window's content. It runs on every repaint and reads the
// model; a click changes the model, and the repaint that follows shows it.
func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		if ui.Button(fmt.Sprintf("Clicked %d times", m.clicks)).Clicked() {
			m.clicks++
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Hello", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
