package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestShrinkSliceGivesBackTheWaste(t *testing.T) {
	items := make([]int, 3, 4096)
	for i := range items {
		items[i] = i + 1
	}
	small := shrinkSlice(items)
	if len(small) != 3 || small[0] != 1 || small[2] != 3 {
		t.Fatalf("shrink changed the contents: %v", small)
	}
	if cap(small) > 8 {
		t.Fatalf("shrank to capacity %d, want the live size", cap(small))
	}
}

func TestShrinkSliceKeepsANearSize(t *testing.T) {
	items := make([]int, 100, 200)
	if got := shrinkSlice(items); cap(got) != 200 {
		t.Fatalf("a slice holding a quarter of its room was made again: cap %d", cap(got))
	}
}

func TestShrinkMapKeepsEveryEntry(t *testing.T) {
	entries := make(map[int]string, 4096)
	for i := 0; i < 5; i++ {
		entries[i] = "v"
	}
	small := shrinkMap(entries, 4096)
	if len(small) != 5 {
		t.Fatalf("shrink kept %d entries, want 5", len(small))
	}
	for i := 0; i < 5; i++ {
		if small[i] != "v" {
			t.Fatalf("entry %d = %q", i, small[i])
		}
	}
}

// A page that held a large list and then a small one gives its storage back
// once a window of quiet paints has held the small one.
func TestShrinkIfWastefulReturnsTheRoomsAPageNoLongerNeeds(t *testing.T) {
	scope := &protoScope{
		labels: make([]string, 1, 4096),
		ids:    make([]gfx.ID, 1, 4096),
	}
	page := &Page{
		Nodes:  make([]protoNode, 2, 4096),
		scopes: []*protoScope{scope},
		keys:   map[keyKey]keyEntry{},
		names:  map[gfx.ID]nameUse{},
		peaks:  shrinkPeaks{nodes: 4096, scopes: 4096, names: 4096},
	}
	for range shrinkWindow - 1 {
		page.notePeaks()
		page.shrinkIfWasteful(nil)
	}
	if cap(page.Nodes) != 4096 {
		t.Fatalf("the page gave its nodes back before the window ended: capacity %d", cap(page.Nodes))
	}
	page.notePeaks()
	page.shrinkIfWasteful(nil)
	if cap(page.Nodes) > 8 {
		t.Fatalf("page nodes kept capacity %d", cap(page.Nodes))
	}
	if cap(page.scopes) > 8 {
		t.Fatalf("page scopes kept capacity %d", cap(page.scopes))
	}
	if cap(scope.labels) > 8 || cap(scope.ids) > 8 {
		t.Fatalf("a scope kept labels %d ids %d", cap(scope.labels), cap(scope.ids))
	}
}

// A page that changes size from one paint to the next (a window being resized
// between two sizes) keeps its storage: it would grow it again in the next
// paint.
func TestShrinkIfWastefulKeepsTheRoomOfAPageThatComesBackToItsSize(t *testing.T) {
	page := &Page{
		Nodes: make([]protoNode, 2, 4096),
		keys:  map[keyKey]keyEntry{},
		names: map[gfx.ID]nameUse{},
		peaks: shrinkPeaks{nodes: 4096},
	}
	for paint := range 4 * shrinkWindow {
		n := 2
		if paint%2 == 0 {
			n = 4096
		}
		page.Nodes = page.Nodes[:n]
		page.notePeaks()
		page.shrinkIfWasteful(nil)
		if cap(page.Nodes) < 4096 {
			t.Fatalf("paint %d: a page that comes back to 4096 nodes gave its room back", paint)
		}
	}
}

func TestPageShrinksGuardHistoryWithoutRecyclingIdentity(t *testing.T) {
	p := &Page{epoch: 20, scopes: make([]*protoScope, 4096), peaks: shrinkPeaks{nodes: 4096}}
	current := &protoScope{epoch: p.epoch, labels: []string{"Open"}, prev: []string{"Save"}}
	keyed := &protoScope{epoch: 2, labels: []string{"gone"}, keys: slotPool{Next: 2}}
	keyed.keys.give(1, p.epoch-1)
	p.scopes[1], p.scopes[2], p.scopes[4095] = current, keyed, &protoScope{epoch: 3, labels: []string{"gone"}}
	for range shrinkWindow {
		p.notePeaks()
		p.shrinkIfWasteful(nil)
	}
	if len(p.scopes) != 3 || cap(p.scopes) > 8 || p.scopes[1] != current || current.prev[0] != "Save" || current.labels[0] != "Open" {
		t.Fatal("lost active guard or retained absent scopes")
	}
	if p.scopes[2] != keyed || keyed.labels != nil || keyed.keys.take(p.epoch) != 2 || keyed.keys.take(p.epoch+1) != 1 {
		t.Fatal("changed key ownership or quarantine")
	}
	if s := p.record(4095); len(s.prev) != 0 || len(s.labels) != 0 {
		t.Fatal("stale guard on re-entry")
	}
}

func TestQuietRepaintsCountTowardNextDeclarationShrink(t *testing.T) {
	p, canvas := identityPage()
	defer p.Close()
	view := func() { Text("Visible") }
	paintIdentities(p, canvas, view)
	if !p.quiet {
		t.Fatal("expected a quiet declaration")
	}
	large := make([]protoNode, len(p.Nodes), 4096)
	copy(large, p.Nodes)
	p.Nodes = large
	p.peaks.nodes = cap(large)
	for range shrinkWindow + 1 {
		canvas.Reset()
		canvas.BeginFrame()
		canvas.SetHoverOnly(true)
		if !p.paintKept(canvas, Rect{Width: 600, Height: 400}) {
			t.Fatal("expected retained paint")
		}
		canvas.EndFrame()
	}
	if cap(p.Nodes) != cap(large) || p.quietPaints != shrinkWindow-1 {
		t.Fatalf("premature shrink or lost paint count: capacity %d quiet %d", cap(p.Nodes), p.quietPaints)
	}
	canvas.SetHoverOnly(false)
	paintIdentities(p, canvas, view)
	if cap(p.Nodes) >= cap(large) || p.quietPaints != 0 {
		t.Fatal("quiet repaints did not advance storage reclamation")
	}
}
