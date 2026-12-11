package base

import (
	"hash/maphash"
	"slices"

	"github.com/vivaui/viva/gfx"
)

// Each gives every item of a list a scope of its own, named by its key: a row
// is declared again when its item changes or when a tracked value it read
// changes, and it keeps its state, its focus and its identity when the list is
// reordered or other rows change. The rows are ordinary scopes: Memo, derived
// values and tracked values work in them as in any other.
//
//	ui.Each(m.hosts.Get(),
//		func(h *ui.Var[Host]) HostID { return h.Get().ID },
//		func(h *ui.Var[Host]) {
//			host := h.Get()
//			ui.Text(host.Name)
//		})
//
// items must be comparable. A row whose data is not passes a pointer the list
// holds, a *ui.Var[Row] as a rule: the pointer is compared by identity, and
// what changes behind it is tracked by the Var, so only the row that changed
// is declared again.
//
// row runs while the list is declared, and is not kept: a closure made in the
// declaration stays on the stack, so a steady paint of a list with an inline
// row allocates nothing.
//
// Declared directly in a scroll area, the rows far from view that have not
// changed keep their room without being laid out or painted, so a change to
// one row of a long list costs that row and the rows near the view, plus going
// over the items. Every row is still declared once, and whenever it changes,
// so its size is its own and what it registers (a shortcut, an Effect, a field)
// stays live. Lazy goes further and does not declare a row far from view at all.
//
// key is evaluated with reads of tracked values suspended: it may Get a value
// to take an ID from it without making the list's scope depend on it. Two items
// with the same key are a mistake and panic where the second one is met.
func Each[T comparable, K comparable](items []T, key func(T) K, row func(T)) {
	c := current()

	p := c.page
	if key == nil || row == nil {
		panic("ui: Each needs its key and row functions")
	}
	f := c.f
	at, _ := p.Name(pkEach)
	id := p.ID(at)
	entry := p.memos[id]
	if entry == nil {
		entry = &memoEntry{id: id, kind: scopeEach, page: p}
		p.memos[id] = entry
	} else if entry.kind != scopeEach {
		panic("ui: the same place was declared as an Each and as another kind of scope; give one of them a Key of its own")
	}
	p.retainMemo(entry)
	state, ok := entry.each.(*eachState[T, K])
	if !ok {
		if entry.each != nil {
			panic("ui: Each: the same Each was declared with another item or key type; give each kind of list a place or a Key of its own")
		}
		state = &eachState[T, K]{seed: maphash.MakeSeed()}
		entry.each = state
	}
	p.beginIdentityOwner(&entry.identityOwner)
	entry.reset()
	if entry.shortcuts != nil {
		entry.shortcuts.begin()
	}
	p.recording = append(p.recording, entry)
	f.memoDepth++
	area := f.listArea()
	b := f.Column()
	p.SetNode(b.i, at)
	node := b.i
	scope := p.resolve(node)
	s := p.record(scope)
	if s.keySub == 0 {
		s.keySub = p.tree.Sub(scope, p.keyName)
	}

	// rows is the list as the last reconciliation left it, and the table finds
	// its rows by key; next is the list as this one leaves it.
	previous := state.rows
	state.next = state.next[:0]
	state.inOrder = state.orderKeys(p, items, key)
	if !state.inOrder {
		state.beginPass(len(items))
	}
	recording, depth, suspended := len(p.recording), f.memoDepth, p.suspended
	finished := false
	defer func() {
		if finished {
			return
		}
		// A key function or a row that panics leaves the page as it was
		// recording it, and the list as the last reconciliation left it.
		p.recording = p.recording[:recording]
		f.memoDepth = depth
		p.suspended = suspended
		state.rows, state.next = previous, state.next[:0]
	}()
	if area != nil {
		state.declareLazy(p, f, area, items, key, row, node, scope, s)
		finished = true
		state.finishEach(p, f, entry, previous)
		return
	}
	for index, item := range items {
		p.suspended++
		k := state.keys[index]
		var r *memoEntry
		var hash uint64
		if state.inOrder {
			r = previous[index] // the row it had, in its place: no key to look up
		} else {
			hash = maphash.Comparable(state.seed, k)
			if state.claimed(hash, k) {
				panic("ui: Each: two items have the same key; key rows by something unique")
			}
			r = state.find(hash, k)
		}
		var cell *eachCell[T, K]
		same := false
		if r == nil {
			cell = &eachCell[T, K]{key: k, hash: hash, item: item, slot: s.keys.take(p.epoch), scope: scope}
			r = &memoEntry{id: p.ID(Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}), cell: cell, page: p}
			p.memos[r.id] = r
		} else {
			cell = r.cell.(*eachCell[T, K])
			same = cell.item == item
		}
		p.suspended--
		if !state.inOrder {
			state.claim(hash, r)
		}
		p.retainMemo(r)
		item := item
		at := Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}
		p.runScope(r, at, f, same, false, func() { row(item) })
		cell.item = item
		state.next = append(state.next, r)
	}
	finished = true
	state.finishEach(p, f, entry, previous)
}

// finishEach ends an Each's declaration: the rows that left the list were not
// kept, and the list of children retires them.
func (state *eachState[T, K]) finishEach(p *Page, f *Frame, entry *memoEntry, previous []*memoEntry) {
	entry.children.finish(p)
	entry.finishDeriveds()
	p.finishMemoShortcuts(entry)
	p.finishScopePopups(entry)
	p.recording = p.recording[:len(p.recording)-1]
	f.memoDepth--
	entry.epoch = p.epoch
	clear(previous)
	state.rows, state.next = state.next, previous[:0]
	if !state.inOrder {
		state.build() // the rows as they stand now; a list in order kept its table
	}
}

// listArea is the state of the scroll area, scrolling up and down only, the
// element being declared sits directly in, or nil: an Each there gives the rows
// far from view room without elements (declareLazy).
func (f *Frame) listArea() *ScrollState {
	parent := f.Parent
	if parent < 0 || int(parent) >= len(f.Nodes) {
		return nil
	}
	s := f.Exts[f.Nodes[parent].Ext].scrollState
	if s == nil || s.sideways {
		return nil
	}
	return s
}

// keySlotOf is the number, in a list's key scope keys, of the row that id is or
// is inside: the row's element is keys' place of that number, and what is in the
// row is named in the scope of that place.
func (p *Page) keySlotOf(id gfx.ID, keys gfx.Scope) (int32, bool) {
	if id.IsZero() || keys == 0 {
		return 0, false
	}
	if id.Scope() == keys {
		slot, ok := id.Name().Index()
		return int32(slot), ok
	}
	for scope := id.Scope(); scope != 0; {
		parent := p.tree.Parent(scope)
		if parent == keys {
			slot, ok := p.tree.ScopeName(scope).Index()
			return int32(slot), ok
		}
		scope = parent
	}
	return 0, false
}

// lazyRowHeight is the height a row never laid out is given: the theme's row,
// until the list has measured some.
const lazyRowHeight = 28

// declareLazy is Each in a scroll area: every item is reconciled, so each keeps
// its row, and the rows near the view (and one that holds the focus, the
// pointer or a press) are declared, between blank room of the others' heights.
//
// In a Lazy area no other row is declared, and a row never laid out is given
// the others' average height. In any other area every other row is declared
// too, unless it is settled away (Page.settledAway): far from view in the last
// paint and again, with its item and all it read unchanged and nothing it
// registers. A change to one row of a long list then costs that row, the rows
// near the view and going over the items, not laying out and painting every
// row again; the room the settled rows keep is the size their last layout
// gave them, so the list is laid out as if they were declared.
func (state *eachState[T, K]) declareLazy(p *Page, f *Frame, area *ScrollState, items []T, key func(T) K, row func(T), node int32, scope gfx.Scope, s *protoScope) {
	n := len(items)
	state.held = state.held[:0]
	// The rows that hold the pointer, a press or the focus, by their numbers
	// in the list's key scope: they are declared wherever they are, so the
	// runtime keeps what it follows.
	var heldSlots [3]int32
	heldCount := 0
	if f.Surface != nil {
		hovered, pressed, focused, _ := f.Surface.Interaction()
		for _, id := range [3]gfx.ID{hovered, pressed, focused} {
			if slot, ok := p.keySlotOf(id, s.keySub); ok {
				heldSlots[heldCount] = slot
				heldCount++
			}
		}
	}
	measured, total, placed := 0, float32(0), -1
	previous := state.rows
	for k, item := range items {
		key := state.keys[k]
		var r *memoEntry
		var hash uint64
		if state.inOrder {
			r = previous[k]
		} else {
			hash = maphash.Comparable(state.seed, key)
			if state.claimed(hash, key) {
				panic("ui: Each: two items have the same key; key rows by something unique")
			}
			r = state.find(hash, key)
		}
		if r == nil {
			cell := &eachCell[T, K]{key: key, hash: hash, item: item, slot: s.keys.take(p.epoch), scope: scope}
			r = &memoEntry{id: p.ID(Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}), cell: cell, page: p}
			p.memos[r.id] = r
		}
		if !state.inOrder {
			state.claim(hash, r)
		}
		p.retainMemo(r)
		cell := r.cell.(*eachCell[T, K])
		if cell.laid && r.painted {
			cell.height, cell.width, cell.measured = r.Rect.Height, r.Rect.Width, true // what its last layout gave it
			if placed < 0 && !r.offscreen {
				placed = k // a row the last layout placed, and painted
			}
		}
		cell.laid = false
		if cell.measured {
			measured++
			total += cell.height
		}
		for _, slot := range heldSlots[:heldCount] {
			if uint32(slot) == cell.slot {
				state.held = append(state.held, int32(k))
				break
			}
		}
		state.next = append(state.next, r)
	}
	guess := float32(lazyRowHeight)
	if measured > 0 {
		guess = total / float32(measured)
	}
	// Where each row starts in the list, and where the list starts in the
	// area's content: found from a row the last layout placed.
	starts := slices.Grow(state.starts[:0], n+1)[:n+1]
	var y float32
	for k, r := range state.next {
		starts[k] = y
		if cell := r.cell.(*eachCell[T, K]); cell.measured {
			y += cell.height
		} else {
			y += guess
		}
	}
	starts[n] = y
	state.starts = starts
	if placed >= 0 {
		state.top = state.next[placed].Rect.Y - area.contentTop - starts[placed]
	}
	viewport := area.Viewport
	if viewport <= 0 {
		viewport = f.bounds.Height
	}
	low := area.Offset - state.top - viewport
	high := area.Offset - state.top + 2*viewport
	first := sortSearch(n, func(k int) bool { return starts[k+1] > low })
	last := first + sortSearch(n-first, func(k int) bool { return starts[first+k] >= high })
	at := 0           // the first row not yet declared or given room
	var width float32 // the widest row in that room, which a settled row keeps
	room := func(k int) {
		if gap := starts[k] - starts[at]; gap > 0 || width > 0 {
			slot := f.Slot().Height(gap).Shrink(0)
			if width > 0 {
				slot.Width(width)
			}
		}
		width = 0
	}
	declare := func(k int) {
		room(k)
		r := state.next[k]
		cell := r.cell.(*eachCell[T, K])
		item := items[k]
		same := cell.item == item
		place := Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}
		p.runScope(r, place, f, same, false, func() { row(item) })
		cell.item, cell.laid = item, true
		at = k + 1
	}
	lazy := area.lazy
	held := state.held
	for k := 0; k < n; {
		for len(held) != 0 && int(held[0]) < k {
			held = held[1:] // declared already, in the rows near the view
		}
		switch {
		case k >= first && k < last:
			declare(k)
			k++
		case len(held) != 0 && int(held[0]) == k:
			declare(k)
			held = held[1:]
			k++
		case !lazy:
			r := state.next[k]
			cell := r.cell.(*eachCell[T, K])
			if !cell.measured || cell.item != items[k] || !p.settledAway(f, r) {
				declare(k)
				k++
				continue
			}
			// Settled away: it keeps its room, and stays as the last paint
			// left it, far from view with nothing to copy.
			width = max(width, cell.width)
			r.epoch = p.epoch
			if r.ownsState {
				p.holdsState()
			}
			k++
		default:
			// Not declared: it is not painted either, so it holds nothing to
			// copy when it is next declared.
			r := state.next[k]
			r.painted, r.offscreen = false, false
			r.cell.(*eachCell[T, K]).item = items[k]
			next := last
			if k >= last {
				next = n
			}
			if len(held) != 0 && int(held[0]) < next {
				next = int(held[0])
			}
			if k < first && next > first {
				next = first
			}
			for j := k + 1; j < next; j++ {
				q := state.next[j]
				q.painted, q.offscreen = false, false
				q.cell.(*eachCell[T, K]).item = items[j]
			}
			k = next
		}
	}
	room(n)
}

// eachState is what an Each keeps between paints: its rows in item order, and
// a table that finds a row by its key without boxing the key.
type eachState[T comparable, K comparable] struct {
	seed  maphash.Seed
	rows  []*memoEntry // in item order, as the last reconciliation left them
	next  []*memoEntry // the list being reconciled
	table []eachSlot   // open addressing over rows; a slot with row < 0 is empty
	pass  []eachSlot   // the same over next: the keys this reconciliation met
	// In a Lazy area: where each row starts in the list, the rows that hold the
	// focus, the pointer or a press, and where the list starts in the area's
	// content, as the last layout placed it.
	starts []float32
	held   []int32
	top    float32
	// keys are this reconciliation's keys, in item order; inOrder says they
	// are the keys of rows, in that order: the list kept its order, and no
	// table needs looking at or making again.
	keys    []K
	inOrder bool
}

// orderKeys takes the items' keys, and reports whether they are the rows' keys
// in the same order: the usual paint, where an item's content changed but no
// row came, went or moved. The keys are taken with reads of tracked values
// suspended, as key is documented to be.
func (state *eachState[T, K]) orderKeys(p *Page, items []T, key func(T) K) bool {
	state.keys = state.keys[:0]
	p.suspended++
	for _, item := range items {
		state.keys = append(state.keys, key(item))
	}
	p.suspended--
	if len(state.keys) != len(state.rows) {
		return false
	}
	for k, r := range state.rows {
		if r.cell.(*eachCell[T, K]).key != state.keys[k] {
			return false
		}
	}
	return true
}

type eachSlot struct {
	hash uint64
	row  int32
}

// eachCell is a row's key and the item it was last declared with.
type eachCell[T comparable, K comparable] struct {
	key   K
	hash  uint64
	item  T
	slot  uint32    // its number among the keys of the Each's scope
	scope gfx.Scope // that scope
	// In a scroll area: the row's size at its last layout, if it was ever laid
	// out (measured), and whether this paint declares it (laid), so the next
	// one takes its size from the layout.
	height, width float32
	measured      bool
	laid          bool
}

// release gives the row's number back when the row is retired.
func (cell *eachCell[T, K]) release(p *Page) {
	p.record(cell.scope).keys.give(cell.slot, p.epoch)
}

// eachRow is what a row's cell is to the scope machinery, which is not typed.
type eachRow interface {
	release(p *Page)
}

// slots sizes a table for n rows and empties it: at least half of it stays
// empty, so a probe ends quickly. A table that has grown far past what it
// holds is made again smaller.
func slots(table []eachSlot, n int) []eachSlot {
	size := 8
	for size < 2*n {
		size <<= 1
	}
	if cap(table) < size || cap(table) > 64 && n*8 < cap(table) {
		table = make([]eachSlot, size)
	} else {
		table = table[:cap(table)]
	}
	for i := range table {
		table[i].row = -1
	}
	return table
}

func (state *eachState[T, K]) put(table []eachSlot, rows []*memoEntry, hash uint64, row int) {
	mask := uint64(len(table) - 1)
	i := hash & mask
	for table[i].row >= 0 {
		i = (i + 1) & mask
	}
	table[i] = eachSlot{hash: hash, row: int32(row)}
}

// build makes the table for the rows as they now stand.
func (state *eachState[T, K]) build() {
	state.table = slots(state.table, len(state.rows))
	for row, r := range state.rows {
		state.put(state.table, state.rows, r.cell.(*eachCell[T, K]).hash, row)
	}
}

// beginPass empties the table of the keys this reconciliation has met.
func (state *eachState[T, K]) beginPass(n int) {
	state.pass = slots(state.pass, n)
}

// claimed reports whether an item with this key came earlier in this reconciliation.
func (state *eachState[T, K]) claimed(hash uint64, key K) bool {
	mask := uint64(len(state.pass) - 1)
	for i := hash & mask; ; i = (i + 1) & mask {
		slot := &state.pass[i]
		if slot.row < 0 {
			return false
		}
		if slot.hash == hash && state.next[slot.row].cell.(*eachCell[T, K]).key == key {
			return true
		}
	}
}

func (state *eachState[T, K]) claim(hash uint64, r *memoEntry) {
	state.put(state.pass, state.next, hash, len(state.next))
}

// find returns the row of the list as it was whose key is key, or nil.
func (state *eachState[T, K]) find(hash uint64, key K) *memoEntry {
	if len(state.table) == 0 {
		return nil
	}
	mask := uint64(len(state.table) - 1)
	for i := hash & mask; ; i = (i + 1) & mask {
		slot := &state.table[i]
		if slot.row < 0 {
			return nil
		}
		if slot.hash == hash {
			if r := state.rows[slot.row]; r.cell.(*eachCell[T, K]).key == key {
				return r
			}
		}
	}
}
