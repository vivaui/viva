package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoFileDropRetainsAndMovesItsArea(t *testing.T) {
	p, canvas := identityPage()
	var state FileDropState
	runs, top := 0, float32(0)
	view := func() {
		Column().Children(func() {
			Slot().Height(top)
			Key("area")
			Memo(func() {
				runs++
				Row().Width(200).Height(80).DropFiles(&state)
			})
		})
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.fileDrops) != 1 || p.identityWork.drops != 0 {
		t.Fatal("a cached file-drop area lost or renewed its route")
	}
	initial := state.route.rect
	top = 120
	paintIdentities(p, canvas, view)
	if runs != 1 || state.route.rect.Y != initial.Y+top {
		t.Fatal("moving a cached drop area did not translate its retained geometry")
	}
	if p.onFileDrop(gfx.FileDropEvent{Phase: gfx.FileDropOver, X: initial.X + 1, Y: initial.Y + 1}).Handled {
		t.Fatal("a cached area accepted files at its old position")
	}
	if !p.onFileDrop(gfx.FileDropEvent{Phase: gfx.FileDropOver, X: initial.X + 1, Y: initial.Y + top + 1}).Handled || !state.Over() {
		t.Fatal("the moved cached area did not accept files at its new position")
	}
	paintIdentities(p, canvas, view)
	if runs != 2 {
		t.Fatal("a file-drag highlight change did not redeclare its reader")
	}
	p.Close()
	if state.Over() || len(p.fileDrops) != 0 || state.route.owner != nil {
		t.Fatal("closing a page retained its drop route or highlight")
	}
}

func TestMemoFileDropRestoresWithParentAndRetiresWithoutLosingPayload(t *testing.T) {
	p, canvas := identityPage()
	var state FileDropState
	version, runs, show := 0, 0, true
	view := func() {
		MemoOn(version, func() {
			if show {
				Key("drop")
				Memo(func() {
					runs++
					Row().Width(200).Height(80).DropFiles(&state)
				})
			}
		})
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	version++
	paintIdentities(p, canvas, view)
	if runs != 1 || len(p.fileDrops) != 1 {
		t.Fatal("a fresh parent lost or duplicated its retained child's drop area")
	}
	r := state.route.rect
	p.onFileDrop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: r.X + 1, Y: r.Y + 1, Paths: []string{"pending"}})
	paintIdentities(p, canvas, view)
	if runs != 2 {
		t.Fatal("a pending drop was not delivered to its declaration")
	}
	show, version = false, version+1
	paintIdentities(p, canvas, view)
	if len(p.fileDrops) != 0 || state.route.owner != nil || state.declared {
		t.Fatal("unmounting retained a file-drop area")
	}
	if p.onFileDrop(gfx.FileDropEvent{Phase: gfx.FileDropOver, X: r.X + 1, Y: r.Y + 1}).Handled {
		t.Fatal("an unmounted area accepted a file drag")
	}
	_, paths := state.Dropped()
	if len(paths) != 1 || paths[0] != "pending" {
		t.Fatal("retiring the route discarded a delivered application payload")
	}
	if x, y := state.Position(); x != r.X+1 || y != r.Y+1 {
		t.Fatalf("the drop landed at %v, %v", x, y)
	}
	if _, paths := state.Dropped(); len(paths) != 0 {
		t.Fatal("a payload was delivered more than once")
	}
}

func TestMemoFileDropResetDoesNotRetireReplacement(t *testing.T) {
	p, canvas := identityPage()
	var state FileDropState
	version := 0
	part := func() { Row().Width(200).Height(80).DropFiles(&state) }
	view := func() { MemoOn(version, part) }
	paintIdentities(p, canvas, view)
	old := state.route
	state = FileDropState{}
	version++
	paintIdentities(p, canvas, view)
	if state.route == old || state.route.owner == nil || len(p.fileDrops) != 1 {
		t.Fatal("retiring the reset state's route damaged its replacement")
	}
	if allocs := testing.AllocsPerRun(100, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("a retained file-drop area allocated %v times", allocs)
	}
}
