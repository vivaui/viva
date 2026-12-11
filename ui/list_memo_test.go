package ui_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type memoListModel struct {
	state   ui.ListState
	runs    int
	n       int
	version int
	show    bool
}

func newMemoList(n int) *memoListModel {
	m := &memoListModel{n: n, show: true}
	labels := make([]string, n)
	for i := range labels {
		labels[i] = "row " + strconv.Itoa(i)
	}
	m.state.Label = func(i int) string { return labels[i] }
	return m
}

func (m *memoListModel) body() {
	m.runs++
	ui.List(&m.state, m.n, func(row ui.ListRow) {
		row.Element.Height(24).Children(func() { ui.Text(m.state.Label(row.Index)) })
	}).Width(200).Height(120).Label("Rows")
}

func (m *memoListModel) page() {
	if m.show {
		ui.MemoOn(m.version, func() { m.body() })
	}
}

func TestMemoListRetainsSelectionAndPaint(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := newMemoList(1000)
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			for range 4 {
				mp.draw(m.page)
			}
			before := m.runs
			for range 5 {
				mp.draw(m.page)
			}
			if !check && m.runs != before {
				t.Fatal("a settled virtual list kept declaring its rows")
			}
			m.state.Select(2)
			mp.draw(m.page)
			fresh := newMemoPage()
			n := newMemoList(1000)
			for range 3 {
				fresh.draw(n.page)
			}
			n.state.Select(2)
			fresh.draw(n.page)
			assertScrollPaint(t, mp, fresh)

			var selection ui.Selection
			m.state.Selection = &selection
			selection.Add(0)
			mp.draw(m.page)
			selection.Remove(0)
			selection.Add(1)
			before = m.runs
			mp.draw(m.page)
			if m.runs != before+1 || m.state.Chosen(0) || !m.state.Chosen(1) {
				t.Fatal("same-size external selection replacement was not declared")
			}
		})
	}
}

func TestMemoListKeepsRowsWhenItsParentDeclaresAgain(t *testing.T) {
	m := newMemoList(1000)
	parent := 0
	view := func() {
		ui.MemoOn(parent, func() {
			ui.Text("Parent").Height(20)
			m.page()
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	before := m.runs
	parent++
	mp.draw(view)
	if m.runs != before {
		t.Fatal("a fresh parent unnecessarily declared its stable child list")
	}
	result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 30, DeltaY: 240, Precise: true})
	if !result.Handled {
		t.Fatal("a fresh parent lost its cached child's wheel route")
	}
	mp.draw(view)
	first, _ := m.state.Visible()
	if first == 0 || m.runs <= before {
		t.Fatal("the cached child did not declare the scrolled rows")
	}
}

func TestMemoListRetainsKeyboardTypeaheadAndOneShotReports(t *testing.T) {
	model := newSelecting("alpha", "beta", "gamma", "delta")
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			model.page()
		}).Fill()
	}
	d := openPage(t, view)
	for range 4 {
		d.repaint()
	}
	before := runs
	d.repaint()
	if runs != before {
		t.Fatal("the list did not settle before receiving input")
	}
	d.click("beta")
	if model.list.Selected() != 1 || model.changed != 1 || !model.list.HasFocus() {
		t.Fatal("a cached row lost its click, selection report or focus")
	}
	d.repaint()
	d.repaint()
	if model.changed != 1 || model.list.Changed() {
		t.Fatal("a retained scope kept reporting the same selection")
	}
	d.key(gfx.KeyDown)
	if model.list.Selected() != 2 || d.Focused() != "gamma" {
		t.Fatal("the list lost arrow-key routing")
	}
	if _, err := d.driver.ShortcutChord(0, 'a'); err != nil {
		t.Fatal(err)
	}
	if model.list.Selected() != 0 || d.Focused() != "alpha" {
		t.Fatal("the list lost typeahead routing")
	}
	d.key(gfx.KeyEnter)
	if model.submitted != 0 {
		t.Fatal("the list lost Enter submission")
	}
	d.repaint()
	if _, ok := model.list.Submitted(); ok {
		t.Fatal("a retained scope kept reporting the same submission")
	}
}

func TestMemoListScrollRequestsSettleAndResumeCaching(t *testing.T) {
	for _, request := range []string{"Start", "Near", "End"} {
		t.Run(request, func(t *testing.T) {
			model := newLogRows(5000)
			runs := 0
			view := func() {
				ui.Memo(func() { runs++; model.page() }).Fill()
			}
			d := openPage(t, view)
			for range 4 {
				d.repaint()
			}
			switch request {
			case "Start":
				model.list.ScrollTo(4000, ui.ListStart)
			case "Near":
				model.list.ScrollIntoView(4000)
			case "End":
				model.list.ScrollToEnd()
			}
			d.repaint()
			for frames := 0; d.driver.Transitioning(); frames++ {
				if frames >= 6 {
					t.Fatal("one scroll request exceeded the existing six-frame bound")
				}
				if err := d.driver.Advance(16 * time.Millisecond); err != nil {
					t.Fatal(err)
				}
			}
			d.repaint()
			d.repaint()
			before := runs
			d.repaint()
			if runs != before {
				t.Fatal("a settled scroll request did not resume caching")
			}
			target := "row 4000"
			if request == "End" {
				target = "row 4999"
				if !model.list.AtEnd() {
					t.Fatal("ScrollToEnd did not reach the measured end")
				}
			}
			if !d.has(target) {
				t.Fatal("the requested row was not published")
			}
			if request == "Start" {
				if delta := d.hit(target).Bounds.Y - d.ListArea("Rows").Y; delta < -2 || delta > 2 {
					t.Fatalf("the requested start row drifted by %v px", delta)
				}
			}
		})
	}
}

func TestMemoListHorizontalWheelUsesRetainedGeometry(t *testing.T) {
	m := newMemoList(100)
	m.state.RowWidth = 1000
	mp := newMemoPage()
	for range 4 {
		mp.draw(m.page)
	}
	before := m.runs
	mp.draw(m.page)
	if m.runs != before {
		t.Fatal("the wide list did not cache")
	}
	result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaX: 80, Precise: true})
	if !result.Handled || m.state.ScrollX() != 80 {
		t.Fatal("the retained list lost horizontal wheel geometry")
	}
	mp.draw(m.page)
	if m.runs <= before {
		t.Fatal("the horizontal offset did not invalidate declaration")
	}
	m.show = false
	mp.draw(m.page)
	result = mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaX: 80, Precise: true})
	if result.Handled || m.state.HasFocus() {
		t.Fatal("an unmounted list still took input")
	}
}

func TestMemoListReorderKeepsCaptureAndEscape(t *testing.T) {
	m := newReordering("a", "b", "c", "d", "e", "f")
	view := func() { ui.Memo(func() { m.page() }).Fill() }
	d := openPage(t, view)
	for range 4 {
		d.repaint()
	}
	target := d.hit("d").Bounds
	d.drag("b", target, 0.9)
	d.repaint()
	d.release(target, 0.9)
	if len(m.moves) != 1 || len(m.moves[0].rows) != 1 || m.moves[0].rows[0] != 1 || m.moves[0].to != 4 {
		t.Fatalf("the retained list lost its captured drop: %v", m.moves)
	}
	d.drag("a", target, 0.9)
	d.key(gfx.KeyEscape)
	d.release(target, 0.9)
	if len(m.moves) != 1 {
		t.Fatal("Escape failed to cancel the retained list's drag")
	}
}

func TestMemoListClipsHorizontalWheelAndRepositionsItsRows(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := newMemoList(100)
			m.state.RowWidth = 1000
			top := float32(0)
			view := func() {
				ui.Column().Width(200).Height(60).Clip().Children(func() {
					ui.Slot().Height(top).Shrink(0)
					ui.Key("list")
					m.page()
				})
			}
			mp := newMemoPageWith(ui.PageConfig{MemoCheck: check})
			for range 4 {
				mp.draw(view)
			}
			if result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 80, DeltaX: 80, Precise: true}); result.Handled {
				t.Fatal("the clipped-away part of the list took horizontal input")
			}
			before := m.runs
			top = 20
			mp.draw(view)
			if m.runs <= before {
				t.Fatal("a moved list replayed its old internal clip")
			}
			if result := mp.page.Wheel(gfx.ScrollEvent{X: 10, Y: 30, DeltaX: 80, Precise: true}); !result.Handled {
				t.Fatal("the moved list lost its visible horizontal route")
			}
		})
	}
}

func TestMemoListGlideMatchesFreshDeclaration(t *testing.T) {
	cached, checked := newMemoPage(), newMemoPageWith(ui.PageConfig{MemoCheck: true})
	keys := []int{1, 9}
	version := 0
	now := time.Duration(0)
	for _, mp := range []*memoPage{cached, checked} {
		mp.Surface.SetClock(func() time.Duration { return now })
	}
	view := func(state *ui.ListState) func() {
		state.Key = func(i int) int { return keys[i] }
		state.Label = func(i int) string { return "row " + strconv.Itoa(keys[i]) }
		state.Glide = gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}
		return func() {
			ui.MemoOn(version, func() {
				ui.List(state, len(keys), func(row ui.ListRow) {
					row.Element.Height(40).Background(gfx.Color{Red: float32(row.Key) / 10, Alpha: 1}).
						Children(func() { ui.Text(state.Label(row.Index)) })
				}).Width(200).Height(200)
			})
		}
	}
	var a, b ui.ListState
	cachedView, checkedView := view(&a), view(&b)
	for range 4 {
		cached.draw(cachedView)
		checked.draw(checkedView)
	}
	keys, version = []int{1, 2, 3, 9}, version+1
	for _, at := range []time.Duration{time.Second, time.Second + 50*time.Millisecond, 2 * time.Second, 3 * time.Second} {
		now = at
		cached.draw(cachedView)
		checked.draw(checkedView)
		assertScrollPaint(t, cached, checked)
		if at == time.Second+50*time.Millisecond && !cached.Surface.Animating() {
			t.Fatal("the retained list stopped its row glide early")
		}
	}
}

func BenchmarkMemoVirtualList(b *testing.B) {
	for _, n := range []int{200, 10000} {
		for _, mode := range []struct {
			name          string
			cached, glide bool
		}{
			{"Declared", false, false}, {"Memo", true, false},
			{"DeclaredGlide", false, true}, {"MemoGlide", true, true},
		} {
			b.Run(strconv.Itoa(n)+"/"+mode.name, func(b *testing.B) {
				m := newMemoList(n)
				mp := newMemoPage()
				if mode.glide {
					mp.Surface.SetClock(func() time.Duration { return 0 })
					m.state.Key = func(i int) int { return i }
					m.state.Glide = gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}
				}
				view := m.body
				if mode.cached {
					view = m.page
				}
				for range 4 {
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
