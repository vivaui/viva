package platform

import "os"

// Renderer is the per-window device policy. Only Auto consults process
// defaults. Keep explicit choices independent between windows.
type Renderer uint8

const (
	RendererAuto Renderer = iota
	RendererGPU
	RendererCPU
)

// Resolve applies the legacy software override at device selection time.
func (r Renderer) Resolve() Renderer {
	if r == RendererAuto && os.Getenv("VIVA_SOFTWARE_RENDERING") == "1" {
		return RendererCPU
	}
	return r
}
