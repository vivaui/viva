package linux

import (
	"errors"
	"unsafe"

	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/vulkan"
)

type vkWaylandSurfaceCreateInfo struct {
	SType            uint32
	Next             uintptr
	Flags            uint32
	Display, Surface uintptr
}

// GDK owns both handles. The swapchain and its surface must go away before
// GDK destroys the content window on unmap.
func waylandSurfaceSource(display, child uintptr) (vulkan.SurfaceSource, error) {
	var create func(uintptr, *vkWaylandSurfaceCreateInfo, unsafe.Pointer, *uintptr) int32
	if err := vulkan.Bind(&create, "vkCreateWaylandSurfaceKHR"); err != nil {
		return vulkan.SurfaceSource{}, err
	}
	return vulkan.SurfaceSource{
		Extension: "VK_KHR_wayland_surface",
		Create: func(instance uintptr) (uintptr, error) {
			const vkStructureWaylandSurfaceCreateInfo = 1000006000
			info := vkWaylandSurfaceCreateInfo{SType: vkStructureWaylandSurfaceCreateInfo, Display: display, Surface: child}
			var surface uintptr
			if err := vulkan.Check(create(instance, &info, nil, &surface), "create Wayland surface"); err != nil {
				return 0, err
			}
			return surface, nil
		},
	}, nil
}

func (s *waylandSurface) startRenderer() error {
	mode := s.w.config.Renderer
	if mode == platform.RendererCPU || (mode == platform.RendererAuto && !vulkanRenderingRequested() && vulkan.DeviceIsSoftware()) {
		return s.w.startCPU()
	}
	source, err := waylandSurfaceSource(s.s.display, s.content)
	if err == nil {
		width, height := s.w.deviceSize()
		rectangles, labels := s.w.text.initial()
		s.gpu, err = vulkan.New(vulkan.Config{
			HardwareOnly: !allowSoftwareVulkan(mode),
			Transparent:  s.w.config.Transparent,
			Surface:      source, Width: uint32(width), Height: uint32(height),
			Scale: s.w.scale, Clear: s.w.config.ClearColor,
			Rectangles: rectangles, Labels: labels, Rasterizer: newWindowRasterizer,
		})
	}
	if err != nil {
		return s.useCPU(err)
	}
	return nil
}

func (s *waylandSurface) closeGPU() {
	if s.frame != 0 {
		s.s.c.destroyProxy(s.frame)
		s.frame = 0
	}
	if s.gpu != nil {
		s.gpu.Close()
		s.gpu = nil
	}
	s.pending = false
}

func (s *waylandSurface) useCPU(reason error) error {
	s.closeGPU()
	if s.w.config.Renderer == platform.RendererGPU {
		return reason
	}
	if err := s.w.startCPU(); err != nil {
		return errors.Join(reason, err)
	}
	diag.Report(diag.Info, "render", "cpu-fallback", "the Wayland window draws on the CPU", diag.String("reason", reason.Error()))
	return nil
}

func (s *waylandSurface) fallback(reason error) {
	if err := s.useCPU(reason); err != nil {
		s.w.app.fail(err)
	}
}

// Never submit a second FIFO present while the compositor may be withholding
// frame callbacks (e.g. a covered window). Keep only the latest scene and size.
func (s *waylandSurface) presentGPU() {
	if !s.pending || s.frame != 0 || s.gpu == nil {
		return
	}
	s.pending = false
	width, height := s.w.deviceSize()
	err := s.gpu.SetScale(s.w.scale)
	if err == nil {
		err = s.gpu.Resize(uint32(width), uint32(height))
	}
	if err == nil {
		s.requestFrame(s.content)
		err = s.gpu.Present()
		if err == nil {
			s.w.firstPaint()
		}
	}
	if err != nil {
		s.fallback(err)
		if s.w.scene != nil {
			s.present(s.w)
		}
	}
}
