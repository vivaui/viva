//go:build !android

package linux

import (
	"fmt"
	"image"
	"math"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/internal/softscene"
)

// CPUOffscreen is Offscreen without a GPU: the scene is drawn by the CPU rasterizer
// (internal/raster) and the labels by the system's Pango, so a machine with no Vulkan driver, or a
// build that does not want to load one, still renders. The pixels agree with the Vulkan pipelines
// to within a few levels (raster_parity_linux_test.go), and text is blended with the same per-channel
// LCD antialiasing as the Vulkan path when the desktop asks for it and the target is opaque.
// It is not safe for concurrent use.
type CPUOffscreen struct {
	services *textServices
	canvas   *raster.Canvas
	raster   raster.Rasterizer
	scale    float32
	clear    scene.Color
	rects    []render.Rectangle
	labels   []raster.Label
}

// NewCPUOffscreen is NewOffscreen for the CPU: a width x height scene in logical pixels, drawn at
// scale device pixels per logical pixel and cleared to clear before each render.
func NewCPUOffscreen(width, height int, scale float64, clear platform.Color) (*CPUOffscreen, error) {
	if width < 1 || height < 1 || width > platform.MaxOffscreenSize || height > platform.MaxOffscreenSize || math.IsNaN(scale) || scale < 1 || scale > maxScale {
		return nil, fmt.Errorf("linux: invalid offscreen size %dx%d at %gx", width, height, scale)
	}
	deviceWidth, deviceHeight := int(math.Ceil(float64(width)*scale)), int(math.Ceil(float64(height)*scale))
	if deviceWidth > platform.MaxOffscreenSize || deviceHeight > platform.MaxOffscreenSize {
		return nil, fmt.Errorf("linux: offscreen size %dx%d at %gx is beyond %d device pixels", width, height, scale, platform.MaxOffscreenSize)
	}
	services, err := newTextServices()
	if err != nil {
		return nil, err
	}
	return &CPUOffscreen{
		services: services,
		canvas:   raster.NewCanvas(deviceWidth, deviceHeight),
		scale:    float32(scale),
		clear:    scene.Color{Red: float32(clear.Red), Green: float32(clear.Green), Blue: float32(clear.Blue), Alpha: float32(clear.Alpha)},
	}, nil
}

// Set replaces the scene: rectangle and triangle instances in paint order and text labels.
func (offscreen *CPUOffscreen) Set(rectangles []render.Rectangle, labels []platform.TextLabel) error {
	if offscreen.canvas == nil {
		return fmt.Errorf("linux: offscreen renderer is closed")
	}
	offscreen.rects = append(offscreen.rects[:0], rectangles...)
	offscreen.labels = offscreen.labels[:0]
	for index := range labels {
		prepared, ok, err := softscene.PrepareLabel(linuxTextRasterizer{offscreen.services}, labels[index], offscreen.scale, offscreen.canvas.Width, offscreen.canvas.Height, offscreen.clear.Alpha >= 1)
		if err != nil {
			return fmt.Errorf("linux: label %d: %w", index, err)
		}
		if ok {
			offscreen.labels = append(offscreen.labels, prepared)
		}
	}
	return nil
}

// Image draws the scene and returns its pixels, top row first, premultiplied RGBA.
func (offscreen *CPUOffscreen) Image() (*image.RGBA, error) {
	if offscreen.canvas == nil {
		return nil, fmt.Errorf("linux: offscreen renderer is closed")
	}
	offscreen.raster.Draw(offscreen.canvas, raster.Params{Scale: offscreen.scale, Clear: offscreen.clear}, offscreen.rects, offscreen.labels)
	canvas := offscreen.canvas
	picture := image.NewRGBA(image.Rect(0, 0, canvas.Width, canvas.Height))
	for y := 0; y < canvas.Height; y++ {
		source := canvas.Pix[y*canvas.Stride : y*canvas.Stride+canvas.Width*4]
		target := picture.Pix[y*picture.Stride : y*picture.Stride+canvas.Width*4]
		for i := 0; i < len(source); i += 4 {
			target[i], target[i+1], target[i+2], target[i+3] = source[i+2], source[i+1], source[i], source[i+3]
		}
	}
	return picture, nil
}

// Close releases the renderer.
func (offscreen *CPUOffscreen) Close() {
	if offscreen.services != nil {
		offscreen.services.close()
		offscreen.services = nil
	}
	offscreen.canvas, offscreen.rects, offscreen.labels = nil, nil, nil
}
