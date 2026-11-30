package base

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

// scrollbarLinger is how long a scroll area's bars stay after the pointer leaves
// the area or the view stops moving, as the overlay bars of a desktop do; the
// bars then fade out over DefaultMotion. A bar that is dragged stays revealed.
const ScrollbarLinger = time.Second

// slotScrollbarFade is the animated value of an area's bars, among those of the
// area's identity. It is below the state transitions' slots: the bars animate
// their own identity, not a control's.
const SlotScrollbarFade uint8 = 200

// ScrollbarTrackDelay is how long a press on a scrollbar's track waits before it
// pages again. A press released inside it pages once and no further, and a press
// held past it pages once more every ScrollbarTrackInterval, the way the
// scrollbars of a desktop do.
const ScrollbarTrackDelay = 400 * time.Millisecond

// ScrollbarTrackInterval is the least time between two pages of a held press on a
// scrollbar's track.
const ScrollbarTrackInterval = 100 * time.Millisecond

// dragScrollbar moves an area by the pointer events this paint delivers to one of its
// bars, as a Slider does its thumb: a press on the thumb holds it where it was taken
// and drags it until it is let go, and a press beside the thumb pages the area
// towards the pointer, repeating while it is held until the thumb reaches the
// pointer and resuming if the pointer moves away from it again. The canvas captures the pointer for the press, so the moves come to the
// bar wherever the pointer is, and a press the runtime stops reporting (a release
// anywhere, a window that deactivated) ends the paging with it.
func (f *Frame) DragScrollbar(s *ScrollState, bar gfx.ID, geometry ScrollAreaGeometry, axis int) {
	canvas := f.Surface
	thumb := geometry.VerticalThumb
	vertical := axis == AxisY
	if !vertical {
		thumb = geometry.HorizontalThumb
	}
	event, have := canvas.PointerOn(bar)
	pointer := s.trackSeen
	if have {
		pointer = event.Y
		if !vertical {
			pointer = event.X
		}
	}

	// A press on the track pages towards the pointer, one page at a time, until the
	// thumb reaches it; a pointer that moves to the other side of the thumb turns it
	// around. The press holds the capture, so a canvas that no longer reports it held
	// has lost it: the paging ends here rather than running on its own.
	if s.track != 0 {
		if s.trackBar != bar {
			return // the area's other bar: the press belongs to this one's sibling
		}
		// The release is the end of the press, and is taken like the one that lets a
		// thumb go: it pages no further. The runtime delivers it while the bar is
		// still the pressed one, but a canvas that no longer reports it held has
		// lost the press all the same.
		if have && event.Kind == gfx.PointerUp {
			s.endTrack()
			canvas.Consume()
			return
		}
		if canvas.Pressed() != bar {
			s.endTrack()
			return
		}
		s.trackSeen = pointer
		s.pageToward(canvas, geometry, pointer, vertical)
		canvas.Consume()
		return
	}

	if !have {
		return
	}
	from, length := thumb.Y, thumb.Height
	if !vertical {
		from, length = thumb.X, thumb.Width
	}
	pointer = event.Y
	if !vertical {
		pointer = event.X
	}

	if event.Kind == gfx.PointerDown && event.Button <= gfx.PointerButtonPrimary {
		if pointer >= from && pointer <= from+length {
			s.grab = pointer - from // taking the thumb does not make it jump
			s.dragging = true
			if vertical {
				s.ScrollTo(geometry.VerticalOffsetForThumb(pointer - s.grab))
			} else {
				s.ScrollToX(geometry.HorizontalOffsetForThumb(pointer - s.grab))
			}
			canvas.Consume()
			return
		}
		// Beside the thumb: page once at once, then keep paging while held.
		s.track = 1
		if pointer < from {
			s.track = -1
		}
		s.trackBar = bar
		s.trackSeen = pointer
		s.trackPages = 0
		s.trackAt = 0
		s.pageToward(canvas, geometry, pointer, vertical)
		canvas.Consume()
		return
	}

	if !s.dragging {
		return
	}
	switch event.Kind {
	case gfx.PointerMove:
		if vertical {
			s.ScrollTo(geometry.VerticalOffsetForThumb(pointer - s.grab))
		} else {
			s.ScrollToX(geometry.HorizontalOffsetForThumb(pointer - s.grab))
		}
		canvas.Consume()
	case gfx.PointerUp:
		s.dragging = false
		canvas.Consume()
	}
}

// pageToward pages a held press on the track by one page when a page is due. The
// thumb's leading edge is what meets the pointer, as on a desktop: paging down
// stops when the thumb's end reaches the pointer, paging up when its start does.
// While the pointer is over the thumb, or the thumb has reached it, the paging
// rests without ending the press: the press is held until it is let go, so a
// pointer that moves off the thumb again resumes paging towards it. It asks for the
// next frame itself, so the paging runs on the frames it requests and stops with
// them.
func (s *ScrollState) pageToward(canvas *gfx.Canvas, geometry ScrollAreaGeometry, pointer float32, vertical bool) {
	from, length, offset := geometry.VerticalThumb.Y, geometry.VerticalThumb.Height, s.Offset
	if !vertical {
		from, length, offset = geometry.HorizontalThumb.X, geometry.HorizontalThumb.Width, s.OffsetX
	}
	if pointer >= from && pointer <= from+length {
		return // the thumb is under the pointer: nothing to page towards
	}
	direction := int8(1)
	thumbAt := pointer - length // paging towards the end: the thumb's end meets the pointer
	if pointer < from {
		direction, thumbAt = -1, pointer // towards the start: the thumb's start does
	}
	var target float32
	if vertical {
		target = geometry.VerticalOffsetForThumb(thumbAt)
	} else {
		target = geometry.HorizontalOffsetForThumb(thumbAt)
	}
	// The pointer is on the other side of the thumb than the press took it: turn
	// around, and page at once on the new side.
	if direction != s.track {
		s.track = direction
		s.trackAt, s.trackPages = 0, 0
	}
	// The area is already at the pointer, or past it (the end of the track): rest.
	if (direction > 0 && offset >= target) || (direction < 0 && offset <= target) {
		return
	}
	if s.trackAt != 0 {
		wait := ScrollbarTrackInterval
		if s.trackPages <= 1 {
			wait = ScrollbarTrackDelay
		}
		if elapsed := canvas.Now() - s.trackAt; elapsed < wait {
			canvas.RequestFrameIn(wait - elapsed)
			return
		}
	}
	page := s.Viewport
	if !vertical {
		page = s.ViewportWidth
	}
	if page <= 0 {
		page = 1
	}
	next := offset + float32(direction)*page
	if (direction > 0 && next > target) || (direction < 0 && next < target) {
		next = target // the last page lands the thumb on the pointer
	}
	if vertical {
		s.ScrollTo(next)
	} else {
		s.ScrollToX(next)
	}
	s.trackPages++
	s.trackAt = canvas.Now()
	if next == target {
		return // landed: the press stays held, and a pointer that moves away resumes it
	}
	if s.trackPages <= 1 {
		canvas.RequestFrameIn(ScrollbarTrackDelay)
	} else {
		canvas.RequestFrameIn(ScrollbarTrackInterval)
	}
}
