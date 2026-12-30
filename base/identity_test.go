package base

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func identityPage() (*Page, *gfx.Canvas) {
	theme := gfx.LightTheme()
	p := NewPage(PageConfig{Theme: &theme})
	canvas := &gfx.Canvas{}
	canvas.KeepPrevious(true)
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(len(value)) * size / 2
	})
	return p, canvas
}

func paintIdentities(p *Page, canvas *gfx.Canvas, view func()) {
	canvas.Reset()
	canvas.BeginFrame()
	p.Draw(canvas, Rect{Width: 600, Height: 400}, view)
	canvas.EndFrame()
}

func TestRetainedIdentityScopeDoesNotRenewItsDescendants(t *testing.T) {
	for _, n := range []int{10, 1000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			p, canvas := identityPage()
			values := make([]bool, n)
			private := make([]*int, n)
			view := func() {
				Part("rows")
				Memo(func() {
					for i := range n {
						KeyInt(i)
						Memo(func() {
							private[i] = State[int]("private")
							*private[i] = i + 1
							Checkbox(&values[i], "Done")
						})
					}
				})
			}
			paintIdentities(p, canvas, view)
			initial := p.epoch
			for range 8 {
				paintIdentities(p, canvas, view)
				if p.identityWork.keys != 0 || p.identityWork.bounds != 0 ||
					p.identityWork.names != 0 || p.identityWork.states != 0 || p.identityWork.memos != 1 {
					t.Fatalf("a retained subtree of %d rows was scanned: %+v", n, p.identityWork)
				}
			}
			if len(p.States) != n || len(p.Bound) != n || len(p.intKeys) != n || len(p.memos) != n+1 {
				t.Fatalf("the retained subtree lost identities: states %d, bounds %d, keys %d, memos %d",
					len(p.States), len(p.Bound), len(p.intKeys), len(p.memos))
			}
			for _, state := range p.States {
				if state.epoch != initial {
					t.Fatal("a skipped state was renewed by writing its epoch")
				}
			}
			for i, value := range private {
				if *value != i+1 {
					t.Fatalf("row %d lost its private state", i)
				}
			}
		})
	}
}

func TestIdentityStateKeepsItsGraceAndCancelsAnOldExpiry(t *testing.T) {
	p, canvas := identityPage()
	show := true
	var value *int
	view := func() {
		Column().Children(func() {
			if show {
				value = State[int]("draft")
			}
		})
	}
	paintIdentities(p, canvas, view)
	original := value
	*value = 17
	show = false
	paintIdentities(p, canvas, view)
	show = true
	paintIdentities(p, canvas, view)
	if value != original || *value != 17 {
		t.Fatal("a state absent for one paint was reclaimed")
	}
	show = false
	paintIdentities(p, canvas, view)
	paintIdentities(p, canvas, view)
	if len(p.States) != 1 {
		t.Fatal("a revived state was removed by its older pending expiry")
	}
	paintIdentities(p, canvas, view)
	if len(p.States) != 0 {
		t.Fatal("a state stayed past its original three-paint expiry boundary")
	}
	show = true
	paintIdentities(p, canvas, view)
	if value == original || *value != 0 {
		t.Fatal("a state recreated after expiry kept the retired value")
	}
}

func TestBoundIdentityMovesBetweenDeclarationOwners(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(strconv.FormatBool(reverse), func(t *testing.T) {
			p, canvas := identityPage()
			inFirst, value := true, false
			var id gfx.ID
			view := func() {
				Column().Children(func() {
					declare := func(name string, contains bool) {
						Part(name)
						MemoOn(contains, func() {
							if contains {
								id = Checkbox(&value, "Choice").N().ID
							} else {
								Text("Empty")
							}
						})
					}
					if reverse {
						declare("second", !inFirst)
						declare("first", inFirst)
					} else {
						declare("first", inFirst)
						declare("second", !inFirst)
					}
				})
			}
			paintIdentities(p, canvas, view)
			original := id
			for range 20 {
				paintIdentities(p, canvas, view)
			}
			inFirst = false
			paintIdentities(p, canvas, view)
			if id != original || len(p.Bound) != 1 {
				t.Fatalf("moving a bound value changed its identity or retained both owners: id %v -> %v, bindings %d",
					original, id, len(p.Bound))
			}
			for range 5 {
				paintIdentities(p, canvas, view)
			}
			if len(p.Bound) != 1 || len(p.names) != 1 {
				t.Fatal("the former owner's cleanup removed or duplicated the moved identity")
			}
		})
	}
}

func TestSharedBindingBeforeRetainedScopeHasDistinctIdentities(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(strconv.FormatBool(nested), func(t *testing.T) {
			p, canvas := identityPage()
			added, value := false, false
			var existing, newcomer gfx.ID
			calls := 0
			view := func() {
				Column().Children(func() {
					if added {
						newcomer = Checkbox(&value, "New").N().ID
					}
					holder := func() {
						Part("holder")
						Memo(func() {
							calls++
							existing = Checkbox(&value, "Existing").N().ID
						})
					}
					if nested {
						Part("parent")
						Memo(holder)
					} else {
						holder()
					}
				})
			}
			paintIdentities(p, canvas, view)
			paintIdentities(p, canvas, view)
			added = true
			paintIdentities(p, canvas, view)
			if existing == newcomer || calls != 2 || len(p.Bound) != 2 {
				t.Fatalf("a retained scope shared its identity with a new consumer: old %v, new %v, calls %d, bindings %d",
					existing, newcomer, calls, len(p.Bound))
			}
			paintIdentities(p, canvas, view)
			if calls != 2 || existing == newcomer {
				t.Fatal("a stable shared binding did not retain its distinct scopes")
			}
		})
	}
}

func TestUnmountedMemoReclaimsItsIdentityRecords(t *testing.T) {
	p, canvas := identityPage()
	show := true
	value := false
	view := func() {
		if show {
			Part("row")
			Memo(func() {
				State[int]("private")
				Checkbox(&value, "Choice")
			})
		}
	}
	paintIdentities(p, canvas, view)
	for range 20 {
		paintIdentities(p, canvas, view)
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.Bound) != 0 || len(p.States) != 1 || len(p.names) != 1 {
		t.Fatal("unmount did not revoke bindings while retaining the state/name grace")
	}
	paintIdentities(p, canvas, view)
	if len(p.memos) != 0 || len(p.States) != 1 {
		t.Fatal("memo expiry changed the private-state grace")
	}
	paintIdentities(p, canvas, view)
	if len(p.States) != 0 || len(p.names) != 0 {
		t.Fatal("an unmounted scope retained its identity records")
	}
}

func TestClosingPageReleasesOwnedAndPendingStates(t *testing.T) {
	p, canvas := identityPage()
	show := true
	view := func() {
		if show {
			Part("row")
			Memo(func() { State[int]("private") })
		}
	}
	paintIdentities(p, canvas, view)
	show = false
	paintIdentities(p, canvas, view)
	p.Close()
	p.Close()
	if len(p.States) != 0 || len(p.memos) != 0 {
		t.Fatal("closing a page retained deferred identity disposal")
	}
	live, liveCanvas := identityPage()
	value := false
	paintIdentities(live, liveCanvas, func() {
		State[int]("root")
		Part("live")
		Memo(func() {
			State[int]("nested")
			Checkbox(&value, "Choice")
		})
	})
	live.Close()
	if len(live.States) != 0 || len(live.Bound) != 0 || len(live.names) != 0 || len(live.memos) != 0 {
		t.Fatal("closing a page retained records from its last live declaration")
	}
}

func TestIdentityWorkBufferReusesLargeDeclarationsAndShrinks(t *testing.T) {
	p := &Page{epoch: 1}
	owners := make([]identityOwner, 10000)
	frame := func() {
		p.epoch++
		for i := range owners {
			p.beginIdentityOwner(&owners[i])
		}
		p.sweepIdentities()
	}
	frame()
	frame()
	if allocations := testing.AllocsPerRun(10, frame); allocations != 0 {
		t.Fatalf("a large stable declaration reallocates its work buffer: %v", allocations)
	}
	before := cap(p.identityDirty)
	p.epoch++
	p.beginIdentityOwner(&owners[0])
	p.sweepIdentities()
	if cap(p.identityDirty) >= before/2 {
		t.Fatal("a small declaration retained the large work-buffer capacity")
	}
}

func TestIdentitySlotsKeepTheirQuarantineAndRemainBounded(t *testing.T) {
	p, canvas := identityPage()
	values := make([]bool, 100)
	index := 0
	var id gfx.ID
	view := func() {
		KeyInt(index)
		id = Checkbox(&values[index], "Choice").N().ID
	}
	paintIdentities(p, canvas, view)
	original := id
	for index = 1; index < len(values); index++ {
		paintIdentities(p, canvas, view)
		if index <= slotQuarantine && id == original {
			t.Fatal("a replacement took the released identity before its quarantine ended")
		}
	}
	if p.tree.Len() > 200 || len(p.Bound) != 1 || len(p.intKeys) != 1 {
		t.Fatalf("identity turnover retained historical records: tree %d, bindings %d, keys %d",
			p.tree.Len(), len(p.Bound), len(p.intKeys))
	}
}

func BenchmarkRetainedIdentityRows(b *testing.B) {
	for _, n := range []int{10, 200, 1000, 10000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			p, canvas := identityPage()
			values := make([]bool, n)
			view := func() {
				Part("rows")
				Memo(func() {
					for i := range n {
						KeyInt(i)
						Memo(func() {
							State[int]("private")
							Checkbox(&values[i], "Done")
						})
					}
				})
			}
			for range 3 {
				paintIdentities(p, canvas, view)
			}
			b.ReportAllocs()
			for b.Loop() {
				paintIdentities(p, canvas, view)
			}
			b.ReportMetric(float64(p.identityWork.keys+p.identityWork.bounds+p.identityWork.names+p.identityWork.states),
				"identity-scans/frame")
			b.ReportMetric(float64(p.identityWork.memos), "memo-visits/frame")
		})
	}
}

func TestMixedPositionalCountsSurviveNestedGrowth(t *testing.T) {
	p, canvas := identityPage()
	for _, n := range []int{1, 300, 0, 300, 1} {
		paintIdentities(p, canvas, func() {
			Column().Children(func() {
				check := func(kind uint8, number int) {
					at, named := p.Name(kind)
					if named || at.Name != gfx.Index(int(kind)<<24|number) {
						t.Fatalf("kind %d number %d got %v", kind, number, at.Name)
					}
				}
				for i := range 300 {
					check(pkButton, i)
				}
				check(pkField, 0)
				for range n {
					Row().Children(func() { check(pkField, 0); check(pkButton, 0); check(pkField, 1) })
				}
				check(pkField, 1)
				check(pkButton, 300)
				got := p.Nodes[p.current()].GetCounts()
				if got[pkButton] != 301 || got[pkField] != 2 || got[pkContainer] != uint32(n) {
					t.Fatalf("mixed counts %v", got)
				}
			})
		})
	}
}

func TestGuardHistoryRotatesWithoutGrowingOnFirstRedraw(t *testing.T) {
	p := &Page{epoch: 1}
	p.ctx.f = &Frame{Surface: testCanvas()}
	id := gfx.Item(1)
	add := func(i int, label string) { p.Guard(Box{}, gfx.Item(i), label) }
	add(1, "first")
	s := p.record(id.Scope())
	if cap(s.prev) == 0 {
		t.Fatal("no history storage for the next paint")
	}
	p.epoch++
	add(1, "second")
	if len(s.prev) != 1 || s.prev[0] != "first" || s.labels[0] != "second" {
		t.Fatal("labels aliased across generations")
	}
	add(2, "extra")
	if s.prev[0] != "first" || s.labels[0] != "second" || s.labels[1] != "extra" || s.ids[1] != gfx.Item(2) {
		t.Fatal("growth corrupted the other generation")
	}
	p.epoch++
	add(1, "extra")
	add(2, "second")
	if s.prev[0] != "second" || s.prev[1] != "extra" || s.labels[0] != "extra" || s.labels[1] != "second" {
		t.Fatal("moved labels lost after rotation")
	}
}
