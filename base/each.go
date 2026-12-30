package base

import (
	"hash/maphash"
	"slices"
	"unsafe"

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
	state, ok := entry.cell.(*eachState[T, K])
	if !ok {
		if entry.cell != nil {
			panic("ui: Each: the same Each was declared with another item or key type; give each kind of list a place or a Key of its own")
		}
		state = &eachState[T, K]{seed: maphash.MakeSeed()}
		entry.cell = state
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
		clear(state.next)
		state.rows, state.next = previous, state.next[:0]
		state.validKeys, state.lazy = false, false
	}()
	state.inOrder = state.orderKeys(p, items, key)
	if !state.inOrder {
		state.build()
		state.pass = slots(state.pass, len(items))
	}
	reuse := state.inOrder && state.scrolled && area != nil && state.lazy == area.lazy
	if !reuse {
		state.indexed = false
		clear(state.quiet)
		state.quiet = state.quiet[:0]
		if area == nil || area.lazy || len(items) < cap(state.gaps.items)/4 {
			state.gaps = gapIndex[T, K]{}
		} else {
			state.gaps.reset()
		}
	}
	state.scrolled = area != nil
	state.lazy = area != nil && area.lazy
	if !reuse {
		state.next = slices.Grow(state.next, len(items))
	}
	// One memo box per row is certain. Node storage depends on the
	// contents, so size it after observing the declaration, never from
	// the backing length of a lazy or settled list.
	if len(previous) == 0 && (area == nil || !area.lazy) {
		p.memoBoxes = slices.Grow(p.memoBoxes, len(items))
	}
	if area != nil {
		if reuse {
			// The same keys in the same order keep the entire child list.
			entry.children.next = nil
		}
		state.declareLazy(p, f, area, items, row, node, scope, s, reuse)
		finished = true
		state.finishEach(p, f, entry, previous, reuse)
		return
	}
	sample := eagerSample(len(items), len(previous) == 0)
	for index, item := range items {
		p.suspended++
		r := state.match(index)
		if r == nil {
			r = state.newRow(p, node, scope, s, index)
		}
		cell := r.cell.(*eachCell[T, K])
		same := cell.item == item
		p.suspended--
		p.retainMemo(r)
		item := item
		at := Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}
		p.runScope(r, at, f, same, false, func() { row(item) })
		cell.item = item
		state.next = append(state.next, r)
		if index+1 == sample || index == 1 && sample > 2 {
			p.reserveRows(f, node, index+1, len(items))
		}
	}
	finished = true
	state.finishEach(p, f, entry, previous, false)
}

// Size a new eager list after its first pair of rows, then refine
// the estimate once a quarter of the list has been declared. Neither
// pass invokes a row callback for sizing.
func eagerSample(n int, initial bool) int {
	if !initial {
		return 0
	}
	return (n + 3) / 4
}

func (p *Page) reserveRows(f *Frame, parent int32, built, total int) {
	used := len(f.Nodes) - int(parent) - 1
	perRow := used / built
	if built == 2 {
		// One container is certain. Budget a child only if both rows
		// actually declared content. A large header cannot multiply its
		// size by the length of the list.
		first := &f.Nodes[parent+1]
		perRow = 1
		if first.First >= 0 && first.Next >= 0 && f.Nodes[first.Next].First >= 0 {
			perRow++
		}
	}
	more := (total - built) * perRow
	f.Nodes = slices.Grow(f.Nodes, more)
	// Each scope names its container by node index. Keep the matching
	// identity array in step, even for a row with anonymous leaves.
	p.Nodes = slices.Grow(p.Nodes, more)
}

// A lazy row is assigned its stable slot only when first declared.
// The dense key slice still validates duplicates outside the viewport.
func (state *eachState[T, K]) newRow(p *Page, node int32, scope gfx.Scope, s *protoScope, k int) *memoEntry {
	key := state.keys[k]
	cell := &eachCell[T, K]{key: key, hash: maphash.Comparable(state.seed, key), slot: s.keys.take(p.epoch), scope: scope}
	r := &memoEntry{id: p.ID(Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}), cell: cell, page: p}
	p.memos[r.id] = r
	return r
}

// finishEach ends an Each's declaration: the rows that left the list were not
// kept, and the list of children retires them.
func (state *eachState[T, K]) finishEach(p *Page, f *Frame, entry *memoEntry, previous []*memoEntry, reuse bool) {
	entry.children.finish(p)
	entry.finishDeriveds()
	p.finishMemoShortcuts(entry)
	p.finishScopePopups(entry)
	p.recording = p.recording[:len(p.recording)-1]
	f.memoDepth--
	entry.epoch = p.epoch
	state.validKeys = true
	if reuse {
		return
	}
	clear(previous)
	state.rows, state.next = state.next, previous[:0]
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
func (state *eachState[T, K]) declareLazy(p *Page, f *Frame, area *ScrollState, items []T, row func(T), node int32, scope gfx.Scope, s *protoScope, reuse bool) {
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
	rows := state.rows
	resize := !reuse
	var quiet []*eachCell[T, K]
	if reuse && !area.lazy {
		if f.Surface == nil || p.ctx.freshMemos || p.checkingMemos() || f.inTextSelectionArea() {
			clear(state.quiet)
			state.gaps.reset()
		} else {
			env := rowEnvironment{f.bounds, p.themeEpoch, f.Surface.PixelScale(), f.Surface.FontGeneration()}
			if state.env != env {
				state.indexed = false
				clear(state.quiet)
				state.gaps.reset()
				state.env = env
			}
			state.quiet = slices.Grow(state.quiet[:0], n)[:n]
			quiet = state.quiet
			state.gaps.prepare(n)
		}
	}
	observe := func(k int, r *memoEntry, cell *eachCell[T, K]) {
		if cell.laid && r.painted {
			if !cell.measured || cell.height != r.Rect.Height {
				resize = true
			}
			cell.height, cell.width, cell.measured = r.Rect.Height, r.Rect.Width, true // what its last layout gave it
			if (placed < 0 || k < placed) && !r.offscreen {
				placed = k // a row the last layout placed, and painted
			}
		}
		cell.laid = false
		if !reuse && cell.measured {
			measured++
			total += cell.height
		}

		for _, slot := range heldSlots[:heldCount] {
			if uint32(slot) == cell.slot {
				state.held = append(state.held, int32(k))
				break
			}
		}
	}
	if reuse {
		// The parent and order are stable. Renew ownership and capture the
		// last layout without relinking the child list or copying row pointers.
		// Only active rows can have a new measurement or ownership
		// record. A newly held slot may name any row, even a quiet one.
		sparse := area.lazy || quiet != nil && state.indexed && heldCount == 0
		count := len(rows)
		if sparse {
			count = len(state.live)
		}
		for i := range count {
			k := i
			if sparse {
				k = state.live[i]
			}
			if quiet != nil && quiet[k] != nil {
				// This leaf has no identity records to renew. Only an
				// interaction in this list needs its slot before layout.
				if heldCount != 0 {
					observe(k, rows[k], quiet[k])
				}
				continue
			}
			r := rows[k]
			r.visited = p.epoch
			if r.scrollScope() != nil {
				p.retainScrollAncestors()
			}
			observe(k, r, r.cell.(*eachCell[T, K]))
		}
		if area.lazy {
			slices.Sort(state.held)
		}
	} else {
		state.live = state.live[:0]
		for k := range items {
			r := state.match(k)
			if r == nil && !area.lazy {
				r = state.newRow(p, node, scope, s, k)
			}
			if r != nil {
				p.retainMemo(r)
				if area.lazy {
					state.live = append(state.live, k)
				}
				observe(k, r, r.cell.(*eachCell[T, K]))
			}
			state.next = append(state.next, r)
		}
		rows = state.next
	}
	if !area.lazy {
		state.live = state.live[:0]
		state.indexed = false
	}
	starts := state.starts
	if resize {
		// Sum in list order, independent of the order rows were scrolled into view.
		if reuse {
			for _, r := range rows {
				if r != nil {
					if cell := r.cell.(*eachCell[T, K]); cell.measured {
						measured++
						total += cell.height
					}
				}
			}
		}
		guess := float32(lazyRowHeight)
		if measured > 0 {
			guess = total / float32(measured)
		}
		// Where each row starts in the list, and where the list starts in the
		// area's content: found from a row the last layout placed.
		starts = slices.Grow(state.starts[:0], n+1)[:n+1]
		var y float32
		for k, r := range rows {
			starts[k] = y
			if r != nil && r.cell.(*eachCell[T, K]).measured {
				y += r.cell.(*eachCell[T, K]).height
			} else {
				y += guess
			}
		}
		starts[n] = y
		state.starts = starts
	}
	if placed >= 0 {
		state.top = rows[placed].Rect.Y - area.contentTop - starts[placed]
	}
	viewport := area.Viewport
	if viewport <= 0 {
		viewport = f.bounds.Height
	}
	low := area.Offset - state.top - viewport - area.contentInset.Top
	high := area.Offset - state.top + 2*viewport + area.contentInset.Bottom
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
	sample := eagerSample(n, !area.lazy && len(state.rows) == 0)
	declare := func(k int) {
		room(k)
		r := rows[k]
		if r == nil {
			r = state.newRow(p, node, scope, s, k)
			rows[k] = r
			state.live = append(state.live, k)
			p.retainMemo(r)
		}
		// A formerly quiet row can acquire identities again.
		r.visited = p.epoch
		cell := r.cell.(*eachCell[T, K])
		if quiet != nil && quiet[k] != nil && len(r.deps) == 0 {
			state.gaps.remove(k)
		}
		item := items[k]
		same := cell.item == item
		place := Place{Node: node, scope: s.keySub, Name: gfx.Index(int(cell.slot))}
		p.runScope(r, place, f, same, false, func() { row(item) })
		cell.item, cell.laid = item, true
		if quiet != nil {
			state.live = append(state.live, k)
			quiet[k] = nil
			// A callback may change font metrics within this declaration.
			if state.env.fonts != f.Surface.FontGeneration() || state.env.scale != f.Surface.PixelScale() {
				clear(quiet)
				state.gaps.reset()
				quiet = nil
			}
		}
		at = k + 1
		if at == sample || at == 2 && sample > 2 {
			p.reserveRows(f, node, at, n)
		}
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
			if quiet != nil {
				// Check a whole gap in item order. Stop before a callback:
				// it can change data or invalidate font measurements.
				end := n
				if k < first {
					end = first
				}
				if len(held) > 0 {
					end = min(end, int(held[0]))
				}
				start := k
				for k < end {
					// A complete block of unsubscribed rows can be compared
					// without chasing a pointer to every row. A mismatch
					// resumes the ordered scan before any callback runs.
					if k%gapRows == 0 && k+gapRows <= end && len(state.gaps.blocks) != 0 {
						block := state.gaps.blocks[k/gapRows]
						// Fixed arrays preserve Go equality (including strings,
						// interfaces and NaNs) and let the compiler compare
						// machine words in bulk for integer and pointer items.
						if block.ready == gapRows && *(*[gapRows]T)(items[k:]) == *(*[gapRows]T)(state.gaps.items[k:]) {
							width = max(width, block.width)
							k += gapRows
							continue
						}
					}
					cell := quiet[k]
					if cell == nil || cell.changed || cell.item != items[k] {
						break
					}
					// Keep the same NaN propagation as max for invalid layouts.
					if !(cell.width <= width) {
						width = max(width, cell.width)
					}
					k++
				}
				if k != start {
					continue
				}
			}
			r := rows[k]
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
			if quiet != nil && !r.ownsState && r.touched == 0 && r.children.first == nil &&
				r.nameCount()+len(r.Bound)+len(r.States) == 0 {
				// Direct subscriptions stay live. Once settledAway has
				// checked dirtiness, a write wakes this cell in the gap
				// scan even if it comes from an earlier row this frame.
				cell.changed = false
				if quiet[k] == nil && len(r.deps) == 0 {
					state.gaps.add(k, cell.item, cell.width, quiet)
				}
				quiet[k] = cell
			} else if quiet != nil {
				state.live = append(state.live, k)
			}
			if r.ownsState {
				p.holdsState()
			}
			k++
		default:
			// A lazy gap needs no access to individual rows.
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
			k = next
		}
	}
	room(n)
	state.indexed = quiet != nil
	if lazy {
		// A row left behind cannot replay its old paint. Its key and state
		// remain live, but the old item may own a large, now obsolete value.
		for _, k := range state.live {
			r := rows[k]
			cell := r.cell.(*eachCell[T, K])
			if !cell.laid {
				r.painted, r.offscreen = false, false
				var zero T
				cell.item = zero
			}
		}
	}
}

type rowEnvironment struct {
	bounds Rect
	theme  uint32
	scale  float32
	fonts  uint32
}

// eachIndex exposes the same set of unsettled rows to replay as to layout.
// The index is usable only after a successful declaration. A panic may
// leave live partially updated, and lazy rows keep their own lifetimes.
type eachIndex interface {
	replayRows() (rows []*memoEntry, live []int, indexed bool)
}

func (state *eachState[T, K]) replayRows() ([]*memoEntry, []int, bool) {
	return state.rows, state.live, state.indexed && state.validKeys && !state.lazy
}

// eachState is what an Each keeps between paints: its rows in item order, and
// a table that finds a row by its key without boxing the key.
type eachState[T comparable, K comparable] struct {
	seed  maphash.Seed
	rows  []*memoEntry // in item order, nil for a lazy row never yet shown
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
	keys               []K
	inOrder, validKeys bool
	// live indexes the rows that have been declared at least once in a
	// Lazy area. In a regular scroll area it indexes just non-quiet
	// rows when indexed is true, rebuilt in declaration order each time.
	scrolled, lazy bool
	live           []int
	indexed        bool
	// A settled leaf owns no identities, state, routes or children.
	// A direct tracked read stays subscribed and wakes the cell on write.
	quiet []*eachCell[T, K]
	gaps  gapIndex[T, K]
	env   rowEnvironment
}

// Keep the dense item snapshot bounded to small values. Large records,
// subscribed leaves and incomplete blocks use the per-cell comparison.
// Indexes never survive a change of order or measurement environment.
const gapRows = 64

type gapBlock struct {
	ready int
	width float32
}
type gapIndex[T, K comparable] struct {
	items  []T
	blocks []gapBlock
}

func (g *gapIndex[T, K]) reset() {
	clear(g.items)
	clear(g.blocks)
	g.items = g.items[:0]
	g.blocks = g.blocks[:0]
}

func (g *gapIndex[T, K]) prepare(n int) {
	var zero T
	if unsafe.Sizeof(zero) > 2*unsafe.Sizeof(uintptr(0)) || n < gapRows || len(g.items) == n {
		return
	}
	g.items = slices.Grow(g.items[:0], n)[:n]
	blocks := (n + gapRows - 1) / gapRows
	g.blocks = slices.Grow(g.blocks[:0], blocks)[:blocks]
}

func (g *gapIndex[T, K]) remove(k int) {
	if len(g.blocks) == 0 {
		return
	}
	g.blocks[k/gapRows].ready--
	var zero T
	g.items[k] = zero
}

func (g *gapIndex[T, K]) add(k int, item T, w float32, cells []*eachCell[T, K]) {
	if len(g.blocks) == 0 {
		return
	}
	g.items[k] = item
	block := &g.blocks[k/gapRows]
	block.ready++
	if block.ready == gapRows {
		first := k / gapRows * gapRows
		for i, c := range cells[first : first+gapRows] {
			if first+i != k {
				w = max(w, c.width)
			}
		}
		block.width = w
	}
}

// orderKeys takes the items' keys, and reports whether they are the rows' keys
// in the same order: the usual paint, where an item's content changed but no
// row came, went or moved. The keys are taken with reads of tracked values
// suspended, as key is documented to be.
func (state *eachState[T, K]) orderKeys(p *Page, items []T, key func(T) K) bool {
	inOrder := state.validKeys && len(items) == len(state.keys)
	if len(items) < len(state.keys) {
		clear(state.keys[len(items):])
	}
	keys := slices.Grow(state.keys[:0], len(items))[:len(items)]
	state.keys = keys
	p.suspended++
	// Compare the stable prefix without rewriting keys. On the first
	// mismatch record that key and collect the tail without calling the
	// key function twice for any item.
	k := 0
	if inOrder {
		for k < len(items) {
			next := key(items[k])
			if keys[k] != next {
				inOrder = false
				keys[k] = next
				k++
				break
			}
			k++
		}
	}
	for ; k < len(items); k++ {
		keys[k] = key(items[k])
	}
	p.suspended--
	return inOrder
}

// The low hash bits select the initial bucket. A short tag from the
// high bits filters candidates. The full key always decides equality.
type eachSlot struct {
	tag uint32
	row int32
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
	changed       bool // a tracked input changed while the row was settled
}

func (cell *eachCell[T, K]) wake() { cell.changed = true }

// release gives the row's number back when the row is retired.
func (cell *eachCell[T, K]) release(p *Page) {
	p.record(cell.scope).keys.give(cell.slot, p.epoch)
}

// eachRow is what a row's cell is to the scope machinery, which is not typed.
type eachRow interface {
	wake()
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

func (state *eachState[T, K]) put(table []eachSlot, hash uint64, row int) {
	mask := uint64(len(table) - 1)
	i := hash & mask
	for table[i].row >= 0 {
		i = (i + 1) & mask
	}
	table[i] = eachSlot{tag: uint32(hash >> 32), row: int32(row)}
}

// build makes the table for the rows as they now stand.
func (state *eachState[T, K]) build() {
	// Only materialized rows have an identity to carry across a reorder.
	if state.lazy {
		state.table = slots(state.table, len(state.live))
		for _, i := range state.live {
			state.put(state.table, state.rows[i].cell.(*eachCell[T, K]).hash, i)
		}
		return
	}
	state.table = slots(state.table, len(state.rows))
	for i, r := range state.rows {
		if r != nil {
			state.put(state.table, r.cell.(*eachCell[T, K]).hash, i)
		}
	}
}

// match checks a key once per item, including lazy rows with no memo.
// An unchanged key order already passed the uniqueness check.
func (state *eachState[T, K]) match(index int) *memoEntry {
	if state.inOrder {
		return state.rows[index]
	}
	key := state.keys[index]
	hash := maphash.Comparable(state.seed, key)
	mask := uint64(len(state.pass) - 1)
	for i := hash & mask; ; i = (i + 1) & mask {
		slot := &state.pass[i]
		if slot.row < 0 {
			*slot = eachSlot{tag: uint32(hash >> 32), row: int32(index)}
			return state.find(hash, key)
		}
		if slot.tag == uint32(hash>>32) && state.keys[slot.row] == key {
			panic("ui: Each: two items have the same key; key rows by something unique")
		}
	}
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
		if slot.tag == uint32(hash>>32) {
			if r := state.rows[slot.row]; r.cell.(*eachCell[T, K]).key == key {
				return r
			}
		}
	}
}
