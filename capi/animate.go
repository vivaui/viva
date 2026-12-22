//go:build darwin || linux || windows

package capi

import (
	"math"
	"time"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

// animationEntry is one host-driven animation registered by a plugin draw.
// The plugin declares it with VIVA_OP_ANIMATE; the host keeps it across paints
// keyed by the animation slot key, invokes the callback from the slot's paint
// hook, and drops it when the version changes, the plugin stops declaring it,
// or the slot is disabled.
type animationEntry struct {
	key        uint32
	version    uint64
	mode       uint32
	duration   time.Duration
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64

	// seenDraw is the draw sequence of the declaration that last kept this
	// entry alive; entries not seen in a successful draw are pruned.
	seenDraw uint64
	// firstPaint is the first paint sequence the callback may run on. A new
	// animation registered during a draw starts on the next painted frame,
	// not the same one.
	firstPaint uint64
	started    bool
	start      time.Duration
	done       bool
}

type animationCall struct {
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
	elapsed    time.Duration
	duration   time.Duration
}

type animateArgs struct {
	key        uint32
	mode       uint32
	version    uint64
	durationNS uint64
	callback   uintptr
	user       uintptr
}

// readAnimateArgs reads a full VivaAnimateArgs. A shorter struct or a
// non-zero reserved word is rejected instead of being read as zeroes.
func readAnimateArgs(ptr unsafe.Pointer) (animateArgs, int32) {
	var a animateArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaAnimateArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsReserved)) != 0 {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsKey))
	a.mode = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsMode))
	a.version = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsVersion))
	a.durationNS = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsDurationNS))
	a.callback = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsCallback))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaAnimateArgsUser))
	if a.callback == 0 {
		return a, statusInvalidArg
	}
	switch a.mode {
	case animateNextFrame:
		// duration is not used for a one-shot next-frame callback.
	case animateDuration:
		if a.durationNS == 0 || a.durationNS > math.MaxInt64 {
			return a, statusInvalidArg
		}
	default:
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiAnimate registers a frame callback or a duration-based animation on the
// slot being declared. The animation is tied to the slot's painted lifetime:
// while the slot is hidden or the window is inactive the host calls no
// callback and asks for no frame; when the slot is disabled every animation is
// dropped before stop and destroy run.
func apiAnimate(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	args, code := readAnimateArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	switch code := s.inst.registerAnimation(s.lifecycle, args); code {
	case statusOK:
		stats.animate.Add(1)
		return statusOK
	case statusLimit:
		stats.rejectedLimit.Add(1)
		return statusLimit
	default:
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
}

// registerAnimation stores or refreshes one animation entry for a draw. The
// same key and version keeps its progress; a new version starts the animation
// over from the next painted frame. A new key past maxAnimationsPerSlot is
// refused with statusLimit without disturbing existing entries; an existing
// key can still change version or refresh its callback at the limit.
func (i *Instance) registerAnimation(lifecycle uint64, args animateArgs) int32 {
	i.animMu.Lock()
	defer i.animMu.Unlock()
	if !i.active.Load() || i.lifecycleGen.Load() != lifecycle {
		return statusNotActive
	}
	entry := i.animations[args.key]
	if entry == nil {
		if len(i.animations) >= maxAnimationsPerSlot {
			return statusLimit
		}
		if i.animations == nil {
			i.animations = make(map[uint32]*animationEntry)
		}
	}
	if entry == nil || entry.version != args.version {
		if entry != nil && animationPending(entry) {
			stats.animateCancelled.Add(1)
		}
		entry = &animationEntry{
			key:        args.key,
			version:    args.version,
			owner:      i.owner,
			generation: lifecycle,
			firstPaint: i.animPaintSeq + 2,
		}
		i.animations[args.key] = entry
	}
	// A finished animation keeps its completed state for the same version so
	// a later draw does not restart it or retain a callback the plugin may
	// already have released. Bumping the version above creates a fresh entry.
	if !entry.done {
		entry.mode = args.mode
		entry.duration = time.Duration(args.durationNS)
		entry.callback = args.callback
		entry.user = args.user
	}
	entry.seenDraw = i.animDrawSeq
	return statusOK
}

// animationPending reports whether an entry can still call the plugin.
func animationPending(entry *animationEntry) bool {
	return entry != nil && !entry.done && entry.callback != 0
}

// beginAnimationDraw advances the draw sequence before a plugin draw runs.
func (i *Instance) beginAnimationDraw() uint64 {
	i.animMu.Lock()
	i.animDrawSeq++
	seq := i.animDrawSeq
	i.animMu.Unlock()
	return seq
}

// pruneAnimations drops entries the successful draw did not declare again, so
// an animation removed from the plugin's view stops on the next paint.
func (i *Instance) pruneAnimations(drawSeq uint64) {
	i.animMu.Lock()
	for key, entry := range i.animations {
		if entry.seenDraw != drawSeq {
			if animationPending(entry) {
				stats.animateCancelled.Add(1)
			}
			delete(i.animations, key)
		}
	}
	i.animMu.Unlock()
}

// cancelAllAnimations drops every animation entry. It runs before stop and
// destroy so a callback can never reach an unloaded plugin.
func (i *Instance) cancelAllAnimations() {
	i.animMu.Lock()
	for _, entry := range i.animations {
		if animationPending(entry) {
			stats.animateCancelled.Add(1)
		}
	}
	i.animations = nil
	i.animMu.Unlock()
}

// paintAnimations is the slot's paint hook. It runs only while the slot's
// element is actually painted: a hidden element, a slot the page no longer
// declares, and an inactive window never reach it, so no callback runs and no
// frame is requested. Callbacks that run advance the slot's content version
// once per frame so the plugin declares the updated state on the next paint.
func (i *Instance) paintAnimations(d *ui.DrawContext) {
	if d == nil || d.Canvas == nil || !i.isActive() {
		return
	}
	canvas := d.Canvas
	if !canvas.WindowActive() {
		return
	}

	i.animMu.Lock()
	i.animPaintSeq++
	seq := i.animPaintSeq
	if len(i.animations) == 0 {
		i.animMu.Unlock()
		return
	}
	now := canvas.Now()
	var calls []animationCall
	needFrame := false
	for _, entry := range i.animations {
		if entry.done {
			continue
		}
		if seq < entry.firstPaint {
			// The frame that declared the animation only asks for the next
			// painted frame; the callback waits for that frame.
			needFrame = true
			continue
		}
		if !entry.started {
			entry.started = true
			entry.start = now
		}
		elapsed := now - entry.start
		if elapsed < 0 {
			elapsed = 0
		}
		duration := time.Duration(0)
		if entry.mode == animateDuration {
			duration = entry.duration
			if elapsed >= duration {
				elapsed = duration
				entry.done = true
			} else {
				needFrame = true
			}
		} else {
			entry.done = true
		}
		callback, user := entry.callback, entry.user
		if entry.done {
			// The callback will not run again for this version. Drop the
			// borrowed pointers now rather than retaining a user value the
			// plugin considers finished.
			entry.callback, entry.user = 0, 0
		}
		calls = append(calls, animationCall{
			callback:   callback,
			user:       user,
			owner:      entry.owner,
			generation: entry.generation,
			elapsed:    elapsed,
			duration:   duration,
		})
	}
	i.animMu.Unlock()

	ran := false
	var ranGeneration uint64
	for _, c := range calls {
		if !i.isActive() || c.owner != i.owner || i.lifecycleGen.Load() != c.generation {
			stats.animateDropped.Add(1)
			continue
		}
		if !i.enter() {
			stats.animateDropped.Add(1)
			continue
		}
		if !i.isActive() || c.owner != i.owner || i.lifecycleGen.Load() != c.generation {
			i.leave()
			stats.animateDropped.Add(1)
			continue
		}
		stats.animateCallbacks.Add(1)
		ran = true
		ranGeneration = c.generation
		func() {
			defer i.leave()
			callAnimate(c.callback, c.owner, c.generation, uint64(c.elapsed), uint64(c.duration), c.user)
		}()
	}
	if ran {
		i.advanceAnimationRevision(ranGeneration)
	}
	if needFrame || ran {
		// Asking for the next frame is part of the slot's painted work: only
		// do it while the slot still holds a lease, so a disable that raced a
		// callback cannot leave a frame request behind the disabled plugin.
		if i.enter() {
			if i.isActive() {
				canvas.RequestFrame()
			}
			i.leave()
		}
	}
}

// advanceAnimationRevision moves the slot's content revision from the paint
// hook without waking the window from outside: the frame loop is already
// running because this paint asked for the next frame. It still counts as an
// accepted redraw so tests can tell animation frames from idle paints.
func (i *Instance) advanceAnimationRevision(generation uint64) {
	if !i.enter() {
		return
	}
	if i.lifecycleGen.Load() != generation {
		i.leave()
		return
	}
	if i.pending.CompareAndSwap(false, true) {
		i.revision.Add(1)
		stats.redrawAccepted.Add(1)
	}
	i.leave()
}

// animationLive reports whether any registered animation has not finished.
// View reads the frame clock while it is true, so the host declares the slot
// again on the next frame and the callback's content is shown.
func (i *Instance) animationLive() bool {
	i.animMu.Lock()
	defer i.animMu.Unlock()
	for _, entry := range i.animations {
		if !entry.done {
			return true
		}
	}
	return false
}
