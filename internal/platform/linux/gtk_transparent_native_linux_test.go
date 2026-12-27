//go:build linux && !android

package linux

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestGTKNativeWaylandTransparent(t *testing.T) {
	if os.Getenv("VIVA_TEST_WAYLAND_TRANSPARENT") != "1" {
		t.Skip("requires a Wayland compositor")
	}
	err := RunGTKApplication(func(application platform.Application) error {
		a := application.(*gtkApplication)
		active := false
		window, err := a.OpenWindow(platform.Config{
			Title: "Viva Wayland transparency", Width: 480, Height: 320, WindowMode: platform.WindowCustomTitlebar,
			Transparent: true, OnTransparentChange: func(ok bool) { active = ok },
			ClearColor: platform.Color{Red: 1, Alpha: 0.5},
			Rectangles: []render.Rectangle{{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 40, Y: 40, Width: 80, Height: 80}, Color: scene.Color{Green: 1, Alpha: 1}}},
			TextLabels: []platform.TextLabel{{X: 60, Y: 160, Width: 340, Height: 60, FontSize: 28, Value: "Wayland", Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, ShapesBefore: 1}},
		})
		if err != nil {
			return err
		}
		w := window.(*gtkWindow)
		if !active {
			return fmt.Errorf("transparent window reported inactive")
		}
		deadline := time.Now().Add(8 * time.Second)
		var check func()
		check = func() {
			if w.firstFrame {
				if vulkanRenderingRequested() && !softwareRenderingRequested() {
					if w.wl == nil || w.wl.gpu == nil {
						a.fail(fmt.Errorf("no Vulkan presenter for transparent window"))
						return
					}
				} else if w.scene != nil {
					canvas := w.scene.Canvas
					if got := canvas.Pix[:4]; !bytes.Equal(got, []byte{0, 0, 128, 128}) {
						a.fail(fmt.Errorf("clear pixel BGRA = %v, want premultiplied half red", got))
						return
					}
					i := int(60*w.scale)*canvas.Stride + int(60*w.scale)*4
					if got := canvas.Pix[i : i+4]; !bytes.Equal(got, []byte{0, 255, 0, 255}) {
						a.fail(fmt.Errorf("foreground pixel BGRA = %v, want opaque green", got))
						return
					}
				}
				a.Quit()
				return
			}
			if time.Now().After(deadline) {
				a.fail(fmt.Errorf("no Wayland frame"))
				return
			}
			time.AfterFunc(25*time.Millisecond, func() { a.Post(check) })
		}
		a.Post(check)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
