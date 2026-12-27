package base

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestWheelGlideRetargetAndInterrupt(t *testing.T) {
	var c gfx.Canvas
	var now time.Duration
	c.SetClock(func() time.Duration { return now })
	s := ScrollState{Content: 1200, Viewport: 100, smoothWheel: true}
	tick := func(dt time.Duration) float32 {
		now += dt
		c.BeginFrame()
		if s.wheel.active {
			s.advanceWheel(&c)
		}
		return s.Offset
	}
	wheel := func(d float32) { s.Wheel(gfx.ScrollEvent{DeltaY: d}) }
	wheel(100)
	tick(0)
	x := tick(30 * time.Millisecond)
	if x <= 0 || x >= 100 {
		t.Fatal(x)
	}
	wheel(50)
	if tick(0) != x || tick(wheelDuration) != 150 {
		t.Fatal(s.Offset)
	}
	if _, ok := c.NextFrame(); ok {
		t.Fatal("idle frame")
	}
	wheel(60)
	tick(0)
	s.Wheel(gfx.ScrollEvent{DeltaY: 2.5, Precise: true})
	if tick(time.Second) != 152.5 {
		t.Fatal("precise input")
	}
	wheel(50)
	tick(0)
	s.ScrollTo(20)
	if tick(time.Second) != 20 {
		t.Fatal("programmatic position")
	}
	wheel(80)
	tick(0)
	c.SetReduceMotion(true)
	if tick(time.Millisecond) != 100 {
		t.Fatal("reduce motion")
	}
	c.SetReduceMotion(false)
	wheel(60)
	tick(0)
	s.Key(gfx.KeyEvent{Key: gfx.KeyHome}, 24)
	if tick(time.Second) != 0 {
		t.Fatal("keyboard")
	}
	wheel(24)
	tick(0)
	for range 4 {
		prev := s.Offset
		wheel(24)
		if tick(16*time.Millisecond) <= prev {
			t.Fatal("continuous wheel events stalled the glide")
		}
	}
	if tick(time.Second) != 120 {
		t.Fatal("lost wheel distance", s.Offset)
	}
}

func TestSmoothWheelPaintUsesActualOffset(t *testing.T) {
	var view View
	c := testCanvas()
	var now time.Duration
	c.SetClock(func() time.Duration { return now })
	var first Box
	paint := func() {
		c.BeginFrame()
		f := view.Begin(c, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100})
		f.Column().Fill().Children(func() {
			f.ScrollArea(listID).Grow(1).SmoothWheel().Children(func() { first = f.Slot().Height(500) })
		})
		f.End()
	}
	paint()
	s := view.ScrollState(listID)
	s.Wheel(gfx.ScrollEvent{DeltaY: 90})
	paint()
	now += 50 * time.Millisecond
	paint()
	if s.Offset <= 0 || s.Offset >= 90 || first.Rect().Y != -float32(int(s.Offset+0.5)) {
		t.Fatalf("row=%v offset=%v", first.Rect(), s.Offset)
	}
}

func BenchmarkSmoothWheel(b *testing.B) {
	var c gfx.Canvas
	var now time.Duration
	c.SetClock(func() time.Duration { return now })
	s := ScrollState{Content: 500, Viewport: 100, smoothWheel: true}
	b.ReportAllocs()
	for b.Loop() {
		s.ScrollTo(0)
		s.Wheel(gfx.ScrollEvent{DeltaY: 50})
		for range 9 {
			now += 16 * time.Millisecond
			c.BeginFrame()
			if s.wheel.active {
				s.advanceWheel(&c)
			}
		}
	}
}
