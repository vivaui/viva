package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/ui"
)

func BenchmarkSettledEachReplay(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mp := newMemoPage()
	items := lazyItems(3000)
	runs := 0
	view := func() {
		runs++
		ui.Scroll().Size(350, 240).Children(func() {
			ui.Each(items, lazyKey, func(it lazyItem) { ui.Text(it.Label).Height(24) })
		})
	}
	for range 5 {
		mp.draw(view)
	}
	mp.Surface.SetHoverOnly(true)
	mp.draw(view)
	before := runs
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		mp.draw(view)
	}
	b.StopTimer()
	if before != runs {
		b.Fatalf("unexpected declarations: %d", runs-before)
	}
}

func TestSettledEachReplayTracksChanges(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mp := newMemoPage()
	items := lazyItems(600)
	var height ui.Var[int]
	height.Set(24)
	runs, reads := 0, 0
	var scroll *ui.ScrollState
	view := func() {
		runs++
		a := ui.Scroll().Size(350, 240)
		scroll = a.ScrollState()
		a.Children(func() {
			ui.Each(items, lazyKey, func(it lazyItem) {
				size := 24
				if it.ID == 580 {
					reads++
					size = height.Get()
				}
				ui.Text(it.Label).Height(float32(size))
			})
		})
	}
	for range 5 {
		mp.draw(view)
	}
	before, oldReads, content := runs, reads, scroll.Content
	mp.Surface.SetHoverOnly(true)
	for range 4 {
		mp.draw(view)
	}
	if runs != before {
		t.Fatal("unchanged page was redeclared")
	}
	height.Set(47)
	mp.draw(view)
	if reads != oldReads+1 || scroll.Content != content+23 {
		t.Fatalf("offscreen change lost: reads %d, height delta %g", reads-oldReads, scroll.Content-content)
	}
	mp.Surface.SetHoverOnly(false)
	items[0].Label = "plain change"
	mp.draw(view)
	for _, text := range mp.Surface.Texts() {
		if text.Value == "plain change" {
			return
		}
	}
	t.Fatal("explicit redraw ignored a plain item change")
}

func TestEachChecksEveryKeyOnceAcrossReorder(t *testing.T) {
	mp := newMemoPage()
	keys := []int{0, 1, 2, 3, 4}
	seen := 0
	view := func() {
		ui.Each(keys, func(k int) int {
			if seen >= len(keys) || keys[seen] != k {
				t.Fatalf("unexpected key %d at call %d", k, seen)
			}
			seen++
			return k
		}, func(k int) { ui.Text("row") })
	}
	for _, i := range []int{0, 0, 2, 1, 4, 0} {
		keys[i], keys[0] = keys[0], keys[i]
		seen = 0
		mp.draw(view)
		if seen != len(keys) {
			t.Fatalf("got %d key calls", seen)
		}
	}
}

func TestSettledEachReplayChecksLiveChildRoutes(t *testing.T) {
	mp := newMemoPage()
	items := lazyItems(400)
	var child *ui.ScrollState
	runs := 0
	view := func() {
		runs++
		ui.Scroll().Size(320, 240).Children(func() {
			ui.Each(items, lazyKey, func(item lazyItem) {
				if item.ID != 0 {
					ui.Text(item.Label).Height(24)
					return
				}
				area := ui.Scroll().Size(300, 80)
				child = area.ScrollState()
				area.Children(func() {
					for range 20 {
						ui.Text("inner").Height(20)
					}
				})
			})
		})
	}
	for range 5 {
		mp.draw(view)
	}
	mp.Surface.SetHoverOnly(true)
	before := runs
	mp.draw(view)
	if runs != before {
		t.Fatal("static nested scroll was redeclared")
	}
	child.ScrollTo(48)
	mp.draw(view)
	if runs == before || child.Offset != 48 {
		t.Fatalf("nested scroll was ignored, offset %g", child.Offset)
	}
}
