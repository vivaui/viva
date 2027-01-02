package raster

import (
	"math"
	"slices"

	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// Label is a prepared image placed in the canvas: text the platform's text engine rasterized, or
// a bitmap. Pix is premultiplied BGRA like the canvas, unless LCD is
// set: then it holds the coverage of each channel of subpixel-antialiased text and an alpha that is
// their luminance, and the renderer tints it per channel instead.
type Label struct {
	Pix    []byte
	Stride int // bytes per row of Pix
	Width  int // destination pixels per row
	Height int
	// SourceWidth and SourceHeight are nonzero only for a bitmap sampled into a different size.
	SourceWidth, SourceHeight int
	// X and Y are the device pixel of the image's top-left corner in the canvas.
	X, Y  int
	Layer uint16
	// ShapesBefore is how many shape instances were painted before this label.
	// Shapes and labels are kept apart; the rasterizer merges them at this index.
	ShapesBefore uint32
	// Clip, when Clipped, is the part of the canvas the image may touch (device pixels).
	Clipped bool
	Clip    render.Scissor
	// LCD marks Pix as per-channel coverage of white text, times Color, as the
	// GPU's LCD shader reads it. Spans, when not empty, give a color per column
	// range of the picture, for a fixed-pitch line whose runs have different
	// colors; the columns outside the spans draw nothing.
	LCD   bool
	Color scene.Color
	Spans []Span
	// Image marks a label drawn from a bitmap rather than text; Radius rounds its
	// corners (logical pixels) and Fade is how much of it is transparent
	// (1-opacity). Both are zero for an ordinary square, opaque image.
	Image  bool
	Radius float32
	Fade   float32
	// HasQuad draws the label into Quad (top-left, top-right, bottom-left,
	// bottom-right, in logical pixels) instead of its axis-aligned box, with
	// Tint interpolated across each triangle and multiplied into the
	// premultiplied pixels. Warped labels are never LCD-tinted and ignore Radius.
	HasQuad bool
	Quad    [4]scene.Point
	Tint    [4]scene.Color
	// ImageTint multiplies an image label's premultiplied pixels by a straight
	// RGBA color when HasImageTint is true.
	ImageTint    scene.Color
	HasImageTint bool
}

// Span is a range of device columns [From, To) of an LCD label's picture that
// is text of one color. Its coverage is the same for every color, so one
// picture is tinted once per span.
type Span struct {
	From, To int
	Color    scene.Color
}

// Hole is a part of the canvas that stays transparent for something else to show through: a native
// view the window hosts. Everything of its layer and the layers below is erased inside Box, and the
// layers above are drawn over it, which is how a popover stands over a page.
type Hole struct {
	Box   render.Scissor // device pixels
	Layer uint16
}

// Params says how to draw one frame.
type Params struct {
	// Scale is device pixels per logical pixel (1.5 at 150 percent). Zero means 1.
	Scale float32
	// Clear is written, as it is and without blending, over the damaged part of the canvas before
	// anything is drawn: straight channel values of the target's byte order are the caller's to
	// choose, premultiplied when the target is composited by the system.
	Clear scene.Color
	// Holes are the parts that end up transparent (see Hole).
	Holes []Hole
	// Damage is the parts of the canvas to redraw, in device pixels: the rectangles of a Region,
	// which do not overlap. Empty redraws all of it. Pixels outside them are not read or written.
	Damage []render.Scissor
}

// Rasterizer draws frames. It holds scratch lists so that a steady stream of frames allocates
// nothing; one Rasterizer must not be used from two goroutines at once.
type Rasterizer struct {
	batches []render.Batch
	order   []int // label indexes, by layer
	holes   []Hole
}

// Draw paints the damaged part of c: clear, then for each layer in ascending order the layer's
// rectangle instances in paint order and after them its labels in list order. This is the order
// the GPU backends use, so a popover layer covers the page layer whatever the list order. The
// scene is sorted once and then drawn into each damaged rectangle in turn.
func (r *Rasterizer) Draw(c *Canvas, p Params, rects []render.Rectangle, labels []Label) {
	if c == nil || c.Width <= 0 || c.Height <= 0 {
		return
	}
	scale := p.Scale
	if !(scale > 0) {
		scale = 1
	}
	r.batches = render.GroupBatches(r.batches, rects)
	r.order = r.order[:0]
	for i := range labels {
		r.order = append(r.order, i)
	}
	slices.SortStableFunc(r.order, func(a, b int) int { return int(labels[a].Layer) - int(labels[b].Layer) })
	r.holes = append(r.holes[:0], p.Holes...)
	slices.SortStableFunc(r.holes, func(a, b Hole) int { return int(a.Layer) - int(b.Layer) })
	if len(p.Damage) == 0 {
		r.drawArea(c, c.Bounds(), p.Clear, scale, rects, labels)
		return
	}
	for _, area := range p.Damage {
		r.drawArea(c, intersect(c.Bounds(), area), p.Clear, scale, rects, labels)
	}
}

// drawArea clears one damaged rectangle and draws the sorted scene into it.
func (r *Rasterizer) drawArea(c *Canvas, damage render.Scissor, clear scene.Color, scale float32, rects []render.Rectangle, labels []Label) {
	if empty(damage) {
		return
	}
	// When an opaque rectangle establishes every pixel, clearing the previous
	// image would only write those pixels twice. Earlier layers and holes
	// are still drawn in order, but get covered before the damage is shown.
	if len(r.batches) == 0 || !coversDamage(&rects[r.batches[0].First], damage, scale, c.Width, c.Height) {
		c.clearRegion(damage, clear)
	}
	bi, li, hi := 0, 0, 0
	holes := r.holes
	for bi < len(r.batches) || li < len(r.order) || hi < len(holes) {
		layer := uint16(math.MaxUint16)
		if bi < len(r.batches) {
			layer = r.batches[bi].Layer
		}
		if li < len(r.order) && labels[r.order[li]].Layer < layer {
			layer = labels[r.order[li]].Layer
		}
		if hi < len(holes) && holes[hi].Layer < layer {
			layer = holes[hi].Layer
		}
		// Interleave the layer's shape batches and labels by paint order. A
		// label can fall between two instances of one batch, which then draws
		// in two parts.
		batchEnd := bi
		for batchEnd < len(r.batches) && r.batches[batchEnd].Layer == layer {
			batchEnd++
		}
		labelEnd := li
		for labelEnd < len(r.order) && labels[r.order[labelEnd]].Layer == layer {
			labelEnd++
		}
		cursor := 0
		if bi < batchEnd {
			cursor = r.batches[bi].First
		}
		for bi < batchEnd || li < labelEnd {
			if li < labelEnd && (bi >= batchEnd || int(labels[r.order[li]].ShapesBefore) <= cursor) {
				drawLabel(c, damage, &labels[r.order[li]], scale)
				li++
				continue
			}
			batch := r.batches[bi]
			area := damage
			if batch.Clipped {
				clip, visible := render.ScissorOf(batch.Clip, scale, c.Width, c.Height)
				if !visible {
					bi++
					if bi < batchEnd {
						cursor = r.batches[bi].First
					}
					continue
				}
				area = intersect(area, clip)
			}
			if empty(area) {
				bi++
				if bi < batchEnd {
					cursor = r.batches[bi].First
				}
				continue
			}
			end := batch.First + batch.Count
			first := cursor
			for cursor < end && (li >= labelEnd || cursor < int(labels[r.order[li]].ShapesBefore)) {
				cursor++
			}
			for k := first; k < cursor; k++ {
				drawInstance(c, area, &rects[k], scale)
			}
			if cursor == end {
				bi++
				if bi < batchEnd {
					cursor = r.batches[bi].First
				}
			}
		}
		for ; hi < len(holes) && holes[hi].Layer == layer; hi++ {
			if box := intersect(damage, holes[hi].Box); !empty(box) {
				c.clearRegion(box, scene.Color{})
			}
		}
	}
}

// coversDamage is the overwrite performed by drawRectangle for an opaque,
// square-cornered rectangle. A clip or pixel-center edge can leave part of the
// old image visible, in which case the normal clear is required.
func coversDamage(rectangle *render.Rectangle, damage render.Scissor, scale float32, width, height int) bool {
	if rectangle.Kind != scene.KindRectangle || rectangle.Radius > 0 || !(rectangle.Color.Alpha >= 1) ||
		!(rectangle.Bounds.Width > 0 && rectangle.Bounds.Height > 0) {
		return false
	}
	box := rectangleBox(rectangle.Bounds, scale)
	if rectangle.Clipped {
		clip, visible := render.ScissorOf(rectangle.Clip, scale, width, height)
		if !visible {
			return false
		}
		box = intersect(box, clip)
	}
	return intersect(box, damage) == damage
}

func (c *Canvas) clearRegion(s render.Scissor, color scene.Color) {
	px := [4]byte{unorm8(color.Blue), unorm8(color.Green), unorm8(color.Red), unorm8(color.Alpha)}
	c.replacePixels(s, px)
}

func drawLabel(c *Canvas, damage render.Scissor, l *Label, scale float32) {
	if l.HasQuad {
		drawQuadLabel(c, damage, l, scale)
		return
	}
	if l.Width <= 0 || l.Height <= 0 {
		return
	}
	area := intersect(damage, render.Scissor{Left: l.X, Top: l.Y, Right: l.X + l.Width, Bottom: l.Y + l.Height})
	if l.Clipped {
		area = intersect(area, l.Clip)
	}
	if empty(area) {
		return
	}
	if l.Image && (l.Fade >= 1 || (l.HasImageTint && l.ImageTint.Alpha <= 0)) {
		return
	}
	if l.SourceWidth > 0 {
		drawScaledBitmap(c, area, l)
		return
	}
	if len(l.Pix) < (l.Height-1)*l.Stride+l.Width*4 {
		return
	}
	if !l.LCD {
		drawPremultipliedLabel(c, area, l)
		return
	}
	if len(l.Spans) == 0 {
		drawLCDLabel(c, area, l, l.Color)
		return
	}
	// A fixed-pitch line has a color per run: the coverage is one picture, tinted
	// in the columns each run owns.
	for index := range l.Spans {
		span := &l.Spans[index]
		columns := intersect(area, render.Scissor{Left: l.X + span.From, Top: l.Y, Right: l.X + span.To, Bottom: l.Y + l.Height})
		if empty(columns) {
			continue
		}
		drawLCDLabel(c, columns, l, span.Color)
	}
}

// drawQuadLabel warps a premultiplied label into l.Quad using the same
// corner order (TL, TR, BL, BR) and diagonal selection rule as
// label_geometry.h and gfx.Quad, with bilinear sampling and per-corner tint.
func drawQuadLabel(c *Canvas, damage render.Scissor, l *Label, scale float32) {
	if l.Image && l.Fade >= 1 {
		return
	}
	srcW, srcH := l.SourceWidth, l.SourceHeight
	if srcW <= 0 || srcH <= 0 {
		srcW, srcH = l.Width, l.Height
	}
	if srcW <= 0 || srcH <= 0 || l.Stride/4 < srcW || len(l.Pix) < srcW*4 ||
		srcH-1 > (len(l.Pix)-srcW*4)/l.Stride {
		return
	}
	minX, maxX := l.Quad[0].X, l.Quad[0].X
	minY, maxY := l.Quad[0].Y, l.Quad[0].Y
	for i := 1; i < 4; i++ {
		minX = min(minX, l.Quad[i].X)
		maxX = max(maxX, l.Quad[i].X)
		minY = min(minY, l.Quad[i].Y)
		maxY = max(maxY, l.Quad[i].Y)
	}
	s := float64(scale)
	area := intersect(damage, render.Scissor{
		Left:   int(math.Floor(float64(minX) * s)),
		Top:    int(math.Floor(float64(minY) * s)),
		Right:  int(math.Ceil(float64(maxX) * s)),
		Bottom: int(math.Ceil(float64(maxY) * s)),
	})
	if l.Clipped {
		area = intersect(area, l.Clip)
	}
	if empty(area) {
		return
	}
	var px, py [4]float64
	for i := range 4 {
		px[i] = float64(l.Quad[i].X) * s
		py[i] = float64(l.Quad[i].Y) * s
	}
	firstArea := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
	secondArea := (px[3]-px[1])*(py[2]-py[1]) - (py[3]-py[1])*(px[2]-px[1])
	tris := [2][3]int{{0, 1, 2}, {1, 3, 2}}
	if firstArea*secondArea < 0 {
		tris = [2][3]int{{0, 1, 3}, {0, 3, 2}}
	}
	fade := float32(1)
	if l.Image && l.Fade > 0 {
		fade = clamp01(1 - l.Fade)
	}
	const inv = 1.0 / 255
	for _, tri := range tris {
		i0, i1, i2 := tri[0], tri[1], tri[2]
		ax, ay := px[i0], py[i0]
		bx, by := px[i1], py[i1]
		cx, cy := px[i2], py[i2]
		area2 := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
		if area2 == 0 {
			continue
		}
		sign := 1.0
		if area2 < 0 {
			sign = -1.0
		}
		invArea2 := 1.0 / area2
		tMinX := min(ax, min(bx, cx))
		tMaxX := max(ax, max(bx, cx))
		tMinY := min(ay, min(by, cy))
		tMaxY := max(ay, max(by, cy))
		box := intersect(area, render.Scissor{
			Left:   int(math.Floor(tMinX)),
			Top:    int(math.Floor(tMinY)),
			Right:  int(math.Ceil(tMaxX)),
			Bottom: int(math.Ceil(tMaxY)),
		})
		if empty(box) {
			continue
		}
		u0, v0 := float64(i0&1), float64(i0>>1)
		u1, v1 := float64(i1&1), float64(i1>>1)
		u2, v2 := float64(i2&1), float64(i2>>1)
		t0, t1, t2 := l.Tint[i0], l.Tint[i1], l.Tint[i2]
		for y := box.Top; y < box.Bottom; y++ {
			sy := float64(y) + 0.5
			di := y*c.Stride + box.Left*4
			for x := box.Left; x < box.Right; x++ {
				sx := float64(x) + 0.5
				if quadEdgeInside(ax, ay, bx, by, sx, sy, sign) &&
					quadEdgeInside(bx, by, cx, cy, sx, sy, sign) &&
					quadEdgeInside(cx, cy, ax, ay, sx, sy, sign) {
					w0 := ((bx-sx)*(cy-sy) - (by-sy)*(cx-sx)) * invArea2
					w1 := ((cx-sx)*(ay-sy) - (cy-sy)*(ax-sx)) * invArea2
					w2 := 1 - w0 - w1
					u := min(max(w0*u0+w1*u1+w2*u2, 0), 1)
					v := min(max(w0*v0+w1*v1+w2*v2, 0), 1)
					tx := min(max(u*float64(srcW)-0.5, 0), float64(srcW-1))
					ty := min(max(v*float64(srcH)-0.5, 0), float64(srcH-1))
					x0 := int(tx)
					y0 := int(ty)
					x1 := min(x0+1, srcW-1)
					y1 := min(y0+1, srcH-1)
					fx := float32(tx - float64(x0))
					fy := float32(ty - float64(y0))
					row0 := y0 * l.Stride
					row1 := y1 * l.Stride
					p00 := l.Pix[row0+x0*4:]
					p10 := l.Pix[row0+x1*4:]
					p01 := l.Pix[row1+x0*4:]
					p11 := l.Pix[row1+x1*4:]
					topB := float32(p00[0])*(1-fx) + float32(p10[0])*fx
					topG := float32(p00[1])*(1-fx) + float32(p10[1])*fx
					topR := float32(p00[2])*(1-fx) + float32(p10[2])*fx
					topA := float32(p00[3])*(1-fx) + float32(p10[3])*fx
					botB := float32(p01[0])*(1-fx) + float32(p11[0])*fx
					botG := float32(p01[1])*(1-fx) + float32(p11[1])*fx
					botR := float32(p01[2])*(1-fx) + float32(p11[2])*fx
					botA := float32(p01[3])*(1-fx) + float32(p11[3])*fx
					texB := (topB*(1-fy) + botB*fy) * inv
					texG := (topG*(1-fy) + botG*fy) * inv
					texR := (topR*(1-fy) + botR*fy) * inv
					texA := (topA*(1-fy) + botA*fy) * inv
					fw0, fw1, fw2 := float32(w0), float32(w1), float32(w2)
					tr := clamp01(fw0*t0.Red + fw1*t1.Red + fw2*t2.Red)
					tg := clamp01(fw0*t0.Green + fw1*t1.Green + fw2*t2.Green)
					tb := clamp01(fw0*t0.Blue + fw1*t1.Blue + fw2*t2.Blue)
					ta := clamp01(fw0*t0.Alpha + fw1*t1.Alpha + fw2*t2.Alpha)
					pa := ta * fade
					pr, pg, pb := tr*pa, tg*pa, tb*pa
					sr, sg, sb, sa := texR*pr, texG*pg, texB*pb, texA*pa
					if sa > 0 || sr > 0 || sg > 0 || sb > 0 {
						over(c.Pix, di, sr, sg, sb, sa)
					}
				}
				di += 4
			}
		}
	}
}

// quadEdgeInside applies the top-left fill rule with ordered endpoints so a
// shared interior diagonal assigns every pixel center to exactly one triangle.
func quadEdgeInside(ax, ay, bx, by, px, py, sign float64) bool {
	dir := sign
	if ax > bx || (ax == bx && ay > by) {
		ax, ay, bx, by = bx, by, ax, ay
		dir = -dir
	}
	ex, ey := bx-ax, by-ay
	side := dir * (ex*(py-ay) - ey*(px-ax))
	if side > 0 {
		return true
	}
	if side < 0 {
		return false
	}
	ex *= dir
	ey *= dir
	return ey < 0 || (ey == 0 && ex > 0)
}

func drawScaledBitmap(canvas *Canvas, area render.Scissor, label *Label) {
	width, height := label.SourceWidth, label.SourceHeight
	if height <= 0 || label.Stride/4 < width || len(label.Pix) < width*4 ||
		height-1 > (len(label.Pix)-width*4)/label.Stride {
		return
	}
	tr, tg, tb, ta := float32(1), float32(1), float32(1), float32(1)
	if label.Image && label.HasImageTint {
		tr, tg, tb, ta = label.ImageTint.Red, label.ImageTint.Green, label.ImageTint.Blue, label.ImageTint.Alpha
	}
	ratioX, ratioY := float64(width)/float64(label.Width), float64(height)/float64(label.Height)
	for y := area.Top; y < area.Bottom; y++ {
		sourceY := min(max((float64(y-label.Y)+0.5)*ratioY-0.5, 0), float64(height-1))
		upper := int(sourceY)
		lower := min(upper+1, height-1)
		weightY := float32(sourceY - float64(upper))
		for x := area.Left; x < area.Right; x++ {
			sourceX := min(max((float64(x-label.X)+0.5)*ratioX-0.5, 0), float64(width-1))
			left := int(sourceX)
			right := min(left+1, width-1)
			weightX := float32(sourceX - float64(left))
			mask := imageMask(label, x, y) * ta
			if mask <= 0 {
				continue
			}
			var sample [4]float32
			for channel := range sample {
				top := float32(label.Pix[upper*label.Stride+left*4+channel])*(1-weightX) + float32(label.Pix[upper*label.Stride+right*4+channel])*weightX
				bottom := float32(label.Pix[lower*label.Stride+left*4+channel])*(1-weightX) + float32(label.Pix[lower*label.Stride+right*4+channel])*weightX
				sample[channel] = (top*(1-weightY) + bottom*weightY) * (1.0 / 255)
			}
			over(canvas.Pix, y*canvas.Stride+x*4, sample[2]*tr*mask, sample[1]*tg*mask, sample[0]*tb*mask, sample[3]*mask)
		}
	}
}

// drawPremultipliedLabel composites an image already in its color, as every
// bitmap and grayscale text is.
func drawPremultipliedLabel(c *Canvas, area render.Scissor, l *Label) {
	const inv = 1.0 / 255
	tr, tg, tb, ta := float32(1), float32(1), float32(1), float32(1)
	tinted := l.Image && l.HasImageTint
	if tinted {
		tr, tg, tb, ta = l.ImageTint.Red, l.ImageTint.Green, l.ImageTint.Blue, l.ImageTint.Alpha
	}
	// plain marks a label whose image mask is 1 at every pixel: a non-image
	// label, or a square image with no fade or tint. Skipping the per-pixel
	// mask is what lets a screen of image tiles (a remote desktop, a video
	// frame) blend at copying speed.
	plain := !l.Image || (l.Radius <= 0 && l.Fade == 0 && !l.HasImageTint)
	for y := area.Top; y < area.Bottom; y++ {
		src := l.Pix[(y-l.Y)*l.Stride+(area.Left-l.X)*4:]
		di := y*c.Stride + area.Left*4
		if plain {
			for x := area.Left; x < area.Right; x++ {
				sb, sg, sr, a := src[0], src[1], src[2], src[3]
				switch a {
				case 0:
				case 255:
					c.Pix[di], c.Pix[di+1], c.Pix[di+2], c.Pix[di+3] = sb, sg, sr, 255
				default:
					keep := 255 - uint32(a)
					c.Pix[di] = overChannel(sb, c.Pix[di], keep)
					c.Pix[di+1] = overChannel(sg, c.Pix[di+1], keep)
					c.Pix[di+2] = overChannel(sr, c.Pix[di+2], keep)
					c.Pix[di+3] = overChannel(a, c.Pix[di+3], keep)
				}
				src = src[4:]
				di += 4
			}
			continue
		}
		for x := area.Left; x < area.Right; x++ {
			sb, sg, sr, a := src[0], src[1], src[2], src[3]
			if l.Image {
				mask := imageMask(l, x, y) * ta
				if mask <= 0 {
					src, di = src[4:], di+4
					continue
				}
				if tinted || mask < 1 {
					a = unorm8(float32(a) * inv * mask)
					sr = unorm8(float32(sr) * inv * tr * mask)
					sg = unorm8(float32(sg) * inv * tg * mask)
					sb = unorm8(float32(sb) * inv * tb * mask)
				}
			}
			switch a {
			case 0:
			case 255:
				c.Pix[di], c.Pix[di+1], c.Pix[di+2], c.Pix[di+3] = sb, sg, sr, 255
			default:
				keep := 255 - uint32(a)
				c.Pix[di] = overChannel(sb, c.Pix[di], keep)
				c.Pix[di+1] = overChannel(sg, c.Pix[di+1], keep)
				c.Pix[di+2] = overChannel(sr, c.Pix[di+2], keep)
				c.Pix[di+3] = overChannel(a, c.Pix[di+3], keep)
			}
			src = src[4:]
			di += 4
		}
	}
}

// overChannel blends an already quantized premultiplied channel. The
// destination term rounds to the nearest byte, with the same saturation as
// the normalized blend when an input channel exceeds its source alpha.
func overChannel(source, destination byte, keep uint32) byte {
	return byte(min(255, uint32(source)+(uint32(destination)*keep+127)/255))
}

// imageMask is how much of device pixel (x, y) an image label draws: its rounded
// corner coverage times its opacity. A square, opaque image covers fully.
func imageMask(l *Label, x, y int) float32 {
	if !l.Image {
		return 1
	}
	mask := 1 - l.Fade
	if l.Radius > 0 {
		mask *= Coverage(scene.Rect{X: float32(l.X), Y: float32(l.Y), Width: float32(l.Width), Height: float32(l.Height)}, l.Radius, 1, x, y)
	}
	return mask
}

// drawLCDLabel tints the per-channel coverage of white text with color and
// composites it over the target, the blend the GPU's text_lcd shader does:
// each channel keeps 1 minus its own coverage, and alpha keeps 1 minus the
// coverage's luminance.
func drawLCDLabel(c *Canvas, area render.Scissor, l *Label, color scene.Color) {
	red, green, blue := uint32(unorm8(color.Red)), uint32(unorm8(color.Green)), uint32(unorm8(color.Blue))
	alpha := uint32(unorm8(color.Alpha))
	if alpha == 0 {
		return
	}
	for y := area.Top; y < area.Bottom; y++ {
		src := l.Pix[(y-l.Y)*l.Stride+(area.Left-l.X)*4:]
		di := y*c.Stride + area.Left*4
		for x := area.Left; x < area.Right; x++ {
			// The color's alpha scales every coverage, as the shader's tint does.
			coverageB := uint32(src[0]) * alpha / 255
			coverageG := uint32(src[1]) * alpha / 255
			coverageR := uint32(src[2]) * alpha / 255
			sourceAlpha := uint32(src[3]) * alpha / 255
			switch {
			case coverageR == 0 && coverageG == 0 && coverageB == 0:
			case coverageR == 255 && coverageG == 255 && coverageB == 255 && sourceAlpha == 255:
				c.Pix[di], c.Pix[di+1], c.Pix[di+2], c.Pix[di+3] = byte(blue), byte(green), byte(red), 255
			default:
				c.Pix[di] = byte((blue*coverageB + uint32(c.Pix[di])*(255-coverageB) + 127) / 255)
				c.Pix[di+1] = byte((green*coverageG + uint32(c.Pix[di+1])*(255-coverageG) + 127) / 255)
				c.Pix[di+2] = byte((red*coverageR + uint32(c.Pix[di+2])*(255-coverageR) + 127) / 255)
				c.Pix[di+3] = byte((sourceAlpha*255 + uint32(c.Pix[di+3])*(255-sourceAlpha) + 127) / 255)
			}
			src = src[4:]
			di += 4
		}
	}
}

// drawInstance paints one scene instance, cut to area.
func drawInstance(c *Canvas, area render.Scissor, rc *render.Rectangle, scale float32) {
	switch rc.Kind {
	case scene.KindTriangle:
		drawTriangle(c, area, rc, scale)
	case scene.KindShadow:
		if rc.Shadow.Blur > 0 {
			drawShadow(c, area, rc, scale)
			return
		}
		drawRectangle(c, area, rc, scale) // a shadow without blur is its casting rectangle
	default:
		drawRectangle(c, area, rc, scale)
	}
}

// pixelSpan is the range of pixel indexes [first, last) whose centers lie in [lo, hi) logical
// pixels, with the edges first snapped to a 1/256 device pixel grid as GPU rasterizers snap
// vertices, so that a shared edge is owned by exactly one side.
func pixelSpan(lo, hi, scale float32) (first, last int) {
	snap := func(v float32) float64 { return math.Floor(float64(v)*float64(scale)*256+0.5) / 256 }
	return int(math.Ceil(snap(lo) - 0.5)), int(math.Ceil(snap(hi) - 0.5))
}

// SolidPixel reports the opaque BGRA pixel a rectangle writes everywhere
// on the canvas, including clipping and pixel-center edge rounding.
func SolidPixel(rc *render.Rectangle, canvas *Canvas, scale float32) (uint32, bool) {
	if !coversDamage(rc, canvas.Bounds(), scale, canvas.Width, canvas.Height) {
		return 0, false
	}
	c := rc.Color
	return 0xff000000 | uint32(unorm8(c.Red))<<16 | uint32(unorm8(c.Green))<<8 | uint32(unorm8(c.Blue)), true
}
