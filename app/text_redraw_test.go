//go:build darwin || windows || linux

package app

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
)

// A text event's repaint leaves the application's OnWake alone: the edit is
// applied by the text system already, and OnWake is for background work a
// wake asked for. This is what keeps typing off whatever the application does
// per frame (parsing a terminal's output, say), while a real wake still runs it.
func TestNativeWindowTextRedrawSkipsOnWake(t *testing.T) {
	var invalidator Invalidator
	wakes, paints := 0, 0
	normalized, err := (Config{
		Title: "text redraw", Width: 240, Height: 120,
		Invalidator: &invalidator,
		OnWake:      func() { wakes++ },
		Paint:       func(canvas *gfx.Canvas, size gfx.Size) { paints++ },
	}).normalize()
	if err != nil {
		t.Fatal(err)
	}
	painter, err := newPainter(&gfx.Canvas{}, &normalized)
	if err != nil {
		t.Fatal(err)
	}
	config, frames := nativeWindowConfig(&normalized, painter)
	if frames != nil {
		defer frames.stop()
	}
	if config.OnTextRedraw == nil {
		t.Fatal("the window has no text redraw handler")
	}
	if config.OnRedraw == nil {
		t.Fatal("the window has no wake redraw handler")
	}

	before := paints
	if _, err := config.OnTextRedraw(); err != nil {
		t.Fatal(err)
	}
	if wakes != 0 {
		t.Fatalf("a text repaint ran OnWake %d times, want none", wakes)
	}
	if paints == before {
		t.Fatal("a text repaint painted nothing")
	}

	if _, err := config.OnRedraw(); err != nil {
		t.Fatal(err)
	}
	if wakes != 1 {
		t.Fatalf("a wake redraw ran OnWake %d times, want one", wakes)
	}
}

// No timer should sit between the native event queue and its first wake.
// A long display interval makes an accidental extra wait deterministic.
func TestInputJoinsTheNativeFrameWake(t *testing.T) {
	cfg := Config{Title: "input", Width: 100, Height: 100, Paint: func(*gfx.Canvas, gfx.Size) {}}
	p := newTestPainter(t, new(gfx.Canvas), cfg)
	native, clock := nativeWindowConfig(&cfg, p)
	defer clock.stop()
	native.SetFrameInterval(time.Hour)
	var posted int
	native.Waker.Bind(func() { posted++ })
	defer native.Waker.Unbind()
	for _, reason := range []frametrace.Reason{frametrace.Scroll, frametrace.Pointer, frametrace.Drop} {
		if _, err := p.repaintAfterInput(reason); err != nil {
			t.Fatal(err)
		}
	}
	if posted != 1 || clock.armed.Load() {
		t.Fatalf("posts=%d, animation timer armed=%t", posted, clock.armed.Load())
	}
	if got := native.Waker.Redrawing(); got != frametrace.Scroll|frametrace.Pointer|frametrace.Drop {
		t.Fatalf("merged reasons %v", got)
	}
	for range 100 {
		if _, err := p.repaintAfterInput(frametrace.Scroll); err != nil {
			t.Fatal(err)
		}
	}
	if posted != 1 || clock.armed.Load() {
		t.Fatal("burst escaped the frame grid")
	}
	if got := native.Waker.Redrawing(); got != frametrace.Scroll {
		t.Fatalf("lost held scroll: %v", got)
	}
}
