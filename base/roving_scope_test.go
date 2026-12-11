package base

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoChoiceRetainsNavigationAndDisabledOptions(t *testing.T) {
	p, canvas := identityPage()
	value, runs, show := 0, 0, true
	view := func() {
		if show {
			MemoOn(value, func() {
				runs++
				Choice(&value, []int{0, 1, 2}, strconv.Itoa).
					DisabledOptions([]bool{false, true, false})
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.rovers) != 1 || p.identityWork.roving != 0 {
		t.Fatal("a cached choice lost or renewed its navigation route")
	}
	scope := p.rovers[0].scope
	result := p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyRight})
	if !result.Handled || result.Focus != scope.At(2) || result.Activate != scope.At(2) {
		t.Fatal("the retained choice did not skip its disabled option")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.rovingRoutes) != 0 || len(p.rovers) != 0 {
		t.Fatal("unmounting kept choice routes")
	}
	if result := p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyRight}); result.Handled {
		t.Fatal("an unmounted choice still handled its old option")
	}
}

func TestMemoTabsRetainOrientationWithoutKeyAllocations(t *testing.T) {
	p, canvas := identityPage()
	value := 0
	view := func() {
		MemoOn(value, func() { Tabs(&value, []int{0, 1, 2}, strconv.Itoa).Vertical() })
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	scope := p.rovers[0].scope
	if result := p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyRight}); result.Handled {
		t.Fatal("vertical tabs took a horizontal navigation key")
	}
	if result := p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyDown}); !result.Handled || result.Activate != scope.At(1) {
		t.Fatal("the cached vertical tabs lost Down")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyDown})
	}); allocs != 0 {
		t.Fatalf("retained tab navigation allocated %v times", allocs)
	}
	p.Close()
	if len(p.rovingRoutes) != 0 || len(p.rovers) != 0 {
		t.Fatal("closing retained tab navigation")
	}
}

func TestRovingRouteRestoresAfterItsParentReruns(t *testing.T) {
	p, canvas := identityPage()
	value, version, childRuns := 0, 0, 0
	view := func() {
		MemoOn(version, func() {
			Text("Parent")
			Key("tabs")
			MemoOn(value, func() {
				childRuns++
				Tabs(&value, []int{0, 1}, strconv.Itoa)
			})
		})
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	version++
	paintIdentities(p, canvas, view)
	if childRuns != 1 || len(p.rovers) != 1 {
		t.Fatal("a fresh parent lost or duplicated cached child navigation")
	}
	scope := p.rovers[0].scope
	if result := p.Key(gfx.KeyEvent{Target: scope.At(0), Key: gfx.KeyEnd}); result.Activate != scope.At(1) {
		t.Fatal("the child route did not survive its parent's declaration")
	}
}
