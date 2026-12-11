package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type notes struct {
	unsaved        bool
	confirmClosing bool
	allowClose     func()
}

func (state *notes) page() {
	// The bar is as tall as the title bar and leaves room for the window buttons
	// on whichever side the platform puts them.
	leading, trailing := ui.TitlebarInsets()
	ui.Column().Fill().Children(func() {
		ui.Row().Height(28).PadRight(trailing).PadLeft(leading).Items(ui.Center).MovesWindow().Children(func() {
			ui.Text("Notes").Muted()
		})
		ui.Column().Grow(1).Pad(24).Items(ui.Start).Children(func() {
			if ui.Button("Settings").Outline().Clicked() {
				// Windows are opened from the start callback or from another
				// window's callbacks, which run on the native event-loop thread.
				_, _ = desktop.OpenWindow(desktop.Application(), app.Config{Title: "Settings", Width: 420, Height: 320},
					ui.PageConfig{View: func() { ui.Text("Settings").FontSize(20).Bold() }})
			}
		})
		ui.Modal(&state.confirmClosing, "Discard changes?", ui.ModalSpec{
			Description: "The note has not been saved.", Width: 400, NoClose: true,
		}, nil, func() {
			if ui.Button("Keep editing").Outline().Clicked() {
				state.confirmClosing = false
			}
			if ui.Button("Discard").Destructive().Clicked() {
				state.confirmClosing = false
				state.unsaved = false
				state.allowClose()
			}
		})
	})
}

func main() {
	theme := gfx.LightTheme()
	state := &notes{unsaved: true}

	err := app.RunApplication(func(application *app.Application) error {
		_, err := desktop.OpenWindow(application, app.Config{
			Title: "Notes", Width: 720, Height: 480,
			// Content runs full height under a transparent title bar; the window
			// moves from the row marked MovesWindow. Keep your own content clear of
			// the window buttons.
			WindowMode: app.WindowCustomTitlebar,
			// The close button asks. Call allow now, later, or never to keep the window.
			OnCloseRequest: func(allow func()) {
				if !state.unsaved {
					allow()
					return
				}
				state.confirmClosing, state.allowClose = true, allow
			},
		}, ui.PageConfig{View: state.page, Theme: &theme})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
