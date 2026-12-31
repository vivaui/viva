package framebuild

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

// Most frames show what the last one did with another color here and another
// word there: a button that is hovered or pressed, a counter, a line being
// typed. When the canvas still holds the paint the last frame was built from,
// such a frame is recognized by comparing the two paints, and only what differs
// is written: nothing is clipped, ordered or matched to the scene again.
//
// patchPaint does that and reports ok. Every shape must be where it was, in the
// order it was, and differ in color or radius only; text may change and move
// without changing how many shapes come before it. Anything else is not ok, and
// the frame is built in full, which also corrects what was written until then.
func (builder *Builder) patchPaint() (texts, shapes, ok bool) {
	c := builder.canvas
	rectangles, triangles, shadows, ok := c.PreviousShapes(builder.builtSerial)
	if !ok || !builder.built || c.PixelScale() != builder.builtScale || c.FontGeneration() != builder.lastFontGeneration ||
		builder.layerShift != 0 || len(builder.order) != len(builder.shapeIDs) ||
		len(c.Images())+len(c.AllTextRuns())+len(builder.lastImages)+len(builder.lastRuns) != 0 ||
		len(builder.clippedTexts) != len(builder.labels) || len(builder.clippedTexts) != len(builder.lastTexts) ||
		len(builder.clippedTexts) != len(builder.lastTextBefores) ||
		len(builder.labels) != 0 && &builder.clippedTexts[0] != &builder.lastTexts[0] ||
		len(c.Rectangles()) != len(rectangles) ||
		!slices.Equal(c.Triangles(), triangles) || !slices.Equal(c.Shadows(), shadows) {
		return false, false, false
	}
	shapes, ok = builder.patchRectangles(c.Rectangles(), rectangles)
	if !ok {
		return false, false, false
	}
	texts, ok = builder.patchTexts(c.Texts())
	if !ok {
		builder.lastTexts = nil // some labels were written: send them all
		return false, false, false
	}
	return texts, shapes, true
}

// patchRectangles writes the rectangles whose color or radius changed.
func (builder *Builder) patchRectangles(now, before []gfx.Rectangle) (changed, ok bool) {
	// seen rectangles of the paint come to kept ones of the frame, and at is
	// where the next of those is among the shapes; both are found out only as
	// far as a change.
	seen, kept, at := 0, 0, 0
	for i := range now {
		a, b := &now[i], &before[i]
		if *a == *b {
			continue
		}
		if a.Bounds != b.Bounds || a.Order != b.Order || a.Layer != b.Layer || a.HasClip != b.HasClip || a.ClipOf != b.ClipOf {
			return changed, false
		}
		for ; seen < i; seen++ {
			if rectangleShown(&now[seen]) {
				kept++
			}
		}
		if !rectangleShown(a) {
			continue
		}
		for at < len(builder.order) && (builder.order[at].triangle || builder.order[at].shadow || int(builder.order[at].index) < kept) {
			at++
		}
		if at == len(builder.order) || kept >= len(builder.clipped) || builder.clipped[kept].Order != a.Order {
			return changed, false
		}
		builder.clipped[kept].Color, builder.clipped[kept].Radius = a.Color, a.Radius
		builder.setShape(builder.shapeIDs[at], builder.order[at])
		changed = true
	}
	return changed, true
}

// rectangleShown reports whether appendRectangle keeps the rectangle.
func rectangleShown(rectangle *gfx.Rectangle) bool {
	if !rectangle.HasClip {
		return true
	}
	visible, _ := clipVisibility(rectangle.Bounds, rectangle.ClipOf)
	return visible
}

// patchTexts writes the labels whose text changed.
func (builder *Builder) patchTexts(texts []gfx.Text) (changed, ok bool) {
	labels := 0
	for i := range texts {
		t := &texts[i]
		if labels < len(builder.clippedTexts) {
			last := &builder.clippedTexts[labels]
			if sameTextPlacement(t, last) {
				if !sameLabelStorage(last.Value, t.Value) {
					changed = changed || last.Value != t.Value
					last.Value = t.Value
					builder.labels[labels].Value = t.Value
				}
				labels++
				continue
			}
		}
		if !visibleText(t) {
			continue
		}
		if labels == len(builder.clippedTexts) || builder.clippedTexts[labels].Order != t.Order {
			return changed, false
		}
		builder.labels[labels] = builder.textLabel(*t, builder.lastFontGeneration, builder.lastTextBefores[labels], nil)
		builder.clippedTexts[labels] = *t
		changed = true
		labels++
	}
	return changed, labels == len(builder.clippedTexts)
}
