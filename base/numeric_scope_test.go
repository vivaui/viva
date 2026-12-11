package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoSliderKeepsKeysAndObservesItsValue(t *testing.T) {
	p, canvas := identityPage()
	state := SliderState{Value: 3}
	show, runs, changed := true, 0, 0
	view := func() {
		if show {
			Memo(func() {
				runs++
				if Slider(&state).Width(200).Range(0, 10).Step(1).Changed() {
					changed++
				}
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 {
		t.Fatal("the settled slider did not skip declaration")
	}
	id, route := state.ID, state.route
	if route == nil || p.identityWork.numeric != 0 {
		t.Fatal("retention lost or renewed slider ownership")
	}
	if result := p.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyRight}); !result.Handled || state.Value != 4 {
		t.Fatal("the retained slider lost its key route")
	}
	paintIdentities(p, canvas, view)
	if changed != 1 {
		t.Fatal("the slider did not report its key change once")
	}
	paintIdentities(p, canvas, view)
	if changed != 1 {
		t.Fatal("the key change was reported again")
	}
	state.Value = 7
	before := runs
	paintIdentities(p, canvas, view)
	if runs != before+1 || state.Value != 7 {
		t.Fatal("a programmatic slider value did not invalidate declaration")
	}
	show = false
	paintIdentities(p, canvas, view)
	if !state.ID.IsZero() || state.Value != 7 || route.owner != nil || len(p.sliders) != 0 {
		t.Fatal("unmount did not remove input without changing the model value")
	}
	if result := p.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyRight}); result.Handled {
		t.Fatal("an unmounted slider still handled its old ID")
	}
}

func TestNumericStateCanResetAndRemount(t *testing.T) {
	p, canvas := identityPage()
	var state SliderState
	show := true
	view := func() {
		if show {
			Memo(func() { Slider(&state).Width(200).Changed() })
		}
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	old := state.route
	state = SliderState{Value: 12}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	if state.route == old || old.owner != nil || state.route.owner.numericCount() != 1 {
		t.Fatal("reset retained the old numeric registration")
	}
	show = false
	paintIdentities(p, canvas, view)
	show = true
	paintIdentities(p, canvas, view)
	if state.ID.IsZero() || state.Value != 12 {
		t.Fatal("the numeric model could not remount")
	}
	p.Close()
	if !state.ID.IsZero() || state.route.owner != nil {
		t.Fatal("closing kept numeric input alive")
	}
}

func TestOrdinarySliderSteadyPaintAllocatesNothing(t *testing.T) {
	p, canvas := identityPage()
	var state SliderState
	view := func() { Slider(&state).Width(200).Changed() }
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	// The page's root keeps a snapshot of what it declared: it is what the
	// page compares when it asks whether it can be replayed.
	if state.route.saved == nil {
		t.Fatal("ordinary numeric input kept no snapshot of what the root declared")
	}
	if allocs := testing.AllocsPerRun(50, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("a steady ordinary slider allocates %v times", allocs)
	}
}
