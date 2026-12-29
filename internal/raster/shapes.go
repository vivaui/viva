package raster

import (
	"math"

	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// The shapes follow the scene shader of the GPU backends (internal/platform/*/shaders) function
// for function: a pixel is shaded when its center is inside the shape's quad, and coverage comes
// from a signed distance in logical pixels, feathered over one device pixel.

func sqrt32(v float32) float32 { return float32(math.Sqrt(float64(v))) }

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// roundedBoxDistance is the signed distance from p to a rounded box centered on the origin.
func roundedBoxDistance(px, py, halfX, halfY, radius float32) float32 {
	qx, qy := abs32(px)-halfX+radius, abs32(py)-halfY+radius
	return sqrt32(max(qx, 0)*max(qx, 0)+max(qy, 0)*max(qy, 0)) + min(max(qx, qy), 0) - radius
}

// Coverage is the fraction of the device pixel (x, y) inside the rounded
// rectangle rect (logical pixels), with the same one-device-pixel edge the
// filled shapes use. A presenter that must show something below a rounded
// corner blends the two pictures with this coverage instead of drawing the
// content and then punching the corner out of it.
func Coverage(rect scene.Rect, radius, scale float32, x, y int) float32 {
	if !(rect.Width > 0 && rect.Height > 0) || !(scale > 0) {
		return 0
	}
	radius = min(max(radius, 0), min(rect.Width, rect.Height)*0.5)
	ps := 1 / scale
	halfW, halfH := rect.Width*0.5, rect.Height*0.5
	lx := (float32(x)+0.5)*ps - rect.X
	ly := (float32(y)+0.5)*ps - rect.Y
	d := roundedBoxDistance(lx-halfW, ly-halfH, halfW, halfH, radius)
	return clamp01(0.5 - d/ps)
}

// drawRectangle paints a rectangle, rounded when it has a radius. A plain rectangle covers the
// pixels whose centers it contains and nothing is blended at its edge; a rounded one is feathered
// by the distance of each center to its outline.
func drawRectangle(c *Canvas, area render.Scissor, rc *render.Rectangle, scale float32) {
	b := rc.Bounds
	if !(b.Width > 0 && b.Height > 0) {
		return
	}
	box := intersect(area, rectangleBox(b, scale))
	if empty(box) {
		return
	}
	col := rc.Color
	radius := min(rc.Radius, min(b.Width, b.Height)*0.5)
	if !(radius > 0) {
		a := col.Alpha
		c.fill(box, col.Red*a, col.Green*a, col.Blue*a, a)
		return
	}
	ps := 1 / scale
	halfW, halfH := b.Width*0.5, b.Height*0.5
	// A pixel whose center is further than half a device pixel inside the outline is fully
	// covered. In the rows that are, the pixels between the corner arcs are all such pixels.
	// All fully covered rows have the same straight span. Submit the
	// interior once, so opaque rows can be copied and translucent ones
	// share the channel tables. Only the arcs need per-pixel coverage.
	left := max(box.Left, int(math.Ceil(float64((b.X+radius)*scale)-0.5)))
	right := min(box.Right, int(math.Floor(float64((b.X+b.Width-radius)*scale)-0.5))+1)
	middle := render.Scissor{Left: left, Right: right, Top: box.Bottom, Bottom: box.Top}
	solidRows := radius >= ps && left < right
	for y := box.Top; y < box.Bottom; y++ {
		ly := (float32(y)+0.5)*ps - b.Y
		qy := abs32(ly-halfH) - halfH + radius
		shade := func(from, to int) {
			i := y*c.Stride + from*4
			for x := from; x < to; x++ {
				lx := (float32(x)+0.5)*ps - b.X
				d := roundedBoxDistance(lx-halfW, ly-halfH, halfW, halfH, radius)
				cov := clamp01(0.5 - d/ps)
				if cov > 0 {
					a := col.Alpha * cov
					over(c.Pix, i, col.Red*a, col.Green*a, col.Blue*a, a)
				}
				i += 4
			}
		}
		if solidRows && qy <= radius-0.5*ps {
			shade(box.Left, left)
			middle.Top = min(y, middle.Top)
			middle.Bottom = y + 1
			shade(right, box.Right)
		} else {
			shade(box.Left, box.Right)
		}
	}
	c.fill(middle, col.Red*col.Alpha, col.Green*col.Alpha, col.Blue*col.Alpha, col.Alpha)
}

// drawShadow paints a soft shadow: the casting rounded rectangle moved by the offset, grown by
// the spread and blurred over a band of the blur's width either side of its edge, with the
// casting rectangle itself cut out.
func drawShadow(c *Canvas, area render.Scissor, rc *render.Rectangle, scale float32) {
	if rc.Shadow.Inset {
		drawInsetShadow(c, area, rc, scale)
		return
	}
	b, sh := rc.Bounds, rc.Shadow
	box := intersect(area, shadowBox(rc, scale))
	if empty(box) {
		return
	}
	ps := 1 / scale
	col := rc.Color
	halfX, halfY := max(b.Width*0.5+sh.Spread, 0), max(b.Height*0.5+sh.Spread, 0)
	var radius float32
	if rc.Radius > 0 {
		radius = min(max(rc.Radius+sh.Spread, 0), min(halfX, halfY))
	}
	hole := min(rc.Radius, min(b.Width, b.Height)*0.5)
	halfW, halfH := b.Width*0.5, b.Height*0.5
	for y := box.Top; y < box.Bottom; y++ {
		ly := (float32(y)+0.5)*ps - b.Y
		// What does not change along the row: the distance terms in y, and the columns of the casting
		// rectangle that are further than half a device pixel inside it, where the cut-out leaves
		// nothing of the shadow.
		sy := abs32(ly-halfH-sh.OffsetY) - halfY + radius
		hy := abs32(ly-halfH) - halfH + hole
		// Along a straight edge both distances depend only on y. Across
		// the opaque interior even the shadow distance is irrelevant.
		// Use the same sample centers as the scalar path at both ends.
		cut := hy <= hole-0.5*ps
		edge := min(float32(0), hole-0.5*ps)
		left, right := hole-edge, b.Width-hole+edge
		if !cut {
			inset := radius - min(sy, 0)
			left = max(left, halfW+sh.OffsetX-halfX+inset)
			right = min(right, halfW+sh.OffsetX+halfX-inset)
		}
		from := max(box.Left, int(math.Ceil(float64((b.X+left)*scale))))
		to := min(box.Right, int(math.Floor(float64((b.X+right)*scale))))
		shade := func(start, end int) {
			i := y*c.Stride + start*4
			for x := start; x < end; x++ {
				lx := (float32(x)+0.5)*ps - b.X
				sx := abs32(lx-halfW-sh.OffsetX) - halfX + radius
				d := sqrt32(max(sx, 0)*max(sx, 0)+max(sy, 0)*max(sy, 0)) + min(max(sx, sy), 0) - radius
				t := clamp01(0.5 - d/(2*sh.Blur))
				if t > 0 {
					alpha := t * t * (3 - 2*t)
					hx := abs32(lx-halfW) - halfW + hole
					inside := sqrt32(max(hx, 0)*max(hx, 0)+max(hy, 0)*max(hy, 0)) + min(max(hx, hy), 0) - hole
					alpha *= 1 - clamp01(0.5-inside/ps)
					alpha *= col.Alpha
					if alpha > 0 {
						over(c.Pix, i, col.Red*alpha, col.Green*alpha, col.Blue*alpha, alpha)
					}
				}
				i += 4
			}
		}
		if to <= from {
			shade(box.Left, box.Right)
			continue
		}
		shade(box.Left, from)
		if !cut {
			t := clamp01(0.5 - (sy-radius)/(2*sh.Blur))
			alpha := t * t * (3 - 2*t) * (1 - clamp01(0.5-(hy-hole)/ps)) * col.Alpha
			if alpha > 0 {
				c.fill(render.Scissor{Left: from, Top: y, Right: to, Bottom: y + 1}, col.Red*alpha, col.Green*alpha, col.Blue*alpha, alpha)
			}
		}
		shade(to, box.Right)
	}
}

// drawInsetShadow paints an inset soft shadow strictly inside the casting rounded
// rectangle, darkening the region outside the cavity shrunk by Spread and shifted by
// OffsetX/OffsetY. Blur == 0 is guarded by one device pixel so crisp inner shadows work.
func drawInsetShadow(c *Canvas, area render.Scissor, rc *render.Rectangle, scale float32) {
	b, sh := rc.Bounds, rc.Shadow
	box := intersect(area, rectangleBox(b, scale))
	if empty(box) {
		return
	}
	ps := 1 / scale
	col := rc.Color
	halfW, halfH := b.Width*0.5, b.Height*0.5
	rawHalfX, rawHalfY := halfW-sh.Spread, halfH-sh.Spread
	collapsed := rawHalfX <= 0 || rawHalfY <= 0
	var radius float32
	if !collapsed && rc.Radius > 0 {
		radius = min(max(rc.Radius-sh.Spread, 0), min(rawHalfX, rawHalfY))
	}
	hole := min(rc.Radius, min(halfW, halfH))
	denom := max(2*sh.Blur, ps)
	for y := box.Top; y < box.Bottom; y++ {
		ly := (float32(y)+0.5)*ps - b.Y
		sy := abs32(ly-halfH-sh.OffsetY) - rawHalfY + radius
		hy := abs32(ly-halfH) - halfH + hole
		i := y*c.Stride + box.Left*4
		for x := box.Left; x < box.Right; x++ {
			lx := (float32(x)+0.5)*ps - b.X
			var alpha float32
			if collapsed {
				alpha = 1
			} else {
				sx := abs32(lx-halfW-sh.OffsetX) - rawHalfX + radius
				d := sqrt32(max(sx, 0)*max(sx, 0)+max(sy, 0)*max(sy, 0)) + min(max(sx, sy), 0) - radius
				t := clamp01(0.5 + d/denom)
				alpha = t * t * (3 - 2*t)
			}
			if alpha > 0 {
				hx := abs32(lx-halfW) - halfW + hole
				inside := sqrt32(max(hx, 0)*max(hx, 0)+max(hy, 0)*max(hy, 0)) + min(max(hx, hy), 0) - hole
				alpha *= clamp01(0.5 - inside/ps)
				alpha *= col.Alpha
				if alpha > 0 {
					over(c.Pix, i, col.Red*alpha, col.Green*alpha, col.Blue*alpha, alpha)
				}
			}
			i += 4
		}
	}
}

func cross2(ax, ay, bx, by float32) float32 { return ax*by - ay*bx }

// edgeDistance is the signed distance from p to the line through from and to, positive on the
// side the edge turns toward.
func edgeDistance(px, py, fx, fy, tx, ty float32) float32 {
	ex, ey := tx-fx, ty-fy
	length := max(sqrt32(ex*ex+ey*ey), 1e-6)
	return (ex*(py-fy) - ey*(px-fx)) / length
}

func segmentDistance(px, py, ax, ay, bx, by float32) float32 {
	ex, ey := bx-ax, by-ay
	along := clamp01(((px-ax)*ex + (py-ay)*ey) / max(ex*ex+ey*ey, 1e-12))
	dx, dy := px-ax-along*ex, py-ay-along*ey
	return sqrt32(dx*dx + dy*dy)
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

// drawTriangle paints a triangle of a mesh. EdgeMask names the edges on the silhouette, which are
// feathered over one device pixel; an edge it does not name is shared with another triangle and is
// cut exactly, by the top-left rule, so that the two meet with no gap and no overlap.
func drawTriangle(c *Canvas, area render.Scissor, rc *render.Rectangle, scale float32) {
	pts := rc.Points
	ax, ay := pts[0].X, pts[0].Y
	bx, by := pts[1].X, pts[1].Y
	cx, cy := pts[2].X, pts[2].Y
	abx, aby, acx, acy := bx-ax, by-ay, cx-ax, cy-ay
	bcx, bcy := cx-bx, cy-by
	area2 := cross2(abx, aby, acx, acy)
	longest2 := max(abx*abx+aby*aby, max(acx*acx+acy*acy, bcx*bcx+bcy*bcy))
	if !(finite(ax) && finite(ay) && finite(bx) && finite(by) && finite(cx) && finite(cy) && finite(area2) && finite(longest2)) || abs32(area2) < 1e-8 {
		return
	}
	edgeMask := uint32(rc.EdgeMask & 7)
	bounded := edgeMask != 7 || abs32(area2) < longest2*0.125
	ps := 1 / scale
	lowX := min(ax, min(bx, cx)) - 0.5*ps
	lowY := min(ay, min(by, cy)) - 0.5*ps
	highX := max(ax, max(bx, cx)) + 0.5*ps
	highY := max(ay, max(by, cy)) + 0.5*ps
	box := intersect(area, triangleBox(&pts, scale))
	if empty(box) {
		return
	}
	colors := rc.VertexColors()
	orientation := float32(-1)
	if cross2(bx-ax, by-ay, cx-ax, cy-ay) > 0 {
		orientation = 1
	}
	coveragePoints, coverageFlags := pts, rc.EdgeMask
	coverageOrientation := orientation
	source, hasSource := rc.StrokeCoverage()
	if hasSource {
		coveragePoints, coverageFlags = source.Points, source.EdgeMask
		a, b, c := coveragePoints[0], coveragePoints[1], coveragePoints[2]
		if cross2(b.X-a.X, b.Y-a.Y, c.X-a.X, c.Y-a.Y) > 0 {
			coverageOrientation = 1
		} else {
			coverageOrientation = -1
		}
	}
	strokeQuad := coverageFlags&scene.StrokeQuadEdgeMask != 0
	coverageEdges := coverageFlags & 7
	fa, fb, fc := coveragePoints[0], coveragePoints[1], coveragePoints[2]
	var strokeWidth, oppositeX, oppositeY, oppositeEndX, oppositeEndY float32
	firstHalf := coverageEdges&1 != 0
	if strokeQuad {
		if firstHalf {
			strokeWidth = coverageOrientation * edgeDistance(fc.X, fc.Y, fa.X, fa.Y, fb.X, fb.Y)
			oppositeX, oppositeY = fc.X, fc.Y
			oppositeEndX, oppositeEndY = fc.X+(fb.X-fa.X), fc.Y+(fb.Y-fa.Y)
		} else {
			strokeWidth = coverageOrientation * edgeDistance(fb.X, fb.Y, fc.X, fc.Y, fa.X, fa.Y)
			oppositeX, oppositeY = fb.X, fb.Y
			oppositeEndX, oppositeEndY = fb.X+(fa.X-fc.X), fb.Y+(fa.Y-fc.Y)
		}
	}
	px := [3][2]float32{{ax, ay}, {bx, by}, {cx, cy}}
	for y := box.Top; y < box.Bottom; y++ {
		dy := float32(y) + 0.5
		py := dy * ps
		i := y*c.Stride + box.Left*4
	pixels:
		for x := box.Left; x < box.Right; x, i = x+1, i+4 {
			dx := float32(x) + 0.5
			ppx := dx * ps
			if ppx < lowX || ppx > highX || py < lowY || py > highY {
				continue
			}
			if bounded {
				for e := uint32(0); e < 3; e++ {
					if edgeMask&(1<<e) != 0 {
						continue
					}
					a, b := px[e], px[(e+1)%3]
					a[0], a[1], b[0], b[1] = a[0]/ps, a[1]/ps, b[0]/ps, b[1]/ps
					direction := orientation
					if a[0] > b[0] || (a[0] == b[0] && a[1] > b[1]) {
						a, b = b, a
						direction = -direction
					}
					ex, ey := b[0]-a[0], b[1]-a[1]
					side := direction * cross2(ex, ey, dx-a[0], dy-a[1])
					ex, ey = ex*direction, ey*direction
					topLeft := ey < 0 || (ey == 0 && ex > 0)
					if side < 0 || (side == 0 && !topLeft) {
						continue pixels
					}
				}
			}
			const far = 1e6
			d0, d1, d2 := float32(far), float32(far), float32(far)
			if coverageEdges&1 != 0 {
				d0 = coverageOrientation * edgeDistance(ppx, py, fa.X, fa.Y, fb.X, fb.Y)
			}
			if coverageEdges&2 != 0 {
				d1 = coverageOrientation * edgeDistance(ppx, py, fb.X, fb.Y, fc.X, fc.Y)
			}
			if coverageEdges&4 != 0 {
				d2 = coverageOrientation * edgeDistance(ppx, py, fc.X, fc.Y, fa.X, fa.Y)
			}
			inside := min(d0, min(d1, d2))
			if strokeQuad {
				// The internal diagonal determines ownership only. The opposite
				// side can be closer to a pixel center even in this half.
				longEdge := d2
				if firstHalf {
					longEdge = d0
				}
				inside = min(inside, strokeWidth-longEdge)
			}
			if inside < 0 {
				// The clipped mesh still supplies the visible line segments
				// for outward feathering. The source's longer segments could
				// extend a fringe past the end of the cut.
				s0, s1, s2 := float32(far), float32(far), float32(far)
				if edgeMask&1 != 0 {
					s0 = segmentDistance(ppx, py, ax, ay, bx, by)
				}
				if edgeMask&2 != 0 {
					s1 = segmentDistance(ppx, py, bx, by, cx, cy)
				}
				if edgeMask&4 != 0 {
					s2 = segmentDistance(ppx, py, cx, cy, ax, ay)
				}
				outside := min(s0, min(s1, s2))
				if strokeQuad && !hasSource {
					outside = min(outside, segmentDistance(ppx, py, oppositeX, oppositeY, oppositeEndX, oppositeEndY))
				}
				inside = -outside
			}
			coverage := float32(1)
			if coverageEdges != 0 {
				coverage = clamp01(0.5 + inside/ps)
			}
			// The color at this point of a shaded face (flat when the three are equal).
			ox, oy := ppx-ax, py-ay
			wb, wc := cross2(ox, oy, acx, acy)/area2, cross2(abx, aby, ox, oy)/area2
			shade := func(c0, c1, c2 float32) float32 { return clamp01(c0 + wb*(c1-c0) + wc*(c2-c0)) }
			r := shade(colors[0].Red, colors[1].Red, colors[2].Red)
			g := shade(colors[0].Green, colors[1].Green, colors[2].Green)
			bl := shade(colors[0].Blue, colors[1].Blue, colors[2].Blue)
			al := shade(colors[0].Alpha, colors[1].Alpha, colors[2].Alpha) * coverage
			if al > 0 {
				over(c.Pix, i, r*al, g*al, bl*al, al)
			}
		}
	}
}

// Box is the rectangle of device pixels outside which an instance paints nothing at scale, before
// any clip of its own: a conservative bound that a caller keeping a damage region adds for the
// instance it replaced or put in place. It can be empty.
func Box(rc *render.Rectangle, scale float32) render.Scissor {
	if !(scale > 0) {
		scale = 1
	}
	switch rc.Kind {
	case scene.KindTriangle:
		return triangleBox(&rc.Points, scale)
	case scene.KindShadow:
		if rc.Shadow.Blur > 0 || rc.Shadow.Inset {
			return shadowBox(rc, scale)
		}
	}
	return rectangleBox(rc.Bounds, scale)
}

func rectangleBox(b scene.Rect, scale float32) render.Scissor {
	x0, x1 := pixelSpan(b.X, b.X+b.Width, scale)
	y0, y1 := pixelSpan(b.Y, b.Y+b.Height, scale)
	return render.Scissor{Left: x0, Top: y0, Right: x1, Bottom: y1}
}

func shadowBox(rc *render.Rectangle, scale float32) render.Scissor {
	b := rc.Bounds
	extent := rc.Shadow.Extent()
	x0, x1 := pixelSpan(b.X-extent, b.X+b.Width+extent, scale)
	y0, y1 := pixelSpan(b.Y-extent, b.Y+b.Height+extent, scale)
	return render.Scissor{Left: x0, Top: y0, Right: x1, Bottom: y1}
}

func triangleBox(pts *[3]scene.Point, scale float32) render.Scissor {
	ps := 1 / scale
	lowX := min(pts[0].X, min(pts[1].X, pts[2].X)) - 0.5*ps
	lowY := min(pts[0].Y, min(pts[1].Y, pts[2].Y)) - 0.5*ps
	highX := max(pts[0].X, max(pts[1].X, pts[2].X)) + 0.5*ps
	highY := max(pts[0].Y, max(pts[1].Y, pts[2].Y)) + 0.5*ps
	return render.Scissor{
		Left: int(math.Ceil(float64(lowX*scale) - 0.5)), Top: int(math.Ceil(float64(lowY*scale) - 0.5)),
		Right: int(math.Floor(float64(highX*scale)-0.5)) + 1, Bottom: int(math.Floor(float64(highY*scale)-0.5)) + 1,
	}
}
