package base

import "runtime"

// A Var is a value the engine tracks: a scope that reads one is declared again
// when it changes, and a scope that reads none is not. The zero Var is usable,
// so it sits in the model as a plain field:
//
//	type model struct {
//		query    ui.Var[string]
//		selected ui.Var[HostID]
//	}
//
// Get and Set run on the window thread only: anywhere else they panic and name
// the call. A goroutine that computes a value delivers it to the window (see
// Post) and the delivered function, which runs on the window thread, sets the
// Var. A Var that no declaration has read yet belongs to no page: a Set on it
// is not checked for the thread and asks no window to paint. The first
// declaration that reads it binds it to that page, and from then on a Set off
// the window thread panics.
//
// Use a Var through its address: the scopes that read it hold a pointer to its
// core, which a copy of the Var would not share.
type Var[T any] struct {
	core  varCore
	value T
}

// currentPage is the page whose declaration is open on this thread: what a
// tracked value is bound to when it is first read in a declaration. It is set
// for the declaration only, and is the one piece of state outside a page that
// the engine keeps (see Page.paintOnce).
var currentPage *Page

// varCore is what a tracked value shares with the readers that depend on it.
type varCore struct {
	version uint64
	readers []varReader
	page    *Page
}

// varDep is one reader's subscription to a tracked value: where in the value's
// list of readers the reader is, so that it can leave in constant time.
type varDep struct {
	core  *varCore
	index int32
}

// varReader is a scope or a derived value that reads tracked values.
type varReader interface {
	// read records that the reader read core.
	read(core *varCore)
	// unread drops the reader's subscription to core.
	unread(core *varCore)
	// moved tells the reader that its subscription to core is at index now.
	moved(core *varCore, index int)
	// varChanged tells the reader that a value it read has changed.
	varChanged()
}

// unsubscribe removes reader from core's readers. The reader that takes its
// place is told where it is, so the list needs no order.
func (core *varCore) unsubscribe(reader varReader, index int) {
	last := len(core.readers) - 1
	if index < 0 || index > last || core.readers[index] != reader {
		return
	}
	core.readers[index] = core.readers[last]
	core.readers[last] = nil
	core.readers = core.readers[:last]
	if index != last {
		core.readers[index].moved(core, index)
	}
}

// changed is called when a value has changed: the readers that declared while
// it was the old one are declared again.
func (core *varCore) changed() {
	core.version++
	for _, reader := range core.readers {
		reader.varChanged()
	}
}

// Get returns the value and records that the scope being declared read it.
// Reading a Var outside a declaration, in an event handler or a delivered
// function, records nothing.
func (v *Var[T]) Get() T {
	p := v.core.page
	if p == nil {
		p = currentPage
	}
	if p != nil {
		p.readVar(&v.core, "Var.Get", 2)
	}
	return v.value
}

// Ptr returns the address of the value, which does not move: what a control
// bound to the value's address takes, and what a pointer method of the value is
// called on. A write through it is not a tracked read: a control bound to it
// reports its own changes, and a scope that has to see a write reads the Var.
func (v *Var[T]) Ptr() *T { return &v.value }

// Set replaces the value. Every scope that read the Var is declared again in
// the next paint, and the window is asked to paint.
func (v *Var[T]) Set(value T) {
	v.core.owner().requireWindowThread("Var.Set", 2)
	v.value = value
	v.core.touch()
}

// Update changes the value in place, for a value that is large or holds
// pointers. It is Set for what fn leaves behind.
func (v *Var[T]) Update(fn func(*T)) {
	v.core.owner().requireWindowThread("Var.Update", 2)
	fn(&v.value)
	v.core.touch()
}

// owner is the page the value belongs to: the one that read it, else the one
// whose declaration is open. It binds a value first written in a declaration.
func (core *varCore) owner() *Page {
	if core.page == nil {
		core.page = currentPage
	}
	return core.page
}

// touch tells the readers of a value that it changed, and the window that it
// has to paint again.
func (core *varCore) touch() {
	core.changed()
	if p := core.owner(); p != nil && p.invalidator != nil && !p.repaintFollows() {
		p.invalidator.Invalidate()
	}
}

// repaintFollows reports whether the page is being declared or painted for a
// click: the pass a handler changes the application in, after which the runtime
// repaints anyway. Asking for a frame there would paint the page once more.
func (p *Page) repaintFollows() bool {
	f := p.View.Frame
	return p.drawing != 0 && f != nil && f.Surface != nil && f.Surface.DeliveringClick()
}

// readVar records that the scope being declared, or the derived value being
// computed, read core.
func (p *Page) readVar(core *varCore, what string, skip int) {
	if core.page == nil {
		core.page = p
	} else if core.page != p {
		if !core.page.closed {
			panic("ui: a Var was read by two pages: a tracked value belongs to one window; give each page its own")
		}
		core.page = p
	}
	if !p.declaring {
		p.requireWindowThread(what, skip+1)
	}
	p.tracked = true
	if p.suspended != 0 && p.reader == nil {
		// A key is not tracked. A derived value computed for one keeps what it
		// reads: it is computed again when that changes.
		return
	}
	p.readerOf().read(core)
}

// readerOf is what a read of a tracked value is recorded on: the derived value
// being computed, else the scope being declared, else the scope being painted,
// else the page's root scope.
func (p *Page) readerOf() varReader {
	if p.reader != nil {
		return p.reader
	}
	if n := len(p.recording); n != 0 {
		return p.recording[n-1]
	}
	if p.paintingMemo != nil {
		// A scope's painter reads what the scope shows: the scope is declared
		// again when it changes.
		return p.paintingMemo
	}
	return &p.rootScope
}

// requireWindowThread panics unless the call runs on the thread that paints
// the page. A page that has not painted yet has none: nothing is checked.
func (p *Page) requireWindowThread(what string, skip int) {
	if p == nil || p.thread == 0 || p.threadOf == nil || p.drawing != 0 {
		return
	}
	if p.threadOf() != p.thread {
		_, file, line, _ := runtime.Caller(skip)
		panic("ui: " + what + " called off the window thread (" + file + ":" + itoa(line) + "): a tracked value is read and written on the thread that paints the page; deliver the new value to the window and set it there")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// A Computed is a value derived from tracked values, with an equality gate: the
// scopes that read it are declared again only when its result changes. It is
// for what many scopes share but few of them change with: the selected row
// among the rows of a list, a search hit. Derived declares one.
//
//	sel := ui.Derived(func() bool { return m.selected.Get() == host.ID })
//	ui.Row().Selected(sel.Get())
//
// It is named by its place among the derived values its scope declares, as a
// State is among the states of its scope: give each its own scope when one of
// them comes and goes.
type Computed[T comparable] struct {
	slot  *derivedCore
	value T
	set   bool
	fn    func() T
}

type derivedCore struct {
	core      varCore // what the readers of the derived value subscribe to
	deps      []varDep
	owner     *Page
	derived   any // the *Computed[T] the slot holds; nil until a declaration fills it
	fn        func()
	stale     bool
	computing bool
}

// Derived declares a value computed from tracked values. Its scope keeps it
// while it is not declared; it is computed again when one of the values it
// read changes.
func Derived[T comparable](fn func() T) *Computed[T] {
	c := current()

	p := c.page
	if fn == nil {
		panic("ui: Derived needs its function")
	}
	scope, ok := p.readerOf().(*memoEntry)
	if !ok || scope == &p.rootScope {
		panic("ui: Derived is declared in a page's view; a derived value belongs to a scope, which Memo and Each declare")
	}
	index := int(scope.derivedCount)
	scope.derivedCount++
	if scope.routes == nil {
		scope.routes = &routeScope{}
	}
	for len(scope.routes.deriveds) <= index {
		scope.routes.deriveds = append(scope.routes.deriveds, &derivedCore{owner: p})
	}
	slot := scope.routes.deriveds[index]
	d, ok := slot.derived.(*Computed[T])
	if !ok {
		if slot.derived != nil {
			panic("ui: the same Derived was declared with a different value type; give each kind of value a place or a Key of its own")
		}
		d = &Computed[T]{slot: slot}
		slot.derived = d
		slot.fn = d.evaluate
	}
	d.fn = fn
	slot.stale = true // it reads what this declaration's function reads
	return d
}

// Get returns the value, computed again first when one of the values it read
// has changed, and records that the scope being declared read it.
func (d *Computed[T]) Get() T {
	if d.slot.computing {
		panic("ui: a Derived reads itself, directly or through another")
	}
	if d.slot.stale {
		if p := d.slot.owner; !p.declaring {
			// The function runs before the read is checked, so it is checked first.
			p.requireWindowThread("Derived.Get", 2)
		}
		d.slot.recompute()
	}
	d.slot.owner.readVar(&d.slot.core, "Derived.Get", 2)
	return d.value
}

func (d *Computed[T]) evaluate() {
	value := d.fn()
	if !d.set || value != d.value {
		d.value, d.set = value, true
		d.slot.core.changed()
	}
}

// recompute reads the tracked values the function reads again and keeps the
// result when it is the one it had: the readers of an unchanged result are not
// declared again.
func (core *derivedCore) recompute() {
	if core.computing {
		panic("ui: a Derived reads itself, directly or through another")
	}
	p := core.owner
	core.stale = false
	core.dropDeps()
	previous := p.reader
	p.reader = core
	core.computing = true
	finished := false
	defer func() {
		core.computing = false
		p.reader = previous
		if !finished {
			// The function panicked: what it read before that is not what it
			// reads, and its result is not one to use. It runs again first.
			core.stale = true
			p.staleDeriveds = append(p.staleDeriveds, core)
		}
	}()
	core.fn()
	finished = true
}

func (core *derivedCore) read(dep *varCore) {
	for i := range core.deps {
		if core.deps[i].core == dep {
			return
		}
	}
	core.deps = append(core.deps, varDep{core: dep, index: int32(len(dep.readers))})
	dep.readers = append(dep.readers, core)
}

func (core *derivedCore) unread(dep *varCore) {
	for i := range core.deps {
		if core.deps[i].core == dep {
			dep.unsubscribe(core, int(core.deps[i].index))
			core.deps = append(core.deps[:i], core.deps[i+1:]...)
			return
		}
	}
}

func (core *derivedCore) moved(dep *varCore, index int) {
	for i := range core.deps {
		if core.deps[i].core == dep {
			core.deps[i].index = int32(index)
			return
		}
	}
}

func (core *derivedCore) varChanged() {
	if core.stale {
		// It waits for the next refresh already. Every path that declares a
		// Derived resets its scope first, which unsubscribes the slot and
		// makes it not stale: a slot that is stale here is in the list.
		return
	}
	core.stale = true
	core.owner.staleDeriveds = append(core.owner.staleDeriveds, core)
}

func (core *derivedCore) dropDeps() {
	for _, dep := range core.deps {
		dep.core.unsubscribe(core, int(dep.index))
	}
	clear(core.deps)
	core.deps = core.deps[:0]
}

// finishDeriveds ends a scope's declaration: the derived values it declared no
// more are dropped, with what they read.
func (entry *memoEntry) finishDeriveds() {
	if entry.routes == nil || len(entry.routes.deriveds) <= int(entry.derivedCount) {
		return
	}
	for _, slot := range entry.routes.deriveds[entry.derivedCount:] {
		// What read a derived value this scope no longer declares keeps a
		// subscription to one nothing computes: it is given back.
		for len(slot.core.readers) != 0 {
			slot.core.readers[len(slot.core.readers)-1].unread(&slot.core)
		}
		slot.dropDeps()
		slot.stale, slot.fn = false, nil
	}
	clear(entry.routes.deriveds[entry.derivedCount:])
	entry.routes.deriveds = entry.routes.deriveds[:entry.derivedCount]
}

// refreshDeriveds computes the derived values a tracked value changed since
// the last paint, before any scope is asked whether it has to declare again:
// a scope that is not declared reads none of them, and has to know whether
// what it read has changed.
func (p *Page) refreshDeriveds() {
	for len(p.staleDeriveds) != 0 {
		core := p.staleDeriveds[len(p.staleDeriveds)-1]
		p.staleDeriveds = p.staleDeriveds[:len(p.staleDeriveds)-1]
		if core.stale && core.fn != nil {
			core.recompute()
		}
	}
}
