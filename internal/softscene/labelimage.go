package softscene

import (
	"math"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// labelImage is a label's picture at one scale, premultiplied BGRA with no
// padding between rows, unless lcd: then it is per-channel coverage with the
// luminance in alpha, and spans are the column ranges of a fixed-pitch line that
// are text of one color.
type labelImage struct {
	pixels        []byte
	width, height int
	// skip is the device column of a text label the picture starts at: a line
	// wider than a texture holds, wide, is drawn from the window of it the canvas
	// shows (textWindow). It is 0 for every other label.
	skip  int
	wide  bool
	lcd   bool
	spans []raster.Span
	// resampled marks pixels as ResampleBGRA's own output, which a later
	// redraw of the same label at the same size may overwrite and reuse, as
	// the scene never aliases it with the bitmap it came from.
	resampled bool
}

// textWindow is the part of a text label drawn into its picture at scale on a
// canvas canvasWidth device pixels wide: the device columns from skip to
// skip+width of the label, height high. A label one texture holds is drawn
// whole. A wider one, wide, is drawn from the columns of it the canvas and its
// clip show, keeping have, the picture it has, while that still holds them
// (platform.WideTextLabelWindow). ok is false when nothing is drawn: none of a
// wide line can be seen, or no texture holds the label.
func textWindow(l platform.TextLabel, scale float32, canvasWidth int, have labelImage) (skip, width, height int, wide, ok bool) {
	full := int(math.Ceil(float64(l.Width * scale)))
	height = int(math.Ceil(float64(l.Height * scale)))
	haveSkip, haveWidth := 0, 0
	if have.wide {
		haveSkip, haveWidth = have.skip, have.width
	}
	skip, width, wide, ok = platform.WideTextLabelWindow(l, scale, full, height, canvasWidth, haveSkip, haveWidth)
	return skip, width, height, wide, ok && platform.LabelTextureFits(width, height)
}

// rasterizeLabel draws a label's text, or resamples its image to the device
// pixels it covers. ok is false when it draws nothing. The picture does not
// depend on where the label is, except that an image smaller than its bitmap
// does, through the fraction of a pixel it starts at, and a line wider than a
// texture holds is drawn from the window of it a canvas canvasWidth device
// pixels wide shows, kept from have, the picture the label has (textWindow).
// With allowLCD, and the desktop asking for subpixel antialiasing, text comes
// back as per-channel coverage for the rasterizer to tint.
func rasterizeLabel(text Rasterizer, l platform.TextLabel, scale float32, canvasWidth int, have labelImage, allowLCD bool, shift *labelShift) (image labelImage, ok bool, err error) {
	if l.Width <= 0 || l.Height <= 0 || (l.Value == "" && len(l.Bitmap) == 0) {
		return labelImage{}, false, nil
	}
	if len(l.Bitmap) > 0 {
		width, height := l.BitmapWidth, l.BitmapHeight
		shownWidth, shownHeight := platform.DeviceExtent(l.X, l.Width, scale), platform.DeviceExtent(l.Y, l.Height, scale)
		switch {
		case shownWidth <= 0 || shownHeight <= 0:
			return labelImage{}, false, nil
		case shownWidth <= width && shownHeight <= height && (shownWidth < width || shownHeight < height):
			var reuse []byte
			if have.resampled && have.width == shownWidth && have.height == shownHeight {
				reuse = have.pixels
			}
			pixels := platform.ResampleBGRAInto(reuse, l.Bitmap, l.BitmapStride, width, height, shownWidth, shownHeight)
			return labelImage{pixels: pixels, width: shownWidth, height: shownHeight, resampled: true}, true, nil
		}
		return labelImage{pixels: platform.TightBitmap(l.Bitmap, width, height, l.BitmapStride), width: width, height: height}, true, nil
	}
	scale = platform.LabelRasterScale(&l, scale)
	skip, width, height, wide, shown := textWindow(l, scale, canvasWidth, have)
	if !shown {
		return labelImage{}, false, nil
	}
	pixels, lcd, err := text.Rasterize(l, scale, skip, width, height, allowLCD && !l.HasQuad, shift.buffer(width*height*4))
	if err != nil {
		return labelImage{}, false, err
	}
	image = labelImage{pixels: pixels, width: width, height: height, skip: skip, wide: wide, lcd: lcd}
	if lcd {
		spans := text.Spans()
		if len(spans) > 0 {
			image.spans = make([]raster.Span, len(spans))
			for index, span := range spans {
				image.spans[index] = raster.Span{
					From: span.Left, To: span.Right,
					Color: scene.Color{Red: span.Color[0], Green: span.Color[1], Blue: span.Color[2], Alpha: span.Color[3]},
				}
			}
		}
	}
	return image, true, nil
}

// PrepareLabel turns one text label (or image) into the picture the rasterizer
// composites, placed on the device pixel grid the way the GPU backends place it:
// the picture's top left is a whole device pixel (platform.DevicePosition), a
// clip takes every device pixel it touches. ok is false when the label draws
// nothing.
func PrepareLabel(text Rasterizer, l platform.TextLabel, scale float32, canvasWidth, canvasHeight int, allowLCD bool) (label raster.Label, ok bool, err error) {
	image, ok, err := rasterizeLabel(text, l, scale, canvasWidth, labelImage{}, allowLCD, nil)
	if err != nil || !ok {
		return raster.Label{}, false, err
	}
	label, ok = placeLabel(l, scale, image, canvasWidth, canvasHeight)
	return label, ok, nil
}

// placeLabel puts a label's picture on the canvas: its top left on a whole
// device pixel and its clip, if a canvas clip cuts it, on the device pixels the
// clip touches. ok is false when the clip leaves nothing.
func placeLabel(l platform.TextLabel, scale float32, image labelImage, canvasWidth, canvasHeight int) (label raster.Label, ok bool) {
	x, y := platform.DevicePosition(l.X, l.OriginX, scale)+image.skip, platform.DevicePosition(l.Y, l.OriginY, scale)
	if len(l.Bitmap) > 0 {
		x, y = platform.DevicePosition(l.X, 0, scale), platform.DevicePosition(l.Y, 0, scale)
	}
	label = raster.Label{Pix: image.pixels, Stride: image.width * 4, Width: image.width, Height: image.height, X: x, Y: y, Layer: l.Layer,
		Image: len(l.Bitmap) > 0, Radius: l.ImageRadius, Fade: l.ImageFade,
		ImageTint:    scene.Color{Red: l.ImageTint.Red, Green: l.ImageTint.Green, Blue: l.ImageTint.Blue, Alpha: l.ImageTint.Alpha},
		HasImageTint: l.HasImageTint,
		ShapesBefore: l.ShapesBefore, LCD: image.lcd, Spans: image.spans,
		Color: scene.Color{Red: float32(l.Color.Red), Green: float32(l.Color.Green), Blue: float32(l.Color.Blue), Alpha: float32(l.Color.Alpha)}}
	if len(l.Bitmap) > 0 && !l.HasQuad {
		label.Width, label.Height = platform.DeviceExtent(l.X, l.Width, scale), platform.DeviceExtent(l.Y, l.Height, scale)
		if label.Width != image.width || label.Height != image.height {
			label.SourceWidth, label.SourceHeight = image.width, image.height
		}
	}
	if l.HasQuad {
		label.HasQuad = true
		label.Radius = 0
		label.LCD = false
		label.Spans = nil
		label.SourceWidth, label.SourceHeight = image.width, image.height
		minX, maxX := l.Quad[0].X, l.Quad[0].X
		minY, maxY := l.Quad[0].Y, l.Quad[0].Y
		for i := range 4 {
			point := l.Quad[i]
			tint := l.Tint[i]
			label.Quad[i] = scene.Point{X: point.X, Y: point.Y}
			label.Tint[i] = scene.Color{Red: float32(tint.Red), Green: float32(tint.Green), Blue: float32(tint.Blue), Alpha: float32(tint.Alpha)}
			minX = min(minX, point.X)
			maxX = max(maxX, point.X)
			minY = min(minY, point.Y)
			maxY = max(maxY, point.Y)
		}
		left := max(int(math.Floor(float64(minX*scale))), 0)
		top := max(int(math.Floor(float64(minY*scale))), 0)
		right := min(int(math.Ceil(float64(maxX*scale))), canvasWidth)
		bottom := min(int(math.Ceil(float64(maxY*scale))), canvasHeight)
		if right <= left || bottom <= top {
			return raster.Label{}, false
		}
		label.X, label.Y = left, top
		label.Width, label.Height = right-left, bottom-top
	}
	if l.Clipped {
		left := max(int(math.Floor(float64(l.Clip.X*scale))), 0)
		top := max(int(math.Floor(float64(l.Clip.Y*scale))), 0)
		right := min(int(math.Ceil(float64((l.Clip.X+l.Clip.Width)*scale))), canvasWidth)
		bottom := min(int(math.Ceil(float64((l.Clip.Y+l.Clip.Height)*scale))), canvasHeight)
		if l.HasQuad {
			left = max(left, label.X)
			top = max(top, label.Y)
			right = min(right, label.X+label.Width)
			bottom = min(bottom, label.Y+label.Height)
		}
		if right <= left || bottom <= top {
			return raster.Label{}, false
		}
		label.Clipped, label.Clip = true, render.Scissor{Left: left, Top: top, Right: right, Bottom: bottom}
	}
	return label, true
}
