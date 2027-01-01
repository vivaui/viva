package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	count int
}

func (m *model) page() {
	theme := ui.PageTheme()
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		button := ui.ButtonBase("Add one").
			Height(theme.Metrics.ControlHeight).PadX(14).Radius(gfx.RadiusFull).
			Background(theme.Card).Border(1, theme.Border).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Secondary)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Children(func() { ui.Text("Add one").Color(theme.CardForeground) })
		if button.Clicked() {
			m.count++
		}
		ui.Textf("Count: %d", m.count)
	})
}

func main() {
	m := &model{}
	window := app.Config{Title: "Custom button", Width: 320, Height: 180}
	if err := desktop.Run(window, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
