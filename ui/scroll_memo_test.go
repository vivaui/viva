package ui_test

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type memoScrollModel struct {
	state   *ui.ScrollState
	runs    int
	version int
	show    bool
}

func assertScrollPaint(t *testing.T, cached, fresh *memoPage) {
	t.Helper()
	got, want := cached.output(), fresh.output()
	if reflect.DeepEqual(got, want) {
		return
	}
	for i := range min(3, len(got.Texts), len(want.Texts)) {
		t.Logf("text %d: cached bounds=%+v clip=%+v order=%d; fresh bounds=%+v clip=%+v order=%d",
			i, got.Texts[i].Bounds, got.Texts[i].ClipOf, got.Texts[i].Order,
			want.Texts[i].Bounds, want.Texts[i].ClipOf, want.Texts[i].Order)
	}
	t.Fatalf("cached/fresh paint differs: texts=%d/%d rectangles=%d/%d hits=%d/%d",
		len(got.Texts), len(want.Texts), len(got.Rectangles), len(want.Rectangles), len(got.Hits), len(want.Hits))
}

func (m *memoScrollModel) body() {
	m.runs++
	area := ui.Scroll().Width(200).Height(120)
	m.state = area.ScrollState()
	area.Children(func() {
		for range 20 {
			ui.Text("Row").Height(30).Shrink(0)
		}
	})
}

func (m *memoScrollModel) page() {
	if m.show {
		ui.MemoOn(m.version, func() { m.body() })
	}
}

func TestMemoScrollRetainsItsOffsetAndWheelRoute(t *testing.T) {
	m := &memoScrollModel{show: true}
	mp := newMemoPage()
	mp.draw(m.page)
	original := m.state
	for range 5 {
		mp.draw(m.page)
	}
	if m.runs != 1 {
		t.Fatalf("the unchanged scroll was declared %d times", m.runs)
	}
	if result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: 60, Precise: true}); !result.Handled || m.state.Offset != 60 {
		t.Fatalf("the cached scroll lost wheel routing: result=%+v offset=%v", result, m.state.Offset)
	}
	mp.draw(m.page)
	if m.runs != 2 || m.state != original || m.state.Offset != 60 {
		t.Fatalf("scrolling did not update the retained content: runs=%d offset=%v", m.runs, m.state.Offset)
	}
	mp.draw(m.page)
	if m.runs != 2 {
		t.Fatal("the settled scroll did not resume caching")
	}
	fresh := newMemoPage()
	fresh.draw(func() {
		ui.Memo(func() {
			area := ui.Scroll().Width(200).Height(120)
			area.ScrollState().ScrollTo(60)
			area.Children(func() {
				for range 20 {
					ui.Text("Row").Height(30).Shrink(0)
				}
			})
		})
	})
	assertScrollPaint(t, mp, fresh)
	m.show = false
	mp.draw(m.page)
	if result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: 60, Precise: true}); result.Handled {
		t.Fatal("the unmounted scroll still took the wheel")
	}
}

func TestMemoScrollObservesProgrammaticAndDirectOffsetChanges(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := &memoScrollModel{show: true}
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			mp.draw(m.page)
			mp.draw(m.page)
			before := m.runs
			top := mp.Surface.Texts()[0].Bounds.Y
			m.state.Offset = 90
			mp.draw(m.page)
			if m.state.Offset != 90 || m.runs != before+1 || mp.Surface.Texts()[0].Bounds.Y != top-90 {
				t.Fatal("a direct offset change did not update the cached content")
			}
			m.state.ScrollToEnd()
			mp.draw(m.page)
			if !m.state.AtEnd() {
				t.Fatal("ScrollToEnd was not honored after a skipped declaration")
			}
		})
	}
}

func TestMemoScrollSidewaysKeepsItsOffsetAndRoute(t *testing.T) {
	var state *ui.ScrollState
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			area := ui.Scroll().Width(200).Height(120).Sideways()
			state = area.ScrollState()
			area.Children(func() { ui.Text("Wide row").Width(1500).Height(30).Shrink(0) })
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	if runs != 1 {
		t.Fatal("the unchanged sideways scroll did not retain its declaration")
	}
	result := mp.page.Wheel(gfx.ScrollEvent{
		X: 10, Y: 10, DeltaY: 100, Precise: true, Modifiers: gfx.ModifierShift,
	})
	if !result.Handled || state.OffsetX != 100 {
		t.Fatalf("the retained sideways route gave result=%+v offsetX=%v", result, state.OffsetX)
	}
	mp.draw(view)
	before := runs
	mp.draw(view)
	if runs != before || state.OffsetX != 100 {
		t.Fatal("the settled sideways scroll did not resume caching")
	}
}

func TestMemoScrollInAPopoverKeepsTheWheelOffThePage(t *testing.T) {
	open := true
	var panel, page *ui.ScrollState
	var panelRect gfx.Rect
	view := func() {
		ui.Column().Fill().Children(func() {
			anchor := ui.Button("Projects")
			ui.Popover(anchor, &open, ui.PopoverSpec{Width: 200}, func() {
				ui.Memo(func() {
					area := ui.Scroll().Width(160).Height(100)
					panel = area.ScrollState()
					area.Children(func() { ui.Slot().Height(600).Shrink(0) })
					area.DrawOver(func(d *ui.DrawContext) { panelRect = d.Rect })
				})
			})
			area := ui.Scroll().Grow(1).FillWidth()
			page = area.ScrollState()
			area.Children(func() { ui.Slot().Height(2000).Shrink(0) })
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	at := gfx.ScrollEvent{X: panelRect.X + 10, Y: panelRect.Y + 10, DeltaY: 5000, Precise: true}
	mp.page.Wheel(at)
	mp.draw(view)
	mp.draw(view)
	at.DeltaY = 60
	mp.page.Wheel(at)
	if panel.Offset != panel.Max() || page.Offset != 0 {
		t.Fatalf("the cached panel leaked wheel input: panel=%v max=%v page=%v", panel.Offset, panel.Max(), page.Offset)
	}
}

func TestMemoScrollbarsRespondToHoverAndPointerCapture(t *testing.T) {
	var state *ui.ScrollState
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			area := ui.Scroll().Width(200).Height(120).Scrollbars()
			state = area.ScrollState()
			area.Children(func() { ui.Text("Content").Height(1000).Shrink(0) })
		})
	}
	d := openPage(t, view)
	d.repaint()
	d.repaint()
	before := runs
	d.repaint()
	if runs != before {
		t.Fatal("resting scrollbars prevented the scope from being cached")
	}
	if err := d.driver.Move(100, 60); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	bar := d.hit("Vertical scrollbar").Bounds
	x := bar.X + bar.Width/2
	y := bar.Y + 4
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(x, y+40); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(x, y+40, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if state.Offset <= 0 || state.Dragging() {
		t.Fatalf("the retained bar lost its drag: offset=%v dragging=%v", state.Offset, state.Dragging())
	}
}

func TestMemoScrollNestedRoutesBubbleAtTheEnd(t *testing.T) {
	var outer, inner *ui.ScrollState
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			area := ui.Scroll().Width(200).Height(160)
			outer = area.ScrollState()
			area.Children(func() {
				ui.Slot().Height(60).Shrink(0)
				child := ui.Scroll().Height(60).Shrink(0)
				inner = child.ScrollState()
				child.Children(func() { ui.Slot().Height(300).Shrink(0) })
				ui.Slot().Height(400).Shrink(0)
			})
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	if runs != 1 {
		t.Fatal("the nested scrolls did not retain their declaration")
	}
	mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 70, DeltaY: 25, Precise: true})
	if inner.Offset != 25 || outer.Offset != 0 {
		t.Fatalf("the nested route moved inner=%v outer=%v", inner.Offset, outer.Offset)
	}
	inner.ScrollTo(inner.Max())
	mp.draw(view)
	mp.draw(view)
	mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 70, DeltaY: 20, Precise: true})
	if outer.Offset != 20 {
		t.Fatalf("the inner end did not hand the wheel to its outer scroll: %v", outer.Offset)
	}
}

func TestMemoScrollChildKeepsItsRouteWhenTheParentReruns(t *testing.T) {
	m := &memoScrollModel{show: true}
	parent := 0
	view := func() {
		ui.Part("parent")
		ui.MemoOn(parent, func() {
			ui.Part("child")
			ui.MemoOn(m.version, func() { m.body() })
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	for range 5 {
		mp.draw(view)
	}
	parent++
	mp.draw(view)
	if m.runs != 1 {
		t.Fatal("the parent's rerun redeclared its unchanged scrolling child")
	}
	mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: 60, Precise: true})
	mp.draw(view)
	if m.state.Offset != 60 || m.runs != 2 {
		t.Fatalf("the child's changed scroll did not reach its retained parent: offset=%v runs=%d", m.state.Offset, m.runs)
	}
}

func TestMemoScrollMovesWithItsClipAndKeepsTheOffset(t *testing.T) {
	m := &memoScrollModel{show: true}
	prefix := false
	view := func() {
		ui.Column().Children(func() {
			if prefix {
				ui.Text("Before").Height(30).Shrink(0)
			}
			m.page()
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	m.state.ScrollTo(60)
	mp.draw(view)
	mp.draw(view)
	prefix = true
	mp.draw(view)
	if m.state.Offset != 60 {
		t.Fatal("moving the scroll reset its state")
	}
	fresh := newMemoPage()
	other := &memoScrollModel{show: true}
	fresh.draw(func() {
		ui.Column().Children(func() {
			ui.Text("Before").Height(30).Shrink(0)
			ui.Memo(func() {
				area := ui.Scroll().Width(200).Height(120)
				other.state = area.ScrollState()
				other.state.ScrollTo(60)
				area.Children(func() {
					for range 20 {
						ui.Text("Row").Height(30).Shrink(0)
					}
				})
			})
		})
	})
	assertScrollPaint(t, mp, fresh)
}

func TestMemoScrollWithCachedRowsReplansWithinOneRetry(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			// The tracked value the page reads is set on the thread that paints
			// it: a subtest runs in its own goroutine, which the OS may move.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			var state *ui.ScrollState
			// An element that appears above the scope is the page's own read: it is
			// a tracked value so that check mode judges the part's copy, not the
			// page's declaration.
			var prefix ui.Var[bool]
			view := func() {
				ui.Column().Children(func() {
					if prefix.Get() {
						ui.Text("Before").Height(30).Shrink(0)
					}
					ui.Memo(func() {
						area := ui.Scroll().Width(200).Height(120)
						state = area.ScrollState()
						area.Children(func() {
							for i := range 20 {
								ui.KeyInt(i)
								ui.MemoOn(i, func() {
									ui.Text("Row").Height(30).Shrink(0)
								})
							}
						})
					})
				})
			}
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			mp.draw(view)
			mp.draw(view)
			state.ScrollTo(60)
			mp.draw(view)
			prefix.Set(true)
			mp.draw(view)
			fresh := newMemoPage()
			fresh.draw(func() {
				ui.Column().Children(func() {
					ui.Text("Before").Height(30).Shrink(0)
					ui.Memo(func() {
						area := ui.Scroll().Width(200).Height(120)
						area.ScrollState().ScrollTo(60)
						area.Children(func() {
							for i := range 20 {
								ui.KeyInt(i)
								ui.MemoOn(i, func() {
									ui.Text("Row").Height(30).Shrink(0)
								})
							}
						})
					})
				})
			})
			assertScrollPaint(t, mp, fresh)
		})
	}
}

func TestMemoScrollAtStillLeavesTheWheelToTheApplication(t *testing.T) {
	fallback, runs := 0, 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.ScrollAt(0).Width(200).Height(120).Children(func() {
				ui.Slot().Height(1000).Shrink(0)
			})
		})
	}
	d := openPageWith(t, ui.PageConfig{View: view}, app.Config{
		OnScroll: func(gfx.ScrollEvent) gfx.EventResult {
			fallback++
			return gfx.EventResult{Handled: true}
		},
	})
	d.repaint()
	if runs != 1 {
		t.Fatal("the manual scroll did not retain its declaration")
	}
	if err := d.driver.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: 60, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if fallback != 1 {
		t.Fatalf("the manual scroll reached its application's handler %d times", fallback)
	}
}
