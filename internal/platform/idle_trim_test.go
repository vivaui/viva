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
