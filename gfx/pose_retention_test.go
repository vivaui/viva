package gfx

import (
	"testing"
	"time"
)

func TestRetainedGlideKeepsItsHistoryWithoutSchedulingFrames(t *testing.T) {
	var canvas Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	id := canvas.Tree().Feature("retained-glide").At(1)
	motion := Motion{Duration: 100 * time.Millisecond, Easing: EaseLinear}
	canvas.BeginFrame()
	canvas.BeginGlide(id, 0, Point{Y: 40}, motion)
	canvas.EndPose()
	canvas.EndFrame()
	for range 8 {
		now += time.Second
		canvas.BeginFrame()
		if !canvas.RetainPose(id, 0) {
			t.Fatal("a retained glide lost its state")
		}
		canvas.EndFrame()
		if canvas.Animating() || canvas.motion.sampled || canvas.motion.wake != 0 {
			t.Fatal("retaining a settled glide sampled time or scheduled a frame")
		}
	}
	canvas.BeginFrame()
	if shown, ok := canvas.GlideShown(id); !ok || shown.Y != 40 {
		t.Fatal("the retained glide forgot the row's previous place")
	}
	canvas.BeginGlide(id, 0, Point{}, motion)
	canvas.EndPose()
	canvas.EndFrame()
	if !canvas.Animating() {
		t.Fatal("a moved retained row did not glide from its previous place")
	}
	canvas.BeginFrame()
	if !canvas.PoseAnimating(id, 0) {
		t.Fatal("BeginFrame lost the previous pose's in-flight state")
	}
	canvas.BeginGlide(id, 0, Point{}, motion)
	canvas.EndPose()
	canvas.EndFrame()
	now += time.Second
	canvas.BeginFrame()
	canvas.EndFrame()
	canvas.BeginFrame()
	if canvas.RetainPose(id, 0) {
		t.Fatal("an unmounted glide remained registered")
	}
	canvas.EndFrame()
}
