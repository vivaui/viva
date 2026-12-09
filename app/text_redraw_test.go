//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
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
