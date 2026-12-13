package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoDragConnectsIndependentScopesAndMovesRegions(t *testing.T) {
	p, canvas := identityPage()
	var state DragState
	sourceRuns, targetRuns, drops := 0, 0, 0
	version, top := 0, float32(0)
	drop := func(source, target gfx.ID) { drops++ }
	view := func() {
		Column().Children(func() {
			Slot().Height(top)
			Key("source")
			Memo(func() {
				sourceRuns++
				Row().Width(200).Height(40).Hit(ID(), "Source").DragSource(&state)
			})
			Key("target")
			MemoOn(version, func() {
				targetRuns++
				Row().Width(200).Height(40).Hit(ID(), "Target").DropTarget(&state, nil, drop)
			})
		})
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if sourceRuns != 1 || targetRuns != 1 || len(state.sources) != 1 || len(state.targets) != 1 || len(p.drags) != 1 {
		t.Fatal("a shared gesture lost or duplicated routes from independent cached scopes")
	}
	version++
	paintIdentities(p, canvas, view)
	if sourceRuns != 1 || targetRuns != 2 || len(state.sources) != 1 || len(state.targets) != 1 {
		t.Fatal("declaring one target lost the other scope's source")
	}
	before := state.regionRect(state.targets[0].region)
	top = 100
	paintIdentities(p, canvas, view)
	target := state.regionRect(state.targets[0].region)
	if sourceRuns != 1 || targetRuns != 2 || target.Y != before.Y+top {
		t.Fatal("moving cached drag regions redeclared or kept old node geometry")
	}
	source := state.sources[0]
	start := state.regionRect(source.region)
	p.Pointer(gfx.PointerEvent{Target: source.ID, Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: start.X + 1, Y: start.Y + 1})
	p.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: target.X + 1, Y: target.Y + 1})
	if !state.Dragging() || state.Target() != state.targets[0].ID {
		t.Fatal("a retained source did not drag onto the moved target")
	}
	p.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: target.X + 1, Y: target.Y + 1})
	if drops != 1 || state.Dragging() {
		t.Fatal("a retained target lost its drop callback or did not finish the gesture")
	}
	p.Close()
	if len(p.dragRoutes) != 0 || len(state.sources)+len(state.targets) != 0 {
		t.Fatal("closing retained drag regions or callbacks")
	}
}

func TestOneDropTargetAcceptsIndependentDrags(t *testing.T) {
	p, canvas := identityPage()
	defer p.Close()
	var a, b DragState
	var first, second, target gfx.ID
	var fromA, fromB, declarations int
	dropA := func(source, dest gfx.ID) {
		if source != first || dest != target {
			t.Errorf("A got drop %v -> %v, want %v -> %v", source, dest, first, target)
		}
		fromA++
	}
	dropB := func(source, dest gfx.ID) {
		if source != second || dest != target {
			t.Errorf("B got drop %v -> %v, want %v -> %v", source, dest, second, target)
		}
		fromB++
	}
	both := true
	view := func() {
		Column().Children(func() {
			first = ID()
			Row().Width(200).Height(40).Hit(first, "A").DragSource(&a)
			second = ID()
			Row().Width(200).Height(40).Hit(second, "B").DragSource(&b)
			Part("shared")
			MemoOn(both, func() {
				declarations++
				target = ID()
				row := Row().Width(200).Height(40).Hit(target, "Target")
				if both {
					row.DropTarget(&a, nil, dropA)
				}
				row.DropTarget(&b, nil, dropB)
			})
		})
	}
	drag := func(source gfx.ID, y float32) {
		p.Pointer(gfx.PointerEvent{Target: source, Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 10, Y: y})
		p.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 10, Y: 100})
		p.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 10, Y: 100})
	}
	paintIdentities(p, canvas, view)
	drag(first, 20)
	if fromA != 1 || fromB != 0 {
		t.Fatalf("first source dropped %d times on A and %d on B, want 1 and 0", fromA, fromB)
	}
	paintIdentities(p, canvas, view)
	if declarations != 1 {
		t.Fatal("target was not replayed")
	}
	drag(first, 20)
	drag(second, 60)
	if fromA != 2 || fromB != 1 {
		t.Fatalf("replayed target got %d drops on A and %d on B, want 2 and 1", fromA, fromB)
	}
	both = false
	paintIdentities(p, canvas, view)
	drag(first, 20)
	drag(second, 60)
	if fromA != 2 || fromB != 2 {
		t.Fatalf("removing A left %d drops on A and %d on B, want 2 and 2", fromA, fromB)
	}
}

func TestRemovingMemoDragSourceConsumesItsRelease(t *testing.T) {
	p, canvas := identityPage()
	var state DragState
	show := true
	drops := 0
	drop := func(source, target gfx.ID) { drops++ }
	view := func() {
		Column().Children(func() {
			if show {
				Key("source")
				Memo(func() {
					Row().Width(200).Height(40).Hit(ID(), "Source").DragSource(&state)
				})
			}
			Key("target")
			Memo(func() {
				Row().Width(200).Height(40).Hit(ID(), "Target").DropTarget(&state, nil, drop)
			})
		})
	}
	paintIdentities(p, canvas, view)
	paintIdentities(p, canvas, view)
	source := state.sources[0]
	p.Pointer(gfx.PointerEvent{Target: source.ID, Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: 1})
	p.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 50})
	show = false
	paintIdentities(p, canvas, view)
	if state.Dragging() || len(state.sources) != 0 || len(state.targets) != 1 {
		t.Fatal("removing the source kept its drag or removed an unrelated target")
	}
	result := p.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 1, Y: 1})
	if !result.Handled || drops != 0 {
		t.Fatal("the cancelled gesture leaked a release or dropped on a surviving target")
	}
}

func TestResetMemoDragDoesNotRetireReplacement(t *testing.T) {
	p, canvas := identityPage()
	var state DragState
	version := 0
	part := func() {
		Row().Width(200).Height(40).Hit(ID(), "Source").DragSource(&state)
	}
	view := func() { MemoOn(version, part) }
	paintIdentities(p, canvas, view)
	old := state.lifetime
	state = DragState{}
	version++
	paintIdentities(p, canvas, view)
	if state.lifetime == old || state.Frame == nil || len(state.sources) != 1 || len(p.dragRoutes) != 1 {
		t.Fatal("retiring reset routes damaged the replacement gesture")
	}
	if allocs := testing.AllocsPerRun(100, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("retaining a drag region allocated %v times", allocs)
	}
}

// A drag the page hosts for a surface it does not declare itself keeps its
// pointer route while the scope that hosts it is not declared.
func TestMemoHostedDragKeepsItsPointerRouteWhileSkipped(t *testing.T) {
	p, canvas := identityPage()
	var state DragState
	runs := 0
	view := func() {
		Memo(func() {
			runs++
			Drag(&state)
		})
	}
	paintIdentities(p, canvas, view)
	paintIdentities(p, canvas, view)
	if runs != 1 || len(p.drags) != 1 || state.epoch != p.epoch {
		t.Fatal("a skipped scope lost the drag it hosts")
	}
	view = func() {}
	paintIdentities(p, canvas, view)
	if len(p.drags) != 0 || state.host != nil {
		t.Fatal("unmounting the scope kept the drag it hosted")
	}
	p.Close()
}

// BenchmarkDropTargetPaint includes the route lookup on each declaration. The
// second case has two independent gestures ending on the same container.
func BenchmarkDropTargetPaint(b *testing.B) {
	for _, shared := range []bool{false, true} {
		name := "one"
		if shared {
			name = "shared"
		}
		b.Run(name, func(b *testing.B) {
			p, canvas := identityPage()
			defer p.Close()
			var a, bState DragState
			drop := func(gfx.ID, gfx.ID) {}
			view := func() {
				Column().Children(func() {
					Row().Width(200).Height(40).Hit(ID(), "A").DragSource(&a)
					Row().Width(200).Height(40).Hit(ID(), "B").DragSource(&bState)
					row := Row().Width(200).Height(40).Hit(ID(), "Target")
					row.DropTarget(&a, nil, drop)
					if shared {
						row.DropTarget(&bState, nil, drop)
					}
				})
			}
			paintIdentities(p, canvas, view)
			b.ReportAllocs()
			for b.Loop() {
				paintIdentities(p, canvas, view)
			}
		})
	}
}
