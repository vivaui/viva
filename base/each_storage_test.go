package base

import (
	"github.com/vivaui/viva/gfx"
	"hash/maphash"
	"testing"
)

func TestEachSlotCandidatesCompareTheWholeKey(t *testing.T) {
	s := eachState[int, int]{seed: maphash.MakeSeed(), keys: []int{11, 22, 22}}
	s.table, s.pass = slots(nil, 3), slots(nil, 3)
	first := &memoEntry{cell: &eachCell[int, int]{key: 11}}
	second := &memoEntry{cell: &eachCell[int, int]{key: 22}}
	s.rows = []*memoEntry{first, second}
	// Deliberately put two different keys in the same probe chain with
	// the same tag. Both the old index and this pass must keep them apart.
	h := maphash.Comparable(s.seed, 22)
	s.put(s.table, h, 0)
	s.put(s.table, h, 1)
	s.put(s.pass, h, 0)
	if s.match(1) != second || s.find(h, 11) != first || s.find(h, 33) != nil {
		t.Fatal("candidate tag decided key identity")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate key was accepted")
		}
	}()
	s.match(2)
}

func TestEachPaintStorageFollowsVisibleRows(t *testing.T) {
	p, c := identityPage()
	defer p.Close()
	items := make([]int, 1000)
	for i := range items {
		items[i] = i
	}
	rows := 0
	view := func() {
		Scroll().Size(280, 180).Children(func() {
			Each(items, func(i int) int { return i }, func(i int) { rows++; Button("row").Height(24) })
		})
	}
	paintIdentities(p, c, view)
	if rows != len(items) || len(p.memoBoxes) < len(items) {
		t.Fatal("eager declaration skipped rows")
	}
	if len(p.memoCaptures) == 0 || len(p.memoCaptures) >= len(items)/2 {
		t.Fatalf("unexpected painted rows: %d", len(p.memoCaptures))
	}
	used := map[*memoCapture]bool{}
	for i := range p.memoBoxes {
		b := &p.memoBoxes[i]
		if b.entry.named != nil || b.entry.GetKeys() != nil || b.entry.GetIntKeys() != nil || b.entry.GetNames() != nil {
			t.Fatal("positional row kept caller name lists")
		}
		if b.capture == nil {
			if b.GetBefore() != (gfx.Mark{}) {
				t.Fatal("unpainted row has a mark")
			}
			continue
		}
		if used[b.capture] || b.capture.parent != nil || b.GetBefore() == (gfx.Mark{}) {
			t.Fatal("alias, retained parent or missing mark")
		}
		used[b.capture] = true
	}
	if len(used) != len(p.memoCaptures) {
		t.Fatal("unclaimed marks")
	}
	for _, entry := range p.memos {
		if entry.kind == scopeEach && entry.GetCell() != nil {
			t.Fatal("list state exposed as row data")
		}
	}
}

func TestNestedMemoCaptureReuse(t *testing.T) {
	p, c := identityPage()
	defer p.Close()
	view := func() {
		MemoOn(p.epoch, func() {
			Text("outer")
			MemoOn(p.epoch, func() { Text("inner") })
			Text("after")
		})
	}
	var saved [2]*memoCapture
	for pass := range 5 {
		paintIdentities(p, c, view)
		if len(p.memoBoxes) != 2 || len(p.memoCaptures) != 2 || p.paintingMemo != nil {
			t.Fatal("unbalanced memo paint")
		}
		a, b := &p.memoBoxes[0], &p.memoBoxes[1]
		if a.GetBefore() == b.GetBefore() || a.capture == nil || b.capture == nil || a.capture.parent != nil || b.capture.parent != nil {
			t.Fatal("nested marks were not independent")
		}
		current := [2]*memoCapture{a.capture, b.capture}
		if pass > 0 && current != saved {
			t.Fatal("marks were reallocated")
		}
		saved = current
	}
}

func TestKeyQueueSnapshots(t *testing.T) {
	var p Page
	if p.fresh.GetFree() != nil {
		t.Fatal("empty pool has free slots")
	}
	p.fresh.give(4, 1)
	p.fresh.give(3, 1)
	previous := p.GetFresh()
	if p.fresh.take(2) != 0 || p.fresh.take(3) != 3 || len(p.fresh.GetFree()) != 1 || len(previous.GetFree()) != 2 {
		t.Fatal("quarantine, ordering or snapshot changed")
	}
}
