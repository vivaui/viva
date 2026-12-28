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

func TestGTKTransparencyDisplaySelection(t *testing.T) {
	half := platform.Color{Red: 1, Green: 0.5, Blue: 0.25, Alpha: 0.5}
	opaque := half
	opaque.Alpha = 1
	for _, test := range []struct {
		name            string
		wayland         bool
		mode            platform.WindowMode
		visual          uintptr
		request, active bool
		clear, want     platform.Color
	}{
		{"wayland", true, platform.WindowCustomTitlebar, 7, true, true, half, platform.Color{Red: 0.5, Green: 0.25, Blue: 0.125, Alpha: 0.5}},
		{"gtk-x11", false, platform.WindowCustomTitlebar, 7, true, false, platform.Color{}, platform.DefaultClearColor()},
		{"no-rgba", true, platform.WindowCustomTitlebar, 0, true, false, half, opaque},
		{"titled", true, platform.WindowTitled, 7, true, false, half, opaque},
		{"preview", true, platform.WindowPreview, 7, false, false, platform.Color{}, platform.Color{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var parent, area, paintable uintptr
			g := &gtkLibrary{
				widgetGetScreen:     func(uintptr) uintptr { return 1 },
				gdkScreenRGBAVisual: func(uintptr) uintptr { return test.visual },
				windowSetVisual: func(widget, visual uintptr) {
					switch widget {
					case 1:
						parent = visual
					case 2:
						area = visual
					}
				},
				windowSetAppPaint: func(widget uintptr, enabled int32) {
					if enabled == 1 {
						paintable = widget
					}
				},
			}
			w := gtkWindow{
				app: &gtkApplication{wayland: test.wayland}, g: g, toplevel: 1, area: 2,
				config: platform.Config{WindowMode: test.mode, Transparent: test.request, ClearColor: test.clear},
			}
			w.configureTransparency()
			if w.config.Transparent != test.active || w.config.ClearColor != test.want {
				t.Fatalf("active=%t, clear=%+v, want %t, %+v", w.config.Transparent, w.config.ClearColor, test.active, test.want)
			}
			if test.active {
				if parent != test.visual || area != test.visual || paintable != w.toplevel {
					t.Fatal("both GTK surfaces need the RGBA visual and the parent must be app-painted")
				}
			} else if parent != 0 || area != 0 || paintable != 0 {
				t.Fatal("changed GTK surfaces without an active transparency request")
			}
		})
	}
}
