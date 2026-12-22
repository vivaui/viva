package gfx

import "testing"

// A popup hangs off its anchor only while part of the anchor is in sight: inside
// the viewport when one is given and inside every open clip around the caller.
func TestCanvasInSightIntersectsTheViewportAndOpenClips(t *testing.T) {
	var canvas Canvas
	field := Rect{X: 100, Y: 200, Width: 120, Height: 32}
	viewport := Rect{Width: 800, Height: 600}

	if !canvas.InSight(field, viewport) {
		t.Fatal("an anchor inside the viewport and no clip is out of sight")
	}
	if !canvas.InSight(field, Rect{}) {
		t.Fatal("an anchor with no clips and no viewport is out of sight")
	}
	if canvas.InSight(Rect{}, viewport) {
		t.Fatal("an empty anchor is in sight")
	}
	if canvas.InSight(field, Rect{X: 0, Y: 300, Width: 800, Height: 600}) {
		t.Fatal("an anchor above the viewport is in sight")
	}
	if !canvas.InSight(field, Rect{X: 100, Y: 231, Width: 800, Height: 600}) {
		t.Fatal("an anchor with one pixel inside the viewport is out of sight")
	}

	// A scroll area's clip hides the anchor below its top edge.
	canvas.Clip(Rect{X: 0, Y: 240, Width: 800, Height: 200})
	if canvas.InSight(field, viewport) {
		t.Fatal("an anchor scrolled above its clip is in sight")
	}
	canvas.clips = canvas.clips[:0]

	// Part of the anchor inside the clip is in sight.
	canvas.Clip(Rect{X: 0, Y: 230, Width: 800, Height: 200})
	if !canvas.InSight(field, viewport) {
		t.Fatal("an anchor with part inside its clip is out of sight")
	}

	// An overlay replaces the ancestor clips with its own viewport, as ClipBounds
	// does: the anchor is judged by what the overlay can show.
	canvas.PushOverlayClip(Rect{X: 0, Y: 0, Width: 800, Height: 100})
	if canvas.InSight(field, viewport) {
		t.Fatal("an anchor outside the overlay viewport is in sight")
	}
	canvas.PushOverlayClip(viewport)
	if !canvas.InSight(field, viewport) {
		t.Fatal("an anchor inside the overlay viewport is out of sight")
	}
	canvas.PopOverlayClip()
	canvas.PopOverlayClip()
	canvas.Unclip()
}
