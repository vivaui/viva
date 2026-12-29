package linux

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

func TestGTKNativeWaylandVulkan(t *testing.T) {
	if os.Getenv("VIVA_TEST_WAYLAND_VULKAN") != "1" {
		t.Skip("requires a Wayland compositor and a Vulkan driver")
	}
	t.Setenv("VIVA_LINUX_RENDERER", "vulkan")
	err := RunGTKApplication(func(application platform.Application) error {
		a := application.(*gtkApplication)
		window, err := a.OpenWindow(platform.Config{
			Title: "Viva Wayland Vulkan", Width: 1400, Height: 900, WindowMode: platform.WindowCustomTitlebar,
			ClearColor: platform.Color{Red: 0.3, Green: 0.4, Blue: 0.9, Alpha: 1},
		})
		if err != nil {
			return err
		}
		w := window.(*gtkWindow)
		var check func()
		deadline := time.Now().Add(8 * time.Second)
		phase := 0
		check = func() {
			s := w.wl
			if s == nil || w.scene != nil {
				a.fail(fmt.Errorf("phase %d: no Vulkan renderer on the Wayland child", phase))
				return
			}
			if time.Now().After(deadline) {
				a.fail(fmt.Errorf("phase %d: compositor did not release the frame", phase))
				return
			}
			if s.gpu != nil && s.frame == 0 && s.gpu.Stats().Presents > 0 {
				t.Logf("phase %d: Wayland Vulkan presents=%d software=%t", phase, s.gpu.Stats().Presents, s.gpu.Software())
				switch phase {
				case 0:
					if s.gpu.Stats().Presents != 1 {
						a.fail(fmt.Errorf("first swapchain presented before the initial configure"))
						return
					}
					// Simulate GDK calling wl_surface.set_buffer_scale(2) on the input
					// subsurface when entering a fractional-scaled output, before the
					// rendered surface switches to 1.25x (1750x1125, odd height).
					s.s.c.request(s.child, 8, 2) // set_buffer_scale(2)
					s.s.c.request(s.child, 6)    // commit
					s.s.c.flush(s.s.display)
					s.preferredScale(150)
				case 1:
					width, height := w.deviceSize()
					if x, y := s.gpu.DeviceSize(); x != uint32(width) || y != uint32(height) {
						a.fail(fmt.Errorf("size %dx%d, expected %dx%d", x, y, width, height))
						return
					}
					w.hide()
					if s.gpu != nil || s.child != 0 || s.content != 0 {
						a.fail(fmt.Errorf("Vulkan surface survived unmap"))
						return
					}
					w.Show()
				case 2:
					a.Quit()
					return
				}
				phase++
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

func TestGTKNativeWaylandCPU(t *testing.T) {
	if os.Getenv("VIVA_TEST_WAYLAND_CPU") != "1" {
		t.Skip("requires a Wayland compositor without hardware Vulkan")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "")
	t.Setenv("VIVA_LINUX_RENDERER", "")
	err := RunGTKApplication(func(application platform.Application) error {
		a := application.(*gtkApplication)
		window, err := a.OpenWindow(platform.Config{Title: "Wayland CPU", Width: 640, Height: 400, ClearColor: platform.Color{Red: 1, Alpha: 1}})
		if err != nil {
			return err
		}
		w := window.(*gtkWindow)
		deadline := time.Now().Add(8 * time.Second)
		var check func()
		check = func() {
			if w.firstFrame {
				if w.wl == nil || w.wl.gpu != nil || w.scene == nil || len(w.wl.buffers) == 0 || w.scene.Canvas.Pix[2] != 255 {
					a.fail(fmt.Errorf("first frame did not reach the CPU Wayland surface"))
					return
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
