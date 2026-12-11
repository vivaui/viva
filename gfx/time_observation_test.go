package gfx

import (
	"testing"
	"time"
)

func TestTimeObservationPropagatesOnlyNestedTimeReads(t *testing.T) {
	var canvas Canvas
	outer := canvas.BeginTimeObservation()
	first := canvas.BeginTimeObservation()
	canvas.Interaction()
	if observed, _ := canvas.EndTimeObservation(first); observed {
		t.Fatal("a stable interaction inspection was recorded as a time dependency")
	}
	second := canvas.BeginTimeObservation()
	canvas.Now()
	if observed, _ := canvas.EndTimeObservation(second); !observed {
		t.Fatal("a nested clock read did not invalidate its observation")
	}
	if observed, _ := canvas.EndTimeObservation(outer); !observed {
		t.Fatal("a nested clock read did not invalidate its enclosing observation")
	}
	next := canvas.BeginTimeObservation()
	if observed, _ := canvas.EndTimeObservation(next); observed {
		t.Fatal("a previous scope's clock read leaked into a later scope")
	}
}

func TestTimeObservationIncludesDelayedFrameRequests(t *testing.T) {
	var canvas Canvas
	o := canvas.BeginTimeObservation()
	canvas.RequestFrameIn(time.Second)
	if observed, _ := canvas.EndTimeObservation(o); !observed {
		t.Fatal("a delayed frame request did not make its scope time-dependent")
	}
	if delay, ok := canvas.NextFrame(); !ok || delay != time.Second {
		t.Fatal("observing a frame request changed its scheduling")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		o := canvas.BeginTimeObservation()
		canvas.Now()
		canvas.EndTimeObservation(o)
	}); allocs != 0 {
		t.Fatalf("observing a clock read allocated %v times", allocs)
	}
}

func TestTimeObservationsRejectOutOfOrderEnd(t *testing.T) {
	var canvas Canvas
	outer := canvas.BeginTimeObservation()
	canvas.BeginTimeObservation()
	defer func() {
		if recover() == nil {
			t.Fatal("ending observations out of stack order did not panic")
		}
	}()
	canvas.EndTimeObservation(outer)
}

// A scope that holds a widget whose value is on its way has to paint it until
// it arrives: the canvas-wide Animating flag is cleared before each paint, so
// the observation is what tells the scope.
func TestTimeObservationCoversTransitionsInFlight(t *testing.T) {
	var canvas Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	id, motion := Item(1), Motion{Duration: time.Second}
	canvas.BeginFrame()
	canvas.Animate(id, 0, 1, motion) // first sighting: settled at its target
	settled := canvas.BeginTimeObservation()
	canvas.Animate(id, 0, 1, motion)
	if observed, _ := canvas.EndTimeObservation(settled); observed {
		t.Fatal("a value at rest made its scope time-dependent")
	}
	inFlight := canvas.BeginTimeObservation()
	canvas.Animate(id, 0, 0, motion)
	observed, refs := canvas.EndTimeObservation(inFlight)
	if !observed {
		t.Fatal("a value in flight did not make its scope time-dependent")
	}
	if len(refs) != 1 || refs[0].ID != id || refs[0].Kind != transitionSlot {
		t.Fatalf("transitions = %v, want the animated scalar of the widget", refs)
	}
	canvas.EndFrame()

	now = 2 * time.Second
	canvas.BeginFrame()
	canvas.Animate(id, 0, 0, motion)
	settled = canvas.BeginTimeObservation()
	canvas.Animate(id, 0, 0, motion)
	if observed, _ := canvas.EndTimeObservation(settled); observed {
		t.Fatal("a value that arrived kept its scope time-dependent")
	}
	canvas.EndFrame()
}

func TestTimeObservationCoversAPoseOnItsWay(t *testing.T) {
	var canvas Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	id, motion := Item(1), Motion{Duration: time.Second}
	canvas.BeginFrame()
	canvas.BeginPose(id, 0, Pose{Offset: Point{X: 10}}, motion, Point{}) // first sighting: at its pose
	canvas.EndPose()
	settled := canvas.BeginTimeObservation()
	canvas.BeginPose(id, 0, Pose{Offset: Point{X: 10}}, motion, Point{})
	canvas.EndPose()
	if observed, _ := canvas.EndTimeObservation(settled); observed {
		t.Fatal("a pose at rest made its scope time-dependent")
	}
	moving := canvas.BeginTimeObservation()
	canvas.BeginPose(id, 0, Pose{Offset: Point{X: 20}}, motion, Point{})
	canvas.EndPose()
	if observed, _ := canvas.EndTimeObservation(moving); !observed {
		t.Fatal("a pose on its way did not make its scope time-dependent")
	}
	canvas.EndFrame()
}

// A scope that is replayed instead of painted keeps the state of its widgets:
// without it the next change of theirs would start from nothing.
func TestRetainTransitionsKeepsWhatAPaintDidNotMake(t *testing.T) {
	var canvas Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	id, motion := Item(1), Motion{Duration: time.Second}
	canvas.BeginFrame()
	canvas.Animate(id, 0, 1, motion)
	canvas.PlayOnce(id, 1, true, time.Second)
	o := canvas.BeginTimeObservation()
	canvas.Animate(id, 0, 1, motion)
	canvas.PlayOnce(id, 1, true, time.Second)
	_, refs := canvas.EndTimeObservation(o)
	canvas.EndFrame()

	// A paint that replays the scope: its widgets paint nothing.
	canvas.BeginFrame()
	canvas.RetainTransitions(refs)
	canvas.EndFrame()
	if canvas.Animating() {
		t.Fatal("retaining a transition advanced it or asked for a frame")
	}

	// A paint that changes both targets: each moves from where it was.
	canvas.BeginFrame()
	now = 500 * time.Millisecond
	canvas.Animate(id, 0, 0, motion)
	canvas.PlayOnce(id, 1, true, time.Second)
	canvas.EndFrame()
	canvas.BeginFrame()
	now = time.Second
	if value := canvas.Animate(id, 0, 0, motion); value <= 0 || value >= 1 {
		t.Fatalf("a retained value = %v, want it on its way from 1 to 0", value)
	}
	if progress, playing := canvas.PlayOnce(id, 1, true, time.Second); playing || progress != 1 {
		t.Fatalf("a retained one-shot gesture = %v, %v, want it finished", progress, playing)
	}
	canvas.EndFrame()
	canvas.BeginFrame()
	if progress, playing := canvas.PlayOnce(id, 1, true, time.Second); playing || progress != 1 {
		t.Fatal("a retained one-shot gesture played again for a trigger that never left")
	}
	canvas.EndFrame()
}

func TestRetainTransitionsKeepsAPoseAndAnOverlayThatAreThere(t *testing.T) {
	var canvas Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	poseID, presenceID := Item(1), Item(2)
	motion := Motion{Duration: time.Second}
	presence := Presence{Motion: motion, Fade: true}
	canvas.BeginFrame() // the overlay enters; the pose starts at its first pose
	o := canvas.BeginTimeObservation()
	canvas.BeginPose(poseID, 0, Pose{Offset: Point{X: 10}}, motion, Point{})
	canvas.EndPose()
	canvas.BeginPresence(presenceID, 0, presence, Point{})
	canvas.EndPresence()
	_, refs := canvas.EndTimeObservation(o)
	canvas.EndFrame()

	canvas.BeginFrame() // the overlay is there
	now = 2 * time.Second
	canvas.BeginPose(poseID, 0, Pose{Offset: Point{X: 10}}, motion, Point{})
	canvas.EndPose()
	canvas.BeginPresence(presenceID, 0, presence, Point{})
	canvas.EndPresence()
	canvas.EndFrame()

	canvas.BeginFrame() // a paint that replays both
	canvas.RetainTransitions(refs)
	canvas.EndFrame()
	if canvas.Animating() {
		t.Fatal("a replayed overlay started to leave")
	}

	canvas.BeginFrame() // the pose is asked to move: it goes from where it was
	canvas.BeginPose(poseID, 0, Pose{Offset: Point{X: 20}}, motion, Point{})
	canvas.EndPose()
	if !canvas.PoseAnimating(poseID, 0) {
		t.Fatal("a retained pose jumped to its new place instead of moving")
	}
	canvas.EndFrame()
}
