//go:build darwin

package darwin

/*
#include <stdlib.h>
#include "native.h"
// core.h is Objective-C and cannot join a cgo preamble; this is its declaration
// of the label picture the CPU renderer asks CoreText for.
int viva_label_bitmap(const viva_text_label *label, double scale, size_t skip, size_t width, size_t height, unsigned char *pixels);
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/internal/softscene"
)

// cpuWindow draws a window with the CPU rasterizer when the machine has no
// Metal device: the scene is painted on the Go side (internal/softscene and
// internal/raster), the glyphs are CoreText's, and the view shows the canvas
// through a few IOSurfaces it sets as its layer's contents in turn. It is not
// safe for concurrent use, like the rest of the window, and runs on the
// event-loop thread.
//
// The canvas stays the one retained picture of the window and each frame's
// damage is copied into the surface about to be shown, rather than painted
// into the surfaces themselves. A surface that missed frames, or that the
// system emptied while it was purgeable, is then brought up to date by copying
// what it missed, which costs far less than painting it again; the rasterizer,
// which reads the pixels it blends over, never reads memory the system may
// take; and no Go code holds a pointer into a locked surface. The price is the
// canvas's memory next to the surfaces', of which only the one shown is held
// while the window is idle.
type cpuWindow struct {
	scene *softscene.Scene
	// overlayPixels backs the native editor's picture in the scene, so a repaint
	// keeps it without the platform drawing it again.
	overlayPixels []byte
	// needOverlay says the native editor's picture changed since it was made.
	needOverlay bool
	// missed is, for each of the view's surfaces, what changed in the canvas
	// since the surface was last filled: the damage of the frames shown in the
	// others since then, which it must be given before it is shown again.
	missed [C.VIVA_CPU_SURFACES]raster.Region
	// rects carries a surface's rectangles to the view without allocating.
	rects [raster.RegionRects]C.viva_cpu_rect
	// lost says the view's shown surface was emptied by the system and must be
	// shown again although the canvas did not change.
	lost bool
}

// newCPUWindow makes the CPU renderer of a window whose view has no Metal
// device, with the window's first content.
func newCPUWindow(view unsafe.Pointer, clear platform.Color, rectangles []render.Rectangle, labels []platform.TextLabel, scale float32, width, height int) (*cpuWindow, error) {
	sc, err := softscene.New(coreTextRasterizer{}, width, height, scale,
		scene.Color{Red: float32(clear.Red), Green: float32(clear.Green), Blue: float32(clear.Blue), Alpha: float32(clear.Alpha)},
		rectangles, labels)
	if err != nil {
		return nil, err
	}
	return &cpuWindow{scene: sc, needOverlay: true}, nil
}

// coreTextRasterizer gives the shared scene the glyphs CoreText draws, through
// the native label picture the Metal path also makes.
type coreTextRasterizer struct{}

func (coreTextRasterizer) Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool) ([]byte, bool, error) {
	if width < 1 || height < 1 || !(scale > 0) {
		return nil, false, fmt.Errorf("darwin: invalid label window %dx%d at %g", width, height, scale)
	}
	staging, err := makeNativeTextLabels([]platform.TextLabel{label})
	if err != nil {
		return nil, false, err
	}
	defer staging.free()
	if staging.count == 0 {
		return nil, false, nil
	}
	pixels := make([]byte, width*height*4)
	status := C.viva_label_bitmap(
		staging.labels(),
		C.double(scale),
		C.size_t(skip),
		C.size_t(width),
		C.size_t(height),
		(*C.uchar)(unsafe.Pointer(&pixels[0])),
	)
	switch status {
	case 0:
		// CoreText draws the glyphs in the label's own color, so the picture is
		// premultiplied BGRA and never per-channel coverage.
		return pixels, false, nil
	case 2:
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("darwin: label bitmap failed with status %d", status)
	}
}

func (coreTextRasterizer) Spans() []softscene.Span { return nil }

// geometry is the view's content size in device pixels and its scale.
func (c *cpuWindow) geometry(view unsafe.Pointer) (width, height int, scale float32, ok bool) {
	var logicalWidth, logicalHeight, viewScale C.double
	if C.viva_view_cpu_geometry(view, &logicalWidth, &logicalHeight, &viewScale) == 0 {
		return 0, 0, 0, false
	}
	if !(viewScale >= 1) || !(logicalWidth > 0) || !(logicalHeight > 0) {
		return 0, 0, 0, false
	}
	deviceWidth := int(math.Ceil(float64(logicalWidth) * float64(viewScale)))
	deviceHeight := int(math.Ceil(float64(logicalHeight) * float64(viewScale)))
	return deviceWidth, deviceHeight, float32(viewScale), deviceWidth > 0 && deviceHeight > 0
}

// apply takes a frame into the scene and reports whether the canvas changed.
func (c *cpuWindow) apply(frame Frame) (bool, error) {
	if frame.TextInput.Changed {
		c.needOverlay = true
	}
	return c.scene.Apply(frame)
}

func (c *cpuWindow) setClearColor(color platform.Color) {
	c.scene.Clear = scene.Color{Red: float32(color.Red), Green: float32(color.Green), Blue: float32(color.Blue), Alpha: float32(color.Alpha)}
	c.scene.DamageAll()
}

// present draws what changed and shows it: the view picks a surface the window
// server is done with, which is given what changed since it was last filled
// (all of the canvas when it is new or was emptied), and shows it. A frame
// whose content changed nothing still refreshes the editor's picture when it
// asks for one.
func (c *cpuWindow) present(view unsafe.Pointer) error {
	width, height, scale, ok := c.geometry(view)
	if !ok {
		return nil
	}
	if err := c.scene.SetScale(scale); err != nil {
		return err
	}
	if err := c.scene.Resize(width, height); err != nil {
		return err
	}
	if c.needOverlay {
		if err := c.refreshOverlay(view, scale); err != nil {
			return err
		}
	}
	damage := c.scene.Paint()
	for index := range c.missed {
		for _, box := range damage {
			c.missed[index].Add(box)
		}
	}
	if len(damage) == 0 && !c.lost {
		return nil
	}
	canvas := c.scene.Canvas
	if len(canvas.Pix) == 0 {
		return nil
	}
	var fresh C.int
	index := C.viva_view_cpu_acquire(view, C.size_t(canvas.Width), C.size_t(canvas.Height), &fresh)
	if index < 0 || int(index) >= len(c.missed) {
		// No surface could be made: every one keeps what it missed, and the next
		// frame tries again.
		return nil
	}
	missed := &c.missed[index]
	if fresh != 0 {
		missed.Set(canvas.Bounds())
	}
	missed.Limit(canvas.Bounds())
	count := 0
	for _, box := range missed.Rects() {
		c.rects[count] = C.viva_cpu_rect{x: C.size_t(box.Left), y: C.size_t(box.Top), width: C.size_t(box.Right - box.Left), height: C.size_t(box.Bottom - box.Top)}
		count++
	}
	if C.viva_view_cpu_present(view, index, (*C.uchar)(unsafe.Pointer(&canvas.Pix[0])), C.size_t(canvas.Stride),
		&c.rects[0], C.size_t(count), C.double(platform.IdleTrimDelay.Seconds())) != 0 {
		// The surface could not be written; the view fills it whole next time.
		return nil
	}
	missed.Reset()
	c.lost = false
	return nil
}

// surfaceLost shows the canvas again after the system emptied the surface the
// view showed while the window was occluded. The canvas is whole, so this is a
// copy and not a paint.
func (c *cpuWindow) surfaceLost(view unsafe.Pointer) error {
	c.lost = true
	return c.present(view)
}

// refreshOverlay takes the native editor's picture from the view and places it
// after the frame's content in its layer, or takes it away when no editor is
// shown. A caret blink and every text change ask for this without a frame.
func (c *cpuWindow) refreshOverlay(view unsafe.Pointer, scale float32) error {
	c.needOverlay = false
	var pixels *C.uchar
	var pixelWidth, pixelHeight C.size_t
	if C.viva_view_text_input_bitmap(view, C.double(scale), &pixels, &pixelWidth, &pixelHeight) != 0 || pixels == nil {
		c.scene.SetOverlay(raster.Label{}, false)
		return nil
	}
	defer C.free(unsafe.Pointer(pixels))
	var x, y, width, height C.double
	var layer C.int
	if C.viva_view_text_input_frame(view, &x, &y, &width, &height, &layer) == 0 {
		c.scene.SetOverlay(raster.Label{}, false)
		return nil
	}
	if pixelWidth < 1 || pixelHeight < 1 || uint64(pixelWidth)*uint64(pixelHeight) > uint64(math.MaxInt)/4 {
		c.scene.SetOverlay(raster.Label{}, false)
		return nil
	}
	size := int(pixelWidth) * int(pixelHeight) * 4
	if cap(c.overlayPixels) < size {
		c.overlayPixels = make([]byte, size)
	}
	c.overlayPixels = c.overlayPixels[:size]
	copy(c.overlayPixels, unsafe.Slice((*byte)(unsafe.Pointer(pixels)), size))
	c.scene.SetOverlay(raster.Label{
		Pix:          c.overlayPixels,
		Stride:       int(pixelWidth) * 4,
		Width:        int(pixelWidth),
		Height:       int(pixelHeight),
		X:            platform.DevicePosition(float32(x), 0, scale),
		Y:            platform.DevicePosition(float32(y), 0, scale),
		Layer:        uint16(layer),
		ShapesBefore: math.MaxUint32,
	}, true)
	return nil
}

// overlayChanged repaints the editor's picture after the view redrew it outside
// a frame: a caret blink or a text change.
func (c *cpuWindow) overlayChanged(view unsafe.Pointer) error {
	width, _, scale, ok := c.geometry(view)
	if !ok || width < 1 {
		return nil
	}
	if err := c.refreshOverlay(view, scale); err != nil {
		return err
	}
	return c.present(view)
}

// close releases the scene and the overlay's pixels.
func (c *cpuWindow) close() {
	c.scene.Close()
	c.overlayPixels = nil
}
