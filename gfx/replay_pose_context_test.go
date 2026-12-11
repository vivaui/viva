package gfx

import (
	"testing"
	"time"
)

func TestReplayRejectsCoordinatesTransformedByAnOuterPose(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	bounds := Rect{X: 10, Y: 20, Width: 30, Height: 40}
	pose := Pose{Offset: Point{X: 20}}
	canvas.Reset()
	canvas.BeginFrame()
	canvas.BeginPose(ID{}, 0, pose, Motion{}, Point{})
	from := canvas.Mark()
	canvas.Fill(bounds, Color{Alpha: 1})
	span := canvas.SpanSince(from)
	canvas.EndPose()
	canvas.EndFrame()
	canvas.Reset()
	canvas.BeginFrame()
	canvas.BeginPose(ID{}, 0, pose, Motion{}, Point{})
	if !canvas.Kept(span) {
		t.Fatal("the transformed source span was not retained")
	}
	if canvas.CanReplay(span) {
		t.Fatal("a fragment with baked outer-pose coordinates was reusable")
	}
	if _, ok := canvas.Replay(span); ok || len(canvas.Rectangles()) != 0 {
		t.Fatal("replaying an outer-transformed fragment appended invalid coordinates")
	}
	canvas.Fill(bounds, Color{Alpha: 1})
	canvas.EndPose()
	canvas.EndFrame()
	if got := canvas.Rectangles()[0].Bounds; got != bounds.Offset(20, 0) {
		t.Fatal("the fresh fragment was transformed more than once")
	}
}

func TestReplayRejectsAnIdentityFragmentUnderANewOuterPose(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	canvas.Reset()
	canvas.BeginFrame()
	from := canvas.Mark()
	canvas.Fill(Rect{Width: 20, Height: 20}, Color{Alpha: 1})
	span := canvas.SpanSince(from)
	canvas.EndFrame()
	canvas.Reset()
	canvas.BeginFrame()
	canvas.BeginPose(ID{}, 0, Pose{Scale: 2}, Motion{}, Point{})
	if !canvas.Kept(span) {
		t.Fatal("the identity source span was not retained")
	}
	if canvas.CanReplayAt(span, 0, 0) {
		t.Fatal("a new outer transform was absent from replay's preconditions")
	}
	canvas.EndPose()
	canvas.EndFrame()
}

func TestReplayWaitsForACompleteIdentityPresenceFrame(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	id := canvas.Tree().Feature("replay-presence").At(1)
	presence := Presence{Motion: Motion{Duration: time.Second, Easing: EaseLinear}, Fade: true, SlideIn: Point{X: 20}}
	bounds := Rect{X: 40, Y: 40, Width: 50, Height: 50}
	var span Span
	for i, at := range []time.Duration{0, time.Second / 2, time.Second, 2 * time.Second} {
		now = at
		canvas.Reset()
		canvas.BeginFrame()
		canvas.BeginPresence(id, 0, presence, Point{})
		from := canvas.Mark()
		replayed, ok := canvas.Replay(span)
		if ok != (i == 3) {
			t.Fatalf("presence frame %d: replay=%v, want only the settled frame reusable", i, ok)
		}
		if ok {
			span = replayed
		} else {
			canvas.Fill(bounds, Color{Alpha: 1})
			span = canvas.SpanSince(from)
		}
		canvas.EndPresence()
		canvas.EndFrame()
		if i >= 2 && canvas.Rectangles()[0].Bounds != bounds {
			t.Fatal("a completed presence retained transformed child coordinates")
		}
	}
}
