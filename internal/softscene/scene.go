// Package softscene is the retained scene of a window drawn by the CPU
// rasterizer: the rectangle instances and text labels the application sent, the
// picture of each label, and the part of the canvas that changed since it was
// last painted. A presenter (an X11 or Wayland surface, a macOS view) takes the
// canvas and the damaged region from it; nothing here depends on a display
// server or a graphics device.
//
// A frame names the instances that changed, so the damage is the pixels those
// covered before and cover now (raster.Box), and a label that is the same as the
// one in its slot keeps its picture and costs nothing. Typing in a text field
// repaints the field.
//
// The text of a label is drawn by the platform's own engine, behind Rasterizer;
// on a Linux desktop that is Pango, on macOS CoreText.
package softscene

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// Span is the columns of an LCD grid label's picture, left to right in device
// pixels, that are text of one color, as the rasterizer's text engine reports
// them.
type Span struct {
	Left, Right int
	Color       [4]float32
}

// Rasterizer draws the glyphs of a text label into the coverage bitmap of its
// picture. The scene owns placement and blending; what draws the glyphs is the
// platform's text engine.
type Rasterizer interface {
	// Rasterize draws the device columns from skip to skip+width of the label,
	// height rows tall, at scale. With allowLCD the result may be the coverage of
	// each color channel (lcd reports it), to be blended with the label's color by
	// the rasterizer. dst is zeroed, owned by the scene and valid for this picture
	// only. The rasterizer must not retain it after returning.
	Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool, dst []byte) (pixels []byte, lcd bool, err error)
	// Spans are the colors of the last LCD grid label rasterized, valid until the
	// next call of Rasterize; empty for a label that is all in label.Color.
	Spans() []Span
}

// Scene is the retained scene of one window drawn by the CPU.
type Scene struct {
	text   Rasterizer
	Canvas *raster.Canvas
	drawer raster.Rasterizer
	Scale  float32
	// Clear is the color the canvas is cleared to before it is painted.
	Clear scene.Color

	Rects      []render.Rectangle
	labels     []softLabel
	shift      *labelShift
	retireText bool
	// Views are the places native views fill; holes are the same in device pixels.
	Views []platform.NativeView
	// overlay is a picture drawn after the frame's own content in its layer: a
	// platform's native text editor, which the frontend of the platform makes.
	overlay    raster.Label
	hasOverlay bool
	holes      []raster.Hole
	drawn      []raster.Label // the labels painted this time, in slot order, excluding the native overlay
	// Damage is the part of the canvas that changed since it was last painted: a
	// few rectangles, so that two small changes far apart repaint only themselves.
	Damage raster.Region
	// painted is what the last Paint drew, which it returns.
	painted raster.Region
	// missing conservatively covers local pixels that the presenter
	// retained but the canvas no longer has. An empty region is normal.
	missing raster.Region
	// rectangleDamage matches the rectangles of a suffix update by ID so a shape
	// that only moved to another slot does not damage its pixels.
	rectangleDamage raster.RectangleDamage
	order           shapeOrder
}

// softLabel is one slot of the label list.
type softLabel struct {
	label platform.TextLabel
	runs  []gfx.TextRun // backs label.Runs, which is only valid for the call that carried it
	// image is the label's picture at imageScale, if it has been drawn.
	image      labelImage
	imageScale float32
	hasImage   bool
	// placed is the picture on the canvas, visible says it draws anything.
	placed  raster.Label
	visible bool
}

// New makes a scene for a canvas of the given device size. rectangles and labels
// are the window's first content.
func New(text Rasterizer, width, height int, scale float32, clear scene.Color, rectangles []render.Rectangle, labels []platform.TextLabel) (*Scene, error) {
	s, err := NewDeferred(text, width, height, scale, clear, rectangles, labels)
	if err != nil {
		return nil, err
	}
	s.Canvas.Resize(width, height)
	return s, nil
}

// NewDeferred leaves storage to the presenter until the first Paint.
// If the presenter supplies no pixels, Paint allocates the usual canvas.
func NewDeferred(text Rasterizer, width, height int, scale float32, clear scene.Color, rectangles []render.Rectangle, labels []platform.TextLabel) (*Scene, error) {
	if width < 1 || height < 1 {
		return nil, fmt.Errorf("softscene: invalid canvas size %dx%d", width, height)
	}
	s := &Scene{
		text:   text,
		Canvas: &raster.Canvas{Width: width, Height: height, Stride: width * 4},
		Scale:  max(scale, 1),
		Clear:  clear,
	}
	s.Rects = append(s.Rects, rectangles...)
	if err := s.setLabels(labels); err != nil {
		return nil, err
	}
	s.DamageAll()
	return s, nil
}

// DamageAll marks the whole canvas as changed.
func (s *Scene) DamageAll() {
	s.cancelMove()
	s.Damage.Set(s.Canvas.Bounds())
}

func (s *Scene) cancelMove() {
	if s.shift != nil {
		s.shift.move = scroll{}
	}
}

// addDamage adds a box of device pixels to what must be painted.
func (s *Scene) addDamage(box render.Scissor) {
	bounds := s.Canvas.Bounds()
	box = render.Scissor{Left: max(box.Left, bounds.Left), Top: max(box.Top, bounds.Top), Right: min(box.Right, bounds.Right), Bottom: min(box.Bottom, bounds.Bottom)}
	s.Damage.Add(box)
}

// Apply takes a frame into the scene and reports whether anything on the canvas
// changed. Nil TextLabels keeps the previous labels, including their text for a
// later font or scale change. The frame builder detaches that text from the
// source document before publishing it.
func (s *Scene) Apply(frame platform.Frame) (bool, error) {
	if frame.Update.Empty() && frame.TextLabels == nil && frame.NativeViews == nil {
		return false, nil
	}
	s.cancelMove()
	s.order.reset(len(s.Rects))
	if !frame.Update.Empty() {
		if err := s.applyRectangles(frame); err != nil {
			return false, err
		}
	}
	if frame.TextLabels == nil && len(s.order.runs) > 0 {
		// A shape can pass a retained label even if its absolute count is unchanged.
		for i := range s.labels {
			l := &s.labels[i]
			if l.visible && s.order.crossed(l.placed.ShapesBefore, l.placed.ShapesBefore) {
				s.addDamage(labelBox(&l.placed))
			}
		}
	}
	if frame.NativeViews != nil {
		s.SetViews(frame.NativeViews)
	}
	if frame.TextLabels != nil {
		if err := platform.ValidateTextLabels(frame.TextLabels); err != nil {
			return false, err
		}
		if err := s.setOrderedLabels(frame.TextLabels, &s.order); err != nil {
			return false, err
		}
	}
	return s.Pending(), nil
}

// Set replaces the whole scene: the rectangles in paint order and the labels.
// It is what a renderer that draws whole frames, like an offscreen one, uses.
func (s *Scene) Set(rectangles []render.Rectangle, labels []platform.TextLabel) error {
	if err := render.ValidateRectangles(rectangles); err != nil {
		return err
	}
	s.Rects = append(s.Rects[:0], rectangles...)
	if err := s.setLabels(labels); err != nil {
		return fmt.Errorf("softscene: %w", err)
	}
	s.DamageAll()
	return nil
}

// Pending reports whether anything waits to be painted.
func (s *Scene) Pending() bool {
	return !s.Damage.Empty()
}

func (s *Scene) applyRectangles(frame platform.Frame) error {
	if err := render.ValidateRectangles(frame.Rectangles); err != nil {
		return err
	}
	update := frame.Update
	if update.First < 0 || update.Count < 0 || update.First > len(frame.Rectangles) || update.Count > len(frame.Rectangles)-update.First {
		return fmt.Errorf("softscene: invalid rectangle update")
	}
	if update.Rebuild {
		s.Rects = append(s.Rects[:0], frame.Rectangles...)
		s.DamageAll()
		return nil
	}
	oldLength, newLength := len(s.Rects), len(frame.Rectangles)
	if newLength < oldLength {
		if !update.Shrink || update.First > newLength || update.First+update.Count != newLength {
			return fmt.Errorf("softscene: rectangle count shrank outside a suffix update")
		}
	} else if newLength > oldLength {
		if update.First > oldLength || update.First+update.Count != newLength {
			return fmt.Errorf("softscene: rectangle count grew outside a suffix update")
		}
	}
	if newLength != oldLength || update.First+update.Count == newLength {
		// A suffix update may insert or remove a shape in the middle of the list,
		// which shifts every slot after it. Match the two suffixes by scene ID so
		// only shapes that were replaced, added, removed or changed damage their
		// pixels, not every shape shifted along with them.
		s.order.reset(update.First)
		s.rectangleDamage.AddSuffixWithOrder(&s.Damage, s.Rects[update.First:], frame.Rectangles[update.First:], s.Scale, s.order.match)
	} else {
		for i := update.First; i < update.First+update.Count; i++ {
			if s.Rects[i] == frame.Rectangles[i] {
				continue
			}
			s.addDamage(raster.Box(&s.Rects[i], s.Scale))
			s.addDamage(raster.Box(&frame.Rectangles[i], s.Scale))
		}
	}
	switch {
	case newLength < oldLength:
		s.Rects = s.Rects[:newLength]
		copy(s.Rects[update.First:], frame.Rectangles[update.First:])
	case newLength > oldLength:
		s.Rects = append(s.Rects, frame.Rectangles[oldLength:]...)
		copy(s.Rects[update.First:update.First+update.Count], frame.Rectangles[update.First:update.First+update.Count])
	default:
		copy(s.Rects[update.First:update.First+update.Count], frame.Rectangles[update.First:update.First+update.Count])
	}
	return nil
}

// shapeOrder records consecutive runs of unchanged shapes in paint order.
// Insertions and deletions already damage their own pixels. A label needs
// damage only if it crossed a surviving shape, even when its slot moved.
type shapeOrder struct {
	prefix int
	runs   []shapeRun
}
type shapeRun struct{ old, next, count int }

func (o *shapeOrder) reset(prefix int) {
	o.prefix = prefix
	o.runs = o.runs[:0]
}

func (o *shapeOrder) match(old, next int) {
	if n := len(o.runs); n > 0 {
		last := &o.runs[n-1]
		if last.old+last.count == old && last.next+last.count == next {
			last.count++
			return
		}
	}
	o.runs = append(o.runs, shapeRun{old, next, 1})
}

func (o *shapeOrder) crossed(before, after uint32) bool {
	if o == nil {
		return before != after
	}
	a, b := int(before)-o.prefix, int(after)-o.prefix
	if a < 0 || b < 0 {
		return a != b
	}
	// Locate the first survivor at or after the old boundary. It must
	// still be after the label, and its predecessor must still be before.
	i := sort.Search(len(o.runs), func(i int) bool { return o.runs[i].old+o.runs[i].count > a })
	if i > 0 {
		prev := o.runs[i-1]
		if b < prev.next+prev.count {
			return true
		}
	}
	if i == len(o.runs) {
		return false
	}
	run := o.runs[i]
	if a <= run.old {
		return b > run.next
	}
	return b-run.next != a-run.old
}

// labelShift borrows immutable text pictures for one update. The destination
// slots keep their own old placement and paint order for damage tracking.
type labelShift struct {
	index    map[gfx.TextIdentity]int
	pictures []labelImage
	move     scroll
	spare    [4][]byte
	busy     map[*byte]bool
}

// shiftedPictures resolves moves before replacing any runs or retiring slots.
// An identity is only a candidate: the text and all raster inputs must match.
// Wide text depends on the viewport, and bitmaps on fractional placement.
func (s *Scene) shiftedPictures(labels []platform.TextLabel) []labelImage {
	if len(s.labels) == 0 {
		return nil
	}
	var pictures []labelImage
	canMove := !s.Pending() && !s.hasOverlay && len(s.holes) == 0 && len(s.drawn) > 0
	for i := range labels {
		next := &labels[i]
		if next.Identity.IsZero() || len(next.Bitmap) != 0 || i < len(s.labels) && s.labels[i].label.Identity == next.Identity {
			continue
		}
		if pictures == nil {
			if s.shift == nil {
				s.shift = &labelShift{}
			}
			if s.shift.index == nil {
				s.shift.index = make(map[gfx.TextIdentity]int, len(s.labels))
			}
			for j := range s.labels {
				old := &s.labels[j]
				if !old.label.Identity.IsZero() && old.hasImage && old.imageScale == s.Scale && !old.image.wide && len(old.label.Bitmap) == 0 {
					s.shift.index[old.label.Identity] = j
				}
			}
			if cap(s.shift.pictures) < len(labels) {
				s.shift.pictures = make([]labelImage, len(labels))
			}
			pictures = s.shift.pictures[:len(labels)]
		}
		if j, ok := s.shift.index[next.Identity]; ok && !labelContentChanged(s.labels[j].label, *next) && !(next.HasQuad && s.labels[j].image.lcd) && s.labels[j].label.HasQuad == next.HasQuad {
			pictures[i] = s.labels[j].image
			if canMove && s.labels[j].visible && !next.HasQuad && !s.labels[j].label.HasQuad {
				placed, visible := placeLabel(*next, s.Scale, pictures[i], s.Canvas.Width, s.Canvas.Height)
				if visible {
					s.shift.move.include(s.labels[j].placed, placed, s.Canvas.Bounds())
				}
			}
		}
	}
	if pictures != nil {
		clear(s.shift.index)
	}
	return pictures
}

// setLabels replaces the label list. A slot whose label is the same as before
// keeps its picture.
func (s *Scene) setLabels(labels []platform.TextLabel) error {
	return s.setOrderedLabels(labels, nil)
}

func (s *Scene) setOrderedLabels(labels []platform.TextLabel, order *shapeOrder) error {
	s.cancelMove()
	pictures := s.shiftedPictures(labels)
	if pictures != nil {
		defer clear(pictures)
	}
	// Keep ordinary viewport fluctuations allocation-free, but don't keep a
	// large page's slot and paint arrays alive after switching to a small one.
	limit := 4 * max(64, len(labels))
	if s.shift != nil && max(cap(s.shift.pictures), len(s.labels)) > limit {
		s.shift = nil
	}
	for i := len(labels); i < len(s.labels); i++ {
		if s.labels[i].visible {
			s.addDamage(labelBox(&s.labels[i].placed))
		}
		s.labels[i] = softLabel{}
	}
	if cap(s.drawn) > limit {
		s.drawn = nil
	}
	if cap(s.labels) > limit {
		s.labels = slices.Clone(s.labels[:min(len(s.labels), len(labels))])
	}
	if len(labels) > cap(s.labels) {
		s.labels = append(s.labels[:cap(s.labels)], make([]softLabel, len(labels)-cap(s.labels))...)
	}
	s.labels = s.labels[:len(labels)]
	for i := range labels {
		var reuse *labelImage
		if pictures != nil && pictures[i].width > 0 {
			reuse = &pictures[i]
		}
		if err := s.setLabel(&s.labels[i], labels[i], reuse, order); err != nil {
			s.cancelMove()
			return fmt.Errorf("softscene: label %d: %w", i, err)
		}
	}
	return nil
}

func (s *Scene) setLabel(slot *softLabel, next platform.TextLabel, reuse *labelImage, order *shapeOrder) error {
	previous := slot.placed
	wasVisible := slot.visible
	redraw := !slot.hasImage || slot.imageScale != s.Scale || labelContentChanged(slot.label, next) || slot.label.HasQuad != next.HasQuad || (next.HasQuad && slot.image.lcd) || (len(next.Bitmap) > 0 && bitmapShownChanged(slot.label, next, s.Scale))
	var have labelImage
	if !redraw && slot.image.wide {
		// A line wider than a texture holds is drawn again when its picture, a window of
		// it, no longer holds the part of it the canvas shows.
		have = slot.image
		skip, width, _, _, ok := textWindow(next, s.Scale, s.Canvas.Width, have)
		redraw = !ok || skip != have.skip || width != have.width
	}
	if reuse == nil && redraw && len(next.Bitmap) > 0 && slot.hasImage && slot.imageScale == s.Scale && slot.image.resampled {
		// A scaled image redrawn at the same size writes into its own old
		// picture instead of allocating a new one every frame.
		have = slot.image
	}
	if reuse != nil {
		slot.image, slot.imageScale, slot.hasImage = *reuse, s.Scale, true
	} else if redraw {
		image, ok, err := rasterizeLabel(s.text, next, s.Scale, s.Canvas.Width, have, s.Clear.Alpha >= 1, s.shift)
		if err != nil {
			return err
		}
		// Wait until the complete update is known before reusing the old
		// picture. Another slot can still borrow it by identity.
		if wasVisible && !previous.Image && len(next.Bitmap) == 0 && ok {
			s.retireText = true
		}
		slot.image, slot.imageScale, slot.hasImage = image, s.Scale, ok
		if !ok {
			slot.image = labelImage{}
		}
	}
	// Publish the raster inputs only once their picture is ready. A failed
	// rasterization must leave the old picture matched to its old inputs.
	slot.runs = append(slot.runs[:0], next.Runs...)
	slot.label = next
	slot.label.Runs = slot.runs
	slot.placed, slot.visible = raster.Label{}, false
	if slot.hasImage && slot.image.width > 0 {
		slot.placed, slot.visible = placeLabel(slot.label, s.Scale, slot.image, s.Canvas.Width, s.Canvas.Height)
	}
	switch {
	case !wasVisible && !slot.visible:
	case redraw || wasVisible != slot.visible || slot.placed.X != previous.X || slot.placed.Y != previous.Y ||
		slot.placed.HasQuad != previous.HasQuad || slot.placed.Quad != previous.Quad || slot.placed.Tint != previous.Tint ||
		order.crossed(previous.ShapesBefore, slot.placed.ShapesBefore) || slot.placed.Radius != previous.Radius || slot.placed.Fade != previous.Fade ||
		slot.placed.HasImageTint != previous.HasImageTint || slot.placed.ImageTint != previous.ImageTint ||
		slot.placed.Layer != previous.Layer || slot.placed.Clipped != previous.Clipped || slot.placed.Clip != previous.Clip:
		if wasVisible {
			s.addDamage(labelBox(&previous))
		}
		if slot.visible {
			s.addDamage(labelBox(&slot.placed))
		}
	}
	return nil
}

// labelBox is the device pixels a placed label may paint.
func labelBox(l *raster.Label) render.Scissor {
	box := render.Scissor{Left: l.X, Top: l.Y, Right: l.X + l.Width, Bottom: l.Y + l.Height}
	if l.Clipped {
		box = render.Scissor{Left: max(box.Left, l.Clip.Left), Top: max(box.Top, l.Clip.Top), Right: min(box.Right, l.Clip.Right), Bottom: min(box.Bottom, l.Clip.Bottom)}
	}
	return box
}

// LabelBox is labelBox for callers that compose the canvas themselves.
func LabelBox(l *raster.Label) render.Scissor { return labelBox(l) }

// labelContentChanged reports whether the two labels need different pictures.
// Where a label is and how it is clipped are not in it: scrolling text costs no
// layout.
func labelContentChanged(previous, next platform.TextLabel) bool {
	return previous.Value != next.Value || previous.Width != next.Width || previous.Height != next.Height || previous.FontSize != next.FontSize || previous.Italic != next.Italic || previous.TabularNums != next.TabularNums || previous.Face != next.Face ||
		previous.Weight != next.Weight || previous.Color != next.Color || previous.FontGeneration != next.FontGeneration || previous.Mono != next.Mono || previous.MonoFace != next.MonoFace || previous.CellWidth != next.CellWidth ||
		previous.Baseline != next.Baseline ||
		!platform.SameTextRuns(previous.Runs, next.Runs) || previous.BitmapID != next.BitmapID || previous.BitmapVersion != next.BitmapVersion ||
		previous.BitmapWidth != next.BitmapWidth || previous.BitmapHeight != next.BitmapHeight || previous.BitmapStride != next.BitmapStride ||
		!platform.SameBitmapBytes(previous.Bitmap, next.Bitmap)
}

// bitmapShownChanged reports whether an image covers a different number of
// device pixels than it did, which happens when it moves across a pixel
// boundary and is smaller than its bitmap.
func bitmapShownChanged(previous, next platform.TextLabel, scale float32) bool {
	return platform.DeviceExtent(previous.X, previous.Width, scale) != platform.DeviceExtent(next.X, next.Width, scale) ||
		platform.DeviceExtent(previous.Y, previous.Height, scale) != platform.DeviceExtent(next.Y, next.Height, scale)
}

// Resize gives the scene a canvas of another device size. Everything is painted
// again.
func (s *Scene) Resize(width, height int) error {
	if width < 1 || height < 1 {
		return fmt.Errorf("softscene: invalid canvas size %dx%d", width, height)
	}
	if width == s.Canvas.Width && height == s.Canvas.Height {
		return nil
	}
	if s.Canvas.Pix == nil {
		// Keep a released or externally backed canvas unallocated until
		// its presenter has chosen the backing store for the new size.
		*s.Canvas = raster.Canvas{Width: width, Height: height, Stride: 4 * width}
	} else {
		s.Canvas.Resize(width, height)
	}
	s.missing.Reset()
	return s.replace()
}

// SetScale draws everything at another scale.
func (s *Scene) SetScale(scale float32) error {
	scale = max(scale, 1)
	if scale == s.Scale {
		return nil
	}
	s.Scale = scale
	return s.replace()
}

// SetViews replaces the places of the native views. The pixels under a view and
// under its old place are painted again.
func (s *Scene) SetViews(views []platform.NativeView) {
	s.cancelMove()
	for _, hole := range s.holes {
		s.addDamage(hole.Box)
	}
	s.Views = append(s.Views[:0], views...)
	s.placeHoles()
}

// placeHoles works out the holes in device pixels, on the grid the views are
// placed on.
func (s *Scene) placeHoles() {
	s.holes = s.holes[:0]
	for _, view := range s.Views {
		b := view.Bounds
		box := render.Scissor{
			Left: int(math.Round(float64(b.X * s.Scale))), Top: int(math.Round(float64(b.Y * s.Scale))),
			Right: int(math.Round(float64((b.X + b.Width) * s.Scale))), Bottom: int(math.Round(float64((b.Y + b.Height) * s.Scale))),
		}
		s.holes = append(s.holes, raster.Hole{Box: box, Layer: view.Layer})
		s.addDamage(box)
	}
}

// Overlays returns the parts of the view that something on a higher layer
// covers, in device pixels: where the pointer belongs to Viva although a page is
// under it.
func (s *Scene) Overlays(index int) []render.Scissor {
	if index < 0 || index >= len(s.holes) {
		return nil
	}
	hole := s.holes[index]
	var covered []render.Scissor
	for i := range s.Rects {
		r := &s.Rects[i]
		if r.Layer <= hole.Layer || r.Kind == scene.KindShadow || r.Color.Alpha <= 0 {
			continue
		}
		box := render.Scissor{Left: max(hole.Box.Left, 0), Top: hole.Box.Top, Right: hole.Box.Right, Bottom: hole.Box.Bottom}
		if shown := raster.Box(r, s.Scale); shown.Right > shown.Left && shown.Bottom > shown.Top {
			box = render.Scissor{Left: max(box.Left, shown.Left), Top: max(box.Top, shown.Top), Right: min(box.Right, shown.Right), Bottom: min(box.Bottom, shown.Bottom)}
			if box.Right > box.Left && box.Bottom > box.Top {
				covered = append(covered, box)
			}
		}
	}
	for i := range s.labels {
		l := &s.labels[i]
		if l.visible && l.placed.Layer > hole.Layer {
			box := labelBox(&l.placed)
			box = render.Scissor{Left: max(box.Left, hole.Box.Left), Top: max(box.Top, hole.Box.Top), Right: min(box.Right, hole.Box.Right), Bottom: min(box.Bottom, hole.Box.Bottom)}
			if box.Right > box.Left && box.Bottom > box.Top {
				covered = append(covered, box)
			}
		}
	}
	return covered
}

// RefreshText draws every label again, after the fonts changed.
func (s *Scene) RefreshText() error {
	for i := range s.labels {
		s.labels[i].hasImage = false
	}
	return s.replace()
}

// replace places every label again and paints all of the canvas.
func (s *Scene) replace() error {
	for i := range s.labels {
		if err := s.setLabel(&s.labels[i], s.labels[i].label, nil, nil); err != nil {
			s.cancelMove()
			return fmt.Errorf("softscene: label %d: %w", i, err)
		}
	}
	s.placeHoles()
	s.DamageAll()
	return nil
}

// SetOverlay sets a picture composited after the frame's content in its layer --
// the platform's native editor, which the platform makes -- or removes it when
// ok is false. Its old and new place are painted again.
func (s *Scene) SetOverlay(label raster.Label, ok bool) {
	if !s.hasOverlay && !ok {
		return
	}
	s.cancelMove()
	if s.hasOverlay {
		s.addDamage(labelBox(&s.overlay))
	}
	s.overlay, s.hasOverlay = label, ok
	if ok {
		s.addDamage(labelBox(&label))
	}
}

// Paint draws what changed into the canvas and returns the rectangles it drew,
// disjoint, none when nothing had changed. A change that covers most of the
// canvas is drawn as the whole canvas. The rectangles are the scene's own and
// are valid until the next Paint.
func (s *Scene) Paint() []render.Scissor {
	if s.Canvas.Pix == nil && s.Canvas.Width > 0 && s.Canvas.Height > 0 {
		// Release gave the pixels back: make them again, all of them to be painted.
		s.Canvas.Resize(s.Canvas.Width, s.Canvas.Height)
		s.DamageAll()
	}
	s.Damage.Limit(s.Canvas.Bounds())
	if !s.Pending() {
		return nil
	}
	s.Trim()
	s.painted = s.Damage
	damage := s.painted.Rects()
	var rest [4 * raster.RegionRects]render.Scissor
	var repaired raster.Region
	if s.shift != nil && s.shift.move.dy != 0 {
		move := s.shift.move
		s.cancelMove()
		if move.valid(s) {
			s.retireText = true
			if s.canCopy(move) {
				damage = move.move(s.Canvas, damage, rest[:0])
			} else {
				// Restore the entire scrolling band, including any gaps
				// between short lines. A reverse scroll can then read it.
				// The presenter still only needs the original damage.
				repaired = s.painted
				repaired.Add(move.band())
				damage = repaired.Rects()
			}
		}
	}
	if s.retireText && len(s.drawn) > 0 {
		if s.shift == nil {
			s.shift = &labelShift{}
		}
		s.recycleRows()
	}
	s.retireText = false
	s.Damage.Reset()
	previous := s.drawn
	s.drawn = s.drawn[:0]
	for i := range s.labels {
		if s.labels[i].visible {
			s.drawn = append(s.drawn, s.labels[i].placed)
		}
	}
	if s.hasOverlay {
		s.drawn = append(s.drawn, s.overlay)
	}
	if len(previous) > len(s.drawn) {
		clear(previous[len(s.drawn):])
	}
	if len(damage) > 0 {
		s.drawer.Draw(s.Canvas, raster.Params{Scale: s.Scale, Clear: s.Clear, Holes: s.holes, Damage: damage}, s.Rects, s.drawn)
	}
	// The platform owns the editor bitmap. Never retire it as a text row.
	if s.hasOverlay {
		last := len(s.drawn) - 1
		s.drawn[last] = raster.Label{}
		s.drawn = s.drawn[:last]
	}
	painted := s.painted.Rects()
	if !s.missing.Empty() {
		if repaired.Empty() {
			s.missing.Subtract(&s.painted)
		} else {
			s.missing.Subtract(&repaired)
		}
	}
	return painted
}

// DiscardPixels records that the canvas contents were reclaimed while the
// presenter still has the current image. The next update can redraw its
// damage from the scene. Only fully restored sources may feed a scroll.
func (s *Scene) DiscardPixels() {
	s.missing.Set(s.Canvas.Bounds())
}

// Release gives back the canvas's pixels while nothing shows them, as when the
// window is unmapped; the labels keep their pictures. The next Paint makes the
// canvas again and paints all of it.
func (s *Scene) Release() {
	s.Canvas.Release()
	s.Trim()
	s.DamageAll()
}

// Close releases the pictures.
func (s *Scene) Close() { *s = Scene{} }

// SolidSurround splits a full repaint into a solid exterior and a conservative
// foreground bound. It only inspects the scene. A presenter taking this path
// must mark the canvas discarded before painting the smaller region, since
// the exterior will be written only to the destination.
func (s *Scene) SolidSurround() (uint32, render.Scissor, bool) {
	bounds := s.Canvas.Bounds()
	if s.Canvas.Pix == nil || len(s.Rects) == 0 || len(s.Views) != 0 || s.hasOverlay ||
		(s.shift != nil && s.shift.move.dy != 0) || len(s.Damage.Rects()) != 1 || s.Damage.Rects()[0] != bounds {
		return 0, render.Scissor{}, false
	}
	// Only use a bottom-layer background. Later layers may be interleaved
	// with labels or holes. Include every label even if it is covered.
	var color uint32
	end := -1
	for i := range s.Rects {
		r := &s.Rects[i]
		if r.Layer != 0 {
			break
		}
		if pixel, ok := raster.SolidPixel(r, s.Canvas, s.Scale); ok {
			color, end = pixel, i
		}
	}
	if end < 0 {
		return 0, render.Scissor{}, false
	}
	var fg raster.Region
	for i := end + 1; i < len(s.Rects); i++ {
		fg.Add(raster.Box(&s.Rects[i], s.Scale))
	}
	for i := range s.labels {
		l := &s.labels[i]
		if !l.visible {
			continue
		}
		if l.placed.HasQuad {
			return 0, render.Scissor{}, false
		}
		fg.Add(labelBox(&l.placed))
	}
	fg.Set(fg.Bounds())
	fg.Limit(bounds)
	return color, fg.Bounds(), !fg.Empty() && fg.Bounds() != bounds
}
