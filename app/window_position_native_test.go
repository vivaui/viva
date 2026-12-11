//go:build (windows || linux) && !android

package app

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestNativeProgrammaticWindowPosition(t *testing.T) {
	if os.Getenv("VIVA_NATIVE_WINDOW_POSITION_TEST") != "1" {
		t.Skip("requires a native desktop session")
	}
	for _, test := range []struct {
		name string
		mode WindowMode
	}{
		{name: "titled", mode: WindowTitled},
		{name: "custom_titlebar", mode: WindowCustomTitlebar},
	} {
		t.Run(test.name, func(t *testing.T) {
			var canvas gfx.Canvas
			var reached bool
			targetX, targetY := 160, 140
			err := RunApplication(func(application *Application) error {
				window, err := application.OpenWindow(Config{
					Title: "Viva content move test", Width: 320, Height: 240, WindowMode: test.mode,
					Paint: func(*gfx.Canvas, gfx.Size) {},
					OnFrameChange: func(frame gfx.Rect) {
						if math.Abs(float64(frame.X)-float64(targetX)) <= 2 &&
							math.Abs(float64(frame.Y)-float64(targetY)) <= 2 {
							reached = true
							application.Quit()
						}
					},
				}, &canvas)
				if err != nil {
					return err
				}
				if err := window.SetPosition(targetX, targetY); err != nil {
					application.Quit()
					return fmt.Errorf("request position: %w", err)
				}
				timer := time.AfterFunc(8*time.Second, application.Quit)
				t.Cleanup(func() { timer.Stop() })
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reached {
				t.Fatal("native move never reached OnFrameChange with the requested content origin")
			}
		})
	}
}
