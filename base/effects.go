package base

import (
	"context"
	"sync"

	"github.com/vivaui/viva/window"
)

// EffectState is one page's asynchronous work, keyed by a value: a load that
// belongs to the current directory, a request that belongs to a host. Create it
// once, with the rest of the model, and declare it in the page:
//
//	var load = ui.NewEffect[LoadResult, string](func(ctx context.Context) (LoadResult, error) {
//		return fetch(ctx)
//	})
//
//	func (m *model) page() {
//		ui.Effect(m.load, m.dir)
//		if result, err, ok := m.load.Take(); ok {
//			m.apply(result, err)
//		}
//	}
//
// The work runs once for a key. A different key cancels the work and starts the
// new one; a page that stops declaring the effect, or a window that closes,
// cancels it too. A result that arrives after its key changed, after the effect
// disappeared or after the window closed is dropped. The run function must
// return when ctx is done; the framework does not kill goroutines or poll.
//
// By default the new run starts at once, without waiting for the cancelled run
// to return, so a run that is slow to notice ctx can overlap the one after it.
// Sequential makes the next run wait for the previous one to return, for work
// that must not overlap.
//
// The run function must not touch a Box or frame: it runs off the paint.
// Its result is read in the page with Take, on the UI thread, after the effect
// was declared; a page drawn into a canvas of the application's own without
// PageConfig.Invalidator keeps the result for the next paint but cannot wake the
// window by itself.
type EffectState[T any, K comparable] struct {
	run func(context.Context, K) (T, error)

	mu         sync.Mutex
	owner      *Page // the page the effect belongs to
	key        K
	keySet     bool
	running    bool
	sequential bool // start the next run only after the previous returned
	inflight   bool // Sequential: a run's goroutine has not returned
	pending    bool // Sequential: a run waits for the one in flight
	listed     bool // in the page's effects
	slot       int
	runID      uint64
	cancelFn   context.CancelFunc
	result     T
	err        error
	has        bool
	epoch      uint32 // the paint that last declared it
	invalidate window.Invalidator
	version    uint64
	owners     map[*identityOwner]*effectOwner[K]
}

// NewEffect makes the state of one effect whose run function does not need its
// key. T is what the work returns and K is what names a run, such as a directory
// or a host ID. NewEffectKeyed gives the run function that key instead; both make
// the same state.
func NewEffect[T any, K comparable](run func(context.Context) (T, error)) *EffectState[T, K] {
	if run == nil {
		panic("ui: NewEffect needs its run function")
	}
	return &EffectState[T, K]{run: func(ctx context.Context, _ K) (T, error) {
		return run(ctx)
	}}
}

// NewEffectKeyed makes the state of one effect whose run function receives the
// key it was started for, so work reads the directory or host that triggered it
// instead of one the model kept. T is what the work returns and K is what names a
// run. NewEffect makes the same state with a run function that takes only the
// context.
func NewEffectKeyed[T any, K comparable](run func(context.Context, K) (T, error)) *EffectState[T, K] {
	if run == nil {
		panic("ui: NewEffectKeyed needs its run function")
	}
	return &EffectState[T, K]{run: run}
}

// Sequential makes the state wait for a run to return before it starts the next
// one: a new key cancels the run in flight, whose result is dropped, but the new
// run starts only after the old run function returned. Keys declared in the
// meantime collapse into the latest, which is the one that starts. The default is
// to start the new run at once, so two runs can overlap. Call it once, before the
// effect is declared in a page; it returns the state for chaining after the
// constructor.
func (s *EffectState[T, K]) Sequential() *EffectState[T, K] {
	s.mu.Lock()
	s.sequential = true
	s.mu.Unlock()
	return s
}

// Cancel stops the run in flight and forgets the state's key and result, as a
// user-facing Cancel button needs: the page cancels on its own when the effect
// disappears or its window closes, but an application's own control has to reach
// the same path. A later declaration starts the work again. The page still owns
// the effect while it is declared, so Cancel is for stopping work the user asked
// to stop, not for taking an effect away from the page.
func (s *EffectState[T, K]) Cancel() { s.cancel() }

// Effect declares state's work for key in the page. The same key does not
// start it again; a different key cancels the run and starts a new one. By
// default the new run starts before the cancelled one returned, so the two can
// overlap; a state that called Sequential starts it after the previous one
// returned. A state whose work finished and whose key did not change keeps its
// result for Take. A Memo retains its ownership without restarting the work.
func Effect[T any, K comparable](state *EffectState[T, K], key K) {
	c := current()

	if c == nil || c.page == nil || c.f == nil {
		panic("ui: Effect is for a page")
	}
	if state == nil {
		panic("ui: Effect needs its state")
	}
	state.use(key)
}

// Take returns the result a run finished with, once, and clears it. It is read
// on the UI thread, after the effect was declared in the page.
func (s *EffectState[T, K]) Take() (T, error, bool) {
	s.mu.Lock()
	if !s.has {
		s.mu.Unlock()
		var zero T
		return zero, nil, false
	}
	result, err := s.result, s.err
	var zero T
	s.result, s.err, s.has = zero, nil, false
	s.version++
	invalidate := s.invalidate
	s.mu.Unlock()
	if invalidate != nil {
		invalidate.Invalidate()
	}
	return result, err, true
}

func (s *EffectState[T, K]) use(key K) {
	c := current()

	p := c.page
	if p.effectContext == nil {
		p.effectContext, p.effectCancel = context.WithCancel(context.Background())
	}
	s.mu.Lock()
	if p.effectContext.Err() != nil {
		s.mu.Unlock()
		return
	}
	if s.owner != nil && s.owner != p {
		s.mu.Unlock()
		panic("ui: an EffectState belongs to one page; create one for each page that declares it")
	}
	if s.owner == nil {
		s.owner = p
	}
	if s.epoch == p.epoch && s.keySet && s.key != key {
		s.mu.Unlock()
		panic("ui: an Effect was declared twice in one paint with different keys")
	}
	if s.epoch != p.epoch {
		s.epoch = p.epoch
		if !s.listed {
			s.listed = true
			s.slot = len(p.effects)
			p.effects = append(p.effects, s)
		}
	}
	s.declareOwnerLocked(p, key)
	if s.sequential && s.inflight {
		if s.keySet && s.key == key {
			s.mu.Unlock()
			return
		}
		s.cancelLocked()
		s.queueLocked(p, key)
		s.mu.Unlock()
		return
	}
	if s.running {
		if s.keySet && s.key == key {
			s.mu.Unlock()
			return
		}
		s.cancelLocked()
	} else if s.keySet && s.key == key {
		s.mu.Unlock()
		return
	} else if s.cancelFn != nil {
		// The run before this one returned, and its context still belongs to the
		// key it ran for: replacing the key releases it, as cancelLocked does
		// for a run in flight.
		s.cancelLocked()
	}
	id, ctx, run, started := s.beginLocked(p, key)
	s.mu.Unlock()
	go func() {
		result, err := run(ctx, started)
		s.finish(id, result, err)
	}()
}

// queueLocked records key as the run to start when the run in flight returns.
func (s *EffectState[T, K]) queueLocked(p *Page, key K) {
	s.key, s.keySet = key, true
	var zero T
	s.result, s.err, s.has = zero, nil, false
	s.invalidate = p.invalidator
	s.pending = true
}

// beginLocked records a run of key and returns what its goroutine needs; the
// caller starts it after unlocking.
func (s *EffectState[T, K]) beginLocked(p *Page, key K) (uint64, context.Context, func(context.Context, K) (T, error), K) {
	s.key, s.keySet = key, true
	var zero T
	s.result, s.err, s.has = zero, nil, false
	s.invalidate = p.invalidator
	ctx, cancel := context.WithCancel(p.effectContext)
	s.cancelFn = cancel
	s.running = true
	if s.sequential {
		s.inflight = true
	}
	s.runID++
	return s.runID, ctx, s.run, key
}

func (s *EffectState[T, K]) finish(ID uint64, result T, err error) {
	s.mu.Lock()
	if s.sequential {
		s.inflight = false
	}
	if s.runID != ID {
		// A cancelled run returned: its result is dropped. Sequential starts
		// the run that queued behind it now, after this goroutine's run returned.
		if s.sequential && s.pending {
			s.pending = false
			next, ctx, run, key := s.beginLocked(s.owner, s.key)
			s.mu.Unlock()
			go func() {
				result, err := run(ctx, key)
				s.finish(next, result, err)
			}()
			return
		}
		s.mu.Unlock()
		return
	}
	s.running = false
	// The key still owns its context after the run returns. Replacement,
	// unmount or page close releases that context, not loss of the handle.
	s.result, s.err, s.has = result, err, true
	s.version++
	invalidate := s.invalidate
	s.mu.Unlock()
	if invalidate != nil {
		invalidate.Invalidate()
	}
}

// cancel stops the run and forgets its key and result: the effect disappeared,
// or its window closed. A later declaration starts it again.
func (s *EffectState[T, K]) cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, group := range s.owners {
		group.life.owner, group.life.state = nil, nil
	}
	s.owners = nil
	s.removeLocked()
}

func (s *EffectState[T, K]) removeLocked() {
	s.cancelLocked()
	s.keySet = false
	if s.listed {
		s.owner.removeEffect(s, s.slot)
		s.listed = false
	}
	s.has = false
	s.pending = false
	s.invalidate = nil
	var zero T
	s.result, s.err = zero, nil
}

// cancelLocked cancels the work in flight; its result, if it still comes, finds
// another runID and is dropped. A Sequential run's goroutine is still waited for
// by finish.
func (s *EffectState[T, K]) cancelLocked() {
	if s.cancelFn != nil {
		s.cancelFn()
		s.cancelFn = nil
	}
	s.running = false
	s.runID++
}

// effectState is an EffectState without its value and key types, so the page can
// cancel the ones it no longer declares.
type effectState interface {
	cancel()
	setSlot(int)
	keep(*Page, *effectOwnerLife)
	unchanged(*Page, *effectOwnerLife) bool
	drop(*Page, *effectOwnerLife)
}

func (s *EffectState[T, K]) setSlot(slot int) {
	s.mu.Lock()
	s.slot = slot
	s.mu.Unlock()
}

func (p *Page) removeEffect(state effectState, slot int) {
	last := len(p.effects) - 1
	if slot < 0 || slot > last || p.effects[slot] != state {
		panic("ui: Effect lost its page registration")
	}
	if slot != last {
		moved := p.effects[last]
		p.effects[slot] = moved
		moved.setSlot(slot)
	}
	p.effects[last] = nil
	p.effects = trimFlexCapacity(p.effects[:last])
}

// Close ends the page's effects. Config's OnClosed calls it for a page that
// paints a window; a page the application draws itself calls it when the page
// goes away. It is safe to call more than once, and a closed page declares no
// new work.
func (p *Page) Close() {
	if p.closed {
		return
	}
	p.closed = true
	p.closeShortcuts()
	p.closeIdentities()
	p.cancelEffects()
	closers := p.closers
	p.closers = nil
	for _, fn := range closers {
		fn()
	}
}

// cancelEffects stops every effect of the page and cancels the context their
// runs derive from, when the window closes.
func (p *Page) cancelEffects() {
	for len(p.effects) != 0 {
		p.effects[len(p.effects)-1].cancel()
	}
	p.effects = p.effects[:0]
	if p.effectCancel != nil {
		p.effectCancel()
		p.effectCancel = nil
	}
}

type effectOwner[K comparable] struct {
	life    effectOwnerLife
	key     K
	version uint64
}

func (s *EffectState[T, K]) declareOwnerLocked(p *Page, key K) {
	owner := p.identityOwner()
	if s.owners == nil {
		s.owners = make(map[*identityOwner]*effectOwner[K])
	}
	group := s.owners[owner]
	if group == nil {
		group = &effectOwner[K]{life: effectOwnerLife{owner: owner, state: s}}
		s.owners[owner] = group
		scope := owner.makeEffectScope()
		scope.owned = append(scope.owned, &group.life)
	} else if n := len(p.recording); n != 0 && p.checkingMemos() && p.recording[n-1].checkedCopy && group.key != key {
		s.mu.Unlock()
		panic("ui: MemoCheck: Effect key changed with the same value (" + p.tree.Text(p.recording[n-1].id) + ")")
	}
	group.key, group.version = key, s.version
	if group.life.declared != p.epoch {
		group.life.declared = p.epoch
		owner.touched++
		p.recordEffects([]*effectOwnerLife{&group.life})
	}
}

func (s *EffectState[T, K]) keep(p *Page, life *effectOwnerLife) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group := s.owners[life.owner]
	if s.owner != p || group == nil || &group.life != life || !s.keySet || group.key != s.key {
		panic("ui: retained Effect lost its key or declaration owner")
	}
	s.epoch = p.epoch
}

func (s *EffectState[T, K]) unchanged(p *Page, life *effectOwnerLife) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	group := s.owners[life.owner]
	return group != nil && &group.life == life && s.owner == p && s.keySet &&
		group.key == s.key && group.version == s.version && !s.has
}

func (s *EffectState[T, K]) drop(p *Page, life *effectOwnerLife) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group := s.owners[life.owner]
	if s.owner != p || group == nil || &group.life != life {
		return
	}
	delete(s.owners, life.owner)
	life.owner, life.state = nil, nil
	if len(s.owners) == 0 {
		s.owners = nil
		s.removeLocked()
	}
}
