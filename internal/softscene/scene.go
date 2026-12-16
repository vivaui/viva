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
	// the rasterizer.
	Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool) (pixels []byte, lcd bool, err error)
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

	Rects  []render.Rectangle
	labels []softLabel
	// Views are the places native views fill; holes are the same in device pixels.
	Views []platform.NativeView
	// overlay is a picture drawn after the frame's own content in its layer: a
	// platform's native text editor, which the frontend of the platform makes.
	overlay    raster.Label
	hasOverlay bool
	holes      []raster.Hole
	drawn      []raster.Label // the labels painted this time, in slot order; scratch
	// Damage is the part of the canvas that changed since it was last painted: a
	// few rectangles, so that two small changes far apart repaint only themselves.
	Damage raster.Region
	// painted is what the last Paint drew, which it returns.
	painted raster.Region
	// oldByID is scratch for matching the rectangles of a suffix update by ID so
	// a shape that only moved to another slot does not damage its pixels.
	oldByID map[scene.ID]int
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
	if width < 1 || height < 1 {
		return nil, fmt.Errorf("softscene: invalid canvas size %dx%d", width, height)
	}
	s := &Scene{
		text:   text,
		Canvas: raster.NewCanvas(width, height),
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
func (s *Scene) DamageAll() { s.Damage.Set(s.Canvas.Bounds()) }

// addDamage adds a box of device pixels to what must be painted.
func (s *Scene) addDamage(box render.Scissor) {
	bounds := s.Canvas.Bounds()
	box = render.Scissor{Left: max(box.Left, bounds.Left), Top: max(box.Top, bounds.Top), Right: min(box.Right, bounds.Right), Bottom: min(box.Bottom, bounds.Bottom)}
	s.Damage.Add(box)
}

// Apply takes a frame into the scene and reports whether anything on the canvas
// changed.
func (s *Scene) Apply(frame platform.Frame) (bool, error) {
	if frame.Update.Empty() && frame.TextLabels == nil && frame.NativeViews == nil {
		return false, nil
	}
	if !frame.Update.Empty() {
		if err := s.applyRectangles(frame); err != nil {
			return false, err
		}
	}
	if frame.NativeViews != nil {
		s.SetViews(frame.NativeViews)
	}
	if frame.TextLabels != nil {
		if err := platform.ValidateTextLabels(frame.TextLabels); err != nil {
			return false, err
		}
		if err := s.setLabels(frame.TextLabels); err != nil {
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
		s.damageSuffix(s.Rects[update.First:], frame.Rectangles[update.First:])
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

// damageSuffix adds the pixels that differ between an old and a new rectangle
// suffix, matched by scene ID. Rectangles that draw nothing take no part, and
// when a rectangle without an ID or a repeated ID cannot be matched across
// slots the whole suffixes damage.
func (s *Scene) damageSuffix(old, next []render.Rectangle) {
	damageAll := func() {
		for i := range old {
			s.addDamage(raster.Box(&old[i], s.Scale))
		}
		for i := range next {
			s.addDamage(raster.Box(&next[i], s.Scale))
		}
	}
	empty := func(r *render.Rectangle) bool {
		box := raster.Box(r, s.Scale)
		return box.Right <= box.Left || box.Bottom <= box.Top
	}
	for i := range old {
		if !empty(&old[i]) && old[i].ID == 0 {
			damageAll()
			return
		}
	}
	for i := range next {
		if !empty(&next[i]) && next[i].ID == 0 {
			damageAll()
			return
		}
	}
	if s.oldByID == nil {
		s.oldByID = make(map[scene.ID]int, len(old))
	}
	clear(s.oldByID)
	for i := range old {
		if empty(&old[i]) {
			continue
		}
		if _, duplicate := s.oldByID[old[i].ID]; duplicate {
			damageAll()
			return
		}
		s.oldByID[old[i].ID] = i
	}
	for i := range next {
		if empty(&next[i]) {
			continue
		}
		r := next[i]
		at, found := s.oldByID[r.ID]
		if !found {
			s.addDamage(raster.Box(&r, s.Scale))
			continue
		}
		if previous := old[at]; previous != r {
			s.addDamage(raster.Box(&previous, s.Scale))
			s.addDamage(raster.Box(&r, s.Scale))
		}
		delete(s.oldByID, r.ID)
	}
	for _, at := range s.oldByID {
		s.addDamage(raster.Box(&old[at], s.Scale))
	}
}

// setLabels replaces the label list. A slot whose label is the same as before
// keeps its picture.
func (s *Scene) setLabels(labels []platform.TextLabel) error {
	for i := len(labels); i < len(s.labels); i++ {
		if s.labels[i].visible {
			s.addDamage(labelBox(&s.labels[i].placed))
		}
	}
	if len(labels) > cap(s.labels) {
		s.labels = append(s.labels[:cap(s.labels)], make([]softLabel, len(labels)-cap(s.labels))...)
	}
	s.labels = s.labels[:len(labels)]
	for i := range labels {
		if err := s.setLabel(&s.labels[i], labels[i]); err != nil {
			return fmt.Errorf("softscene: label %d: %w", i, err)
		}
	}
	return nil
}

func (s *Scene) setLabel(slot *softLabel, next platform.TextLabel) error {
	previous := slot.placed
	wasVisible := slot.visible
	redraw := !slot.hasImage || slot.imageScale != s.Scale || labelContentChanged(slot.label, next) || (len(next.Bitmap) > 0 && bitmapShownChanged(slot.label, next, s.Scale))
	var have labelImage
	if !redraw && slot.image.wide {
		// A line wider than a texture holds is drawn again when its picture, a window of
		// it, no longer holds the part of it the canvas shows.
		have = slot.image
		skip, width, _, _, ok := textWindow(next, s.Scale, s.Canvas.Width, have)
		redraw = !ok || skip != have.skip || width != have.width
	}
	slot.runs = append(slot.runs[:0], next.Runs...)
	slot.label = next
	slot.label.Runs = slot.runs
	if redraw {
		image, ok, err := rasterizeLabel(s.text, slot.label, s.Scale, s.Canvas.Width, have, s.Clear.Alpha >= 1)
		if err != nil {
			return err
		}
		slot.image, slot.imageScale, slot.hasImage = image, s.Scale, ok
		if !ok {
			slot.image = labelImage{}
		}
	}
	slot.visible = false
	if slot.hasImage && slot.image.width > 0 {
		slot.placed, slot.visible = placeLabel(slot.label, s.Scale, slot.image, s.Canvas.Width, s.Canvas.Height)
	}
	switch {
	case !wasVisible && !slot.visible:
	case redraw || wasVisible != slot.visible || slot.placed.X != previous.X || slot.placed.Y != previous.Y ||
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
	return previous.Value != next.Value || previous.Width != next.Width || previous.Height != next.Height || previous.FontSize != next.FontSize || previous.Italic != next.Italic || previous.Face != next.Face ||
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
	s.Canvas.Resize(width, height)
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
		if err := s.setLabel(&s.labels[i], s.labels[i].label); err != nil {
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
	s.painted = s.Damage
	s.Damage.Reset()
	s.drawn = s.drawn[:0]
	for i := range s.labels {
		if s.labels[i].visible {
			s.drawn = append(s.drawn, s.labels[i].placed)
		}
	}
	if s.hasOverlay {
		s.drawn = append(s.drawn, s.overlay)
	}
	damage := s.painted.Rects()
	s.drawer.Draw(s.Canvas, raster.Params{Scale: s.Scale, Clear: s.Clear, Holes: s.holes, Damage: damage}, s.Rects, s.drawn)
	return damage
}

// Release gives back the canvas's pixels while nothing shows them, as when the
// window is unmapped; the labels keep their pictures. The next Paint makes the
// canvas again and paints all of it.
func (s *Scene) Release() {
	s.Canvas.Release()
	s.DamageAll()
}

// Close releases the pictures.
func (s *Scene) Close() {
	s.Canvas, s.Rects, s.labels, s.drawn = nil, nil, nil, nil
}
