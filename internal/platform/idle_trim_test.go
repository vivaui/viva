package platform

import (
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

var idleTestHeap []byte

// The garbage of a burst is given back when the window goes idle, once, and an
// application that runs without the collector keeps running without it.
func TestReleaseIdleHeapCollectsWhatIsWorthCollecting(t *testing.T) {
	collections := func() uint32 {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.NumGC
	}
	settle := func() {
		for deadline := time.Now().Add(10 * time.Second); releasingHeap.Load(); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the collection did not end")
			}
		}
	}
	defer debug.SetGCPercent(debug.SetGCPercent(1000))
	debug.FreeOSMemory()
	before := collections()
	ReleaseIdleHeap()
	settle()
	if got := collections(); got != before {
		t.Fatalf("a clean heap was collected %d times", got-before)
	}
	idleTestHeap = make([]byte, 16<<20)
	idleTestHeap = nil
	before = collections()
	ReleaseIdleHeap()
	settle()
	if collections() == before {
		t.Fatal("16 MiB of garbage was left on the heap")
	}
	debug.SetGCPercent(-1)
	idleTestHeap = make([]byte, 16<<20)
	idleTestHeap = nil
	before = collections()
	ReleaseIdleHeap()
	settle()
	if got := collections(); got != before {
		t.Fatal("the collector ran although the application turned it off")
	}
}

// A window that keeps painting is left alone, and one that stopped is collected
// once and then holds no timer.
func TestIdleHeapWaitsForTheWindowToStopPainting(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(1000))
	debug.FreeOSMemory()
	collections := func() uint32 {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.NumGC
	}
	idleTestHeap = make([]byte, 16<<20)
	idleTestHeap = nil
	before := collections()
	var idle IdleHeap
	for start := time.Now(); time.Since(start) < IdleTrimDelay+IdleTrimDelay/2; time.Sleep(50 * time.Millisecond) {
		idle.Painted()
	}
	if got := collections(); got != before {
		t.Fatalf("a window that was painting was collected %d times", got-before)
	}
	for deadline := time.Now().Add(3 * IdleTrimDelay); collections() == before; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("an idle window kept its garbage")
		}
	}
	if idle.armed.Load() {
		t.Error("an idle window still has a timer")
	}
}
