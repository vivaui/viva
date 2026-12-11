package base

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoScrollStateKeepsItsOwnerWithoutFrameSweeps(t *testing.T) {
	p, canvas := identityPage()
	show := true
	var state *ScrollState
	view := func() {
		if show {
			Memo(func() {
				area := Scroll().Width(200).Height(100)
				state = area.ScrollState()
				area.Children(func() { Slot().Height(1000).Shrink(0) })
			})
		}
	}
	paintIdentities(p, canvas, view)
	id, original := state.ID, state
	initial := p.View.Frame.Scrolls.slots[id].declared
	state.ScrollTo(70)
	paintIdentities(p, canvas, view)
	initial = p.View.Frame.Scrolls.slots[id].declared
	for range 8 {
		paintIdentities(p, canvas, view)
		slot := p.View.Frame.Scrolls.slots[id]
		if slot == nil || &slot.state != original || state.Offset != 70 || slot.declared != initial {
			t.Fatal("retaining the scope lost or renewed its scroll state")
		}
		if p.identityWork.scrolls != 0 || p.View.Frame.Scrolls.scanned != 0 {
			t.Fatalf("retaining the scope scanned scroll records: owned=%d unowned=%d",
				p.identityWork.scrolls, p.View.Frame.Scrolls.scanned)
		}
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.View.Frame.Scrolls.slots) != 0 || original.Offset != 0 {
		t.Fatal("unmounting kept the scroll slot or its offset")
	}
}

func TestClosingReleasesLiveAndPredeclaredScrollStates(t *testing.T) {
	p, canvas := identityPage()
	view := func() {
		Memo(func() { Scroll().Height(100).Children(func() { Slot().Height(500) }) })
	}
	paintIdentities(p, canvas, view)
	p.View.ScrollState(gfx.Item(700)).ScrollTo(20)
	p.Close()
	p.Close()
	store := &p.View.Frame.Scrolls
	if len(store.slots) != 0 || len(store.free) != 0 || store.first != nil || len(p.View.Frame.scrollRoutes) != 0 {
		t.Fatal("closing kept scroll states or input geometry")
	}
}

func TestScrollStateCanReturnToABareViewLifetime(t *testing.T) {
	p, canvas := identityPage()
	var state *ScrollState
	view := func() {
		Memo(func() {
			area := Scroll().Height(100)
			state = area.ScrollState()
			area.Children(func() { Slot().Height(500).Shrink(0) })
		})
	}
	paintIdentities(p, canvas, view)
	id := state.ID
	state.ScrollTo(60)
	p.View.Draw(canvas, gfx.LightTheme(), Rect{Width: 200, Height: 100}, func(f *Frame) {
		f.ScrollArea(id).Height(100).Children(func() { f.Slot().Height(500).Shrink(0) })
	})
	if state.Offset != 60 {
		t.Fatal("transferring to the bare view lost the existing offset")
	}
	p.View.Draw(canvas, gfx.LightTheme(), Rect{Width: 200, Height: 100}, func(f *Frame) { f.Slot() })
	if len(p.View.Frame.Scrolls.slots) != 0 || state.Offset != 0 {
		t.Fatal("the bare view did not release its undeclared scroll state")
	}
	paintIdentities(p, canvas, view)
	if state.Offset != 0 {
		t.Fatal("returning to the page retained a scroll position removed by the bare view")
	}
}

func TestScrollStoreReturnsItsPeakAfterALargeUnmount(t *testing.T) {
	p, canvas := identityPage()
	n := 10000
	view := func() {
		for i := range n {
			KeyInt(i)
			Scroll().Height(1)
		}
	}
	paintIdentities(p, canvas, view)
	n = 1
	paintIdentities(p, canvas, view)
	store := &p.View.Frame.Scrolls
	if len(store.slots) != 1 || len(store.free) > 64 || store.peak > 128 {
		t.Fatalf("a shrunken page retained peak scroll storage: live=%d free=%d peak=%d",
			len(store.slots), len(store.free), store.peak)
	}
	if allocs := testing.AllocsPerRun(50, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("a shrunken page reallocates its scroll storage each paint: %v", allocs)
	}
}

func TestScrollToDuringDeclarationAppliesInTheUpcomingLayout(t *testing.T) {
	var view View
	f := view.Begin(testCanvas(), gfx.LightTheme(), Rect{Width: 200, Height: 100})
	area := f.ScrollArea(listID).Height(100)
	area.ScrollState().ScrollTo(60)
	var content Box
	area.Children(func() { content = f.Slot().Height(500).Shrink(0) })
	f.End()
	if content.Rect().Y != -60 || area.ScrollState().Offset != 60 {
		t.Fatalf("the layout did not read the current state: contentY=%v offset=%v",
			content.Rect().Y, area.ScrollState().Offset)
	}
}

func TestScrollLayoutClampsBeforePlacingShrunkenContent(t *testing.T) {
	var view View
	logPage(&view, false, 20)
	view.ScrollState(listID).ScrollTo(400)
	last := logPage(&view, false, 5)
	state := view.ScrollState(listID)
	if state.Offset != state.Max() || last.Rect().Y+last.Rect().Height != 100 {
		t.Fatalf("shrinking left the paint at a stale offset: offset=%v max=%v last=%+v",
			state.Offset, state.Max(), last.Rect())
	}
}

func BenchmarkScrollScopeFrames(b *testing.B) {
	for _, n := range []int{200, 1000} {
		for _, cached := range []bool{false, true} {
			name := strconv.Itoa(n) + "/Declared"
			if cached {
				name = strconv.Itoa(n) + "/Memo"
			}
			b.Run(name, func(b *testing.B) {
				p, canvas := identityPage()
				labels := make([]string, n)
				for i := range labels {
					labels[i] = "Row " + strconv.Itoa(i)
				}
				body := func() {
					Scroll().Width(200).Height(200).Children(func() {
						for _, label := range labels {
							Text(label).Height(20).Shrink(0)
						}
					})
				}
				view := func() {
					if cached {
						Memo(func() { body() })
					} else {
						body()
					}
				}
				for range 3 {
					paintIdentities(p, canvas, view)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					paintIdentities(p, canvas, view)
				}
				b.ReportMetric(float64(p.identityWork.scrolls+p.View.Frame.Scrolls.scanned), "scroll-scans/frame")
				b.ReportMetric(float64(len(p.View.Frame.scrollRoutes)), "scroll-routes/frame")
			})
		}
	}
}
