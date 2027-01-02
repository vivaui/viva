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
	// Turned marks a picture of SourceWidth by SourceHeight pixels drawn into the
	// parallelogram of Turn. X, Y, Width and Height are then the box around it.
	Turned bool
	Turn   Turn
}

// Turn is where a turned picture lands, in device pixels: its top left corner from
// the corner of the label's box, and its top and left edges from there.
type Turn struct{ X, Y, AcrossX, AcrossY, DownX, DownY float32 }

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
	c.clearRegion(damage, clear)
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
				drawLabel(c, damage, &labels[r.order[li]])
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

func (c *Canvas) clearRegion(s render.Scissor, color scene.Color) {
	px := [4]byte{unorm8(color.Blue), unorm8(color.Green), unorm8(color.Red), unorm8(color.Alpha)}
	row := c.Pix[s.Top*c.Stride+s.Left*4 : s.Top*c.Stride+s.Right*4]
	for i := 0; i < len(row); i += 4 {
		copy(row[i:i+4], px[:])
	}
	for y := s.Top + 1; y < s.Bottom; y++ {
		copy(c.Pix[y*c.Stride+s.Left*4:], row)
	}
}

func drawLabel(c *Canvas, damage render.Scissor, l *Label) {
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
	if l.Image && l.Fade >= 1 {
		return
	}
	if l.Turned {
		drawTurnedLabel(c, area, l)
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

func drawScaledBitmap(canvas *Canvas, area render.Scissor, label *Label) {
	width, height := label.SourceWidth, label.SourceHeight
	if height <= 0 || label.Stride/4 < width || len(label.Pix) < width*4 ||
		height-1 > (len(label.Pix)-width*4)/label.Stride {
		return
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
			mask := imageMask(label, x, y)
			if mask <= 0 {
				continue
			}
			var sample [4]float32
			for channel := range sample {
				top := float32(label.Pix[upper*label.Stride+left*4+channel])*(1-weightX) + float32(label.Pix[upper*label.Stride+right*4+channel])*weightX
				bottom := float32(label.Pix[lower*label.Stride+left*4+channel])*(1-weightX) + float32(label.Pix[lower*label.Stride+right*4+channel])*weightX
				sample[channel] = (top*(1-weightY) + bottom*weightY) * (1.0 / 255)
			}
			over(canvas.Pix, y*canvas.Stride+x*4, sample[2]*mask, sample[1]*mask, sample[0]*mask, sample[3]*mask)
		}
	}
}

// drawTurnedLabel composites a premultiplied picture into a parallelogram, each
// pixel of it from the four of the picture that are around where it falls.
func drawTurnedLabel(c *Canvas, area render.Scissor, l *Label) {
	width, height, t := l.SourceWidth, l.SourceHeight, l.Turn
	det := float64(t.AcrossX*t.DownY - t.AcrossY*t.DownX)
	if det == 0 || width <= 0 || height <= 0 || l.Stride < width*4 || len(l.Pix) < (height-1)*l.Stride+width*4 {
		return
	}
	// Around the picture there is nothing.
	at := func(x, y, channel int) float32 {
		if x < 0 || y < 0 || x >= width || y >= height {
			return 0
		}
		return float32(l.Pix[y*l.Stride+x*4+channel])
	}
	for y := area.Top; y < area.Bottom; y++ {
		for x := area.Left; x < area.Right; x++ {
			px, py := float64(x-l.X)+0.5-float64(t.X), float64(y-l.Y)+0.5-float64(t.Y)
			u := (px*float64(t.DownY) - py*float64(t.DownX)) / det * float64(width)
			v := (py*float64(t.AcrossX) - px*float64(t.AcrossY)) / det * float64(height)
			if u <= -0.5 || v <= -0.5 || u >= float64(width)+0.5 || v >= float64(height)+0.5 {
				continue
			}
			left, upper := int(math.Floor(u-0.5)), int(math.Floor(v-0.5))
			wx, wy := float32(u-0.5-float64(left)), float32(v-0.5-float64(upper))
			var sample [4]float32
			for channel := range sample {
				top := at(left, upper, channel)*(1-wx) + at(left+1, upper, channel)*wx
				bottom := at(left, upper+1, channel)*(1-wx) + at(left+1, upper+1, channel)*wx
				sample[channel] = (top*(1-wy) + bottom*wy) * (1.0 / 255)
			}
			if sample[3] > 0 {
				over(c.Pix, y*c.Stride+x*4, sample[2], sample[1], sample[0], sample[3])
			}
		}
	}
}

// drawPremultipliedLabel composites an image already in its color, as every
// bitmap and grayscale text is.
func drawPremultipliedLabel(c *Canvas, area render.Scissor, l *Label) {
	const inv = 1.0 / 255
	for y := area.Top; y < area.Bottom; y++ {
		src := l.Pix[(y-l.Y)*l.Stride+(area.Left-l.X)*4:]
		di := y*c.Stride + area.Left*4
		for x := area.Left; x < area.Right; x++ {
			sr, sg, sb, a := src[0], src[1], src[2], src[3]
			if l.Image {
				mask := imageMask(l, x, y)
				if mask <= 0 {
					src, di = src[4:], di+4
					continue
				}
				if mask < 1 {
					a = unorm8(float32(a) * inv * mask)
					sr = unorm8(float32(sr) * inv * mask)
					sg = unorm8(float32(sg) * inv * mask)
					sb = unorm8(float32(sb) * inv * mask)
				}
			}
			switch a {
			case 0:
			case 255:
				c.Pix[di], c.Pix[di+1], c.Pix[di+2], c.Pix[di+3] = sr, sg, sb, 255
			default:
				k := 1 - float32(a)*inv
				c.Pix[di] = unorm8(float32(sr)*inv + float32(c.Pix[di])*inv*k)
				c.Pix[di+1] = unorm8(float32(sg)*inv + float32(c.Pix[di+1])*inv*k)
				c.Pix[di+2] = unorm8(float32(sb)*inv + float32(c.Pix[di+2])*inv*k)
				c.Pix[di+3] = unorm8(float32(a)*inv + float32(c.Pix[di+3])*inv*k)
			}
			src = src[4:]
			di += 4
		}
	}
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
