// Package image is the opt-in page control for an image of package
// components. A page declares an image with the caller's decoded bitmap and a
// viewport, then chooses how the image is scaled:
//
//	picture := image.New()
//	...
//	picture.Reset().Bitmap(m.bitmap).Fit()
//	image.View("Fit preview", picture).FillWidth().Height(220)
//
//	picture.Reset().Bitmap(m.bitmap).Actual()
//	image.View("Actual pixels", picture).Size(160, 100)
//
//	picture.Reset().Bitmap(m.bitmap).Zoom(m.zoom).Pan(m.pan)
//	image.View("Zoom and pan", picture).FillWidth().Height(220)
//
// The caller owns the decoded pixels, their lifetime and the viewport size; the
// wrapper owns the control's handlers and draw function. File decoding, byte
// and pixel limits and document lifetime remain the application's. There is no
// hidden loading or animation: the bitmap is painted where the caller put it.
//
// Fit is the default and shows the whole image inside the viewport. Actual
// shows one bitmap pixel per device pixel, independent of the display scale.
// Zoom sets an explicit scale; Pan moves the scaled image inside the viewport.
// The component clamps Pan so it never exposes empty space.
//
// Pointer, Key and Scroll are the caller's interaction callbacks. The wrapper
// routes the events aimed at the view to them, so a page can drag to pan or
// handle the wheel to zoom without reproducing the control's input plumbing.
// Drag pans with a primary-button drag and Wheel zooms around the pointer,
// keeping the bitmap point under it in place; assign them to Pointer and Scroll
// or call them from handlers the application routes itself. ZoomAt, ZoomBy and
// PanBy expose the same clamped geometry for buttons and other controls.
// Clicked reports a click after View, like the component views do.
//
// It is a separate package so an application that does not import it pays
// nothing for it. Keep a State in the model beside its bitmap: its handlers
// and draw function are made once, so a warm paint allocates nothing. Do not
// copy one after it has been painted.
//
// The package shares its name with the standard library's image package; a
// file that imports both aliases one of them.
package image

import (
	"math"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	// wheelZoomRate is the zoom factor for one logical pixel of wheel travel: a
	// desktop notch moves about forty-eight pixels, while a precise trackpad
	// moves continuously.
	wheelZoomRate = 1.0015
	// wheelZoomStep caps one wheel event's travel so a fast flick does not jump
	// the whole zoom range at once.
	wheelZoomStep = 120
	// maxDeviceZoom caps one bitmap pixel at thirty-two device pixels.
	maxDeviceZoom = 32
	// fitZoomOut is how far below the fitted view a zoom may go: one quarter.
	fitZoomOut = 4
)

// State is one image's caller-owned values and page control. Configure it with
// the chainable methods, then view it. A new State fits its bitmap; the zero
// value paints nothing.
type State struct {
	bitmap gfx.Bitmap
	zoom   float32
	pan    gfx.Point

	// bounds and pixelScale are the viewport painted last, which the zoom and
	// pan methods use to keep a point in place and clamp the picture.
	bounds     gfx.Rect
	pixelScale float32
	dragging   bool
	dragAt     gfx.Point
	dragID     int32

	// Pointer receives the presses, moves and releases over the view, such as a
	// drag that pans the image. A nil callback leaves them to the page.
	Pointer func(gfx.PointerEvent) gfx.EventResult
	// Key receives the keys pressed while the view has the focus.
	Key func(gfx.KeyEvent) gfx.EventResult
	// Scroll receives the wheel over the view, such as a zoom gesture. A nil
	// callback leaves the wheel to the page.
	Scroll func(gfx.ScrollEvent) gfx.EventResult

	handlers ui.Handlers
	drawFn   func(*ui.DrawContext)
	prepared bool
	id       gfx.ID
	clicked  gfx.ID
	hadClick bool
}

// New returns an empty image view that fits its bitmap in the viewport.
func New() *State { return new(State) }

// Reset clears the bitmap, zoom and pan, returning the image to fit. The
// interaction callbacks are kept, so a page that reconfigures the view every
// paint does not lose its input wiring.
func (i *State) Reset() *State {
	i.bitmap = gfx.Bitmap{}
	i.zoom = 0
	i.pan = gfx.Point{}
	i.dragging = false
	i.id = gfx.ID{}
	i.clicked = gfx.ID{}
	i.hadClick = false
	return i
}

// Bitmap is the caller-decoded, immutable picture painted in the viewport.
// The caller owns Pix and must keep it unchanged while a canvas can retain it.
func (i *State) Bitmap(bitmap gfx.Bitmap) *State { i.bitmap = bitmap; return i }

// Fit shows the whole image inside the viewport, centered and with its original
// proportions. It is the default and clears any explicit zoom and pan.
func (i *State) Fit() *State {
	i.zoom = 0
	i.pan = gfx.Point{}
	return i
}

// Actual shows one bitmap pixel per device pixel, independent of the display
// scale, like the component's Zoom 1. It keeps the current pan.
func (i *State) Actual() *State { i.zoom = 1; return i }

// Zoom sets an explicit scale. A zoom of one is Actual; zero or less fits the
// viewport. It keeps the current pan.
func (i *State) Zoom(zoom float32) *State {
	if zoom < 0 {
		zoom = 0
	}
	i.zoom = zoom
	return i
}

// Pan offsets the scaled image inside the viewport. The component clamps it so
// the viewport is never left with empty space beside an oversized image.
func (i *State) Pan(pan gfx.Point) *State { i.pan = pan; return i }

// ZoomAt scales the picture by factor around anchor, a point in window logical
// pixels, keeping the bitmap point under anchor in place. The zoom stays
// between a quarter of the fitted size (or actual size, for a small picture)
// and thirty-two device pixels per bitmap pixel. It uses the viewport painted
// last, so it does nothing before the first paint.
func (i *State) ZoomAt(anchor gfx.Point, factor float32) *State {
	if i == nil || !(factor > 0) || math.IsInf(float64(factor), 1) || !i.ready() {
		return i
	}
	bounds, scale := i.bounds, i.scale()
	width, height := i.scaledSize(scale)
	pan := clampPan(i.pan, width, height, bounds)
	ax, ay := clamp(anchor.X, bounds.X, bounds.X+bounds.Width), clamp(anchor.Y, bounds.Y, bounds.Y+bounds.Height)
	left := bounds.X + (bounds.Width-width)/2 + pan.X
	top := bounds.Y + (bounds.Height-height)/2 + pan.Y
	bitmapX, bitmapY := (ax-left)/scale, (ay-top)/scale

	fit := i.fitZoom()
	fitted := i.zoom
	if fitted <= 0 {
		fitted = fit
	}
	next := clamp(fitted*factor, min(float32(1), fit/fitZoomOut), max(float32(maxDeviceZoom), fit))
	if next <= 0 {
		return i
	}
	nextScale := next / i.pixelScale
	nextWidth, nextHeight := i.scaledSize(nextScale)
	nextLeft := ax - bitmapX*nextScale
	nextTop := ay - bitmapY*nextScale
	i.zoom = next
	i.pan = clampPan(gfx.Point{
		X: nextLeft - (bounds.X + (bounds.Width-nextWidth)/2),
		Y: nextTop - (bounds.Y + (bounds.Height-nextHeight)/2),
	}, nextWidth, nextHeight, bounds)
	return i
}

// ZoomBy scales the picture around the viewport's center, keeping the point in
// the middle in place. It uses the viewport painted last.
func (i *State) ZoomBy(factor float32) *State {
	if i == nil || !i.ready() {
		return i
	}
	return i.ZoomAt(gfx.Point{X: i.bounds.X + i.bounds.Width/2, Y: i.bounds.Y + i.bounds.Height/2}, factor)
}

// PanBy moves the picture by delta logical pixels and clamps it like Pan, so a
// drag past the edge does not build up.
func (i *State) PanBy(delta gfx.Point) *State {
	if i == nil || !i.ready() {
		return i
	}
	scale := i.scale()
	width, height := i.scaledSize(scale)
	pan := clampPan(i.pan, width, height, i.bounds)
	pan.X += delta.X
	pan.Y += delta.Y
	i.pan = clampPan(pan, width, height, i.bounds)
	return i
}

// Drag pans the picture with a primary-button drag inside the painted
// viewport. Give it to Pointer or call it with the events the application
// routes to the view; presses outside the view and other buttons are left for
// the page. Releasing, or losing the press, ends the drag.
func (i *State) Drag(event gfx.PointerEvent) gfx.EventResult {
	if i == nil || !i.ready() {
		return gfx.EventResult{}
	}
	switch event.Kind {
	case gfx.PointerDown:
		if (event.Button != gfx.PointerButtonPrimary && event.Button != gfx.PointerButtonNone) ||
			!i.contains(event.X, event.Y) {
			return gfx.EventResult{}
		}
		i.dragging = true
		i.dragID = event.PointerID
		i.dragAt = gfx.Point{X: event.X, Y: event.Y}
		return gfx.EventResult{Handled: true}
	case gfx.PointerMove:
		if !i.dragging || event.PointerID != i.dragID {
			return gfx.EventResult{}
		}
		delta := gfx.Point{X: event.X - i.dragAt.X, Y: event.Y - i.dragAt.Y}
		i.dragAt = gfx.Point{X: event.X, Y: event.Y}
		if delta.X == 0 && delta.Y == 0 {
			return gfx.EventResult{Handled: true}
		}
		i.PanBy(delta)
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerUp:
		if !i.dragging || event.PointerID != i.dragID {
			return gfx.EventResult{}
		}
		i.dragging = false
		return gfx.EventResult{Handled: true}
	case gfx.PointerExit:
		if i.dragging && !event.Captured && event.PointerID == i.dragID {
			i.dragging = false
		}
	}
	return gfx.EventResult{}
}

// Wheel zooms around the pointer by the wheel's travel: a mouse notch moves
// several percent and a precise trackpad moves continuously. It uses the
// viewport painted last and leaves wheel events outside the view to the page.
func (i *State) Wheel(event gfx.ScrollEvent) gfx.EventResult {
	if i == nil || !i.ready() || event.DeltaY == 0 || !i.contains(event.X, event.Y) {
		return gfx.EventResult{}
	}
	delta := clamp(event.StepY(1), -wheelZoomStep, wheelZoomStep)
	factor := float32(math.Pow(wheelZoomRate, -float64(delta)))
	beforeZoom, beforePan := i.zoom, i.pan
	i.ZoomAt(gfx.Point{X: event.X, Y: event.Y}, factor)
	return gfx.EventResult{Handled: true, Repaint: i.zoom != beforeZoom || i.pan != beforePan}
}

// View declares the image. label names it for assistive technology. The caller
// must give the box its viewport dimensions: Size, FillWidth with Height, or
// the layout of the page around it.
func View(label string, image *State) ui.Box {
	if image == nil {
		panic("image: View needs its State")
	}
	image.prepare()
	return ui.Control(label, &image.handlers).Draw(image.drawFn)
}

// Clicked reports whether the paint just made delivered a click on the view. It
// is false in ordinary paints. Ask it after View.
func (i *State) Clicked() bool {
	return i.hadClick && !i.id.IsZero() && i.clicked == i.id
}

func (i *State) prepare() {
	if i.prepared {
		return
	}
	i.prepared = true
	i.handlers.Role = gfx.RoleGroup
	i.handlers.Pointer = i.pointer
	i.handlers.Key = i.key
	i.handlers.Scroll = i.scroll
	i.drawFn = i.draw
}

func (i *State) pointer(event gfx.PointerEvent) gfx.EventResult {
	if i.Pointer == nil {
		return gfx.EventResult{}
	}
	return i.Pointer(event)
}

func (i *State) key(event gfx.KeyEvent) gfx.EventResult {
	if i.Key == nil {
		return gfx.EventResult{}
	}
	return i.Key(event)
}

func (i *State) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if i.Scroll == nil {
		return gfx.EventResult{}
	}
	return i.Scroll(event)
}

// ready reports whether the bitmap and a painted viewport can be zoomed or
// panned.
func (i *State) ready() bool {
	return i != nil && i.bitmap.Width > 0 && i.bitmap.Height > 0 && i.bounds.Width > 0 && i.bounds.Height > 0 && i.pixelScale > 0
}

// fitZoom is the device pixels per bitmap pixel at which the whole picture fits
// the viewport.
func (i *State) fitZoom() float32 {
	if i.bitmap.Width <= 0 || i.bitmap.Height <= 0 || i.bounds.Width <= 0 || i.bounds.Height <= 0 {
		return 0
	}
	return min(i.bounds.Width/float32(i.bitmap.Width), i.bounds.Height/float32(i.bitmap.Height)) * i.pixelScale
}

// scale is the logical pixels per bitmap pixel in effect.
func (i *State) scale() float32 {
	if i.zoom > 0 {
		return i.zoom / i.pixelScale
	}
	return i.fitZoom() / i.pixelScale
}

func (i *State) scaledSize(scale float32) (width, height float32) {
	return float32(i.bitmap.Width) * scale, float32(i.bitmap.Height) * scale
}

func (i *State) contains(x, y float32) bool {
	if !i.ready() {
		return false
	}
	return x >= i.bounds.X && x < i.bounds.X+i.bounds.Width && y >= i.bounds.Y && y < i.bounds.Y+i.bounds.Height
}

func clampPan(pan gfx.Point, width, height float32, bounds gfx.Rect) gfx.Point {
	x, y := max((width-bounds.Width)/2, 0), max((height-bounds.Height)/2, 0)
	pan.X = clamp(pan.X, -x, x)
	pan.Y = clamp(pan.Y, -y, y)
	return pan
}

func clamp(value, low, high float32) float32 {
	return min(max(value, low), high)
}

func (i *State) draw(d *ui.DrawContext) {
	i.id = d.Node.ID
	i.clicked, i.hadClick = d.Canvas.ClickTarget()
	i.bounds = d.Rect
	i.pixelScale = d.Canvas.PixelScale()
	if i.pixelScale <= 0 {
		i.pixelScale = 1
	}
	components.PaintImageView(d.Canvas, *d.Theme, d.Rect, components.ImageViewOptions{
		Bitmap: i.bitmap,
		Zoom:   i.zoom,
		Pan:    i.pan,
	})
}
