package linux

import (
	"errors"
	"os"
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/vulkan"
)

func TestRendererPolicyGTK(t *testing.T) {
	w := &gtkWindow{config: platform.Config{Renderer: platform.RendererGPU}}
	if !errors.Is(w.startCPU(), platform.ErrNoGraphics) {
		t.Fatal("GPU request silently used GTK software")
	}
	reason := errors.New("lost surface")
	if err := (&waylandSurface{w: w}).useCPU(reason); !errors.Is(err, reason) || w.scene != nil {
		t.Fatalf("lost GPU failure: %v", err)
	}
}

func TestCPUWindowRendererPolicy(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("requires X11")
	}
	t.Setenv("VIVA_LINUX_RENDERER", "vulkan")
	t.Setenv("VIVA_SOFTWARE_RENDERING", "")
	prior := cpuRendererPreferred.Swap(false)
	defer cpuRendererPreferred.Store(prior)
	a := &linuxApplication{}
	defer a.closeAll()
	config := platform.Config{Title: "Viva policy", Width: 120, Height: 90, Renderer: platform.RendererCPU}
	control, err := a.OpenWindow(config)
	if err != nil {
		t.Fatal(err)
	}
	first := control.(*nativeWindow).state
	waitExpose(t, first)
	if _, ok := first.renderer.(*cpuWindowRenderer); !ok || cpuRendererPreferred.Load() {
		t.Fatal("explicit CPU must only affect its own window")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	cpuRendererPreferred.Store(true)
	config.Renderer = platform.RendererGPU
	control, err = a.OpenWindow(config)
	if vulkan.DeviceIsSoftware() {
		if !errors.Is(err, platform.ErrNoGraphics) {
			t.Fatalf("hardware required, got %T, %v", control, err)
		}
	} else if err == nil {
		if _, ok := control.(*nativeWindow).state.renderer.(*vulkanWindow); !ok {
			t.Fatal("explicit GPU fell back to software")
		}
	} else if !errors.Is(err, platform.ErrNoGraphics) {
		t.Fatal(err)
	}
	config.Renderer = platform.RendererAuto
	control, err = a.OpenWindow(config)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := control.(*nativeWindow).state.renderer.(*cpuWindowRenderer); !ok {
		t.Fatal("Auto ignored the software override")
	}
	if _, ok := first.renderer.(*cpuWindowRenderer); !ok {
		t.Fatal("opening another window changed the first")
	}
}
