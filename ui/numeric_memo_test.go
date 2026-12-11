package ui_test

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoSliderMovesItsTrackAndKeepsPointerCapture(t *testing.T) {
	state := ui.SliderState{Value: 25}
	top, runs := float32(0), 0
	view := func() {
		ui.Column().Children(func() {
			ui.Slot().Height(top).Shrink(0)
			ui.Key("slider")
			ui.Memo(func() {
				runs++
				ui.Slider(&state).Width(200).Range(0, 100).Step(5).Label("Volume")
			})
		})
	}
	d := openPage(t, view)
	for range 3 {
		d.repaint()
	}
	before := runs
	top = 30
	d.repaint()
	if runs != before {
		t.Fatal("moving the unchanged slider unnecessarily declared it")
	}
	hit := d.hit("Volume").Bounds
	if hit.Y < 30 {
		t.Fatal("the retained slider did not move its hit")
	}
	x, y := hit.X+hit.Width*0.25, hit.Y+hit.Height/2
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(hit.X+hit.Width+100, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(hit.X+hit.Width+100, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if state.Value != 100 || state.Dragging() {
		t.Fatalf("captured drag left value=%v dragging=%v", state.Value, state.Dragging())
	}
}

func TestMemoSliderCheckModeMatchesFreshValues(t *testing.T) {
	a, b := ui.SliderState{Value: 20}, ui.SliderState{Value: 20}
	view := func(state *ui.SliderState) func() {
		return func() {
			ui.Memo(func() { ui.Slider(state).Width(200).Range(0, 100).Step(5).Label("Volume") })
		}
	}
	cached := newMemoPage()
	checked := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	for _, value := range []float32{20, 20, 40, 40, 80, 80} {
		a.Value, b.Value = value, value
		cached.draw(view(&a))
		checked.draw(view(&b))
		assertScrollPaint(t, cached, checked)
	}
}

func TestMemoSplitterKeepsKeysAndPreferredWidthAcrossResize(t *testing.T) {
	state := ui.SplitterState{Pos: 300}
	view := func() {
		ui.Memo(func() { splitPageWith(&state)() }).Fill()
	}
	d := openPage(t, view)
	for range 3 {
		d.repaint()
	}
	if err := d.driver.Resize(340, 480); err != nil {
		t.Fatal(err)
	}
	if state.Pos != 252 {
		t.Fatalf("narrow window left pane=%v", state.Pos)
	}
	if err := d.driver.Resize(480, 480); err != nil {
		t.Fatal(err)
	}
	if state.Pos != 300 {
		t.Fatal("the cached splitter lost its preferred width")
	}
	d.click("Resize panes")
	d.key(gfx.KeyLeft)
	if state.Pos != 284 {
		t.Fatal("the cached splitter lost its arrow-key route")
	}
	d.key(gfx.KeyHome)
	if state.Pos != 80 {
		t.Fatal("the splitter lost its minimum")
	}
}

func TestMemoSplitterDisablesKeysAndReleasesRouting(t *testing.T) {
	state := ui.SplitterState{Pos: 200}
	show, disabled := true, true
	view := func() {
		if show {
			ui.MemoOn(disabled, func() {
				ui.Row().Width(400).Height(100).Children(func() {
					ui.Slot().Width(state.Pos)
					ui.Splitter(&state).Mins(80, 80).Disabled(disabled).Label("Resize")
					ui.Slot().Grow(1)
				})
			})
		}
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	id := state.ID
	if result := mp.page.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyRight}); result.Handled || state.Pos != 200 {
		t.Fatal("the disabled splitter handled a key")
	}
	disabled = false
	mp.draw(view)
	mp.draw(view)
	if result := mp.page.Key(gfx.KeyEvent{Target: state.ID, Key: gfx.KeyRight}); !result.Handled {
		t.Fatal("the re-enabled cached splitter lost its keys")
	}
	show = false
	mp.draw(view)
	if !state.ID.IsZero() || state.Dragging() {
		t.Fatal("the unmounted splitter kept its input identity")
	}
}

func BenchmarkNumericScopes(b *testing.B) {
	for _, n := range []int{1, 100} {
		for _, cached := range []bool{false, true} {
			name := strconv.Itoa(n) + "/Declared"
			if cached {
				name = strconv.Itoa(n) + "/Memo"
			}
			b.Run(name, func(b *testing.B) {
				states := make([]ui.SliderState, n)
				body := func() {
					ui.Column().Width(200).Children(func() {
						for i := range states {
							ui.KeyInt(i)
							ui.Slider(&states[i]).Height(20)
						}
					})
				}
				view := body
				if cached {
					view = func() { ui.Memo(func() { body() }) }
				}
				mp := newMemoPage()
				for range 3 {
					mp.draw(view)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					mp.draw(view)
				}
			})
		}
	}
}
