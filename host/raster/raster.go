// Package raster provides Viva's pure-Go CPU offscreen scene renderer for
// external hosts and headless tests. Importing it is opt-in so applications
// and hosts that do not need CPU offscreen rendering do not link
// internal/raster.
package raster

import (
	"fmt"
	"image"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/host"
	"github.com/vivaui/viva/internal/platform"
	internalraster "github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// LabelRasterizer draws a label into width by height device pixels at scale.
// It returns tightly packed, premultiplied BGRA pixels, top row first. The
// returned buffer belongs to the offscreen renderer and must not be reused.
type LabelRasterizer func(label host.TextLabel, scale float32, width, height int) (bgra []byte, err error)

// New creates a pure-Go scene renderer. Dimensions are logical pixels; scale
// must be in [1, 64], with at most 16384 device pixels per axis. A nil
// rasterize omits text but still draws shapes, bitmaps and native-view holes.
// The renderer is not safe for concurrent use.
func New(config host.OffscreenConfig, rasterize LabelRasterizer) (host.Offscreen, error) {
	const limit = 16384
	if config.Width < 1 || config.Height < 1 || config.Width > limit || config.Height > limit ||
		math.IsNaN(config.Scale) || config.Scale < 1 || config.Scale > 64 {
		return nil, fmt.Errorf("host/raster: invalid offscreen size %dx%d at %gx", config.Width, config.Height, config.Scale)
	}
	width := int(math.Ceil(float64(config.Width) * config.Scale))
	height := int(math.Ceil(float64(config.Height) * config.Scale))
	if width > limit || height > limit {
		return nil, fmt.Errorf("host/raster: offscreen size %dx%d at %gx is beyond %d device pixels", config.Width, config.Height, config.Scale, limit)
	}
	return &offscreen{
		canvas:    internalraster.NewCanvas(width, height),
		scale:     float32(config.Scale),
		clear:     scene.Color{Red: float32(config.ClearColor.Red), Green: float32(config.ClearColor.Green), Blue: float32(config.ClearColor.Blue), Alpha: float32(config.ClearColor.Alpha)},
		opaque:    config.ClearColor.Alpha >= 1,
		rasterize: rasterize,
	}, nil
}

type offscreen struct {
	canvas    *internalraster.Canvas
	raster    internalraster.Rasterizer
	scale     float32
	clear     scene.Color
	opaque    bool
	rasterize LabelRasterizer
	rects     []render.Rectangle
	labels    []internalraster.Label
	editor    internalraster.Label
	holes     []internalraster.Hole
}

func (o *offscreen) Set(frame host.Frame) error {
	if o.canvas == nil {
		return fmt.Errorf("host/raster: offscreen renderer is closed")
	}
	o.rects = append(o.rects[:0], frame.Rectangles...)
	clear(o.labels)
	o.labels = o.labels[:0]
	for index, label := range frame.TextLabels {
		prepared, ok, err := o.prepareLabel(label)
		if err != nil {
			return fmt.Errorf("host/raster: label %d: %w", index, err)
		}
		if ok {
			o.labels = append(o.labels, prepared)
		}
	}
	if frame.TextInput.Changed {
		o.editor = internalraster.Label{}
		input := frame.TextInput.Input
		if input != nil && !input.HideNativeOverlays && input.State.Value != "" && input.Width > 0 && input.Height > 0 && o.rasterize != nil {
			value := input.State.Value
			if input.Secure {
				value = strings.Repeat("•", utf8.RuneCountInString(value))
			}
			label := host.TextLabel{
				Value: value, X: input.X, Y: input.Y, Width: input.Width, Height: input.Height,
				FontSize: input.FontSize, Weight: 400, Layer: input.Layer, ShapesBefore: math.MaxUint32,
				Mono: input.Terminal || input.MonoFace != 0, MonoFace: input.MonoFace, Color: input.Color,
				Clipped: true, Clip: gfx.Rect{X: input.X, Y: input.Y, Width: input.Width, Height: input.Height},
			}
			prepared, ok, err := o.prepareLabel(label)
			if err != nil {
				return fmt.Errorf("host/raster: text input: %w", err)
			}
			if ok {
				o.editor = prepared
			}
		}
	}
	if o.editor.Width > 0 {
		o.labels = append(o.labels, o.editor)
	}
	if frame.NativeViews != nil {
		o.holes = o.holes[:0]
		for _, view := range frame.NativeViews {
			if view.Bounds.Width <= 0 || view.Bounds.Height <= 0 {
				continue
			}
			if box, visible := render.ScissorOf(scene.Rect(view.Bounds), o.scale, o.canvas.Width, o.canvas.Height); visible {
				o.holes = append(o.holes, internalraster.Hole{Box: box, Layer: view.Layer})
			}
		}
	}
	return nil
}

func (o *offscreen) prepareLabel(label host.TextLabel) (internalraster.Label, bool, error) {
	if label.Width <= 0 || label.Height <= 0 || (label.Value == "" && len(label.Bitmap) == 0) {
		return internalraster.Label{}, false, nil
	}
	scale := o.scale
	x, y := platform.DevicePosition(label.X, label.OriginX, scale), platform.DevicePosition(label.Y, label.OriginY, scale)
	var pixels []byte
	var width, height int
	var destWidth, destHeight int
	isBitmap := len(label.Bitmap) > 0
	if isBitmap {
		width, height = label.BitmapWidth, label.BitmapHeight
		stride := label.BitmapStride
		// Validate without overflowing on malformed dimensions or strides.
		if width <= 0 || height <= 0 || width > len(label.Bitmap)/4 || stride < width*4 ||
			height-1 > (len(label.Bitmap)-width*4)/stride {
			return internalraster.Label{}, false, fmt.Errorf("invalid bitmap dimensions or stride")
		}
		shownWidth, shownHeight := platform.DeviceExtent(label.X, label.Width, scale), platform.DeviceExtent(label.Y, label.Height, scale)
		if shownWidth <= 0 || shownHeight <= 0 {
			return internalraster.Label{}, false, nil
		}
		if shownWidth <= width && shownHeight <= height && (shownWidth < width || shownHeight < height) {
			pixels = platform.ResampleBGRA(label.Bitmap, stride, width, height, shownWidth, shownHeight)
			width, height = shownWidth, shownHeight
		} else {
			// Copy even tightly packed bitmaps: frames are borrowed until Set returns.
			pixels = make([]byte, width*height*4)
			for row := range height {
				copy(pixels[row*width*4:(row+1)*width*4], label.Bitmap[row*stride:row*stride+width*4])
			}
		}
		destWidth, destHeight = shownWidth, shownHeight
		x, y = platform.DevicePosition(label.X, 0, scale), platform.DevicePosition(label.Y, 0, scale)
	} else {
		if o.rasterize == nil {
			return internalraster.Label{}, false, nil
		}
		width = int(math.Ceil(float64(label.Width * scale)))
		height = int(math.Ceil(float64(label.Height * scale)))
		var err error
		pixels, err = o.rasterize(label, scale, width, height)
		if err != nil {
			return internalraster.Label{}, false, err
		}
		destWidth, destHeight = width, height
	}
	prepared := internalraster.Label{
		Pix:          pixels,
		Stride:       width * 4,
		Width:        destWidth,
		Height:       destHeight,
		X:            x,
		Y:            y,
		Layer:        label.Layer,
		ShapesBefore: label.ShapesBefore,
		Image:        isBitmap,
		Radius:       label.ImageRadius,
		Fade:         label.ImageFade,
	}
	if isBitmap && (destWidth != width || destHeight != height) {
		prepared.SourceWidth, prepared.SourceHeight = width, height
	}
	if label.Clipped {
		left := max(int(math.Floor(float64(label.Clip.X*scale))), 0)
		top := max(int(math.Floor(float64(label.Clip.Y*scale))), 0)
		right := min(int(math.Ceil(float64((label.Clip.X+label.Clip.Width)*scale))), o.canvas.Width)
		bottom := min(int(math.Ceil(float64((label.Clip.Y+label.Clip.Height)*scale))), o.canvas.Height)
		if right <= left || bottom <= top {
			return internalraster.Label{}, false, nil
		}
		prepared.Clipped, prepared.Clip = true, render.Scissor{Left: left, Top: top, Right: right, Bottom: bottom}
	}
	return prepared, true, nil
}

func (o *offscreen) Image() (*image.RGBA, error) {
	if o.canvas == nil {
		return nil, fmt.Errorf("host/raster: offscreen renderer is closed")
	}
	o.raster.Draw(o.canvas, internalraster.Params{Scale: o.scale, Clear: o.clear, Holes: o.holes}, o.rects, o.labels)
	canvas := o.canvas
	picture := image.NewRGBA(image.Rect(0, 0, canvas.Width, canvas.Height))
	for y := range canvas.Height {
		source := canvas.Pix[y*canvas.Stride : y*canvas.Stride+canvas.Width*4]
		target := picture.Pix[y*picture.Stride : y*picture.Stride+canvas.Width*4]
		for i := 0; i < len(source); i += 4 {
			target[i], target[i+1], target[i+2], target[i+3] = source[i+2], source[i+1], source[i], source[i+3]
			if o.opaque {
				target[i+3] = 255
			}
		}
	}
	return picture, nil
}

func (o *offscreen) Close() {
	*o = offscreen{}
}
