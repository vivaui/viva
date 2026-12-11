package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func main() {
	err := app.RunApplication(func(application *app.Application) error {
		var window *app.Window
		var latest *app.NotificationHandle
		var err error
		window, err = desktop.OpenWindow(application, app.Config{Title: "System notifications", Width: 600, Height: 300}, ui.PageConfig{View: func() {
			ui.Column().Fill().Pad(24).Gap(12).Children(func() {
				if !app.Supports(app.CapabilityNotificationActivation) {
					ui.Text("Interactive notifications are not supported on this target.")
					return
				}
				ui.Text("On macOS, run the packaged application and allow system notifications.")
				if ui.Button("Show notification").Clicked() {
					latest.Close()
					latest, err = application.ShowNotification(app.Notification{Title: "Viva", Body: "Click to restore the application window."}, app.NotificationEvents{
						OnActivate: func() { window.Show() },
						OnError:    func(err error) { log.Printf("notification delivery: %v", err) },
					})
					if err != nil {
						log.Printf("request notification: %v", err)
					}
				}
				if ui.Button("Withdraw notification").Clicked() {
					latest.Close()
					latest = nil
				}
			})
		}})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
