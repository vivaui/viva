package windows

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
)

// Damage is kept in device pixels at the scale the last draw used: the pixels
// the old and new geometry of every changed shape and label covered. A draw
// repaints only those rectangles, clipped out of the retained scene, and leaves
// the rest of the flip-sequential back buffer as it was.

// presentParameters is DXGI_PRESENT_PARAMETERS on 64-bit Windows: the count,
// four bytes of padding, then the dirty-rect, scroll-rect and scroll-offset
// pointers.
type presentParameters struct {
	DirtyRectsCount uint32
	_               uint32
	DirtyRects      *scissorRect
	ScrollRect      uintptr
	ScrollOffset    uintptr
}

// markDamageAll makes the next draw repaint the whole target.
func (renderer *renderer) markDamageAll() {
	renderer.fullDamage = true
	renderer.damage.Reset()
}

// damageReady reports whether apply can turn shapes into device-pixel damage:
// the target size and scale of the last draw are known and a whole repaint is
// not already pending.
func (renderer *renderer) damageReady() bool {
	return !renderer.fullDamage && renderer.drawnScale > 0 && renderer.drawnWidth > 0 && renderer.drawnHeight > 0
}

// addLabelDamage adds the pixels the previous and next versions of a label
// cover; either may be nil when that version does not exist.
func (renderer *renderer) addLabelDamage(labels ...*platform.TextLabel) {
	if !renderer.damageReady() {
		return
	}
	for _, label := range labels {
		if label == nil {
			continue
		}
		if box := labelDamageBox(label, renderer.drawnScale, renderer.drawnWidth, renderer.drawnHeight); box.Right > box.Left && box.Bottom > box.Top {
			renderer.damage.Add(box)
		}
	}
}

// labelDamageBox is the device pixels a label may paint at scale in a width by
// height target: the quad its texture or image is drawn with, cut to its clip
// and the target.
func labelDamageBox(label *platform.TextLabel, scale float32, width, height int) render.Scissor {
	if scale <= 0 {
		return render.Scissor{}
	}
	var box render.Scissor
	switch {
	case label.HasQuad:
		minX, maxX := label.Quad[0].X, label.Quad[0].X
		minY, maxY := label.Quad[0].Y, label.Quad[0].Y
		for i := 1; i < 4; i++ {
			minX = min(minX, label.Quad[i].X)
			maxX = max(maxX, label.Quad[i].X)
			minY = min(minY, label.Quad[i].Y)
			maxY = max(maxY, label.Quad[i].Y)
		}
		box = render.Scissor{
			Left:   int(math.Floor(float64(minX * scale))),
			Top:    int(math.Floor(float64(minY * scale))),
			Right:  int(math.Ceil(float64(maxX * scale))),
			Bottom: int(math.Ceil(float64(maxY * scale))),
		}
	case label.TextureID != 0 || len(label.Bitmap) > 0:
		x, y := platform.DevicePosition(label.X, 0, scale), platform.DevicePosition(label.Y, 0, scale)
		box = render.Scissor{Left: x, Top: y, Right: x + platform.DeviceExtent(label.X, label.Width, scale), Bottom: y + platform.DeviceExtent(label.Y, label.Height, scale)}
	default:
		if label.Width <= 0 || label.Height <= 0 || label.Value == "" {
			return render.Scissor{}
		}
		x, y := platform.DevicePosition(label.X, label.OriginX, scale), platform.DevicePosition(label.Y, label.OriginY, scale)
		w, h := int(math.Ceil(float64(label.Width*scale))), int(math.Ceil(float64(label.Height*scale)))
		box = render.Scissor{Left: x, Top: y, Right: x + w, Bottom: y + h}
	}
	scissor, visible := labelScissor(*label, scale, width, height)
	if !visible {
		return render.Scissor{}
	}
	box = render.Scissor{
		Left:   max(box.Left, int(scissor.Left)),
		Top:    max(box.Top, int(scissor.Top)),
		Right:  min(box.Right, int(scissor.Right)),
		Bottom: min(box.Bottom, int(scissor.Bottom)),
	}
	if box.Right <= box.Left || box.Bottom <= box.Top {
		return render.Scissor{}
	}
	return box
}

// labelPaintsChanged reports whether the two labels put different pixels on
// the screen: different content, texture, geometry, clip, layer or place in
// the paint order.
func labelPaintsChanged(previous, next platform.TextLabel) bool {
	return labelContentChanged(previous, next) ||
		previous.X != next.X || previous.Y != next.Y || previous.Width != next.Width || previous.Height != next.Height ||
		previous.OriginX != next.OriginX || previous.OriginY != next.OriginY ||
		previous.Layer != next.Layer || previous.ShapesBefore != next.ShapesBefore ||
		previous.Clipped != next.Clipped || previous.Clip != next.Clip ||
		previous.HasQuad != next.HasQuad || previous.Quad != next.Quad || previous.Tint != next.Tint ||
		previous.ImageRadius != next.ImageRadius || previous.ImageFade != next.ImageFade ||
		previous.HasImageTint != next.HasImageTint || previous.ImageTint != next.ImageTint ||
		previous.Baseline != next.Baseline || previous.CellWidth != next.CellWidth ||
		previous.Mono != next.Mono || previous.MonoFace != next.MonoFace || previous.Face != next.Face || previous.TabularNums != next.TabularNums
}

// labelOrderChanged reports whether the label slots that existed last frame
// and are still in the frame changed their relative paint order. A new slot
// reused from the free list can look like a move; repainting the labels is the
// conservative answer for that rare frame.
func (renderer *renderer) labelOrderChanged(oldSlotCount int) bool {
	next := 0
	for _, slot := range renderer.labelPrevious {
		if slot >= oldSlotCount || !renderer.labelUsed[slot] {
			continue
		}
		for next < len(renderer.labelFrame) && (renderer.labelFrame[next] >= oldSlotCount || !renderer.labelUsed[renderer.labelFrame[next]]) {
			next++
		}
		if next >= len(renderer.labelFrame) || renderer.labelFrame[next] != slot {
			return true
		}
		next++
	}
	return false
}

// addRasterizingLabelDamage adds the box of every label whose texture the next
// draw will rasterize or replace (a dropped texture, a changed scale, a font
// generation change): its pixels change even though the label list did not.
func (renderer *renderer) addRasterizingLabelDamage(scale float32, width, height int) {
	for index := range renderer.labels {
		if index >= len(renderer.labelUsed) || !renderer.labelUsed[index] {
			continue
		}
		label := &renderer.labels[index]
		if label.label.TextureID != 0 {
			continue
		}
		l := &label.label
		if l.Width <= 0 || l.Height <= 0 || l.Value == "" && len(l.Bitmap) == 0 {
			continue
		}
		skip, windowWidth, shown := label.window(scale, width)
		if !shown || !renderer.needsRaster(label, scale, skip, windowWidth) {
			continue
		}
		renderer.addLabelDamage(l)
	}
}

// takeDamage returns the region the next draw paints and clears the pending
// damage. The whole target is painted after a size, scale or resource change,
// or when the swap chain needs a whole frame for a non-empty update.
func (renderer *renderer) takeDamage(width, height int, scale float32) (raster.Region, bool) {
	bounds := render.Scissor{Right: width, Bottom: height}
	clear := renderer.clearTargetColor()
	full := renderer.fullDamage || renderer.drawnScale != scale || renderer.drawnWidth != width || renderer.drawnHeight != height || renderer.drawnScale <= 0 || renderer.drawnClear != clear
	var damage raster.Region
	if full {
		damage.Set(bounds)
	} else {
		renderer.addRasterizingLabelDamage(scale, width, height)
		renderer.damage.Limit(bounds)
		damage = renderer.damage
	}
	renderer.damage.Reset()
	renderer.fullDamage = false
	renderer.drawnWidth, renderer.drawnHeight, renderer.drawnScale, renderer.drawnClear = width, height, scale, clear
	if damage.Empty() {
		return damage, false
	}
	if renderer.dirtyRectsDisabled {
		damage.Set(bounds)
	}
	return damage, true
}

// clearTargetColor is the value the render target is cleared to.
func (renderer *renderer) clearTargetColor() [4]float32 {
	clear := [4]float32{float32(renderer.color.Red), float32(renderer.color.Green), float32(renderer.color.Blue), float32(renderer.color.Alpha)}
	if renderer.usesComposition() {
		clear[0] *= clear[3]
		clear[1] *= clear[3]
		clear[2] *= clear[3]
	}
	return clear
}

// clearInstanceColor is the premultiplied colour the scene shader writes for
// the clear value. The rectangle fragment shader multiplies the instance's
// colour by its alpha, so the colour is divided by alpha first; ok is false
// when the clear value cannot be written that way.
func (renderer *renderer) clearInstanceColor() (color [4]float32, ok bool) {
	clear := renderer.clearTargetColor()
	if clear[3] > 0 {
		return [4]float32{clear[0] / clear[3], clear[1] / clear[3], clear[2] / clear[3], clear[3]}, true
	}
	if clear[0] == 0 && clear[1] == 0 && clear[2] == 0 {
		return [4]float32{}, true
	}
	return [4]float32{}, false
}

// intersectScissor narrows one scissor rect to another; visible is false when
// nothing is left.
func intersectScissor(a, b scissorRect) (scissorRect, bool) {
	out := scissorRect{
		Left:   max(a.Left, b.Left),
		Top:    max(a.Top, b.Top),
		Right:  min(a.Right, b.Right),
		Bottom: min(a.Bottom, b.Bottom),
	}
	return out, out.Right > out.Left && out.Bottom > out.Top
}

// ensureClearBuffer makes the one-instance structured buffer the clear draws
// with, if the renderer has none.
func (renderer *renderer) ensureClearBuffer() error {
	if renderer.clearBuffer != 0 && renderer.clearView != 0 {
		return nil
	}
	release(&renderer.clearView)
	release(&renderer.clearBuffer)
	// The buffer itself is a plain default resource; the low-memory upload
	// policy stages writes through a dynamic buffer the way uploadInstances does.
	description := bufferDesc{Bytes: rectangleInstanceBytes, Bind: 8, Misc: 0x40, Stride: rectangleInstanceBytes}
	if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&renderer.clearBuffer)))); err != nil {
		if renderer.lowMemoryUploads {
			err = lowMemoryUploadError(err)
		}
		return fmt.Errorf("create clear buffer: %w", err)
	}
	view := resourceViewDesc{Dimension: 1, Fields: [4]uint32{0, 1}}
	if err := hresult(comCall3(renderer.device, 7, renderer.clearBuffer, uintptr(unsafe.Pointer(&view)), uintptr(unsafe.Pointer(&renderer.clearView)))); err != nil {
		release(&renderer.clearBuffer)
		if renderer.lowMemoryUploads {
			err = lowMemoryUploadError(err)
		}
		return fmt.Errorf("create clear buffer view: %w", err)
	}
	return nil
}

func (renderer *renderer) writeClearInstance(instance *rectangleInstance) error {
	if !renderer.lowMemoryUploads {
		comCall6(renderer.context, 48, renderer.clearBuffer, 0, 0, uintptr(unsafe.Pointer(instance)), 0, 0)
		return nil
	}
	const n = rectangleInstanceBytes
	if n > renderer.uploadCapacity {
		description := bufferDesc{Bytes: n, Usage: dynamicUsage, Bind: 1, CPU: cpuWriteAccess}
		var upload uintptr
		if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&upload)))); err != nil {
			return lowMemoryUploadError(fmt.Errorf("create clear upload buffer: %w", err))
		}
		release(&renderer.upload)
		renderer.upload, renderer.uploadCapacity = upload, n
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.upload, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return lowMemoryUploadError(fmt.Errorf("map clear upload buffer: %w", err))
	}
	*(*rectangleInstance)(mapped.Data) = *instance
	comCall2(renderer.context, 15, renderer.upload, 0)
	region := box{Right: n, Bottom: 1, Back: 1}
	comCall8(renderer.context, 46, renderer.clearBuffer, 0, 0, 0, 0, renderer.upload, 0, uintptr(unsafe.Pointer(&region)))
	return nil
}

// clearDamage fills the damaged rectangles with the clear colour through the
// rectangle pipeline, replacing their contents without touching the rest of
// the target.
func (renderer *renderer) clearDamage(width, height int, scale float32, boxes []render.Scissor) error {
	color, ok := renderer.clearInstanceColor()
	if !ok {
		return fmt.Errorf("windows: clear colour cannot be drawn partially")
	}
	if err := renderer.ensureClearBuffer(); err != nil {
		return err
	}
	scratch := &renderer.drawScratch
	comCall3(renderer.context, 33, 1, uintptr(unsafe.Pointer(&renderer.target)), 0)
	comCall3(renderer.context, 35, 0, 0, uintptr(^uint32(0))) // default blend: replace the target
	comCall1(renderer.context, 43, renderer.raster)
	scratch.viewport = viewport{Width: float32(width), Height: float32(height), MaxDepth: 1}
	comCall2(renderer.context, 44, 1, uintptr(unsafe.Pointer(&scratch.viewport)))
	comCall1(renderer.context, 24, 4)
	frame := &scratch.frame
	*frame = frameConstants{Width: float32(width) / scale, Height: float32(height) / scale, PixelSize: 1 / scale}
	if err := renderer.writeFrame(frame); err != nil {
		return err
	}
	comCall3(renderer.context, 7, 0, 1, uintptr(unsafe.Pointer(&renderer.constants)))
	comCall3(renderer.context, 16, 0, 1, uintptr(unsafe.Pointer(&renderer.constants)))
	comCall3(renderer.context, 11, renderer.rectangleVertex, 0, 0)
	comCall3(renderer.context, 9, renderer.rectangleFragment, 0, 0)
	comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&renderer.clearView)))
	instance := rectangleInstance{Color: color}
	for _, box := range boxes {
		clip := scissorRect{Left: int32(box.Left), Top: int32(box.Top), Right: int32(box.Right), Bottom: int32(box.Bottom)}
		if clip.Right <= clip.Left || clip.Bottom <= clip.Top {
			continue
		}
		renderer.setScissor(clip)
		instance.Bounds = [4]float32{
			float32(clip.Left) / scale, float32(clip.Top) / scale,
			float32(clip.Right-clip.Left) / scale, float32(clip.Bottom-clip.Top) / scale,
		}
		if err := renderer.writeClearInstance(&instance); err != nil {
			return err
		}
		comCall4(renderer.context, 21, 6, 1, 0, 0)
	}
	scratch.empty = 0
	comCall3(renderer.context, 8, 1, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	return nil
}
