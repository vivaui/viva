package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoKeepsDelayedPaintingLiveWithoutInvalidatingSiblings(t *testing.T) {
	active := true
	timedRuns, stableRuns, paints := 0, 0, 0
	draw := func(d *ui.DrawContext) {
		paints++
		if active {
			d.Canvas.Now()
			d.Canvas.RequestFrameIn(time.Second)
		}
	}
	view := func() {
		ui.Column().Children(func() {
			ui.Key("clock")
			ui.Memo(func() {
				timedRuns++
				ui.Slot().Size(40, 40).Draw(draw)
			})
			ui.Key("stable")
			ui.Memo(func() {
				stableRuns++
				ui.Text("Stable")
			})
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
		if delay, ok := mp.Surface.NextFrame(); !ok || delay != time.Second {
			t.Fatal("a retained page stopped its delayed painter")
		}
	}
	if timedRuns != 4 || paints != 4 || stableRuns != 1 {
		t.Fatal("a delayed painter froze or invalidated an unrelated sibling")
	}
	active = false
	mp.draw(view)
	before := timedRuns
	for range 3 {
		mp.draw(view)
	}
	if timedRuns != before || stableRuns != 1 {
		t.Fatal("a painter that stopped reading time kept invalidating its scope")
	}
	if _, ok := mp.Surface.NextFrame(); ok {
		t.Fatal("a stopped painter left an idle frame request")
	}
}

func TestMemoTracksTimeReadDuringDeclaration(t *testing.T) {
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Canvas().Now()
			ui.Text("Clock")
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	if runs != 4 {
		t.Fatal("a clock read during declaration was cached as stable")
	}
}

// A transition belongs to the scope that holds the widget: the scope paints it
// until it arrives, and a scope that is copied afterwards keeps its state, so
// the next change still moves from where it was.
func TestMemoPaintsATransitionUntilItArrivesAndKeepsItsStateWhenCopied(t *testing.T) {
	now := time.Duration(0)
	target := float32(1)
	runs, paints := 0, 0
	draw := func(d *ui.DrawContext) {
		paints++
		d.Canvas.Animate(gfx.Item(7), 0, target, gfx.Motion{Duration: time.Second, Easing: gfx.EaseLinear})
	}
	view := func() {
		ui.MemoOn(target, func() {
			runs++
			ui.Slot().Size(40, 40).Draw(draw)
		})
	}
	mp := newMemoPage()
	mp.Surface.SetClock(func() time.Duration { return now })
	mp.draw(view) // first sighting: settled at its target
	mp.draw(view)
	if runs != 1 || paints != 1 {
		t.Fatal("a transition at rest was not cached")
	}
	target = 0
	mp.draw(view) // the target changed: it starts moving
	now = 500 * time.Millisecond
	mp.draw(view)
	if runs != 3 || paints != 3 {
		t.Fatal("a transition in flight was not painted")
	}
	now = 2 * time.Second
	mp.draw(view) // it arrives
	mp.draw(view)
	if runs != 4 || paints != 4 {
		t.Fatal("a transition in flight froze, or one that arrived kept its scope painting")
	}
	if _, ok := mp.Surface.NextFrame(); ok {
		t.Fatal("a transition that arrived left a frame request")
	}
	target = 1
	mp.draw(view) // the copied scope kept the state: this moves from where it was
	now = 2500 * time.Millisecond
	mp.draw(view)
	if runs != 6 {
		t.Fatal("a change after a copied scope did not paint its transition")
	}
	if _, ok := mp.Surface.NextFrame(); !ok {
		t.Fatal("a transition restarted from nothing instead of moving from where it was")
	}
}
