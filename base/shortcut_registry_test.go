package base

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

func shortcutRegistryPage() (*Page, *shortcutRegistry) {
	p := &Page{window: true}
	p.shortcutOwner()
	return p, p.shortcuts
}

func registryShortcut(id int) shortcutEntry {
	return shortcutEntry{ID: gfx.Item(id), key: gfx.KeyF4}
}

func registryOrder(r *shortcutRegistry, s *shortcutScope) []gfx.ID {
	var ids []gfx.ID
	var visit func(*shortcutScope)
	visit = func(scope *shortcutScope) {
		for at := scope.first; at != 0; at = r.nodes[at-1].next {
			n := &r.nodes[at-1]
			if n.child != nil {
				visit(n.child)
			} else {
				ids = append(ids, n.entry.ID)
			}
		}
	}
	visit(s)
	return ids
}

func TestShortcutScopeKeepsUnchangedRegistrationsInPlace(t *testing.T) {
	p, r := shortcutRegistryPage()
	scope := shortcutScope{registry: r}
	entry := registryShortcut(1)
	r.root.begin()
	scope.begin()
	scope.register(entry)
	scope.finish()
	r.root.keep(&scope)
	p.finishShortcuts()
	at, storage := r.byID[entry.ID], &r.nodes[0]

	p.resetShortcutWork()
	r.root.begin()
	scope.begin()
	scope.register(entry)
	scope.finish()
	r.root.keep(&scope)
	p.finishShortcuts()
	if at != r.byID[entry.ID] || storage != &r.nodes[0] {
		t.Fatal("an unchanged shortcut replaced its identity or storage")
	}
	want := shortcutWork{declared: 1, visited: 2}
	if r.work != want {
		t.Fatalf("unchanged declaration work = %+v, want %+v", r.work, want)
	}
}

func TestShortcutScopeReordersAndUnregistersImmediately(t *testing.T) {
	p, r := shortcutRegistryPage()
	scopes := [3]shortcutScope{}
	for i := range scopes {
		scopes[i].registry = r
	}
	declare := func(order ...int) {
		t.Helper()
		p.resetShortcutWork()
		r.root.begin()
		for _, i := range order {
			scope := &scopes[i]
			scope.begin()
			scope.register(registryShortcut(i + 1))
			scope.finish()
			r.root.keep(scope)
		}
		p.finishShortcuts()
	}
	winner := func(want int) {
		t.Helper()
		result, handled := p.deliverShortcut(keymap.Chord{Key: gfx.KeyF4}, gfx.ID{})
		if !handled || result.Activate != gfx.Item(want) {
			t.Fatalf("winner = %+v, %v; want %d", result, handled, want)
		}
	}

	declare(0, 1, 2)
	winner(1)
	snapshot := p.GetShortcuts()
	declare(2, 0, 1)
	winner(3)
	want := []gfx.ID{gfx.Item(3), gfx.Item(1), gfx.Item(2)}
	if got := registryOrder(r, &r.root); !reflect.DeepEqual(got, want) {
		t.Fatalf("reordered registrations = %v, want %v", got, want)
	}
	for i, entry := range p.GetShortcuts() {
		if entry.ID != want[i] {
			t.Fatalf("registration snapshot is not in declaration order: %v", p.GetShortcuts())
		}
	}
	if snapshot[0].ID != gfx.Item(1) {
		t.Fatal("reordering changed a previously inspected snapshot")
	}
	declare(0, 1)
	winner(1)
	if _, ok := r.byID[gfx.Item(3)]; ok || scopes[2].count != 0 || scopes[2].node != 0 {
		t.Fatal("the removed scope still owns a live shortcut")
	}
	declare(1)
	winner(2)
	declare()
	if r.root.count != 0 || r.active != 0 || r.nodes != nil || r.byID != nil {
		t.Fatalf("the last unmount retained registrations or storage: %+v", r)
	}
	declare(2, 0)
	winner(3)
}

func TestShortcutScopeUnloadsNestedRegistrations(t *testing.T) {
	p, r := shortcutRegistryPage()
	parent, child := shortcutScope{registry: r}, shortcutScope{registry: r}
	r.root.begin()
	parent.begin()
	parent.register(registryShortcut(1))
	child.begin()
	child.register(registryShortcut(2))
	child.finish()
	parent.keep(&child)
	parent.register(registryShortcut(3))
	parent.finish()
	r.root.keep(&parent)
	p.finishShortcuts()
	if r.root.count != 3 || parent.count != 3 || child.count != 1 {
		t.Fatalf("nested counts = %d, %d, %d", r.root.count, parent.count, child.count)
	}

	r.root.begin()
	p.finishShortcuts()
	if parent.count != 0 || child.count != 0 || parent.node != 0 || child.node != 0 || len(r.byID) != 0 {
		t.Fatal("unloading a parent retained its descendants' registrations")
	}
}

func TestShortcutScopeUpdatesOnlyItsOwnEntry(t *testing.T) {
	p, r := shortcutRegistryPage()
	entry := registryShortcut(1)
	r.root.begin()
	r.root.register(entry)
	p.finishShortcuts()
	before := r.byID[entry.ID]
	entry.key, entry.own = gfx.KeyF3, gfx.Item(2)
	p.resetShortcutWork()
	r.root.begin()
	r.root.register(entry)
	p.finishShortcuts()
	if r.byID[entry.ID] != before || r.work.updated != 1 || r.work.linked != 0 {
		t.Fatalf("entry update replaced or reordered its registration: %+v", r.work)
	}
	if _, handled := p.deliverShortcut(keymap.Chord{Key: gfx.KeyF4}, gfx.ID{}); handled {
		t.Fatal("the old chord remained registered")
	}
	if result, handled := p.deliverShortcut(keymap.Chord{Key: gfx.KeyF3}, gfx.ID{}); !handled || result.Activate != entry.ID {
		t.Fatalf("the new chord was not registered: %+v, %v", result, handled)
	}
}

func TestShortcutScopeWorkDoesNotScaleWithSkippedRows(t *testing.T) {
	for _, n := range []int{10, 1000, 10000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			p, r := shortcutRegistryPage()
			rows, changed := shortcutScope{registry: r}, shortcutScope{registry: r}
			r.root.begin()
			rows.begin()
			for i := range n {
				rows.register(registryShortcut(i + 1))
			}
			rows.finish()
			r.root.keep(&rows)
			changed.begin()
			changed.register(registryShortcut(n + 1))
			changed.finish()
			r.root.keep(&changed)
			p.finishShortcuts()

			p.resetShortcutWork()
			r.root.begin()
			r.root.keep(&rows)
			changed.begin()
			changed.register(registryShortcut(n + 1))
			changed.finish()
			r.root.keep(&changed)
			p.finishShortcuts()
			want := shortcutWork{declared: 1, visited: 3}
			if r.work != want {
				t.Fatalf("work with %d skipped rows = %+v, want %+v", n, r.work, want)
			}
			if r.root.count != n+1 {
				t.Fatalf("kept %d registrations, want %d", r.root.count, n+1)
			}
		})
	}
}

func TestShortcutRegistryCompactsAfterLargeUnmount(t *testing.T) {
	p, r := shortcutRegistryPage()
	scopes := make([]shortcutScope, 1000)
	r.root.begin()
	for i := range scopes {
		scope := &scopes[i]
		scope.registry = r
		scope.register(registryShortcut(i + 1))
		scope.finish()
		r.root.keep(scope)
	}
	p.finishShortcuts()
	r.root.begin()
	for i := 990; i < len(scopes); i++ {
		r.root.keep(&scopes[i])
	}
	p.finishShortcuts()
	if len(r.nodes) != 20 || r.active != 20 || len(r.byID) != 10 || r.root.count != 10 {
		t.Fatalf("a shrunken registry retained its peak storage: slots %d, active %d, entries %d, count %d",
			len(r.nodes), r.active, len(r.byID), r.root.count)
	}
	for i := 990; i < len(scopes); i++ {
		scope := &scopes[i]
		scope.begin()
		scope.register(registryShortcut(i + 1))
		scope.finish()
	}
	result, handled := p.deliverShortcut(keymap.Chord{Key: gfx.KeyF4}, gfx.ID{})
	if !handled || result.Activate != gfx.Item(991) {
		t.Fatalf("compaction changed the routing order: %+v, %v", result, handled)
	}
}

func TestClosingAPageUnregistersOnlyItsShortcuts(t *testing.T) {
	p, r := shortcutRegistryPage()
	other, otherRegistry := shortcutRegistryPage()
	for _, registry := range []*shortcutRegistry{r, otherRegistry} {
		registry.root.register(registryShortcut(1))
		registry.root.finish()
	}
	p.Close()
	p.Close()
	if _, handled := p.matchShortcut(gfx.KeyEvent{Key: gfx.KeyF4}); handled {
		t.Fatal("the closed page kept its shortcut")
	}
	if _, handled := other.matchShortcut(gfx.KeyEvent{Key: gfx.KeyF4}); !handled {
		t.Fatal("closing one page unregistered another page's shortcut")
	}
}

func BenchmarkShortcutScopeOneRow(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			p, r := shortcutRegistryPage()
			rows, changed := shortcutScope{registry: r}, shortcutScope{registry: r}
			for i := range n {
				rows.register(registryShortcut(i + 1))
			}
			rows.finish()
			r.root.keep(&rows)
			changed.register(registryShortcut(n + 1))
			changed.finish()
			r.root.keep(&changed)
			p.finishShortcuts()
			b.ReportAllocs()
			for b.Loop() {
				p.resetShortcutWork()
				r.root.begin()
				r.root.keep(&rows)
				changed.begin()
				changed.register(registryShortcut(n + 1))
				changed.finish()
				r.root.keep(&changed)
				p.finishShortcuts()
			}
			b.ReportMetric(float64(r.work.declared), "registrations/frame")
			b.ReportMetric(float64(r.work.visited), "visits/frame")
			b.ReportMetric(float64(r.work.scanned), "scans/frame")
		})
	}
}

// A scope that finishes while it is still the innermost one recorded (an Each
// finishes its rows before it leaves the list it records in, and an overlay's
// contents before the overlay's root) is kept in the scope that encloses it,
// not in itself.
func TestShortcutScopeKeptInTheScopeThatEnclosesIt(t *testing.T) {
	p, r := shortcutRegistryPage()
	outer, each, row := &memoEntry{}, &memoEntry{}, &memoEntry{}
	p.recording = []*memoEntry{outer, each, row}
	row.shortcuts = &shortcutScope{registry: r}
	row.shortcuts.begin()
	row.shortcuts.register(registryShortcut(1))
	row.shortcuts.finish()
	p.recording = p.recording[:2]
	p.finishMemoShortcuts(row) // the row has left: the Each holds it
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.finishMemoShortcuts(each) // the Each has not: the scope before it holds it
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("finishing a scope that is still the innermost one recorded did not return")
	}
	if each.shortcuts.node == 0 || r.nodes[each.shortcuts.node-1].parent != outer.shortcuts {
		t.Fatal("the Each's shortcuts were not kept in the scope that encloses it")
	}
	if want := []gfx.ID{gfx.Item(1)}; !reflect.DeepEqual(registryOrder(r, outer.shortcuts), want) {
		t.Fatalf("order = %v, want %v", registryOrder(r, outer.shortcuts), want)
	}
	if r.root.count != 0 || outer.shortcuts.count != 1 || each.shortcuts.count != 1 {
		t.Fatalf("counts = %d, %d, %d, want 0, 1, 1", r.root.count, outer.shortcuts.count, each.shortcuts.count)
	}
}

// A kept paint links a registration its scope does not hold after the ones it
// does, so that it routes, and says that the paint has to declare the page:
// where it belongs is where the scope that holds it is declared.
func TestShortcutKeptPaintFlagsARegistrationItCannotPlace(t *testing.T) {
	p, r := shortcutRegistryPage()
	held, fresh := shortcutScope{registry: r}, shortcutScope{registry: r}
	r.root.begin()
	held.begin()
	held.register(registryShortcut(1))
	held.finish()
	r.root.keep(&held)
	r.root.keep(&fresh) // it holds none: the root does not hold it
	p.finishShortcuts()

	p.advanceShortcuts()
	held.begin()
	held.register(registryShortcut(1))
	held.finish()
	r.root.keep(&held)
	if r.unplaced {
		t.Fatal("a registration the root already holds was flagged as unplaced")
	}
	fresh.begin()
	fresh.register(registryShortcut(2))
	fresh.finish()
	r.root.keep(&fresh)
	if !r.unplaced {
		t.Fatal("a registration the root does not hold was placed without a flag")
	}
	if want := []gfx.ID{gfx.Item(1), gfx.Item(2)}; !reflect.DeepEqual(registryOrder(r, &r.root), want) {
		t.Fatalf("order = %v, want %v", registryOrder(r, &r.root), want)
	}
}
