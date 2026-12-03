//go:build linux && (amd64 || arm64)

package video

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Opt in with an isolated X11/Wayland display. This exercises the real window
// renderer, its clock and invalidation, rather than a simulated canvas.
func TestLinuxNativeVideoView(t *testing.T) {
	if os.Getenv("VIVA_LINUX_VIDEO_NATIVE") != "1" {
		t.Skip("set VIVA_LINUX_VIDEO_NATIVE=1 with an isolated display")
	}
	path := os.Getenv("VIVA_TEST_VIDEO_FILE")
	if path == "" {
		path = "../../internal/media/testdata/colors.mp4"
	}
	p, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var inv app.Invalidator
	page := ui.NewPage(ui.PageConfig{Root: "video", Invalidator: &inv})
	defer page.Close()
	paints, pausedPaints := 0, 0
	var failure error
	err = app.RunApplication(func(a *app.Application) error {
		var canvas gfx.Canvas
		_, err := a.OpenWindow(app.Config{Title: "Viva Linux video regression", Width: 640, Height: 360, Invalidator: &inv,
			Paint: func(c *gfx.Canvas, size gfx.Size) {
				paints++
				page.Draw(c, gfx.Rect{Width: size.Width, Height: size.Height}, func(f ui.C) { View(f, "Video", p).Fill() })
			},
		}, &canvas)
		if err != nil {
			return err
		}
		p.Play()
		a.PostAfter(800*time.Millisecond, func() {
			if w, h := p.Size(); w == 0 || h == 0 || p.Err() != nil || p.Position() == 0 {
				failure = fmt.Errorf("no native playback: size=%dx%d position=%v error=%v", w, h, p.Position(), p.Err())
			}
			p.Pause()
			a.PostAfter(250*time.Millisecond, func() {
				pausedPaints = paints
				a.PostAfter(250*time.Millisecond, func() {
					if paints != pausedPaints {
						failure = fmt.Errorf("paused view kept repainting: %d -> %d", pausedPaints, paints)
					}
					p.Play()
					a.PostAfter(700*time.Millisecond, a.Quit)
				})
			})
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if failure != nil {
		t.Fatal(failure)
	}
	t.Logf("native frames=%d; paused frames stayed at %d", paints, pausedPaints)
}
