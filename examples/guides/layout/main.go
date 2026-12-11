package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	saved bool
	notes bool
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		ui.Text("Deploy settings").FontSize(18).Bold()
		ui.Text("Where the build goes when it passes.").Muted()
		ui.Divider()
		ui.Row().Items(ui.Center).Gap(8).Children(func() {
			ui.Text("Notify the team")
			ui.Spacer()
			ui.Switch(&m.notes, "Notify the team")
		})
		ui.Spacer()
		ui.Row().Gap(8).Justify(ui.End).Children(func() {
			ui.Button("Cancel").Outline()
			if ui.Button("Save").Clicked() {
				m.saved = true
			}
		})
	})
}

func newConfig(m *model) app.Config {
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.page, Theme: &theme})
	return desktop.Configure(page, app.Config{Title: "Layout", Width: 420, Height: 220})
}

func main() {
	var canvas gfx.Canvas
	if err := app.RunCanvas(newConfig(&model{}), &canvas); err != nil {
		log.Fatal(err)
	}
}
