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
// pointer. The canvas captures the pointer for the press, so the moves come to the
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

// pageToward pages a held press on the track by one page when a page is due, and
// stops once the thumb has reached the pointer. It asks for the next frame itself,
// so the paging runs on the frames it requests and stops with them.
func (s *ScrollState) pageToward(canvas *gfx.Canvas, geometry ScrollAreaGeometry, pointer float32, vertical bool) {
	var target, offset float32
	if vertical {
		target, offset = geometry.VerticalOffsetForThumb(pointer), s.Offset
	} else {
		target, offset = geometry.HorizontalOffsetForThumb(pointer), s.OffsetX
	}
	// The pointer is on the other side of the thumb than the press took it: turn
	// around, and page at once on the new side.
	direction := int8(1)
	if target < offset {
		direction = -1
	}
	if direction != s.track {
		s.track = direction
		s.trackAt, s.trackPages = 0, 0
	}
	// The thumb has reached the pointer, or passed it: land on it and stop.
	if (direction > 0 && offset >= target) || (direction < 0 && offset <= target) {
		if offset != target {
			if vertical {
				s.ScrollTo(target)
			} else {
				s.ScrollToX(target)
			}
		}
		s.endTrack()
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
		s.endTrack()
		return
	}
	if s.trackPages <= 1 {
		canvas.RequestFrameIn(ScrollbarTrackDelay)
	} else {
		canvas.RequestFrameIn(ScrollbarTrackInterval)
	}
}
