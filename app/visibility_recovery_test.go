//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestNativeWindowVisibilityGateRecoversOnActivationAndInput(t *testing.T) {
	var invalidator Invalidator
	paints := 0
	normalized, err := (Config{
		Title: "visibility recovery", Width: 240, Height: 120,
		Invalidator: &invalidator,
		Paint:       func(canvas *gfx.Canvas, size gfx.Size) { paints++ },
		OnScroll:    func(gfx.ScrollEvent) gfx.EventResult { return gfx.EventResult{Handled: true, Repaint: true} },
		OnKey:       func(gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{Handled: true, Repaint: true} },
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
	if config.OnVisibility == nil || config.OnRedraw == nil {
		t.Fatal("window is missing visibility or redraw handlers")
	}

	assertRedrawPaints := func(label string, wantPaint bool) {
		t.Helper()
		before := paints
		if _, err := config.OnRedraw(); err != nil {
			t.Fatalf("%s: OnRedraw: %v", label, err)
		}
		gotPaint := paints > before
		if gotPaint != wantPaint {
			t.Fatalf("%s: OnRedraw painted = %v, want %v", label, gotPaint, wantPaint)
		}
	}

	// PointerExit and PointerCancel must not reveal a hidden window.
	config.OnVisibility(false)
	if _, err := config.OnPointer(platform.PointerEvent{Kind: platform.PointerExit}); err != nil {
		t.Fatal(err)
	}
	assertRedrawPaints("after PointerExit", false)
	if _, err := config.OnPointer(platform.PointerEvent{Kind: platform.PointerCancel}); err != nil {
		t.Fatal(err)
	}
	assertRedrawPaints("after PointerCancel", false)

	// Window activation must reveal a stale hidden gate.
	config.OnActivate()
	assertRedrawPaints("after OnActivate", true)

	// Active pointer input must reveal a stale hidden gate.
	config.OnVisibility(false)
	assertRedrawPaints("hidden before PointerDown", false)
	if _, err := config.OnPointer(platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 10, Y: 10}); err != nil {
		t.Fatal(err)
	}
	assertRedrawPaints("after PointerDown", true)

	// Scroll input must reveal a stale hidden gate.
	config.OnVisibility(false)
	assertRedrawPaints("hidden before OnScroll", false)
	if _, err := config.OnScroll(platform.ScrollEvent{DeltaY: 12, X: 10, Y: 10, Precise: true}); err != nil {
		t.Fatal(err)
	}
	assertRedrawPaints("after OnScroll", true)

	// Key input must reveal a stale hidden gate.
	config.OnVisibility(false)
	assertRedrawPaints("hidden before OnKey", false)
	if _, err := config.OnKey(platform.KeyEvent{Key: gfx.KeyDown}); err != nil {
		t.Fatal(err)
	}
	assertRedrawPaints("after OnKey", true)
}
