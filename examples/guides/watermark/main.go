// A native watermark stays above embedded views without receiving input.
package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"log"
)

func main() {
	config := app.Config{Title: "Native watermark", Width: 800, Height: 500}
	if app.Supports(app.CapabilityWindowWatermark) {
		config.Watermark = app.Watermark{Text: "DRAFT", Angle: -25, FontWeight: gfx.WeightLight, Insets: gfx.All(24)}
	}
	if err := desktop.Run(config, ui.PageConfig{View: func() {
		ui.Column().Fill().Pad(24).Children(func() { ui.Button("The watermark does not intercept input") })
	}}); err != nil {
		log.Fatal(err)
	}
}
