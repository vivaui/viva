package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

func BenchmarkListSelectAllRouting(b *testing.B) {
	p, canvas := identityPage()
	var list ListState
	var selection Selection
	list.Selection = &selection
	view := func() {
		List(&list, 4, func(row ListRow) { row.Element.Height(24) }).Height(120)
	}
	paintIdentities(p, canvas, view)
	p.baseShortcut = func(gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{} }
	event := gfx.KeyEvent{Target: list.RowID(0), Text: "a", Modifiers: keymap.Primary}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		p.onShortcut(event)
	}
}

func TestSelectionRevisionTracksMembershipNotSize(t *testing.T) {
	var selection Selection
	selection.Clear()
	selection.Remove(1)
	if selection.version != 0 {
		t.Fatal("an empty selection changed without a membership change")
	}
	selection.Add(1)
	version := selection.version
	selection.Add(1)
	selection.Remove(2)
	if selection.version != version {
		t.Fatal("a no-op selection edit changed its revision")
	}
	selection.Remove(1)
	selection.Add(2)
	if selection.Len() != 1 || selection.version == version {
		t.Fatal("replacing one member did not change the selection revision")
	}
	selection.Clear()
	version = selection.version
	selection.Clear()
	if selection.version != version {
		t.Fatal("clearing an empty selection changed its revision")
	}
}

func TestMemoListRetainsRoutingWithoutRenewingOwnership(t *testing.T) {
	p, canvas := identityPage()
	var state ListState
	show, version := true, 0
	view := func() {
		MemoOn(version, func() {
			if show {
				List(&state, 100, func(row ListRow) { row.Element.Height(24) }).Height(100)
			}
		})
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	declared := state.list.lifetime.declared
	for range 8 {
		paintIdentities(p, canvas, view)
		if state.list.lifetime.declared != declared || p.identityWork.lists != 0 {
			t.Fatal("a cached list renewed or scanned its ownership")
		}
		if len(p.listStates) != 1 {
			t.Fatal("a cached list lost or duplicated its input route")
		}
	}
	show, version = false, version+1
	paintIdentities(p, canvas, view)
	if state.list.lifetime.owner != nil || state.list.f != nil || state.list.Scroll != nil {
		t.Fatal("removing a list from a live Memo kept window routing")
	}
	if first, last := state.Visible(); first != 0 || last != -1 {
		t.Fatal("an unmounted list still reported visible rows")
	}
	if !state.RowID(0).IsZero() {
		t.Fatal("an unmounted list still exposed a live row identity")
	}
	show, version = true, version+1
	paintIdentities(p, canvas, view)
	if state.list.lifetime.owner == nil || len(p.listStates) != 1 {
		t.Fatal("the same ListState could not remount")
	}
	p.Close()
	if state.list.f != nil || state.list.lifetime.owner != nil || len(p.listStates) != 0 {
		t.Fatal("closing a page kept list routing")
	}
}

func TestListOwnershipCanMoveBetweenScopes(t *testing.T) {
	p, canvas := identityPage()
	var state ListState
	at := 1
	view := func() {
		KeyInt(at)
		Memo(func() {
			List(&state, 100, func(row ListRow) { row.Element.Height(24) }).Height(100)
		})
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	state.Select(2)
	previous := state.list.lifetime.owner
	at = 2
	paintIdentities(p, canvas, view)
	if state.list.lifetime.owner == previous || state.list.f == nil || state.Selected() != 2 {
		t.Fatal("moving ListState lost its new owner or model choice")
	}
	if scope := previous.listScope(); scope != nil && len(scope.owned) != 0 {
		t.Fatal("the previous scope kept ownership of the moved list")
	}
}

func TestMountedListStateCanBeReset(t *testing.T) {
	p, canvas := identityPage()
	var state ListState
	view := func() {
		Memo(func() {
			List(&state, 100, func(row ListRow) { row.Element.Height(24) }).Height(100)
		})
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	state = ListState{}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	owner := state.list.lifetime.owner
	if owner == nil || owner.listCount() != 1 || len(p.listStates) != 1 {
		t.Fatal("resetting a mounted ListState duplicated its ownership or lost routing")
	}
	p.Close()
	if state.list.f != nil {
		t.Fatal("closing did not release the replacement ListState")
	}
}

// A Select's key and wheel routes are kept while the scope that holds it is not
// declared, and are retired with the scope.
func TestMemoSelectStaysRoutedWhileSkippedAndIsRetiredWithItsScope(t *testing.T) {
	p, canvas := identityPage()
	value, runs := "", 0
	view := func() {
		Memo(func() {
			runs++
			Select(&value, []string{"a", "b", "c"}, nil)
		})
	}
	paintIdentities(p, canvas, view)
	paintIdentities(p, canvas, view)
	if runs != 1 || len(p.selects) != 1 {
		t.Fatalf("a skipped scope lost the select it holds: runs %d, routes %d", runs, len(p.selects))
	}
	view = func() {}
	paintIdentities(p, canvas, view)
	if len(p.selects) != 0 {
		t.Fatal("unmounting the scope kept the select it held")
	}
	p.Close()
}
