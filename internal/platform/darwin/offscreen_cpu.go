//go:build darwin && vivahead && !ios

package darwin

/*
#include <stdlib.h>
#include "native.h"
*/
import "C"

import (
	"fmt"
	"math"
	"unicode/utf16"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/internal/softscene"
	"github.com/vivaui/viva/text"
)

// CPUOffscreen is Offscreen without a Metal device: the scene is drawn by the
// CPU rasterizer (internal/raster) and the glyphs are CoreText's, so a
// screenshot can be taken on a machine with no graphics driver, and the CPU
// pipelines can be exercised on any machine with VIVA_SOFTWARE_RENDERING=1. It
// is not safe for concurrent use.
type CPUOffscreen struct {
	scene *softscene.Scene
	scale float32
}

// NewCPUOffscreen is NewOffscreen for the CPU: a width x height scene in
// logical pixels, drawn at scale device pixels per logical pixel and cleared to
// clear before each render.
func NewCPUOffscreen(width, height int, scale float64, clear Color) (*CPUOffscreen, error) {
	if width < 1 || height < 1 || math.IsNaN(scale) || scale < 1 || scale > maxOffscreenScale ||
		width > platform.MaxOffscreenSize || height > platform.MaxOffscreenSize {
		return nil, fmt.Errorf("darwin: invalid offscreen size %dx%d at %gx", width, height, scale)
	}
	deviceWidth := int(math.Ceil(float64(width) * scale))
	deviceHeight := int(math.Ceil(float64(height) * scale))
	if deviceWidth > platform.MaxOffscreenSize || deviceHeight > platform.MaxOffscreenSize {
		return nil, fmt.Errorf("darwin: offscreen size %dx%d at %gx is beyond %d device pixels", width, height, scale, platform.MaxOffscreenSize)
	}
	sc, err := softscene.New(coreTextRasterizer{}, deviceWidth, deviceHeight, float32(scale),
		scene.Color{Red: float32(clear.Red), Green: float32(clear.Green), Blue: float32(clear.Blue), Alpha: float32(clear.Alpha)},
		nil, nil)
	if err != nil {
		return nil, err
	}
	return &CPUOffscreen{scene: sc, scale: float32(scale)}, nil
}

// maxOffscreenScale matches the Metal offscreen renderer's limit.
const maxOffscreenScale = 4

// Set replaces the scene: rectangle and triangle instances in paint order,
// text labels, and the native text editor's picture (nil for none).
func (offscreen *CPUOffscreen) Set(rectangles []render.Rectangle, labels []TextLabel, input *TextInput) error {
	if err := offscreen.scene.Set(rectangles, labels); err != nil {
		return err
	}
	if input == nil {
		offscreen.scene.SetOverlay(raster.Label{}, false)
		return nil
	}
	if err := validateTextInput(input); err != nil {
		return err
	}
	label, ok, err := offscreen.inputOverlay(input)
	if err != nil {
		return err
	}
	offscreen.scene.SetOverlay(label, ok)
	return nil
}

// inputOverlay asks CoreText for the editor's picture, as the window's view
// does for its own editor.
func (offscreen *CPUOffscreen) inputOverlay(input *TextInput) (raster.Label, bool, error) {
	value := input.State.Value
	if input.Secure {
		value = repeatBullets(value)
	}
	var bytes *C.uchar
	data := []byte(value)
	if len(data) > 0 {
		bytes = (*C.uchar)(unsafe.Pointer(&data[0]))
	}
	start, end := text.UTF16Offset(value, input.State.Selection.Start), text.UTF16Offset(value, input.State.Selection.End)
	markedStart, markedEnd := text.UTF16Offset(value, input.State.Composition.Start), text.UTF16Offset(value, input.State.Composition.End)
	alignment := int(input.Alignment)
	if input.Placed || input.Terminal {
		// A placed field draws its own caret and the terminal its own grid.
		alignment = 0
	}
	var pixels *C.uchar
	var pixelWidth, pixelHeight C.size_t
	status := C.viva_text_input_bitmap_c(
		C.double(offscreen.scale), bytes, C.size_t(len(data)),
		C.double(input.FontSize), C.double(input.Weight),
		C.double(input.Color.Red), C.double(input.Color.Green), C.double(input.Color.Blue), C.double(input.Color.Alpha),
		C.double(input.Width), C.double(input.Height),
		C.size_t(start), C.size_t(end-start), C.size_t(markedStart), C.size_t(markedEnd-markedStart),
		C.int(boolInt(input.State.Composing)), C.int(1), C.int(boolInt(input.Terminal)),
		C.int(boolInt(input.HideNativeOverlays)), C.int(input.MonoFace), C.int(input.Face),
		C.double(input.CellWidth), C.double(input.Baseline), C.int(alignment),
		&pixels, &pixelWidth, &pixelHeight,
	)
	if status != 0 || pixels == nil {
		if status == 0 || status == 2 {
			return raster.Label{}, false, nil
		}
		return raster.Label{}, false, fmt.Errorf("darwin: offscreen editor rasterization failed with status %d", status)
	}
	defer C.free(unsafe.Pointer(pixels))
	if pixelWidth < 1 || pixelHeight < 1 || uint64(pixelWidth)*uint64(pixelHeight) > uint64(math.MaxInt)/4 {
		return raster.Label{}, false, nil
	}
	size := int(pixelWidth) * int(pixelHeight) * 4
	picture := make([]byte, size)
	copy(picture, unsafe.Slice((*byte)(unsafe.Pointer(pixels)), size))
	return raster.Label{
		Pix:          picture,
		Stride:       int(pixelWidth) * 4,
		Width:        int(pixelWidth),
		Height:       int(pixelHeight),
		X:            platform.DevicePosition(input.X, 0, offscreen.scale),
		Y:            platform.DevicePosition(input.Y, 0, offscreen.scale),
		Layer:        input.Layer,
		ShapesBefore: math.MaxUint32,
	}, true, nil
}

// repeatBullets is the masked form of a password field's text: one bullet per
// UTF-16 unit, so every range still lines up with the model.
func repeatBullets(value string) string {
	units := utf16.Encode([]rune(value))
	bullets := make([]rune, len(units))
	for index := range bullets {
		bullets[index] = '•'
	}
	return string(bullets)
}

// Render draws the scene and returns its pixels as premultiplied BGRA, top row
// first, with their dimensions in device pixels.
func (offscreen *CPUOffscreen) Render() (pixels []byte, width, height int, err error) {
	offscreen.scene.Paint()
	canvas := offscreen.scene.Canvas
	pixels = make([]byte, len(canvas.Pix))
	copy(pixels, canvas.Pix)
	return pixels, canvas.Width, canvas.Height, nil
}

// Close releases the pictures.
func (offscreen *CPUOffscreen) Close() {
	if offscreen.scene != nil {
		offscreen.scene.Close()
		offscreen.scene = nil
	}
}
