package base

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
)

// SelectionScroll scrolls the scrolling area an element is in while a drag that
// selects holds the pointer above or below it, as a text view does: a step of lines
// every 50 ms that grows with the distance. Keep one beside the selection. A
// TextSelectionArea has its own; this is for a control that selects what it paints.
type SelectionScroll struct {
	area   *ScrollState // the one around the element
	stepAt time.Duration
}

const selectionScrollStep = 50 * time.Millisecond

// Step takes the step that is due. Call it in every paint of the drag, before the
// element is declared, with where the pointer is and how high a line is, and then
// extend the selection to what came under the pointer. It asks for the frame of the
// next step while the pointer is outside.
func (s *SelectionScroll) Step(y, line float32) {
	c := current()
	s.find(c.f)
	s.step(c.f.Surface, y, line)
}

// find notes the area around the element that is declared next.
func (s *SelectionScroll) find(f *Frame) {
	s.area = nil
	for i := f.Parent; i >= 0 && s.area == nil; i = f.Nodes[i].Parent {
		if n := &f.Nodes[i]; n.Ext != 0 {
			s.area = f.Exts[n.Ext].scrollState
		}
	}
}

func (s *SelectionScroll) step(canvas *gfx.Canvas, y, line float32) {
	area := s.area
	if area == nil || canvas == nil || line <= 0 {
		return
	}
	distance := y - area.top
	if distance >= 0 {
		if distance = y - area.top - area.Viewport; distance <= 0 {
			return
		}
	}
	if now := canvas.Now(); now-s.stepAt >= selectionScrollStep {
		s.stepAt = now
		lines := float32(int(min(1+float32(math.Abs(float64(distance)))/line, 8)))
		if distance < 0 {
			lines = -lines
		}
		area.ScrollTo(min(max(area.Offset+lines*line, 0), area.Max()))
	}
	canvas.RequestFrameIn(selectionScrollStep)
}
