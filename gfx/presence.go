package gfx

import (
	"math"
	"slices"
	"unsafe"
)

// Presence describes how one overlay enters and leaves: a dialog fading in and
// out while it grows from 95% of its size, a menu sliding a few pixels from the
// edge it opens on, a sheet sliding in from the side. It is the shape of the
// animation, not the state of it; the canvas keeps the state (see
// Canvas.BeginPresence).
type Presence struct {
	// Motion is the duration and curve of entering and of leaving. A zero
	// duration disables the transition.
	Motion Motion
	// Fade multiplies the opacity of everything in the overlay by its progress.
	Fade bool
	// Scale is the size of the overlay at the start of entering and the end of
	// leaving, as a fraction of its own: 0.95 is Tailwind's zoom-95. Zero and one
	// leave the size alone.
	Scale float32
	// SlideIn is where the overlay sits relative to its place when it starts to
	// enter, and SlideOut where it ends up when it has left, in logical pixels.
	// A menu slides in a few pixels from its trigger and just fades out; a sheet
	// slides both ways. An overlay that is turned around halfway jumps by the
	// difference of the two at that moment, which is why they are small.
	SlideIn, SlideOut Point
}

func (presence Presence) moves() bool {
	return presence.Fade || (presence.Scale > 0 && presence.Scale != 1) || presence.SlideIn != Point{} || presence.SlideOut != Point{}
}

// presenceOpen is a group begun and not yet ended in the current paint pass: the
// entry it animates and where its primitives start in the canvas's lists.
type presenceOpen struct {
	// entry indexes motionState.presences; -1 for a group that does not animate.
	entry                                int
	rectangles, triangles, images, texts int
	runs                                 int
	shadows                              int
	hits                                 int
	hoverHints                           int
	// order is the canvas's last paint order when the group opened. The
	// snapshot stores its primitives relative to it.
	order uint32
	// pose is what BeginPose asked for; unused by a presence.
	pose poseTarget
}

// hitMotion is the placement a moving presence applies to one hit, as scale
// and translation. It is the same transform the painted rectangles and text
// take, so a native overlay anchored to the hit follows them.
type hitMotion struct {
	scale  float32
	offset Point
}

func (transform presenceTransform) hitMotion() hitMotion {
	// A zero declaration has already resolved to one. A sampled zero
	// collapses the anchor to the pivot along with the painted panel.
	scale := transform.scale
	return hitMotion{
		scale: scale,
		offset: Point{
			X: transform.pivot.X - transform.pivot.X*scale + transform.offset.X,
			Y: transform.pivot.Y - transform.pivot.Y*scale + transform.offset.Y,
		},
	}
}

func (motion hitMotion) moves() bool {
	return motion.scale != 1 || motion.offset != (Point{})
}

func (motion hitMotion) rect(rect Rect) Rect {
	return Rect{
		X:      rect.X*motion.scale + motion.offset.X,
		Y:      rect.Y*motion.scale + motion.offset.Y,
		Width:  rect.Width * motion.scale,
		Height: rect.Height * motion.scale,
	}
}

// after composes outer after motion, in the order nested presences apply: an
// inner popup moves first and the dialog around it moves the result.
func (motion hitMotion) after(outer hitMotion) hitMotion {
	return hitMotion{
		scale: motion.scale * outer.scale,
		offset: Point{
			X: motion.offset.X*outer.scale + outer.offset.X,
			Y: motion.offset.Y*outer.scale + outer.offset.Y,
		},
	}
}

type hitMotionEntry struct {
	index  int
	motion hitMotion
}

// presenceSnapshot is what an overlay painted in its last frame, untouched by
// its transition: what a leaving overlay is drawn from after the application has
// stopped painting it. Primitive orders are relative to the start of the group.
type presenceSnapshot struct {
	rectangles []Rectangle
	shadows    []Shadow
	triangles  []Triangle
	images     []Image
	texts      []Text
	runs       []TextRun
}

// presenceEntry is one overlay that is open or leaving. Its progress is a
// motionSlot: 0 is gone, 1 is fully shown.
type presenceEntry struct {
	motionSlot
	presence Presence
	pivot    Point
	snapshot presenceSnapshot
	// captured says EndPresence has copied a frame. A group never ended has
	// nothing to leave with, and is dropped when the application stops painting it.
	captured bool
}

// BeginPresence starts the group of primitives that make up one overlay (or one
// part of it, such as its backdrop) and gives it an entrance and an exit. id
// names the overlay and slot distinguishes the parts of one overlay that move
// differently; pivot is the point the overlay grows from. Everything the canvas
// paints until the matching EndPresence belongs to the group.
//
// While the application keeps painting the group, it fades and moves in from its
// first frame, and a frame later is simply there. When the application stops
// painting it, the canvas keeps drawing the last frame it painted, fading and
// moving it out, until it is gone: the application needs no state for a
// leaving overlay, and the leaving overlay is only a picture. It has no hit
// regions, no focus scope, no Escape target, so it never takes a press or the
// keyboard from what is under it. If the application paints the group again
// while it leaves, it turns around from where it is.
//
// This is the one place the canvas keeps something its application no longer
// paints ("state follows what is painted"). It
// holds a copy of the group's last frame while the group is open, and drops it
// when the exit ends.
//
// A group does not animate, and BeginPresence costs a stack push, with ID zero
// (a static preview), without a clock, outside BeginFrame and EndFrame, under
// reduced motion, and for a presence without a duration or without effect: the
// overlay is then just painted and just gone. Images are moved but not faded,
// for a Bitmap has no opacity.
func (canvas *Canvas) BeginPresence(id ID, slot uint8, presence Presence, pivot Point) {
	state := &canvas.motion
	open := presenceOpen{
		entry:      -1,
		rectangles: len(canvas.rectangles), triangles: len(canvas.triangles), images: len(canvas.images),
		texts: len(canvas.texts), runs: len(canvas.runs), shadows: len(canvas.shadows),
		hits: len(canvas.hits), hoverHints: len(canvas.hoverHints), order: canvas.order,
	}
	if state.active && !state.reduce && !id.IsZero() && presence.Motion.Duration > 0 && presence.moves() {
		now := state.frameTime()
		index := state.presenceFor(id, slot)
		if index < 0 {
			// An overlay that opens enters, unlike a control that appears on a
			// page: opening is the event the user asked for.
			state.presences = append(state.presences, presenceEntry{motionSlot: motionSlot{
				id: id, slot: slot, from: 0, to: 0, start: now,
			}})
			index = len(state.presences) - 1
		}
		entry := &state.presences[index]
		entry.seen = state.frame
		entry.presence, entry.pivot = presence, pivot
		if entry.to != 1 {
			entry.retarget(now, 1, presence.Motion)
		}
		open.entry = index
		canvas.noteTransition(transitionPresence, id, slot)
	}
	state.open = append(state.open, open)
}

// EndPresence closes the group opened by BeginPresence. A group that is still
// entering is faded and moved here, in place, after its last primitive.
func (canvas *Canvas) EndPresence() {
	state := &canvas.motion
	if len(state.open) == 0 {
		return
	}
	open := state.open[len(state.open)-1]
	state.open = state.open[:len(state.open)-1]
	if open.entry < 0 || open.entry >= len(state.presences) {
		return
	}
	entry := &state.presences[open.entry]
	if !entry.captured && len(state.sparePresences) != 0 {
		entry.snapshot = state.takePresenceBuffers(canvas, open)
	}
	entry.snapshot.capture(canvas, open)
	entry.captured = true
	now := state.frameTime()
	progress := entry.value(now)
	if !entry.settled(now) {
		state.animating = true
		canvas.noteTime() // an overlay on its way in must be painted until it is there
	}
	if progress != 1 {
		entry.presence.apply(canvas, open, entry.pivot, progress, false)
		state.recordHitMotions(canvas, open, entry.presence.transform(entry.pivot, progress, false).hitMotion())
	}
}

// transform returns the placement and opacity of the group at progress.
// leaving selects the exit slide.
func (presence Presence) transform(pivot Point, progress float32, leaving bool) presenceTransform {
	transform := presenceTransform{pivot: pivot, scale: 1, alpha: 1}
	if presence.Scale > 0 && presence.Scale != 1 {
		// Keep overshoot in either direction, stopping at an empty panel.
		transform.scale = max(0, presence.Scale+(1-presence.Scale)*progress)
	}
	slide := presence.SlideIn
	if leaving {
		slide = presence.SlideOut
	}
	transform.offset = Point{X: slide.X * (1 - progress), Y: slide.Y * (1 - progress)}
	if presence.Fade {
		if !(progress > 0) {
			transform.alpha = 0
		} else if progress < 1 {
			transform.alpha = progress
		}
	}
	return transform
}

// recordHitMotions keeps the transform of every hit the group painted, so a
// native overlay anchored to a control moves with it. Nested groups compose in
// the order they end: an inner group records first, the outer one adds its
// placement to it.
func (state *motionState) recordHitMotions(canvas *Canvas, open presenceOpen, motion hitMotion) {
	if !motion.moves() {
		return
	}
	for index := open.hits; index < len(canvas.hits); index++ {
		existing := -1
		for entry := len(state.hitMotions) - 1; entry >= 0; entry-- {
			if state.hitMotions[entry].index == index {
				existing = entry
				break
			}
		}
		if existing >= 0 {
			state.hitMotions[existing].motion = state.hitMotions[existing].motion.after(motion)
			continue
		}
		state.hitMotions = append(state.hitMotions, hitMotionEntry{index: index, motion: motion})
	}
}

// HitPresenceRect moves rect by the presence that painted the hit at index in
// Canvas.Hits, and reports whether that hit is inside a moving presence. A
// native overlay anchored to a control (a text editor's frame and caret) uses
// it to follow the control while its overlay slides or grows, instead of
// staying at the place the control will occupy once the motion ends.
func (canvas *Canvas) HitPresenceRect(index int, rect Rect) (Rect, bool) {
	if rect == (Rect{}) || index < 0 || index >= len(canvas.hits) {
		return Rect{}, false
	}
	for entry := len(canvas.motion.hitMotions) - 1; entry >= 0; entry-- {
		if canvas.motion.hitMotions[entry].index != index {
			continue
		}
		motion := canvas.motion.hitMotions[entry].motion
		if !motion.moves() {
			return Rect{}, false
		}
		return motion.rect(rect), true
	}
	return Rect{}, false
}

// presenceFor finds the entry of an overlay part.
func (state *motionState) presenceFor(id ID, slot uint8) int {
	for index := range state.presences {
		if state.presences[index].id == id && state.presences[index].slot == slot {
			return index
		}
	}
	return -1
}

// leave closes the paint pass for overlays: an entry the pass did not paint
// starts to leave, and one that is leaving is drawn from its snapshot at its
// progress. An entry whose exit has finished is released.
func (state *motionState) leave(canvas *Canvas) {
	state.open = state.open[:0]
	if len(state.presences) == 0 {
		return
	}
	if state.clock == nil || state.reduce {
		clear(state.presences)
		state.presences = state.presences[:0]
		return
	}
	now := state.frameTime()
	kept := state.presences[:0]
	for _, entry := range state.presences {
		if entry.seen != state.frame {
			if !entry.captured {
				continue
			}
			if entry.to != 0 {
				entry.retarget(now, 0, entry.presence.Motion)
			}
			if entry.settled(now) {
				state.recyclePresence(entry.snapshot)
				continue
			}
			state.animating = true
			entry.snapshot.replay(canvas, entry.presence, entry.pivot, entry.value(now))
		}
		kept = append(kept, entry)
	}
	clear(state.presences[len(kept):])
	state.presences = kept
}

// A dialog normally has two independent transitions, its background and
// its panel. Keep enough scratch for that pair, never a page-sized buffer.
// Shrink and disabling animation release even these cleared arrays.
const maxPresenceScratch = 8 << 10

func presenceBytes[T any](items []T) int {
	var elem T
	return cap(items) * int(unsafe.Sizeof(elem))
}

func (s *presenceSnapshot) bytes() int {
	return presenceBytes(s.rectangles) + presenceBytes(s.shadows) + presenceBytes(s.triangles) +
		presenceBytes(s.images) + presenceBytes(s.texts) + presenceBytes(s.runs)
}

func (state *motionState) recyclePresence(s presenceSnapshot) {
	if size := s.bytes(); size == 0 || size > maxPresenceScratch {
		return
	}
	if len(state.sparePresences) == 2 {
		// Replace the oldest so a pair of small overlays cannot permanently
		// prevent another size or mix of primitives from being reused.
		state.sparePresences = slices.Delete(state.sparePresences, 0, 1)
	}
	clear(s.rectangles)
	s.rectangles = s.rectangles[:0]
	clear(s.shadows)
	s.shadows = s.shadows[:0]
	clear(s.triangles)
	s.triangles = s.triangles[:0]
	clear(s.images)
	s.images = s.images[:0]
	clear(s.texts)
	s.texts = s.texts[:0]
	clear(s.runs)
	s.runs = s.runs[:0]

	state.sparePresences = append(state.sparePresences, s)
}

// Match by capacity, independent of overlay identity or the order in
// which groups close. Reserve the larger buffers for a larger group.
func (state *motionState) takePresenceBuffers(c *Canvas, open presenceOpen) presenceSnapshot {
	best := -1
	for i := range state.sparePresences {
		s := &state.sparePresences[i]
		if cap(s.rectangles) < len(c.rectangles)-open.rectangles ||
			cap(s.shadows) < len(c.shadows)-open.shadows ||
			cap(s.triangles) < len(c.triangles)-open.triangles ||
			cap(s.images) < len(c.images)-open.images ||
			cap(s.texts) < len(c.texts)-open.texts ||
			cap(s.runs) < len(c.runs)-open.runs {
			continue
		}
		if best < 0 || s.bytes() < state.sparePresences[best].bytes() {
			best = i
		}
	}
	if best < 0 {
		return presenceSnapshot{}
	}
	got := state.sparePresences[best]
	state.sparePresences = slices.Delete(state.sparePresences, best, best+1)
	return got
}

// A shorter frame of an open overlay must not keep the old frame's
// pixels, label strings or stroke coverage alive beyond its new length.
func capturePresenceList[T any](dst, src []T) []T {
	if len(src) < len(dst) {
		clear(dst[len(src):])
	}
	return append(dst[:0], src...)
}

// capture copies what the group painted since open.
func (snapshot *presenceSnapshot) capture(canvas *Canvas, open presenceOpen) {
	snapshot.rectangles = capturePresenceList(snapshot.rectangles, canvas.rectangles[open.rectangles:])
	for index := range snapshot.rectangles {
		snapshot.rectangles[index].Order -= open.order
	}
	snapshot.shadows = capturePresenceList(snapshot.shadows, canvas.shadows[open.shadows:])
	for index := range snapshot.shadows {
		snapshot.shadows[index].Order -= open.order
	}
	snapshot.triangles = capturePresenceList(snapshot.triangles, canvas.triangles[open.triangles:])
	for index := range snapshot.triangles {
		snapshot.triangles[index].Order -= open.order
	}
	snapshot.images = capturePresenceList(snapshot.images, canvas.images[open.images:])
	for index := range snapshot.images {
		snapshot.images[index].Order -= open.order
	}
	snapshot.texts = capturePresenceList(snapshot.texts, canvas.texts[open.texts:])
	for index := range snapshot.texts {
		snapshot.texts[index].Order -= open.order
		if snapshot.texts[index].RunCount > 0 {
			snapshot.texts[index].RunFirst -= int32(open.runs)
		}
	}
	snapshot.runs = capturePresenceList(snapshot.runs, canvas.runs[open.runs:])
}

// replay appends the snapshot to the canvas, moved and faded to progress.
func (snapshot *presenceSnapshot) replay(canvas *Canvas, presence Presence, pivot Point, progress float32) {
	open := presenceOpen{
		rectangles: len(canvas.rectangles), triangles: len(canvas.triangles), images: len(canvas.images),
		texts: len(canvas.texts), runs: len(canvas.runs), shadows: len(canvas.shadows),
		hoverHints: len(canvas.hoverHints), order: canvas.order,
	}
	base := canvas.order
	order := base
	canvas.rectangles = append(canvas.rectangles, snapshot.rectangles...)
	for index := open.rectangles; index < len(canvas.rectangles); index++ {
		canvas.rectangles[index].Order += base
		order = max(order, canvas.rectangles[index].Order)
	}
	canvas.shadows = append(canvas.shadows, snapshot.shadows...)
	for index := open.shadows; index < len(canvas.shadows); index++ {
		canvas.shadows[index].Order += base
		order = max(order, canvas.shadows[index].Order)
	}
	canvas.triangles = append(canvas.triangles, snapshot.triangles...)
	for index := open.triangles; index < len(canvas.triangles); index++ {
		canvas.triangles[index].Order += base
		order = max(order, canvas.triangles[index].Order)
	}
	canvas.images = append(canvas.images, snapshot.images...)
	for index := open.images; index < len(canvas.images); index++ {
		canvas.images[index].Order += base
		order = max(order, canvas.images[index].Order)
	}
	canvas.texts = append(canvas.texts, snapshot.texts...)
	for index := open.texts; index < len(canvas.texts); index++ {
		canvas.texts[index].Order += base
		order = max(order, canvas.texts[index].Order)
		if canvas.texts[index].RunCount > 0 {
			canvas.texts[index].RunFirst += int32(open.runs)
		}
	}
	canvas.order = order
	canvas.runs = append(canvas.runs, snapshot.runs...)
	presence.apply(canvas, open, pivot, progress, true)
}

// presenceTransform is the placement and opacity of an overlay at one moment.
type presenceTransform struct {
	pivot, offset Point
	scale, alpha  float32
	// sin and cos turn the element about the pivot, after scaling; both zero is
	// no turn, which is the zero value.
	sin, cos float32
	// scaleText makes a label follow the scale, as a picture scaled with the
	// element; without it a scaled element keeps its text at its own size, which
	// stays sharp. A turned element always warps its text.
	scaleText bool
}

func (transform presenceTransform) turned() bool { return transform.sin != 0 }

// turn returns transform turned by angle radians, clockwise on a y-down page.
func (transform presenceTransform) turn(angle float32) presenceTransform {
	if angle != 0 {
		sin, cos := math.Sincos(float64(angle))
		transform.sin, transform.cos = float32(sin), float32(cos)
	}
	return transform
}

// Keep the scale-and-slide operation small enough to inline for every
// vertex of an animated panel. Rotation is only needed for a turned pose.
func (transform *presenceTransform) point(point Point) Point {
	if transform.sin != 0 {
		return transform.rotatedPoint(point)
	}
	return transform.scaledPoint(point)
}

func (transform *presenceTransform) scaledPoint(point Point) Point {
	return Point{
		X: transform.pivot.X + (point.X-transform.pivot.X)*transform.scale + transform.offset.X,
		Y: transform.pivot.Y + (point.Y-transform.pivot.Y)*transform.scale + transform.offset.Y,
	}
}

func (transform *presenceTransform) rotatedPoint(point Point) Point {
	x, y := (point.X-transform.pivot.X)*transform.scale, (point.Y-transform.pivot.Y)*transform.scale
	return Point{
		X: transform.pivot.X + x*transform.cos - y*transform.sin + transform.offset.X,
		Y: transform.pivot.Y + x*transform.sin + y*transform.cos + transform.offset.Y,
	}
}

// rect is where rect lands: moved and scaled, and for a turned transform the
// box that holds the turned rectangle, which is what a clip or a hit region
// can be.
func (transform presenceTransform) rect(rect Rect) Rect {
	if !transform.turned() {
		origin := transform.point(Point{X: rect.X, Y: rect.Y})
		return Rect{X: origin.X, Y: origin.Y, Width: rect.Width * transform.scale, Height: rect.Height * transform.scale}
	}
	corners := [4]Point{
		transform.point(Point{X: rect.X, Y: rect.Y}), transform.point(Point{X: rect.X + rect.Width, Y: rect.Y}),
		transform.point(Point{X: rect.X, Y: rect.Y + rect.Height}), transform.point(Point{X: rect.X + rect.Width, Y: rect.Y + rect.Height}),
	}
	left, top, right, bottom := corners[0].X, corners[0].Y, corners[0].X, corners[0].Y
	for _, corner := range corners[1:] {
		left, right = min(left, corner.X), max(right, corner.X)
		top, bottom = min(top, corner.Y), max(bottom, corner.Y)
	}
	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// centred is a rectangle of the scaled size of rect, centred where the centre of
// rect lands: how a primitive that cannot turn (a shadow, a bitmap) follows a
// turned element.
func (transform presenceTransform) centred(rect Rect) Rect {
	centre := transform.point(Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2})
	width, height := rect.Width*transform.scale, rect.Height*transform.scale
	return Rect{X: centre.X - width/2, Y: centre.Y - height/2, Width: width, Height: height}
}

func (transform presenceTransform) color(color Color) Color {
	color.Alpha *= transform.alpha
	return color
}

// Reconstruct RoundedBorder's inset at device precision. Subtracting
// snapped coordinates can give a slightly different width on each axis.
func (canvas *Canvas) borderPair(backing, fill Rectangle) bool {
	width := canvas.roundToDevice(fill.Bounds.X - backing.Bounds.X)
	return width > 0 && width <= hairline && backing.Layer == fill.Layer && backing.HasClip == fill.HasClip &&
		backing.Bounds.Inset(All(width)) == fill.Bounds
}

// vectorizeBorderBackings turns the backing of every RoundedBorder painted
// since first into a vector ring. A fade multiplies the opacity of each shape,
// so a backing left under the fill would show through it for as long as the
// overlay is not fully there. A ring keeps both rounded edges without painting
// under the fill; at rest the cheaper pair of rounded rectangles is unchanged.
// A non-nil placement writes the faces at their final scale and position.
// Poses pass nil because they can rotate the completed geometry.
func vectorizeBorderBackings(canvas *Canvas, first int, placement *presenceTransform) {
	last := len(canvas.rectangles) - 1
	for index := first; index < last; index++ {
		backing, fill := canvas.rectangles[index], canvas.rectangles[index+1]
		if !canvas.borderPair(backing, fill) {
			continue
		}
		if backing.Color.Alpha > 0 {
			appendRoundedBorderRing(canvas, backing, fill, placement)
		}
		canvas.rectangles[index].Color = Color{}
		index++
	}
}

// A solid control inside a solid panel covers the panel. Fading both at the
// same pixel would instead stack two partial opacities. Tile the panel and its
// opaque insets so each pixel along a shared edge belongs to just one face.
// Only disjoint, unclipped holes are valid input to earcut.
func vectorizePanel(canvas *Canvas, open presenceOpen, placement *presenceTransform) {
	rects := canvas.rectangles[open.rectangles:]
	for len(rects) > 1 && (rects[0].Color.Alpha == 0 || canvas.borderPair(rects[0], rects[1])) {
		rects = rects[1:]
	}
	if len(rects) < 2 || rects[0].Color.Alpha != 1 || canvas.ClipRadius() > 0 {
		return
	}
	panel := rects[0]
	if panel.HasClip && !contains(panel.ClipOf, panel.Bounds) {
		return
	}
	// Bound the overlap checks and tessellation for a view with many small marks.
	var indices [maxPanelFills + 1]int
	var outlines [maxPanelFills + 1]panelOutline
	outlines[0].outer = Clip{Bounds: panel.Bounds, Radius: panel.Radius}
	n := 1
next:
	for i := 1; i < len(rects); i++ {
		r := rects[i]
		b := r.Bounds
		if r.Layer != panel.Layer || r.Color.Alpha != 1 || b.Width <= 0 || b.Height <= 0 ||
			b.X <= panel.Bounds.X || b.Y <= panel.Bounds.Y || b.Right() >= panel.Bounds.Right() || b.Bottom() >= panel.Bounds.Bottom() ||
			outlines[0].outer.reachesRoundedCorner(b) || r.HasClip && !contains(r.ClipOf, b) {
			continue
		}
		for _, o := range outlines[1:n] {
			h := o.outer.Bounds
			if h.Right() >= b.X && b.Right() >= h.X && h.Bottom() >= b.Y && b.Bottom() >= h.Y {
				continue next
			}
		}
		indices[n] = i
		outlines[n] = panelOutline{outer: Clip{Bounds: b, Radius: r.Radius}}
		if i+1 < len(rects) && canvas.borderPair(r, rects[i+1]) {
			i++
			fill := rects[i]
			if fill.Color.Alpha != 1 || fill.HasClip && !contains(fill.ClipOf, fill.Bounds) {
				continue
			}
			outlines[n].inner = Clip{Bounds: fill.Bounds, Radius: fill.Radius}
		}
		n++
		if n == len(indices) {
			break
		}
	}
	if n == 1 {
		return
	}
	faces := canvas.panelTriangles(outlines[:n])
	if len(faces) == 0 {
		return
	}
	// A panel mesh is grouped by paint, including the border and the
	// following inset of each control. Merge one complete group at a
	// time so its paint and the movement of later faces are shared.
	end := len(canvas.triangles)
	canvas.triangles = slices.Grow(canvas.triangles, len(faces))[:end+len(faces)]
	for len(faces) > 0 {
		first := len(faces) - 1
		last := &faces[first]
		for first > 0 && faces[first-1].fill == last.fill && faces[first-1].inset == last.inset {
			first--
		}
		r := &rects[indices[last.fill]+int(last.inset)]
		at := end
		for at > open.triangles && canvas.triangles[at-1].Order >= r.Order {
			at--
		}
		copy(canvas.triangles[at+len(faces):], canvas.triangles[at:end])
		writeRingFaces(canvas.triangles[at+first:at+len(faces)], faces[first:], r, placement)
		end, faces = at, faces[:first]
	}
	for i, index := range indices[:n] {
		rects[index].Color = Color{}
		if outlines[i].inner != (Clip{}) {
			rects[index+1].Color = Color{}
		}
	}
}

// The outer contour cuts the hole in the panel. A bordered control has a
// second contour separating its backing from the immediately following fill.
type panelOutline struct {
	outer, inner Clip
}

func (canvas *Canvas) panelTriangles(outlines []panelOutline) []ringTriangle {
	for _, entry := range canvas.rings {
		if slices.Equal(entry.outlines, outlines) {
			return entry.triangles
		}
	}
	faces := canvas.buildPanelTriangles(outlines)
	if len(faces) > 0 {
		canvas.cacheRing(ringCacheEntry{outlines: slices.Clone(outlines), triangles: faces})
	}
	return faces
}

func (canvas *Canvas) buildPanelTriangles(outlines []panelOutline) []ringTriangle {
	// A border with a solid interior is itself a panel with one plain inset.
	// Build these first because triangulation reuses the canvas scratch.
	var borders [maxPanelFills + 1][]ringTriangle
	for i, o := range outlines {
		if o.inner != (Clip{}) {
			borders[i] = canvas.buildPanelTriangles([]panelOutline{{outer: o.outer}, {outer: o.inner}})
			if len(borders[i]) == 0 {
				return nil
			}
		}
	}
	canvas.ringPoints, canvas.ringEnds = canvas.ringPoints[:0], canvas.ringEnds[:0]
	for _, outline := range outlines {
		canvas.ringPoints = appendRoundedRectContour(canvas.ringPoints, outline.outer.Bounds, outline.outer.Radius)
		canvas.ringEnds = append(canvas.ringEnds, int32(len(canvas.ringPoints)))
	}
	canvas.triangulateRings()
	s := &canvas.earcut
	if len(s.triangles) == 0 || len(s.ends) != len(outlines) {
		return nil
	}
	// An n-vertex convex inset takes n-2 triangles.
	count := len(s.triangles) / 3
	for i := 1; i < len(s.ends); i++ {
		if borders[i] != nil {
			count += len(borders[i])
		} else {
			count += int(s.ends[i]-s.ends[i-1]) - 2
		}
	}
	if count > maxRingTriangles {
		return nil
	}
	faces := make([]ringTriangle, 0, count)
	outer := *s
	outer.ends = outer.ends[:1]
	for at := 0; at < len(s.triangles); at += 3 {
		points, edges := outer.triangle(at)
		faces = append(faces, ringTriangle{points: points, edges: edges})
	}
	for i := 1; i < len(s.ends); i++ {
		if borders[i] != nil {
			for _, face := range borders[i] {
				// Both sides of the border meet another face. Feather only
				// the outside of the parent panel.
				face.edges = 0
				face.inset, face.fill = face.fill, uint8(i)
				faces = append(faces, face)
			}
			continue
		}
		points := s.points[s.ends[i-1]:s.ends[i]]
		for k := 2; k < len(points); k++ {
			faces = append(faces, ringTriangle{points: [3]Point{points[0], points[k-1], points[k]}, fill: uint8(i)})
		}
	}
	return faces
}

// ringKey names one border ring's geometry: only the two rounded rectangles
// decide its triangles, not the color the fade multiplies into them.
type ringKey struct {
	backing, fill             Rect
	backingRadius, fillRadius float32
}

// A cached triangle holds only geometry. The paint supplies the colour,
// clip and order of the panel (fill zero) or control. For a bordered control,
// inset is 0 for the border and 1 for the following fill rectangle.
type ringTriangle struct {
	points             [3]Point
	edges, fill, inset uint8
}

// A fade uses the same border or panel geometry on every frame.
type ringCacheEntry struct {
	key       ringKey
	outlines  []panelOutline
	triangles []ringTriangle
}

// ringCacheCap bounds the retained rings; an overlay uses one or two, and a
// page that cycles through many distinct borders must not keep them all.
const (
	maxPanelFills    = 64
	ringCacheCap     = 8
	maxRingTriangles = 4096
)

func (canvas *Canvas) cacheRing(entry ringCacheEntry) {
	if len(canvas.rings) >= ringCacheCap {
		copy(canvas.rings, canvas.rings[1:])
		canvas.rings = canvas.rings[:len(canvas.rings)-1]
	}
	canvas.rings = append(canvas.rings, entry)
}

func writeRingFaces(dst []Triangle, faces []ringTriangle, r *Rectangle, transform *presenceTransform) {
	t := Triangle{Color: r.Color, Layer: r.Layer, ClipOf: r.ClipOf, HasClip: r.HasClip, Order: r.Order}
	if transform != nil {
		t.Color.Alpha *= transform.alpha
		if t.HasClip {
			t.ClipOf = transform.rect(t.ClipOf)
		}
		for i := range faces {
			points := &faces[i].points
			t.Points[0] = transform.scaledPoint(points[0])
			t.Points[1] = transform.scaledPoint(points[1])
			t.Points[2] = transform.scaledPoint(points[2])
			t.EdgeMask = faces[i].edges
			dst[i] = t
		}
		return
	}
	for i := range faces {
		t.Points, t.EdgeMask = faces[i].points, faces[i].edges
		dst[i] = t
	}
}

func appendRoundedBorderRing(canvas *Canvas, backing, fill Rectangle, placement *presenceTransform) {
	key := ringKey{backing: backing.Bounds, fill: fill.Bounds, backingRadius: backing.Radius, fillRadius: fill.Radius}
	var cached []ringTriangle
	for index := range canvas.rings {
		if canvas.rings[index].key == key {
			cached = canvas.rings[index].triangles
			break
		}
	}

	first := len(canvas.triangles)
	if cached != nil {
		// The backing precedes any later content of the control. Make
		// a gap at that paint order once, then write the completed
		// faces directly, without rotating a second copy of the ring.
		at := first
		for at > 0 && canvas.triangles[at-1].Order > backing.Order {
			at--
		}
		n := len(cached)
		canvas.triangles = slices.Grow(canvas.triangles, n)[:first+n]
		copy(canvas.triangles[at+n:], canvas.triangles[at:first])
		writeRingFaces(canvas.triangles[at:at+n], cached, &backing, placement)
		return
	}
	canvas.ringPoints = appendRoundedRectContour(canvas.ringPoints[:0], backing.Bounds, backing.Radius)
	canvas.ringEnds = append(canvas.ringEnds[:0], int32(len(canvas.ringPoints)))
	canvas.ringPoints = appendRoundedRectContour(canvas.ringPoints, fill.Bounds, fill.Radius)
	canvas.ringEnds = append(canvas.ringEnds, int32(len(canvas.ringPoints)))
	canvas.earClipRings(backing.Color)
	last := len(canvas.triangles)
	for index := first; index < last; index++ {
		triangle := &canvas.triangles[index]
		triangle.Layer = backing.Layer
		triangle.ClipOf, triangle.HasClip = backing.ClipOf, backing.HasClip
		// The ring takes the place of the backing rectangle, whose own color is
		// cleared: it is the same paint, so it shares that paint's order.
		triangle.Order = backing.Order
	}
	if last-first > 0 && last-first <= maxRingTriangles {
		entry := ringCacheEntry{key: key, triangles: make([]ringTriangle, last-first)}
		for index := range entry.triangles {
			triangle := canvas.triangles[first+index]
			entry.triangles[index] = ringTriangle{points: triangle.Points, edges: triangle.EdgeMask}
		}
		canvas.cacheRing(entry)
	}
	if first == last {
		return
	}
	if placement != nil {
		placement.placeTriangles(canvas.triangles[first:last], true)
	}
	at := 0
	for at < first && canvas.triangles[at].Order <= backing.Order {
		at++
	}
	reverseTriangles(canvas.triangles[at:first])
	reverseTriangles(canvas.triangles[first:last])
	reverseTriangles(canvas.triangles[at:last])
}

func appendRoundedRectContour(points []Point, bounds Rect, radius float32) []Point {
	radius = min(max(radius, 0), bounds.Width/2, bounds.Height/2)
	left, top := bounds.X, bounds.Y
	right, bottom := left+bounds.Width, top+bounds.Height
	if radius == 0 {
		return append(points,
			Point{X: left, Y: top}, Point{X: right, Y: top},
			Point{X: right, Y: bottom}, Point{X: left, Y: bottom})
	}

	points = append(points, Point{X: left + radius, Y: top}, Point{X: right - radius, Y: top})
	points = appendArcSweep(points, Point{X: right - radius, Y: top + radius}, float64(radius), -math.Pi/2, 0, math.NaN())
	points = append(points, Point{X: right, Y: top + radius}, Point{X: right, Y: bottom - radius})
	points = appendArcSweep(points, Point{X: right - radius, Y: bottom - radius}, float64(radius), 0, math.Pi/2, math.NaN())
	points = append(points, Point{X: right - radius, Y: bottom}, Point{X: left + radius, Y: bottom})
	points = appendArcSweep(points, Point{X: left + radius, Y: bottom - radius}, float64(radius), math.Pi/2, math.Pi, math.NaN())
	points = append(points, Point{X: left, Y: bottom - radius}, Point{X: left, Y: top + radius})
	points = appendArcSweep(points, Point{X: left + radius, Y: top + radius}, float64(radius), math.Pi, 3*math.Pi/2, math.NaN())
	return append(points, Point{X: left + radius, Y: top})
}

func reverseTriangles(triangles []Triangle) {
	for left, right := 0, len(triangles)-1; left < right; left, right = left+1, right-1 {
		triangles[left], triangles[right] = triangles[right], triangles[left]
	}
}

// apply moves and fades the primitives painted since open, which are the group's.
// The size of text is not scaled: a glyph's size is a texture, and a few percent
// is not worth one per frame, so a label moves with the overlay but keeps its size.
func (presence Presence) apply(canvas *Canvas, open presenceOpen, pivot Point, progress float32, leaving bool) {
	transform := presence.transform(pivot, progress, leaving)
	if presence.Fade && transform.alpha < 1 {
		if transform.scale == 0 {
			transform.alpha = 0
		}
		// Place existing strokes first. The generated faces are written
		// directly at the final position, with one clip per fill.
		transform.placeTriangles(canvas.triangles[open.triangles:], true)
		vectorizePanel(canvas, open, &transform)
		vectorizeBorderBackings(canvas, open.rectangles, &transform)
		open.triangles = len(canvas.triangles)
	}
	transform.apply(canvas, open, presence.Fade)
}

// apply places and fades everything the canvas painted since open began. fade
// multiplies every colour by the transform's alpha.
func (transform presenceTransform) apply(canvas *Canvas, open presenceOpen, fade bool) {
	// Labels can keep their original size even when the panel collapses.
	if transform.scale == 0 {
		transform.alpha, fade = 0, true
	}
	for index := open.hoverHints; index < len(canvas.hoverHints); index++ {
		canvas.hoverHints[index].Bounds = transform.rect(canvas.hoverHints[index].Bounds)
	}
	moving := transform.scale != 1 || transform.offset != (Point{})
	if transform.turned() {
		transform.turnRectangles(canvas, open)
	}
	for index := open.rectangles; index < len(canvas.rectangles); index++ {
		rectangle := &canvas.rectangles[index]
		rectangle.Bounds = transform.rect(rectangle.Bounds)
		rectangle.Radius *= transform.scale
		if fade {
			rectangle.Color = transform.color(rectangle.Color)
		}
		if rectangle.HasClip {
			rectangle.ClipOf = transform.rect(rectangle.ClipOf)
		}
	}
	for index := open.shadows; index < len(canvas.shadows); index++ {
		shadow := &canvas.shadows[index]
		if transform.turned() {
			shadow.Bounds = transform.centred(shadow.Bounds)
		} else {
			shadow.Bounds = transform.rect(shadow.Bounds)
		}
		shadow.Radius *= transform.scale
		shadow.Style.OffsetX *= transform.scale
		shadow.Style.OffsetY *= transform.scale
		shadow.Style.Blur *= transform.scale
		shadow.Style.Spread *= transform.scale
		if fade {
			shadow.Color = transform.color(shadow.Color)
		}
		if shadow.HasClip {
			shadow.ClipOf = transform.rect(shadow.ClipOf)
		}
	}
	if open.triangles < len(canvas.triangles) {
		transform.placeTriangles(canvas.triangles[open.triangles:], fade)
	}
	for index := open.images; index < len(canvas.images); index++ {
		image := &canvas.images[index]
		if image.Backdrop {
			continue
		}
		if transform.turned() {
			image.Bounds = transform.centred(image.Bounds)
		} else {
			image.Bounds = transform.rect(image.Bounds)
		}
		image.Radius *= transform.scale
		if fade {
			image.Fade = 1 - (1-image.Fade)*transform.alpha
		}
		if image.HasClip {
			image.ClipOf = transform.rect(image.ClipOf)
		}
	}
	for index := open.texts; index < len(canvas.texts); index++ {
		text := &canvas.texts[index]
		if transform.turned() || (transform.scale != 1 && transform.scaleText) {
			transform.warpText(text)
		} else {
			oldCenter := Point{X: text.Bounds.X + text.Bounds.Width/2, Y: text.Bounds.Y + text.Bounds.Height/2}
			center := transform.point(oldCenter)
			text.Bounds.X, text.Bounds.Y = center.X-text.Bounds.Width/2, center.Y-text.Bounds.Height/2
			if text.HasQuad {
				// The quad places the label's picture; the text's size is not
				// scaled, so move the corners by the centre's delta. Its tints stay
				// as they are: the fade is already in the label's colour.
				dx, dy := center.X-oldCenter.X, center.Y-oldCenter.Y
				for corner := range text.Quad {
					text.Quad[corner].X += dx
					text.Quad[corner].Y += dy
				}
			}
			if moving {
				// A moving label's sub-pixel origin changes every frame. Native
				// text backends key retained textures by it, so keeping the
				// fraction would rasterize every visible label again on every
				// frame. Whole-pixel motion leaves the origin at zero; the label
				// still moves with its panel, and static text keeps its sub-pixel
				// placement.
				text.Bounds.X = float32(math.Round(float64(text.Bounds.X)))
				text.Bounds.Y = float32(math.Round(float64(text.Bounds.Y)))
			}
		}
		if fade {
			text.Style.Color = transform.color(text.Style.Color)
		}
		if text.HasClip {
			text.ClipOf = transform.rect(text.ClipOf)
		}
	}
	if fade {
		for index := open.runs; index < len(canvas.runs); index++ {
			canvas.runs[index].Color = transform.color(canvas.runs[index].Color)
		}
	}
}

// warpText places a label's picture in the quad its corners land on: scaled,
// turned and moved with the element. The box it is rasterised in keeps its size,
// so the text keeps its layout; a backend that cannot draw text into a quad
// paints the line axis-aligned where the label's centre went.
func (transform presenceTransform) warpText(text *Text) {
	source := text.Quad
	if !text.HasQuad {
		left, top, right, bottom := text.Bounds.X, text.Bounds.Y, text.Bounds.X+text.Bounds.Width, text.Bounds.Y+text.Bounds.Height
		source = [4]Point{{X: left, Y: top}, {X: right, Y: top}, {X: left, Y: bottom}, {X: right, Y: bottom}}
		white := Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
		text.Tint = [4]Color{white, white, white, white}
		text.HasQuad = true
	}
	for corner := range source {
		text.Quad[corner] = transform.point(source[corner])
	}
	centre := transform.point(Point{X: text.Bounds.X + text.Bounds.Width/2, Y: text.Bounds.Y + text.Bounds.Height/2})
	text.Bounds.X, text.Bounds.Y = centre.X-text.Bounds.Width/2, centre.Y-text.Bounds.Height/2
}

// turnRectangles replaces the rectangles painted since open began with vector
// shapes: a rectangle cannot be turned, but its outline, rounded corners
// included, can, and keeps the order it was painted in among the other
// primitives. They are placed with the group's triangles afterwards.
func (transform presenceTransform) turnRectangles(canvas *Canvas, open presenceOpen) {
	if open.rectangles >= len(canvas.rectangles) {
		return
	}
	shapes := canvas.poseShapes[:0]
	for _, rectangle := range canvas.rectangles[open.rectangles:] {
		if rectangle.Color.Alpha <= 0 || rectangle.Bounds.Width <= 0 || rectangle.Bounds.Height <= 0 {
			continue
		}
		canvas.posePoints = appendRoundedRectContour(canvas.posePoints[:0], rectangle.Bounds, rectangle.Radius)
		centre := Point{X: rectangle.Bounds.X + rectangle.Bounds.Width/2, Y: rectangle.Bounds.Y + rectangle.Bounds.Height/2}
		points := canvas.posePoints
		for index := range points {
			next := points[(index+1)%len(points)]
			shapes = append(shapes, Triangle{
				Points: [3]Point{centre, points[index], next}, Color: rectangle.Color, Layer: rectangle.Layer,
				// Only the outline feathers: the edge between the contour's two points.
				EdgeMask: 2, ClipOf: rectangle.ClipOf, HasClip: rectangle.HasClip, Order: rectangle.Order,
			})
		}
	}
	canvas.poseShapes = shapes
	canvas.rectangles = canvas.rectangles[:open.rectangles]
	insertTrianglesByOrder(canvas, open.triangles, len(shapes), func(i int) Triangle { return shapes[i] })
}

// Merge the new faces in paint order, working backwards so no second copy
// of the group is needed. Equal orders keep the new faces first.
func insertTrianglesByOrder(canvas *Canvas, first, count int, face func(int) Triangle) {
	end := len(canvas.triangles)
	canvas.triangles = slices.Grow(canvas.triangles, count)[:end+count]
	for i := count - 1; i >= 0; i-- {
		t := face(i)
		for end > first && canvas.triangles[end-1].Order >= t.Order {
			end--
			canvas.triangles[end+i+1] = canvas.triangles[end]
		}
		canvas.triangles[end+i] = t
	}
}

func (transform *presenceTransform) placeTriangles(triangles []Triangle, fade bool) {
	for index := range triangles {
		triangle := &triangles[index]
		if transform.turned() {
			for corner := range triangle.Points {
				triangle.Points[corner] = transform.rotatedPoint(triangle.Points[corner])
			}
		} else {
			triangle.Points[0] = transform.scaledPoint(triangle.Points[0])
			triangle.Points[1] = transform.scaledPoint(triangle.Points[1])
			triangle.Points[2] = transform.scaledPoint(triangle.Points[2])
		}
		if triangle.Coverage != nil {
			coverage := *triangle.Coverage
			for corner := range coverage.Points {
				coverage.Points[corner] = transform.point(coverage.Points[corner])
			}
			triangle.Coverage = &coverage
		}
		if fade {
			triangle.Color.Alpha *= transform.alpha
			triangle.Shade[0].Alpha *= transform.alpha
			triangle.Shade[1].Alpha *= transform.alpha
		}
		if triangle.HasClip {
			triangle.ClipOf = transform.rect(triangle.ClipOf)
		}
	}
}
