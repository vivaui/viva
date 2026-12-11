package main

import (
	"log"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// slowWork stands in for anything that takes a while: a request, a disk scan.
var slowWork = func() string {
	time.Sleep(time.Second)
	return "done"
}

type model struct {
	status   string // read by the page, written only on the window thread
	delivery *app.Delivery
}

func (m *model) page() {
	ui.Row().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		if ui.Button("Refresh").Clicked() {
			m.status = "working"
			go func() {
				result := slowWork()
				// Post runs the update on the window thread; the goroutine
				// never touches what the page reads. It reports whether the
				// update was accepted: false means the window is closing.
				if !m.delivery.Post(func() { m.status = result }) {
					log.Print("the window is closing; the result is dropped")
				}
			}()
		}
		ui.Text(m.status)
	})
}

func newConfig(m *model, delivery *app.Delivery) app.Config {
	theme := gfx.LightTheme()
	m.delivery = delivery
	page := ui.NewPage(ui.PageConfig{View: m.page, Theme: &theme})
	return desktop.Configure(page, app.Config{Title: "Background", Width: 480, Height: 240, Delivery: delivery})
}

func main() {
	var delivery app.Delivery
	var canvas gfx.Canvas
	if err := app.RunCanvas(newConfig(&model{status: "idle"}, &delivery), &canvas); err != nil {
		log.Fatal(err)
	}
}
