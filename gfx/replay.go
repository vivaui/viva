package gfx

import "slices"

// A part of a page that has not changed since the last paint can be drawn by
// copying what it painted then, instead of painting it again: a subtree cache
// (ui.Memo) records the stretch of each primitive list a part painted, and
// in a later paint replays that stretch.
//
// The previous paint's lists are what the stretch is copied from, so a canvas
// that replays keeps them: KeepPrevious(true) makes Reset swap the lists with a
// second set instead of emptying them, which costs one more frame of primitives
// in memory and nothing else. A canvas that never asks keeps one set, as before.
//
// A stretch is replayed where it was painted, unmoved: the caller replays only a
// part whose place, clip and layer are as they were. Everything a stretch holds
// is copied, hit regions and native views included, with the paint orders and
// the indexes that refer across lists (Text.RunFirst) moved to where the copy
// lands.

// Mark is a position in every primitive list of a paint: where a stretch starts
// or ends.
type Mark struct {
	rectangles, triangles, shadows, images, texts, runs, hits, hitTexts, nativeViews uint32
	hoverHints                                                                       uint32
	cursorImageAts                                                                   uint32
	order                                                                            uint32
	// epoch is the paint the mark was taken in.
	epoch uint32
	// The clip, layer and focus scope in effect at the mark: what everything the
	// stretch holds was clipped to and placed on.
	clip    Rect
	clipped bool
	posed   bool // an enclosing group applies a non-identity transform
	layer   uint16
	scope   ID
}

// Span is what one part of a paint painted: the stretch of each list between two
// marks of the same paint.
type Span struct{ from, to Mark }

// FirstHit is how many hits the paint held before the span began.
func (span Span) FirstHit() int { return int(span.from.hits) }

// SpanOf is the span from one mark to another of the same paint. A caller that
// keeps the marks of a paint makes the stretches between them with it. It
// reports false for marks of two paints: their positions do not belong to one
// list of primitives.
func SpanOf(from, to Mark) (Span, bool) {
	if from.epoch == 0 || from.epoch != to.epoch {
		return Span{}, false
	}
	return Span{from: from, to: to}, true
}

// Empty reports whether the span holds nothing, or was never recorded.
func (span Span) Empty() bool { return span.empty() }

func (span *Span) empty() bool {
	f, t := &span.from, &span.to
	return f.epoch == 0 || f.rectangles == t.rectangles && f.triangles == t.triangles &&
		f.shadows == t.shadows && f.images == t.images && f.texts == t.texts &&
		f.runs == t.runs && f.hits == t.hits && f.hitTexts == t.hitTexts &&
		f.nativeViews == t.nativeViews && f.hoverHints == t.hoverHints && f.cursorImageAts == t.cursorImageAts
}

// KeepPrevious requests retention of the previous paint through Reset.
// Turning it off drops that paint when no RetainPrevious user still needs it.
func (canvas *Canvas) KeepPrevious(keep bool) {
	canvas.previous.requested = keep
	canvas.syncPreviousRetention()
}

// PreviousRetention is one user's hold on the previous paint. Keep the pointer
// returned by RetainPrevious and release it when the user's caches are gone.
// It belongs to the canvas thread.
type PreviousRetention struct {
	canvas *Canvas
}

// RetainPrevious keeps replay data independently of other users and the
// explicit KeepPrevious request. Acquiring a hold allocates once, not per frame.
func (canvas *Canvas) RetainPrevious() *PreviousRetention {
	canvas.previous.holders++
	canvas.syncPreviousRetention()
	return &PreviousRetention{canvas: canvas}
}

// Release drops this hold. It is safe to call more than once.
func (retention *PreviousRetention) Release() {
	if retention == nil || retention.canvas == nil {
		return
	}
	canvas := retention.canvas
	retention.canvas = nil
	canvas.previous.holders--
	canvas.syncPreviousRetention()
}

// syncPreviousRetention follows the holds on the previous paint. One that is no
// longer held is emptied, not dropped: a user that takes a hold again in a later
// paint (a page that replays itself in some paints and not in others) finds
// the arrays it filled, instead of growing new ones in every paint that holds
// it. What they held is let go at once; their room is given back by Trim and
// Shrink as any list's is.
func (canvas *Canvas) syncPreviousRetention() {
	canvas.previous.keep = canvas.previous.requested || canvas.previous.holders != 0
	if !canvas.previous.keep {
		canvas.previous.lists.empty()
		canvas.previous.tails = canvasTails{}
	}
}

// empty cuts every list to nothing, keeping its array, and clears what the
// lists held, so nothing they reference is kept alive.
func (lists *primitiveLists) empty() {
	clear(lists.rectangles)
	clear(lists.triangles) // a triangle may point at its stroke's coverage
	clear(lists.shadows)
	clear(lists.runs)
	clear(lists.images)
	clear(lists.texts)
	clear(lists.hits)
	clear(lists.hitTexts)
	clear(lists.cursorImageAts)
	clear(lists.nativeViews)
	clear(lists.hoverHints)
	lists.rectangles, lists.triangles, lists.shadows = lists.rectangles[:0], lists.triangles[:0], lists.shadows[:0]
	lists.images, lists.texts, lists.runs = lists.images[:0], lists.texts[:0], lists.runs[:0]
	lists.hits, lists.hitTexts, lists.cursorImageAts = lists.hits[:0], lists.hitTexts[:0], lists.cursorImageAts[:0]
	lists.nativeViews, lists.hoverHints = lists.nativeViews[:0], lists.hoverHints[:0]
}

// Mark returns where the canvas's lists stand now.
func (canvas *Canvas) Mark() Mark {
	mark := Mark{
		rectangles: uint32(len(canvas.rectangles)), triangles: uint32(len(canvas.triangles)),
		shadows: uint32(len(canvas.shadows)), images: uint32(len(canvas.images)),
		texts: uint32(len(canvas.texts)), runs: uint32(len(canvas.runs)),
		hits: uint32(len(canvas.hits)), hitTexts: uint32(len(canvas.hitTexts)),
		cursorImageAts: uint32(len(canvas.cursorImageAts)), hoverHints: uint32(len(canvas.hoverHints)),
		nativeViews: uint32(len(canvas.nativeViews)),
		order:       canvas.order,
		epoch:       canvas.previous.epoch, layer: canvas.currentLayer(), scope: canvas.currentFocusScope(),
	}
	mark.clip, mark.clipped = canvas.clipSnapshot()
	mark.posed = canvas.replayContextPosed()
	return mark
}

// Delivering reports whether this paint is delivering a click or a pointer event
// (an event pass), in which a declaration runs its handlers: a part that is
// replayed is not declared, so a cache declares every part in such a paint.
func (canvas *Canvas) Delivering() bool {
	canvas.noteClickAsk(true)
	return canvas.eventPass || canvas.hasPointer
}

// DeliveringClick reports whether this paint is the event pass of a click, whose
// output is discarded and which a repaint always follows. It notes nothing, so
// asking does not make the paint one that listens for clicks.
func (canvas *Canvas) DeliveringClick() bool { return canvas.eventPass }

// SpanSince is what the canvas painted since from, in this paint.
func (canvas *Canvas) SpanSince(from Mark) Span { return Span{from: from, to: canvas.Mark()} }

// CanReplay reports whether span was recorded in the previous paint of a canvas
// that keeps it, under the clip, layer and focus scope in effect now, so Replay
// can copy it unchanged. An enclosing pose or presence must be at its
// identity transform in both paints; transformed fragments contain final,
// rather than local, coordinates.
func (canvas *Canvas) CanReplay(span Span) bool { return canvas.canReplay(&span) }

func (canvas *Canvas) canReplay(span *Span) bool {
	if !canvas.kept(span) {
		return false
	}
	clip, clipped := canvas.clipSnapshot()
	f := &span.from
	return !f.posed && !canvas.replayContextPosed() &&
		f.layer == canvas.currentLayer() && f.scope == canvas.currentFocusScope() && f.clipped == clipped && (!clipped || f.clip == clip)
}

// Replay appends what span painted in the previous paint, and returns the span
// of the copy in this paint, to be replayed again by the next. It reports false,
// and appends nothing, when CanReplay does.
func (canvas *Canvas) Replay(span Span) (Span, bool) { return canvas.ReplayAt(span, 0, 0) }

// RebaseSpan locates span inside the copy of previous returned by ReplayAt.
// It copies no primitives: nested caches use it to follow their parent's replay
// without updating every child on each parent copy. The source spans may be
// older than one paint; replayed must still be in this or the previous paint.
// The child's clip, layer and focus scope remain its own.
func (canvas *Canvas) RebaseSpan(span, previous, replayed Span) (Span, bool) {
	if span.from.epoch == 0 || replayed.from.epoch == 0 || span.from.epoch != previous.from.epoch ||
		span.to.epoch != span.from.epoch || previous.to.epoch != previous.from.epoch ||
		replayed.to.epoch != replayed.from.epoch {
		return Span{}, false
	}
	current := replayed.from.epoch == canvas.previous.epoch
	if !current && !canvas.Kept(replayed) {
		return Span{}, false
	}
	sf, st := span.from.positions(), span.to.positions()
	pf, pt := previous.from.positions(), previous.to.positions()
	rf, rt := replayed.from.positions(), replayed.to.positions()
	limits := canvas.Mark().positions()
	for i := range sf {
		if sf[i] < pf[i] || st[i] < sf[i] || st[i] > pt[i] ||
			pt[i] < pf[i] || rt[i] < rf[i] || current && rt[i] > limits[i] || pt[i]-pf[i] != rt[i]-rf[i] {
			return Span{}, false
		}
		sf[i], st[i] = rf[i]+sf[i]-pf[i], rf[i]+st[i]-pf[i]
	}
	if span.from.order < previous.from.order || span.to.order < span.from.order ||
		span.to.order > previous.to.order || previous.to.order < previous.from.order ||
		replayed.to.order < replayed.from.order ||
		previous.to.order-previous.from.order != replayed.to.order-replayed.from.order {
		return Span{}, false
	}
	result := span
	result.from.setPositions(sf)
	result.to.setPositions(st)
	result.from.epoch, result.to.epoch = replayed.from.epoch, replayed.to.epoch
	result.from.order = replayed.from.order + span.from.order - previous.from.order
	result.to.order = replayed.from.order + span.to.order - previous.from.order
	return result, true
}

func (mark Mark) positions() [11]uint32 {
	return [11]uint32{mark.rectangles, mark.triangles, mark.shadows, mark.images,
		mark.texts, mark.runs, mark.hits, mark.hitTexts, mark.nativeViews,
		mark.hoverHints, mark.cursorImageAts}
}

func (mark *Mark) setPositions(p [11]uint32) {
	mark.rectangles, mark.triangles, mark.shadows, mark.images = p[0], p[1], p[2], p[3]
	mark.texts, mark.runs, mark.hits, mark.hitTexts = p[4], p[5], p[6], p[7]
	mark.nativeViews, mark.hoverHints, mark.cursorImageAts = p[8], p[9], p[10]
}

// ReplayAt is Replay moved by (dx, dy): a part that is unchanged but sits
// elsewhere, a row of a list that scrolled. Under a clip it is replayed moved only
// when everything it painted lay inside the clip then and lies inside it moved,
// since the clip cut nothing of it then and must cut nothing now.
func (canvas *Canvas) ReplayAt(span Span, dx, dy float32) (Span, bool) {
	if !canvas.canReplay(&span) || (dx != 0 || dy != 0) && span.from.clipped && !canvas.canMoveReplay(&span, dx, dy) {
		return Span{}, false
	}
	from := canvas.Mark()
	old := &canvas.previous.lists
	f, t := &span.from, &span.to
	// Plain rows can be copied as three contiguous slices. If the
	// origin of an externally indexed list changed, the general path
	// below rebases any run, hit-text and cursor indices. Replay itself
	// never changes the clip, focus scope, layer or pose.
	if dx == 0 && dy == 0 && from.order == f.order &&
		f.triangles == t.triangles && f.shadows == t.shadows && f.images == t.images &&
		f.runs == t.runs && f.nativeViews == t.nativeViews && f.hoverHints == t.hoverHints &&
		f.hitTexts == t.hitTexts && f.cursorImageAts == t.cursorImageAts &&
		from.runs == f.runs && from.hitTexts == f.hitTexts && from.cursorImageAts == f.cursorImageAts {
		canvas.rectangles = append(canvas.rectangles, old.rectangles[f.rectangles:t.rectangles]...)
		canvas.texts = append(canvas.texts, old.texts[f.texts:t.texts]...)
		canvas.hits = append(canvas.hits, old.hits[f.hits:t.hits]...)
		canvas.order = t.order
		to := from
		to.rectangles, to.texts, to.hits, to.order = uint32(len(canvas.rectangles)), uint32(len(canvas.texts)), uint32(len(canvas.hits)), canvas.order
		return Span{from: from, to: to}, true
	}
	canvas.rectangles = append(canvas.rectangles, old.rectangles[f.rectangles:t.rectangles]...)
	canvas.triangles = append(canvas.triangles, old.triangles[f.triangles:t.triangles]...)
	canvas.shadows = append(canvas.shadows, old.shadows[f.shadows:t.shadows]...)
	canvas.images = append(canvas.images, old.images[f.images:t.images]...)
	runShift := int32(int64(from.runs) - int64(f.runs))
	textStart := len(canvas.texts)
	canvas.texts = append(canvas.texts, old.texts[f.texts:t.texts]...)
	if runShift != 0 {
		for index := textStart; index < len(canvas.texts); index++ {
			if canvas.texts[index].RunCount > 0 {
				canvas.texts[index].RunFirst += runShift
			}
		}
	}
	// The copy is painted here, so it takes the frame's next paint orders in
	// the order the copy itself was painted in.
	canvas.replayOrders(&from, &span)
	canvas.runs = append(canvas.runs, old.runs[f.runs:t.runs]...)
	textBase := int32(len(canvas.hitTexts))
	canvas.hitTexts = append(canvas.hitTexts, old.hitTexts[f.hitTexts:t.hitTexts]...)
	cursorBase := int32(len(canvas.cursorImageAts))
	if f.cursorImageAts < t.cursorImageAts {
		canvas.cursorImageAts = append(canvas.cursorImageAts, old.cursorImageAts[f.cursorImageAts:t.cursorImageAts]...)
		canvas.hasCursorImageAt = true
	}
	hitBase := len(canvas.hits)
	canvas.hits = append(canvas.hits, old.hits[f.hits:t.hits]...)
	// Text and CursorImageAt index the whole paint's lists, counted from one:
	// a copy moves them from where the span began then to where it lands now.
	textShift, cursorShift := textBase-int32(f.hitTexts), cursorBase-int32(f.cursorImageAts)
	if textShift != 0 || cursorShift != 0 {
		for index := hitBase; index < len(canvas.hits); index++ {
			if canvas.hits[index].Text != 0 {
				canvas.hits[index].Text += textShift
			}
			if canvas.hits[index].CursorImageAt != 0 {
				canvas.hits[index].CursorImageAt += cursorShift
			}
		}
	}
	canvas.nativeViews = append(canvas.nativeViews, old.nativeViews[f.nativeViews:t.nativeViews]...)
	for _, hint := range old.hoverHints[f.hoverHints:t.hoverHints] {
		hint.hitAt = uint32(int64(hint.hitAt) + int64(from.hits) - int64(f.hits))
		canvas.hoverHints = append(canvas.hoverHints, hint)
	}
	if dx != 0 || dy != 0 {
		canvas.moveSince(from, dx, dy)
	}
	return canvas.SpanSince(from), true
}

// CanReplayAt checks ReplayAt's full precondition without appending anything.
// A cache check compares a fresh paint only when the old span could replace it.
func (canvas *Canvas) CanReplayAt(span Span, dx, dy float32) bool {
	if !canvas.canReplay(&span) {
		return false
	}
	if (dx != 0 || dy != 0) && span.from.clipped {
		return canvas.canMoveReplay(&span, dx, dy)
	}
	return true
}

func (canvas *Canvas) canMoveReplay(span *Span, dx, dy float32) bool {
	extent, ok := canvas.previous.lists.extent(*span)
	return ok && contains(span.from.clip, extent) && contains(span.from.clip, extent.Offset(dx, dy))
}

// Orders inside a recorded span already have the right relative order, including
// ties and gaps. Moving their origin replaces the old five-way merge.
func (canvas *Canvas) replayOrders(from *Mark, previous *Span) {
	start := previous.from.order
	canvas.order = from.order + previous.to.order - start
	if from.order == start {
		return
	}
	for i := int(from.rectangles); i < len(canvas.rectangles); i++ {
		canvas.rectangles[i].Order = from.order + canvas.rectangles[i].Order - start
	}
	for i := int(from.triangles); i < len(canvas.triangles); i++ {
		canvas.triangles[i].Order = from.order + canvas.triangles[i].Order - start
	}
	for i := int(from.shadows); i < len(canvas.shadows); i++ {
		canvas.shadows[i].Order = from.order + canvas.shadows[i].Order - start
	}
	for i := int(from.images); i < len(canvas.images); i++ {
		canvas.images[i].Order = from.order + canvas.images[i].Order - start
	}
	for i := int(from.texts); i < len(canvas.texts); i++ {
		canvas.texts[i].Order = from.order + canvas.texts[i].Order - start
	}
}

// moveSince moves everything painted since from by (dx, dy). Clips stay: the
// caller made sure they cut nothing.
func (canvas *Canvas) moveSince(from Mark, dx, dy float32) {
	for i := from.rectangles; i < uint32(len(canvas.rectangles)); i++ {
		canvas.rectangles[i].Bounds = canvas.rectangles[i].Bounds.Offset(dx, dy)
	}
	for i := from.triangles; i < uint32(len(canvas.triangles)); i++ {
		points := &canvas.triangles[i].Points
		for k := range points {
			points[k].X += dx
			points[k].Y += dy
		}
	}
	for i := from.shadows; i < uint32(len(canvas.shadows)); i++ {
		canvas.shadows[i].Bounds = canvas.shadows[i].Bounds.Offset(dx, dy)
	}
	for i := from.images; i < uint32(len(canvas.images)); i++ {
		canvas.images[i].Bounds = canvas.images[i].Bounds.Offset(dx, dy)
	}
	for i := from.texts; i < uint32(len(canvas.texts)); i++ {
		text := &canvas.texts[i]
		text.Bounds = text.Bounds.Offset(dx, dy)
		if text.HasQuad {
			for corner := range text.Quad {
				text.Quad[corner].X += dx
				text.Quad[corner].Y += dy
			}
		}
	}
	for i := from.hits; i < uint32(len(canvas.hits)); i++ {
		hit := &canvas.hits[i]
		hit.Bounds = hit.Bounds.Offset(dx, dy)
		if selected := hit.TextSelection; selected != nil && len(selected.Bounds) > 0 {
			rows := make([]Rect, len(selected.Bounds))
			for i, row := range selected.Bounds {
				rows[i] = row.Offset(dx, dy)
			}
			hit.TextSelection = &TextSelection{Text: selected.Text, Start: selected.Start, End: selected.End, Bounds: rows}
		}
		if hit.Text != 0 {
			if index := int(hit.Text) - 1; index < len(canvas.hitTexts) {
				canvas.hitTexts[index].Bounds = canvas.hitTexts[index].Bounds.Offset(dx, dy)
			}
		}
	}
	for i := from.nativeViews; i < uint32(len(canvas.nativeViews)); i++ {
		canvas.nativeViews[i].Bounds = canvas.nativeViews[i].Bounds.Offset(dx, dy)
	}
	for i := from.hoverHints; i < uint32(len(canvas.hoverHints)); i++ {
		canvas.hoverHints[i].Bounds = canvas.hoverHints[i].Bounds.Offset(dx, dy)
	}
}

// Rewind takes back everything painted since to, in this paint: a part that is
// painted again a better way (a cache that found its guess wrong) starts over
// from where it began. It reports false, and changes nothing, for a mark of
// another paint or one past what was painted.
// NoteRetry records that the frame being painted took a paint back and painted
// it again (a page whose cached part did not fit): the runtime's frame trace
// reports it. Retries reads the count of the frame, which BeginFrame clears.
func (canvas *Canvas) NoteRetry() { canvas.retries++ }

// Retries is how many times the frame being painted was taken back and painted
// again (NoteRetry).
func (canvas *Canvas) Retries() int { return canvas.retries }

func (canvas *Canvas) Rewind(to Mark) bool {
	if to.epoch != canvas.previous.epoch || int(to.rectangles) > len(canvas.rectangles) || int(to.triangles) > len(canvas.triangles) ||
		int(to.shadows) > len(canvas.shadows) || int(to.images) > len(canvas.images) || int(to.texts) > len(canvas.texts) ||
		int(to.runs) > len(canvas.runs) || int(to.hits) > len(canvas.hits) || int(to.hitTexts) > len(canvas.hitTexts) ||
		int(to.cursorImageAts) > len(canvas.cursorImageAts) ||
		int(to.nativeViews) > len(canvas.nativeViews) || int(to.hoverHints) > len(canvas.hoverHints) {
		return false
	}
	clear(canvas.texts[to.texts:]) // their strings are not kept past the rewind
	clear(canvas.hits[to.hits:])
	clear(canvas.hitTexts[to.hitTexts:])
	clear(canvas.cursorImageAts[to.cursorImageAts:])
	clear(canvas.images[to.images:])
	clear(canvas.hoverHints[to.hoverHints:])
	canvas.rectangles = canvas.rectangles[:to.rectangles]
	canvas.triangles = canvas.triangles[:to.triangles]
	canvas.shadows = canvas.shadows[:to.shadows]
	canvas.images = canvas.images[:to.images]
	canvas.texts = canvas.texts[:to.texts]
	canvas.runs = canvas.runs[:to.runs]
	canvas.hits = canvas.hits[:to.hits]
	canvas.hitTexts = canvas.hitTexts[:to.hitTexts]
	canvas.cursorImageAts = canvas.cursorImageAts[:to.cursorImageAts]
	canvas.hasCursorImageAt = len(canvas.cursorImageAts) > 0
	canvas.nativeViews = canvas.nativeViews[:to.nativeViews]
	canvas.hoverHints = canvas.hoverHints[:to.hoverHints]
	canvas.order = to.order
	kept := canvas.motion.hitMotions[:0]
	for _, entry := range canvas.motion.hitMotions {
		if entry.index < int(to.hits) {
			kept = append(kept, entry)
		}
	}
	canvas.motion.hitMotions = kept
	return true
}

// Kept reports whether the previous paint still holds what span painted. A
// part is planned as a copy with it before the paint that copies it, while the
// clips, layers and focus scopes it will paint under are not open yet: the copy
// itself (Replay, ReplayAt) checks with CanReplay that they are the ones it was
// painted under.
func (canvas *Canvas) Kept(span Span) bool {
	return canvas.kept(&span)
}

func (canvas *Canvas) kept(span *Span) bool {
	return canvas.previous.keep && !span.empty() && span.from.epoch+1 == canvas.previous.epoch && canvas.previous.lists.holds(&span.to)
}

// PreviousHits are the hit regions span declared, in the previous paint: what a
// cache asks to know whether a part's controls are hovered, pressed or focused.
func (canvas *Canvas) PreviousHits(span Span) []Hit {
	if !canvas.kept(&span) {
		return nil
	}
	return canvas.previous.lists.hits[span.from.hits:span.to.hits]
}

// HitsSince are the hit regions declared since from, in this paint.
func (canvas *Canvas) HitsSince(from Mark) []Hit {
	if int(from.hits) > len(canvas.hits) {
		return nil
	}
	return canvas.hits[from.hits:]
}

// DisableHitsSince makes every descendant region declared after from inert.
// A child's own opt-in focusability cannot escape a disabled ancestor.
func (canvas *Canvas) DisableHitsSince(from Mark) {
	for i := range canvas.HitsSince(from) {
		hit := &canvas.hits[int(from.hits)+i]
		hit.Disabled, hit.Focusable, hit.SkipTab = true, false, true
		hit.FocusableDisabled, hit.SecondaryWhenDisabled = false, false
	}
}

// HintSince gives the hits named id that the canvas took since from the Hint
// hint: the tooltip and accessibility description of a control whose painter
// declared its hit without one.
func (canvas *Canvas) HintSince(from Mark, id ID, hint string) {
	if id.IsZero() || int(from.hits) > len(canvas.hits) {
		return
	}
	for index := int(from.hits); index < len(canvas.hits); index++ {
		if canvas.hits[index].ID == id {
			canvas.hits[index].Hint = hint
		}
	}
}

// SameAsPrevious reports whether what span painted in this paint is what prev
// painted in the previous one, moved by (dx, dy): the check of a cache that
// replays prev in place of painting span.
func (canvas *Canvas) SameAsPrevious(span, prev Span, dx, dy float32) bool {
	if !canvas.previous.keep || prev.from.epoch+1 != canvas.previous.epoch || !canvas.previous.lists.holds(&prev.to) {
		return false
	}
	var scratch Canvas
	scratch.previous = previousPaint{keep: true, epoch: canvas.previous.epoch, lists: canvas.previous.lists}
	scratch.layers, scratch.focusScopes = canvas.layers, canvas.focusScopes
	scratch.clips, scratch.overlayClips = canvas.clips, canvas.overlayClips
	scratch.rectangles = make([]Rectangle, 0, prev.to.rectangles-prev.from.rectangles)
	scratch.rectangles = append(scratch.rectangles, canvas.rectangles[:span.from.rectangles]...)
	scratch.triangles = append(scratch.triangles, canvas.triangles[:span.from.triangles]...)
	scratch.shadows = append(scratch.shadows, canvas.shadows[:span.from.shadows]...)
	scratch.images = append(scratch.images, canvas.images[:span.from.images]...)
	scratch.texts = append(scratch.texts, canvas.texts[:span.from.texts]...)
	scratch.runs = append(scratch.runs, canvas.runs[:span.from.runs]...)
	scratch.hits = append(scratch.hits, canvas.hits[:span.from.hits]...)
	scratch.hitTexts = append(scratch.hitTexts, canvas.hitTexts[:span.from.hitTexts]...)
	scratch.nativeViews = append(scratch.nativeViews, canvas.nativeViews[:span.from.nativeViews]...)
	scratch.hoverHints = append(scratch.hoverHints, canvas.hoverHints[:span.from.hoverHints]...)
	prev.from.clip, prev.from.clipped, prev.from.layer, prev.from.scope = span.from.clip, span.from.clipped, span.from.layer, span.from.scope
	copied, ok := scratch.ReplayAt(prev, dx, dy)
	if !ok {
		return false
	}
	return slices.EqualFunc(canvas.rectangles[span.from.rectangles:span.to.rectangles], scratch.rectangles[copied.from.rectangles:], sameRectangle) &&
		slices.EqualFunc(canvas.triangles[span.from.triangles:span.to.triangles], scratch.triangles[copied.from.triangles:], sameTriangle) &&
		slices.EqualFunc(canvas.shadows[span.from.shadows:span.to.shadows], scratch.shadows[copied.from.shadows:], sameShadow) &&
		slices.EqualFunc(canvas.images[span.from.images:span.to.images], scratch.images[copied.from.images:], sameImage) &&
		slices.EqualFunc(canvas.texts[span.from.texts:span.to.texts], scratch.texts[copied.from.texts:], sameText) &&
		slices.Equal(canvas.runs[span.from.runs:span.to.runs], scratch.runs[copied.from.runs:]) &&
		slices.EqualFunc(canvas.hits[span.from.hits:span.to.hits], scratch.hits[copied.from.hits:copied.to.hits], sameHit) &&
		slices.Equal(canvas.hitTexts[span.from.hitTexts:span.to.hitTexts], scratch.hitTexts[copied.from.hitTexts:copied.to.hitTexts]) &&
		slices.Equal(canvas.hoverHints[span.from.hoverHints:span.to.hoverHints], scratch.hoverHints[copied.from.hoverHints:copied.to.hoverHints]) &&
		slices.Equal(canvas.nativeViews[span.from.nativeViews:span.to.nativeViews], scratch.nativeViews[copied.from.nativeViews:])
}

// The paint order a replay hands out is its own, so a comparison of what a
// part painted ignores it: the copy's place among the other primitives is
// checked by the span it lands in, not by the numbers.
func sameRectangle(a, b Rectangle) bool { a.Order, b.Order = 0, 0; return a == b }
func sameTriangle(a, b Triangle) bool {
	if a.Coverage != b.Coverage {
		if a.Coverage == nil || b.Coverage == nil || *a.Coverage != *b.Coverage {
			return false
		}
		a.Coverage = b.Coverage
	}
	a.Order, b.Order = 0, 0
	return a == b
}
func sameShadow(a, b Shadow) bool { a.Order, b.Order = 0, 0; return a == b }
func sameText(a, b Text) bool     { a.Order, b.Order = 0, 0; return a == b }

func sameImage(a, b Image) bool {
	return a.Source == b.Source && a.Bounds == b.Bounds && a.Layer == b.Layer && a.ClipOf == b.ClipOf && a.HasClip == b.HasClip &&
		a.Backdrop == b.Backdrop && a.DevicePixels == b.DevicePixels && a.Radius == b.Radius && a.Fade == b.Fade &&
		a.Tinted == b.Tinted && (!a.Tinted || a.Tint == b.Tint) && a.Bitmap.Width == b.Bitmap.Width && a.Bitmap.Height == b.Bitmap.Height
}

func sameHit(a, b Hit) bool { return a == b }

func contains(outer, inner Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// primitiveLists is one paint's primitives.
type primitiveLists struct {
	rectangles     []Rectangle
	triangles      []Triangle
	shadows        []Shadow
	images         []Image
	texts          []Text
	runs           []TextRun
	hits           []Hit
	hoverHints     []HoverHint
	hitTexts       []HitText
	cursorImageAts []CursorImageFunc
	nativeViews    []NativeView
}

// extent is the rectangle everything span painted lies in, and false when it
// painted nothing with an extent.
func (lists *primitiveLists) extent(span Span) (Rect, bool) {
	f, t := span.from, span.to
	var out Rect
	have := false
	grow := func(r Rect) {
		if !have {
			out, have = r, true
			return
		}
		x0, y0 := min(out.X, r.X), min(out.Y, r.Y)
		out = Rect{X: x0, Y: y0, Width: max(out.X+out.Width, r.X+r.Width) - x0, Height: max(out.Y+out.Height, r.Y+r.Height) - y0}
	}
	for _, r := range lists.rectangles[f.rectangles:t.rectangles] {
		grow(r.Bounds)
	}
	for _, s := range lists.shadows[f.shadows:t.shadows] {
		grow(s.Bounds.Inset(All(-s.Style.Extent())))
	}
	for _, tr := range lists.triangles[f.triangles:t.triangles] {
		for _, p := range tr.Points {
			grow(Rect{X: p.X, Y: p.Y})
		}
	}
	for _, i := range lists.images[f.images:t.images] {
		grow(i.Bounds)
	}
	for _, x := range lists.texts[f.texts:t.texts] {
		grow(x.Bounds)
	}
	for _, h := range lists.hits[f.hits:t.hits] {
		grow(h.Bounds)
	}
	for _, v := range lists.nativeViews[f.nativeViews:t.nativeViews] {
		grow(v.Bounds)
	}
	for _, hint := range lists.hoverHints[f.hoverHints:t.hoverHints] {
		grow(hint.Bounds)
	}
	return out, have
}

func (lists *primitiveLists) holds(t *Mark) bool {
	return int(t.rectangles) <= len(lists.rectangles) && int(t.triangles) <= len(lists.triangles) &&
		int(t.shadows) <= len(lists.shadows) && int(t.images) <= len(lists.images) &&
		int(t.texts) <= len(lists.texts) && int(t.runs) <= len(lists.runs) &&
		int(t.hits) <= len(lists.hits) && int(t.hitTexts) <= len(lists.hitTexts) && int(t.nativeViews) <= len(lists.nativeViews) &&
		int(t.cursorImageAts) <= len(lists.cursorImageAts) && int(t.hoverHints) <= len(lists.hoverHints)
}

// previousPaint is the previous paint's lists, kept for Replay, and the number of
// the paint now in progress.
type previousPaint struct {
	keep, requested bool
	holders         uint32
	epoch           uint32
	lists           primitiveLists
	tails           canvasTails // the lists' tails, kept with them as they swap
}

// canvasTails is how long each pointer-holding list of a paint was when the
// canvas last trimmed it: what lies past its length up to there is stale.
type canvasTails struct{ triangles, images, texts, hits, hitTexts, nativeViews, hoverHints, cursorImageAts int }

// releaseTail clears items[len(items):*end], what an earlier paint held past this
// one's length, and records this length. Everything past it was cleared before,
// so the cost is what the list shrank by, not its capacity.
func releaseTail[T any](items []T, end *int) {
	if *end > len(items) && *end <= cap(items) {
		clear(items[len(items):*end])
	}
	*end = len(items)
}

// rotate starts a paint: with keep, the lists just painted become the previous
// paint's and the previous paint's arrays are reused for this one.
func (canvas *Canvas) rotate() {
	canvas.previous.epoch++
	if !canvas.previous.keep {
		return
	}
	old := &canvas.previous.lists
	canvas.rectangles, old.rectangles = old.rectangles[:0], canvas.rectangles
	canvas.triangles, old.triangles = old.triangles[:0], canvas.triangles
	canvas.shadows, old.shadows = old.shadows[:0], canvas.shadows
	canvas.images, old.images = old.images[:0], canvas.images
	canvas.texts, old.texts = old.texts[:0], canvas.texts
	canvas.runs, old.runs = old.runs[:0], canvas.runs
	canvas.hits, old.hits = old.hits[:0], canvas.hits
	canvas.hitTexts, old.hitTexts = old.hitTexts[:0], canvas.hitTexts
	canvas.cursorImageAts, old.cursorImageAts = old.cursorImageAts[:0], canvas.cursorImageAts
	canvas.nativeViews, old.nativeViews = old.nativeViews[:0], canvas.nativeViews
	canvas.hoverHints, old.hoverHints = old.hoverHints[:0], canvas.hoverHints
	canvas.tails, canvas.previous.tails = canvas.previous.tails, canvas.tails
}

// trimPrevious gives back the previous paint's arrays after a large page, as Trim
// does for the current one.
func (canvas *Canvas) trimPrevious(floor int) {
	old := &canvas.previous.lists
	old.rectangles = trimCapacity(old.rectangles, floor)
	old.triangles = trimCapacity(old.triangles, floor)
	old.shadows = trimCapacity(old.shadows, floor)
	old.images = trimCapacity(old.images, floor)
	old.texts = trimCapacity(old.texts, floor)
	old.runs = trimCapacity(old.runs, floor)
	old.hits = trimCapacity(old.hits, floor)
	old.hitTexts = trimCapacity(old.hitTexts, floor)
	old.cursorImageAts = trimCapacity(old.cursorImageAts, floor)
	old.nativeViews = trimCapacity(old.nativeViews, floor)
	old.hoverHints = trimCapacity(old.hoverHints, floor)
}
