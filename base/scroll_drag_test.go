package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestScrollContentDrag(t *testing.T) {
	viewport, text := gfx.Item(1), gfx.Item(2)
	s := ScrollState{Content: 360, Viewport: 120, Offset: 100}
	down := gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: viewport, Y: 50}
	for _, event := range []gfx.PointerEvent{
		{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: text},
		{Kind: gfx.PointerDown, Button: gfx.PointerButtonSecondary, Target: viewport},
		{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: viewport, Device: gfx.PointerTouch},
	} {
		if got := s.DragContent(viewport, event); got.Handled || s.Dragging() {
			t.Fatalf("unexpected grab for %+v", event)
		}
	}
	if got := s.DragContent(viewport, down); !got.Handled || got.Focus != viewport || s.Offset != 100 {
		t.Fatalf("press changed the position or failed to grab: %+v offset=%v", got, s.Offset)
	}
	move := gfx.PointerEvent{Kind: gfx.PointerMove, Captured: true, Target: viewport, Y: 65}
	if got := s.DragContent(viewport, move); !got.Repaint || s.Offset != 85 {
		t.Fatalf("drag did not follow the pointer: %+v offset=%v", got, s.Offset)
	}
	move.Y = 250
	s.DragContent(viewport, move)
	if s.Offset != 0 {
		t.Fatalf("drag went past the start: %v", s.Offset)
	}
	move.Y--
	s.DragContent(viewport, move)
	if s.Offset != 1 {
		t.Fatalf("reversing direction at the edge did not immediately move: %v", s.Offset)
	}
	move.Y = -250
	s.DragContent(viewport, move)
	if s.Offset != s.Max() {
		t.Fatalf("drag went past the end: %v", s.Offset)
	}
	up := gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, Target: viewport}
	if got := s.DragContent(viewport, up); !got.Handled || s.Dragging() {
		t.Fatalf("release did not end the drag: %+v", got)
	}
	s.DragContent(viewport, down)
	s.DragContent(viewport, gfx.PointerEvent{Kind: gfx.PointerExit})
	if got := s.DragContent(viewport, move); got.Handled || s.Dragging() {
		t.Fatal("a cancelled drag resumed on a move")
	}
}

func BenchmarkScrollContentDrag(b *testing.B) {
	viewport := gfx.Item(1)
	s := ScrollState{Content: 360, Viewport: 120, Offset: 100}
	s.DragContent(viewport, gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: viewport})
	move := gfx.PointerEvent{Kind: gfx.PointerMove, Captured: true, Target: viewport}
	b.ReportAllocs()
	for b.Loop() {
		move.Y = 1 - move.Y
		s.DragContent(viewport, move)
	}
}
