package base

import "github.com/vivaui/viva/gfx"

// A declaration scope owns its shortcuts and the positions of its child scopes.
// Re-running one scope reconciles only that scope's list; a skipped scope keeps
// its registrations without copying them into a per-paint routing table.
type shortcutScope struct {
	registry          *shortcutRegistry
	node              uint32
	first, last, next uint32
	count             int
	// begun says a declaration walked the scope from its first shortcut, and
	// begunAt is the paint that began it: one that panicked leaves the scope
	// begun, and the next paint does not walk it.
	begun   bool
	begunAt uint32
}

type shortcutNode struct {
	entry      shortcutEntry
	child      *shortcutScope
	parent     *shortcutScope
	prev, next uint32
	epoch      uint32 // the paint that last registered it
}

type shortcutWork struct {
	declared, visited, updated, linked, removed, scanned int
}

// Slots, rather than pointers into a growing slice, keep registration identities
// stable without allocating an object for each shortcut.
type shortcutRegistry struct {
	root   shortcutScope
	nodes  []shortcutNode
	byID   map[gfx.ID]uint32
	free   uint32
	active int
	epoch  uint32 // the paint being declared
	// kept says the paint declares no shortcut of the page's own: a scope it
	// does not begin is visited where it is, and nothing is retired.
	kept bool
	// unplaced says a kept paint linked a registration its scope did not
	// hold, at a place the paint cannot know: it has to declare the page.
	unplaced bool
	// hasActions says an Action has registered a shortcut on this page: only
	// then can one shortcut take another's.
	hasActions bool
	// pageWide is where checkShortcutConflicts keeps the page-wide
	// registrations of a paint, in the order the page's shortcuts are walked.
	pageWide []shortcutEntry
	work     shortcutWork
}

func (r *shortcutRegistry) take() uint32 {
	r.active++
	if r.free != 0 {
		at := r.free
		r.free = r.nodes[at-1].next
		r.nodes[at-1] = shortcutNode{}
		return at
	}
	r.nodes = append(r.nodes, shortcutNode{})
	return uint32(len(r.nodes))
}

func (s *shortcutScope) begin() { s.next, s.begun, s.begunAt = s.first, true, s.registry.epoch }

// walking reports whether the scope is being declared in the paint the
// registry is in: what lies from its next shortcut on is on its way out.
func (s *shortcutScope) walking() bool { return s.begun && s.begunAt == s.registry.epoch }

func (s *shortcutScope) adjust(delta int) {
	for s != nil {
		s.count += delta
		if s.node == 0 {
			break
		}
		s = s.registry.nodes[s.node-1].parent
	}
}

func (r *shortcutRegistry) weight(at uint32) int {
	if child := r.nodes[at-1].child; child != nil {
		return child.count
	}
	return 1
}

func (r *shortcutRegistry) unlink(at uint32) {
	n := &r.nodes[at-1]
	parent := n.parent
	if parent == nil {
		return
	}
	if n.prev != 0 {
		r.nodes[n.prev-1].next = n.next
	} else {
		parent.first = n.next
	}
	if n.next != 0 {
		r.nodes[n.next-1].prev = n.prev
	} else {
		parent.last = n.prev
	}
	if parent.next == at {
		parent.next = n.next
	}
	parent.adjust(-r.weight(at))
	n.parent, n.prev, n.next = nil, 0, 0
}

// use leaves an unchanged registration alone, or moves it before the next
// unvisited item in this declaration. Reordering does not renumber other scopes.
func (s *shortcutScope) use(at uint32) {
	r := s.registry
	r.work.visited++
	if r.kept && !s.walking() {
		if r.nodes[at-1].parent == s {
			// A scope this paint does not declare is kept as it is: its place
			// in the order its parent declared is part of what it is.
			r.nodes[at-1].epoch = r.epoch
			return
		}
		// A registration this scope does not hold yet, in a scope that is not
		// declaring: where it belongs is where the scope that holds it is
		// declared, which this paint does not declare. It is linked after the
		// ones the scope holds, so that it routes, and the paint is given up
		// for one that declares the whole page and puts it in its place.
		r.unplaced = true
	}
	if s.next == at && r.nodes[at-1].parent == s {
		s.next = r.nodes[at-1].next
		return
	}
	r.unlink(at)
	n := &r.nodes[at-1]
	n.parent, n.next = s, s.next
	if s.next != 0 {
		n.prev = r.nodes[s.next-1].prev
		r.nodes[s.next-1].prev = at
	} else {
		n.prev, s.last = s.last, at
	}
	if n.prev != 0 {
		r.nodes[n.prev-1].next = at
	} else {
		s.first = at
	}
	s.adjust(r.weight(at))
	r.work.linked++
}

func (s *shortcutScope) register(entry shortcutEntry) {
	r := s.registry
	r.work.declared++
	if entry.action {
		r.hasActions = true
	}
	at, ok := s.next, false
	if at != 0 {
		n := &r.nodes[at-1]
		ok = n.child == nil && n.entry.ID == entry.ID
	}
	// The usual declaration order already names the next registration.
	if !ok {
		at, ok = r.byID[entry.ID]
	}
	if !ok {
		at = r.take()
		if r.byID == nil {
			r.byID = make(map[gfx.ID]uint32)
		}
		r.byID[entry.ID] = at
	}
	if r.nodes[at-1].entry != entry {
		r.nodes[at-1].entry = entry
		r.work.updated++
	}
	r.nodes[at-1].epoch = r.epoch
	s.use(at)
}

func (s *shortcutScope) keep(child *shortcutScope) {
	if child.count == 0 {
		return
	}
	r := s.registry
	if child.node == 0 {
		child.node = r.take()
		r.nodes[child.node-1].child = child
	}
	s.use(child.node)
}

func (r *shortcutRegistry) remove(at uint32) {
	r.unlink(at)
	n := r.nodes[at-1]
	if n.child != nil {
		child := n.child
		child.next = child.first
		child.finish()
		child.node = 0
	} else {
		delete(r.byID, n.entry.ID)
	}
	r.nodes[at-1] = shortcutNode{next: r.free}
	r.free = at
	r.active--
	r.work.removed++
}

func (s *shortcutScope) finish() {
	r := s.registry
	for s.next != 0 {
		r.remove(s.next)
	}
	s.begun = false
}

func (r *shortcutRegistry) appendEntries(scope *shortcutScope, entries []shortcutEntry) []shortcutEntry {
	for at := scope.first; at != 0; at = r.nodes[at-1].next {
		n := &r.nodes[at-1]
		if n.child != nil {
			entries = r.appendEntries(n.child, entries)
		} else {
			entries = append(entries, n.entry)
		}
	}
	return entries
}

// Compact only after a substantial unmount, not after an ordinary declaration.
// Scope and control identities stay unchanged while their storage is reclaimed.
func (r *shortcutRegistry) trim() {
	if r.active == 0 {
		r.nodes, r.byID, r.free, r.pageWide = nil, nil, 0, nil
		return
	}
	if len(r.nodes) <= 128 || r.active > len(r.nodes)/4 {
		return
	}
	remap := make([]uint32, len(r.nodes))
	nodes := make([]shortcutNode, 0, r.active)
	byID := make(map[gfx.ID]uint32, r.root.count)
	for i, node := range r.nodes {
		r.work.scanned++
		if node.parent == nil {
			continue
		}
		nodes = append(nodes, node)
		remap[i] = uint32(len(nodes))
	}
	move := func(at uint32) uint32 {
		if at == 0 {
			return 0
		}
		return remap[at-1]
	}
	for i := range nodes {
		n := &nodes[i]
		n.prev, n.next = move(n.prev), move(n.next)
		if child := n.child; child != nil {
			child.node = uint32(i + 1)
			child.first, child.last, child.next = move(child.first), move(child.last), move(child.next)
		} else {
			byID[n.entry.ID] = uint32(i + 1)
		}
	}
	root := &r.root
	root.first, root.last, root.next = move(root.first), move(root.last), move(root.next)
	r.nodes, r.byID, r.free = nodes, byID, 0
}

func (p *Page) shortcutOwner() *shortcutScope { return p.shortcutOwnerOf(p.recording) }

// shortcutOwnerOf is the scope that owns the shortcuts declared while
// recording holds: the innermost of them, or the page's root. A scope that is
// declaring while it has none is walked from its first shortcut, as one that
// has shortcuts is: it is begun when it is made, which is before anything is
// linked into it. Begun later, the walk would start again at what a child
// scope declared before it and retire it when the scope ends. A scope a kept
// frame keeps is not declaring, and is not begun: it holds what it held, and
// what it does not hold is a place the paint cannot know.
func (p *Page) shortcutOwnerOf(recording []*memoEntry) *shortcutScope {
	if p.shortcuts == nil {
		p.shortcuts = &shortcutRegistry{epoch: p.epoch}
		p.shortcuts.root.registry = p.shortcuts
	}
	owner := &p.shortcuts.root
	for _, memo := range recording {
		if memo.shortcuts == nil {
			memo.shortcuts = &shortcutScope{registry: p.shortcuts}
			memo.shortcuts.begin()
		}
		owner = memo.shortcuts
	}
	return owner
}

// keepMemoShortcuts keeps the shortcuts of entry in the scope that encloses
// it: the innermost scope recording a declaration other than entry, or the
// page's root. A scope that is still the innermost one recorded is kept in
// the one before it: its own declaration has not been left yet (an Each
// finishes its rows before it leaves the list it is recording in, and an
// overlay's contents finish before the overlay's root does).
func (p *Page) keepMemoShortcuts(entry *memoEntry) {
	if entry.shortcuts == nil || entry.shortcuts.count == 0 {
		return
	}
	recording := p.recording
	if n := len(recording); n != 0 && recording[n-1] == entry {
		recording = recording[:n-1]
	}
	p.shortcutOwnerOf(recording).keep(entry.shortcuts)
}

func (p *Page) finishMemoShortcuts(entry *memoEntry) {
	s := entry.shortcuts
	if s == nil {
		return
	}
	s.finish()
	if s.count == 0 && s.node != 0 {
		s.registry.remove(s.node)
	}
	p.keepMemoShortcuts(entry)
}

// advanceShortcuts begins a paint that declares no shortcut of the page's own:
// the registry's epoch moves on, nothing it holds is retired, and the scopes
// the paint keeps or declares again stay in the order they were declared in.
func (p *Page) advanceShortcuts() {
	if p.shortcuts != nil {
		p.shortcuts.epoch, p.shortcuts.kept, p.shortcuts.unplaced = p.epoch, true, false
	}
}

func (p *Page) beginShortcuts() {
	if p.shortcuts != nil {
		p.shortcuts.epoch, p.shortcuts.kept, p.shortcuts.unplaced = p.epoch, false, false
		p.shortcuts.root.begin()
	}
}

func (p *Page) finishShortcuts() {
	if p.shortcuts != nil {
		p.shortcuts.root.finish()
		p.shortcuts.trim()
	}
}

func (p *Page) resetShortcutWork() {
	if p.shortcuts != nil {
		p.shortcuts.work = shortcutWork{}
	}
}

func (p *Page) closeShortcuts() {
	if p.shortcuts != nil {
		p.shortcuts.root.begin()
		p.shortcuts.root.finish()
		p.shortcuts.trim()
	}
}
