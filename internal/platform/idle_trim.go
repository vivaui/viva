package platform

import (
	"math"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"time"
)

// IdleTrimDelay is how long a window goes without presenting before its
// renderer gives back the memory only drawing needs: the driver's caches on
// Windows, the presentation buffers the CPU renderer keeps off screen and the
// Metal layer's third drawable on macOS, and its packing buffer on Linux, with the garbage painting left on the Go
// heap (ReleaseIdleHeap). Each platform waits for it with a one-shot
// timer or deadline that a burst of painting arms once; an idle window does
// nothing further. It is longer than a caret blink, so a blinking caret, which
// presents twice a second, keeps its buffers.
const IdleTrimDelay = 2 * time.Second

// idleGarbage is how much garbage an idle window leaves alone: less than the
// heap grows by between two collections of a small page.
const idleGarbage = 4 << 20

var releasingHeap atomic.Bool

// ReleaseIdleHeap gives the garbage of a burst of painting back to the system,
// when there is enough of it to be worth a collection. The collector runs as the
// heap grows, so a window that opens a large page and is then left alone would
// hold the garbage of its first frame until something is painted again. It
// collects on a goroutine that ends with the collection, off the window's
// thread. An application that turned the collector off keeps that.
func ReleaseIdleHeap() {
	samples := [...]metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/free:bytes"}, {Name: "/gc/gogc:percent"},
	}
	metrics.Read(samples[:])
	for i := range samples {
		if samples[i].Value.Kind() != metrics.KindUint64 {
			return
		}
	}
	objects, live, free, percent := samples[0].Value.Uint64(), samples[1].Value.Uint64(), samples[2].Value.Uint64(), samples[3].Value.Uint64()
	if percent == math.MaxUint64 || max(objects, live)-live+free < idleGarbage || !releasingHeap.CompareAndSwap(false, true) {
		return
	}
	go func() {
		debug.FreeOSMemory()
		releasingHeap.Store(false)
	}()
}

// IdleHeap calls ReleaseIdleHeap once a window has not painted for
// IdleTrimDelay, for a renderer that has no idle timer of its own. A burst of
// painting arms one timer; an idle window has none. The zero value is ready.
type IdleHeap struct {
	painted atomic.Int64 // when the window painted last, since idleEpoch
	armed   atomic.Bool
	stopped atomic.Bool
	timer   *time.Timer // written by Painted only, on the window's thread
}

var idleEpoch = time.Now()

// Painted records that the window painted. It must run on the window's thread.
func (idle *IdleHeap) Painted() {
	idle.painted.Store(int64(time.Since(idleEpoch)))
	if idle.stopped.Load() || !idle.armed.CompareAndSwap(false, true) {
		return
	}
	if idle.timer == nil {
		idle.timer = time.AfterFunc(IdleTrimDelay, idle.fire)
		return
	}
	idle.timer.Reset(IdleTrimDelay)
}

func (idle *IdleHeap) fire() {
	if idle.stopped.Load() {
		return
	}
	painted := idle.painted.Load()
	if rest := IdleTrimDelay - (time.Since(idleEpoch) - time.Duration(painted)); rest > 0 {
		time.AfterFunc(rest, idle.fire)
		return
	}
	idle.armed.Store(false)
	if idle.painted.Load() != painted && idle.armed.CompareAndSwap(false, true) {
		// It painted just now and found the timer still armed.
		time.AfterFunc(IdleTrimDelay, idle.fire)
		return
	}
	ReleaseIdleHeap()
}

// Stop ends it when the window closes.
func (idle *IdleHeap) Stop() { idle.stopped.Store(true) }
