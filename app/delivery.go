package app

import "sync"

// PostLimit bounds the updates waiting to run on an application's thread. It is
// the size of a Windows message queue for one thread (10,000 posted messages,
// the documented default), the nearest platform limit to what a desktop
// application queues for the thread that owns its windows.
const PostLimit = 10000

// Delivery is the one way work reaches the thread that owns an application's
// windows, pages and retained scene. It is safe to use from any goroutine and
// never blocks: a goroutine hands over an update and goes on.
//
// The zero value is ready to use. An entry point binds it to its loop when the
// window is set up (Application.Delivery for a multi-window application,
// Config.Delivery for a single-window one); Post is refused until then and
// after the loop ends.
//
// Post queues an update in order and asks the loop to run it:
//
//	go func() {
//		hosts, err := load()
//		if !delivery.Post(func() { m.hosts, m.err = hosts, err }) {
//			// The queue is full, or the application is not running.
//		}
//	}()
//
// It returns false, and queues nothing, when the queue is full or the
// application is not running; the result says whether the update was accepted
// and must be handled. A caller with a snapshot that a newer one may replace
// uses PostLatest, which never fails for a queue that is full.
//
// An update runs on the application's thread and may change anything the page
// reads, tracked values included; it must not wait for that thread. It does not
// repaint by itself: what it changes asks for its paint (a tracked value's Set
// does). Each wake runs the updates that were queued when it began; those that
// arrive while it runs wait for the next one, so a backlog cannot starve
// painting.
//
// Delivery owns no goroutine, timer or channel.
type Delivery struct {
	mu       sync.Mutex
	wake     func(func()) // asks the thread to run a drain; nil until the loop binds it
	owner    *wakeState   // the window (or application) the Delivery is bound to
	queue    []postEntry
	running  []postEntry // the batch the thread is running, kept so a drain allocates nothing
	slots    []*Latest
	free     []int
	waking   bool
	draining bool
	closed   bool
	dead     int // entries a released Latest left in the queue
}

type postEntry struct {
	fn     func()
	latest *Latest
}

// Latest is a registered place for a snapshot that a newer one may replace: a
// session's output so far, a panel's contents. An application holds a bounded
// number of them, one per thing that has snapshots, and never makes one per
// event.
//
//	stream := delivery.NewLatest()
//	...
//	delivery.PostLatest(stream, func() { m.text = buffer.String() })
//
// PostLatest keeps the newest update for a Latest and drops the one it
// replaces, so it never fails for a full queue, and the queue holds at most one
// update per Latest: PostLimit bounds the updates Post queues, and the number
// of registered places bounds the ones PostLatest queues. It is for idempotent
// snapshots only: an update that says
// "this ended", "this failed" or "this opened" is a transition, is lost when it
// is replaced, and goes through Post with the data it needs. The replaced
// update does not run, and an update must publish the whole snapshot, never a
// delta.
//
// Order is kept within one Latest, where the newest runs where the one it
// replaced would have. It is not kept between Latest values or with Post: a
// snapshot posted after another Latest's takes the place of the one it
// replaced. Two updates that must run in order share one Latest or both go
// through Post.
//
// Release gives the place back when the thing it names is gone.
type Latest struct {
	delivery *Delivery // the Delivery that registered it; it never changes
	id       int
	at       int  // its place in the queue while an update waits, else -1
	released bool // it was given back; the Delivery's lock guards it
}

// NewLatest registers a place for replaceable snapshots. It returns nil for a
// nil Delivery and for one that has ended.
func (d *Delivery) NewLatest() *Latest {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	slot := &Latest{delivery: d, at: -1}
	if n := len(d.free); n != 0 {
		slot.id = d.free[n-1]
		d.free = d.free[:n-1]
		d.slots[slot.id] = slot
	} else {
		slot.id = len(d.slots)
		d.slots = append(d.slots, slot)
	}
	d.mu.Unlock()
	return slot
}

// Release gives the place back. An update waiting for it is dropped, and so
// is one the thread has taken with the batch it is running but has not begun;
// one it has begun running finishes. Releasing twice, or a Latest of a
// Delivery that has closed, does nothing.
func (slot *Latest) Release() {
	if slot == nil || slot.delivery == nil {
		return
	}
	d := slot.delivery
	d.mu.Lock()
	if !slot.released {
		slot.released = true
		if slot.at >= 0 {
			d.queue[slot.at] = postEntry{}
			d.dead++
			slot.at = -1
			if d.dead > PostLimit/8 {
				d.compact()
			}
		}
		d.slots[slot.id] = nil
		d.free = append(d.free, slot.id)
	}
	d.mu.Unlock()
}

// Post queues update to run on the application's thread. It reports whether
// the update was accepted: false means the queue is full, or no loop has bound
// the Delivery, or the loop has ended, and the update will not run.
func (d *Delivery) Post(update func()) bool {
	if d == nil || update == nil {
		return false
	}
	d.mu.Lock()
	if d.wake == nil || d.closed {
		d.mu.Unlock()
		return false
	}
	if len(d.queue) >= PostLimit && d.dead != 0 {
		d.compact() // places given back do not count against the limit
	}
	if len(d.queue) >= PostLimit {
		d.mu.Unlock()
		return false
	}
	d.queue = append(d.queue, postEntry{fn: update})
	post, needed := d.takeWake()
	d.mu.Unlock()
	if needed {
		post(d.drain)
	}
	return true
}

// PostLatest queues update as the snapshot of slot, replacing the one waiting
// for it. It never fails for a full queue. It does nothing before the loop
// binds the Delivery, once the application has ended, or for a place that is
// gone (nil, or released), and panics for a Latest of another Delivery.
func (d *Delivery) PostLatest(slot *Latest, update func()) {
	if d == nil || slot == nil || update == nil {
		return
	}
	if slot.delivery != d {
		panic("app: PostLatest needs a Latest this Delivery registered and an update")
	}
	d.mu.Lock()
	if slot.released || d.wake == nil || d.closed {
		d.mu.Unlock()
		return
	}
	if slot.at >= 0 {
		d.queue[slot.at].fn = update
		d.mu.Unlock()
		return
	}
	d.queue = append(d.queue, postEntry{fn: update, latest: slot})
	slot.at = len(d.queue) - 1
	post, needed := d.takeWake()
	d.mu.Unlock()
	if needed {
		post(d.drain)
	}
}

// takeWake says whether this call has to ask the thread to drain, and marks
// the wake as on its way: one drain is pending at a time, however many
// goroutines post. The caller holds the lock.
func (d *Delivery) takeWake() (post func(func()), needed bool) {
	if d.wake == nil || d.waking {
		return nil, false
	}
	d.waking = true
	return d.wake, true
}

// bind makes the Delivery deliver to a loop: post asks that loop's thread to
// run the function it is given, as a platform's event-loop post does. A loop
// that binds a Delivery with updates waiting is asked to drain at once, which
// is what a window does again when its post primitive is installed. owner is
// the window (or the application) it is bound to: it binds one loop.
func (d *Delivery) bind(post func(func()), owner *wakeState) {
	if d == nil || post == nil {
		return
	}
	d.mu.Lock()
	if d.closed {
		// It ended with its window: this one gets no Delivery, and what is
		// posted to it is refused.
		d.mu.Unlock()
		return
	}
	if d.owner != nil && d.owner != owner {
		d.mu.Unlock()
		panic("app: a Delivery is bound to one loop: a window needs its own Delivery; Application.Delivery belongs to the application's loop, and is not a window's")
	}
	d.owner, d.wake = owner, post
	// A wake marked on its way before the loop bound may have been dropped:
	// updates that wait are asked for again. A mark with nothing waiting is
	// cleared, so the next update asks for a wake of its own.
	needed := len(d.queue) != 0
	d.waking = needed
	d.mu.Unlock()
	if needed {
		post(d.drain)
	}
}

// close refuses updates from now on and drops the ones waiting: the loop ended.
func (d *Delivery) close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.closed, d.wake = true, nil
	clear(d.queue)
	d.queue, d.dead = nil, 0
	for _, slot := range d.slots {
		if slot != nil {
			slot.at, slot.released = -1, true
		}
	}
	d.mu.Unlock()
}

// drain runs the updates queued when it began, in order, on the thread that
// owns the windows. Updates that arrive while it runs wait for the next drain.
func (d *Delivery) drain() { d.drainUpdates() }

// drainUpdates is drain, and reports whether application code ran on this
// thread: an update of this drain, or one of a drain this call is nested in.
func (d *Delivery) drainUpdates() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	if d.draining {
		// A drain is running, on this thread: what was posted while it runs
		// waits for the next one, as it does when the post is asynchronous.
		// The wake this call answered was not a drain, so none is on its way.
		// An update of that drain is running all the same, and a paint made
		// from inside it is not one without application code.
		d.waking = false
		d.mu.Unlock()
		return true
	}
	if len(d.queue) == 0 {
		d.waking = false
		d.mu.Unlock()
		return false
	}
	d.draining = true
	d.running = append(d.running[:0], d.queue...)
	clear(d.queue)
	d.queue, d.dead = d.queue[:0], 0
	for _, entry := range d.running {
		if entry.latest != nil {
			entry.latest.at = -1
		}
	}
	d.waking = false
	batch := d.running
	d.mu.Unlock()
	ran := false
	next := 0
	func() {
		// An update that panics ends its drain all the same: the updates
		// behind it are queued again, before what was posted while it ran,
		// and drained next. An update that ran is not run a second time.
		defer func() {
			rest := batch[next:]
			d.mu.Lock()
			if !d.closed && len(rest) != 0 {
				d.requeue(rest)
			}
			clear(batch)
			d.draining = false
			var post func(func())
			var needed bool
			if len(d.queue) != 0 {
				// A post that ran its wake on this thread found a drain
				// running and left its update for the next one: that drain is
				// asked for here.
				post, needed = d.takeWake()
			}
			d.mu.Unlock()
			if needed {
				post(d.drain)
			}
		}()
		for next < len(batch) {
			entry := batch[next]
			next++
			if entry.fn == nil {
				continue
			}
			if entry.latest != nil && d.released(entry.latest) {
				// Its place was given back after the batch took it.
				continue
			}
			entry.fn()
			ran = true
		}
	}()
	return ran
}

// released reports whether a place was given back.
func (d *Delivery) released(slot *Latest) bool {
	d.mu.Lock()
	released := slot.released
	d.mu.Unlock()
	return released
}

// requeue puts the entries a batch did not reach back, before the entries
// posted while it ran. The caller holds the lock.
func (d *Delivery) requeue(rest []postEntry) {
	merged := make([]postEntry, 0, len(rest)+len(d.queue))
	for _, entry := range rest {
		if entry.fn == nil {
			continue
		}
		if slot := entry.latest; slot != nil && (slot.released || slot.at >= 0) {
			// Its place was given back, or a newer snapshot for it was posted
			// while the batch ran: that one is the update for the place.
			continue
		}
		merged = append(merged, entry)
	}
	merged = append(merged, d.queue...)
	dead := 0
	for i, entry := range merged {
		if entry.fn == nil {
			dead++
			continue
		}
		if entry.latest != nil {
			entry.latest.at = i
		}
	}
	d.queue, d.dead = merged, dead
}

// compact takes the entries released Latest values left behind out of the
// queue, in order. The caller holds the lock.
func (d *Delivery) compact() {
	kept := d.queue[:0]
	for _, entry := range d.queue {
		if entry.fn == nil {
			continue
		}
		if entry.latest != nil {
			entry.latest.at = len(kept)
		}
		kept = append(kept, entry)
	}
	clear(d.queue[len(kept):])
	d.queue, d.dead = kept, 0
}

// attachDelivery makes the window config describes deliver its Delivery's
// updates: the Delivery wakes the window, every wake drains it before OnWake,
// and the window closing ends it. A window with a Delivery is given the
// Invalidator its wake goes through. OnWake and OnClosed are wrapped for
// every window, with or without a Delivery: a closed window runs neither.
// Each entry point that opens a window calls it once; calling it again on
// the same config does nothing.
func (config *Config) attachDelivery() {
	if config.attached {
		return
	}
	state := &wakeState{delivery: config.Delivery}
	if state.delivery != nil {
		if config.Invalidator == nil {
			config.Invalidator = new(Invalidator)
		}
		invalidator := config.Invalidator
		post := func(func()) { invalidator.Invalidate() }
		// A Delivery another window holds panics here, and leaves this config
		// as it was: it is not attached to a window it does not have.
		state.delivery.bind(post, state)
		// The loop's post primitive is installed after this: a wake the Delivery
		// asked for before that is dropped, so it asks again when it is.
		invalidator.waker.SetBindHook(func() {
			if !state.ended.Load() {
				state.delivery.bind(post, state)
			}
		})
	}
	config.wake, config.attached = state, true
	onWake, onClosed := config.OnWake, config.OnClosed
	config.OnWake = func() {
		if state.ended.Load() {
			return
		}
		if onWake != nil {
			state.woke = true
			onWake()
		}
	}
	config.OnClosed = func() {
		state.ended.Store(true)
		if state.delivery != nil {
			state.delivery.close()
		}
		if onClosed != nil {
			onClosed()
		}
	}
}
