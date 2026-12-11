package gfx

import "math"

// ClipRounded is Clip with the corners of bounds rounded by radius, as CSS does for an
// element with overflow hidden and a border radius. It restricts painting until the matching
// Unclip; nested clips intersect, and of several rounded ones the innermost that is open
// rounds the corners.
//
// A renderer's scissor is a rectangle, so the corners are cut where primitives are
// recorded: a filled rectangle or a filled path that reaches into a corner is cut to the
// rounded shape (its cut edge feathered like any shape's edge), and one that stays clear of
// the corners is recorded as it was. Text, images and shadows are clipped to the rectangle
// only, as are strokes: a glyph is not cut at a rounded corner.
func (canvas *Canvas) ClipRounded(bounds Rect, radius float32) {
	canvas.clips = append(canvas.clips, Clip{Bounds: bounds, Radius: max(radius, 0)})
}

// ClipScroll is ClipRounded for the view of a scroll area. A focusable control
// declared outside it is scrolled away rather than cut off: its hit stays as a
// stop of the keyboard with no area the pointer reaches (Hit.Offscreen), so Tab
// moves to it and the area brings it into view.
func (canvas *Canvas) ClipScroll(bounds Rect, radius float32) {
	canvas.clips = append(canvas.clips, Clip{Bounds: bounds, Radius: max(radius, 0), Scrolls: true})
}

// ClipRadius is the corner radius of the innermost open clip that has rounded
// corners, or 0 when none is open.
func (canvas *Canvas) ClipRadius() float32 {
	if clip, ok := canvas.roundedClip(); ok {
		return clip.Radius
	}
	return 0
}

// roundedClip is the innermost open clip that has rounded corners, if any.
func (canvas *Canvas) roundedClip() (Clip, bool) {
	base := 0
	if n := len(canvas.overlayClips); n > 0 {
		base = canvas.overlayClips[n-1]
	}
	for index := len(canvas.clips) - 1; index >= base; index-- {
		if canvas.clips[index].Radius > 0 {
			return canvas.clips[index], true
		}
	}
	return Clip{}, false
}

// reachesRoundedCorner reports whether any part of area lies in one of the four corner squares
// of the clip, the only places the rounded shape differs from its rectangle.
func (clip Clip) reachesRoundedCorner(area Rect) bool {
	b := clip.Bounds
	radius := min(clip.Radius, b.Width/2, b.Height/2)
	if radius <= 0 {
		return false
	}
	left, top := area.X < b.X+radius, area.Y < b.Y+radius
	right, bottom := area.X+area.Width > b.X+b.Width-radius, area.Y+area.Height > b.Y+b.Height-radius
	if area.X+area.Width <= b.X || area.X >= b.X+b.Width || area.Y+area.Height <= b.Y || area.Y >= b.Y+b.Height {
		return false
	}
	return (left || right) && (top || bottom)
}

// roundedShape is the polygon of bounds with its corners rounded by radius, with as many chords
// to an arc as its size needs: few for a small corner, nine at most.
func roundedShape(bounds Rect, radius float32) iconClipShape {
	var shape iconClipShape
	radius = min(max(radius, 0), min(bounds.Width, bounds.Height)/2)
	if radius <= 0 {
		for _, point := range [...]Point{
			{X: bounds.X, Y: bounds.Y}, {X: bounds.X + bounds.Width, Y: bounds.Y},
			{X: bounds.X + bounds.Width, Y: bounds.Y + bounds.Height}, {X: bounds.X, Y: bounds.Y + bounds.Height},
		} {
			shape.points[shape.count] = point
			shape.count++
		}
		return shape
	}
	steps := min(max(int(math.Ceil(float64(radius)/2)), 3), 9)
	right, bottom := bounds.X+bounds.Width-radius, bounds.Y+bounds.Height-radius
	left, top := bounds.X+radius, bounds.Y+radius
	corners := [...]struct{ x, y, from float64 }{
		{float64(right), float64(top), -math.Pi / 2},
		{float64(right), float64(bottom), 0},
		{float64(left), float64(bottom), math.Pi / 2},
		{float64(left), float64(top), math.Pi},
	}
	for _, corner := range corners {
		for step := 0; step <= steps; step++ {
			angle := corner.from + (math.Pi/2)*float64(step)/float64(steps)
			shape.points[shape.count] = Point{
				X: float32(corner.x + float64(radius)*math.Cos(angle)),
				Y: float32(corner.y + float64(radius)*math.Sin(angle)),
			}
			shape.count++
		}
	}
	return shape
}

// appendRectangleRounded records a rectangle that reaches into a corner of clip as the part of
// it inside the rounded shape. It reports false, having recorded nothing, when the rectangle
// stays clear of the corners and can be recorded as it is.
func (canvas *Canvas) appendRectangleRounded(clip Clip, bounds Rect, color Color, radius float32) bool {
	if color.Alpha <= 0 || !clip.reachesRoundedCorner(bounds) {
		return false
	}
	shape := roundedShape(clip.Bounds, clip.Radius)
	outline := roundedShape(bounds, radius)
	center := Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	layer, order := canvas.currentLayer(), canvas.nextOrder()
	scissor, hasClip := canvas.clipSnapshot()
	for index := 0; index < outline.count; index++ {
		next := outline.points[(index+1)%outline.count]
		// The fan's only outer edge is the second one: its other two meet the neighbors.
		shape.eachTriangle([3]Point{center, outline.points[index], next}, 2, func(points [3]Point, edges uint8, _ [3][3]float32) {
			canvas.triangles = append(canvas.triangles, Triangle{
				Points: points, Color: color, Layer: layer, EdgeMask: edges & triangleAllEdges,
				ClipOf: scissor, HasClip: hasClip, Order: order,
			})
		})
	}
	return true
}

// appendTriangleRounded records a filled triangle that reaches into a corner of clip as the
// pieces of it inside the rounded shape, and reports false when it stays clear of the corners.
func (canvas *Canvas) appendTriangleRounded(clip Clip, points [3]Point, color Color, edgeMask uint8) bool {
	if color.Alpha <= 0 {
		return false
	}
	box := Rect{X: min(points[0].X, points[1].X, points[2].X), Y: min(points[0].Y, points[1].Y, points[2].Y)}
	box.Width = max(points[0].X, points[1].X, points[2].X) - box.X
	box.Height = max(points[0].Y, points[1].Y, points[2].Y) - box.Y
	if !clip.reachesRoundedCorner(box) {
		return false
	}
	shape := roundedShape(clip.Bounds, clip.Radius)
	layer, order := canvas.currentLayer(), canvas.nextOrder()
	scissor, hasClip := canvas.clipSnapshot()
	shape.eachTriangle(points, edgeMask, func(piece [3]Point, edges uint8, _ [3][3]float32) {
		canvas.triangles = append(canvas.triangles, Triangle{
			Points: piece, Color: color, Layer: layer, EdgeMask: edges & triangleAllEdges,
			ClipOf: scissor, HasClip: hasClip, Order: order,
		})
	})
	return true
}
