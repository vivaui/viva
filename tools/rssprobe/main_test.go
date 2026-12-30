package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

// The lines below are copied from a run of the headless build, so the parser
// answers for the trace as the runtime actually writes it.
func TestHeapTraceReadsLiveFromGCLine(t *testing.T) {
	trace := newHeapTrace(strings.NewReader(strings.Join([]string{
		`gc 5 @1.711s 2%: 0.042+13+0.011 ms clock, 0.42+6.9/7.6/0.66+0.11 ms cpu, 12->15->6 MB, 13 MB goal, 0 MB stacks, 0 MB globals, 10 P`,
		`gc 6 @2.112s 1%: 0.97+22+0.007 ms clock, 9.7+1.5/0.041/0+0.078 ms cpu, 12->14->7 MB, 14 MB goal, 0 MB stacks, 0 MB globals, 10 P`,
		`scavenger gap: 4.7s`,
		`gc 8 @2.163s 2%: 10+3.3+0.44 ms clock, 103+0.70/0.003/0+4.4 ms cpu, 17->20->12 MB, 20 MB goal, 0 MB stacks, 0 MB globals, 10 P`,
		"",
	}, "\n")))
	trace.read()
	if got := trace.live(); got != 12 {
		t.Fatalf("heap live = %v, want 12 (the third figure of the last gc line)", got)
	}
}

func TestHeapTraceIgnoresOtherLines(t *testing.T) {
	trace := newHeapTrace(strings.NewReader("hello world\nno gc here\n"))
	trace.read()
	if got := trace.live(); got != -1 {
		t.Fatalf("heap live = %v without a gc line, want -1", got)
	}
}

func TestSummaryUsesLastValidSample(t *testing.T) {
	var out strings.Builder
	trace := newHeapTrace(nil)
	trace.line("gc 1 @0.1s: 3->4->0 MB")
	if !summarize(&out, "", []rssSample{{rssKB: 900}, {rssKB: 100}, {rssKB: 200}, {rssKB: -1}}, trace) ||
		!strings.Contains(out.String(), "min 100 KB, median 200 KB, max 900 KB, final 200 KB") || !strings.Contains(out.String(), "heap live 0.0 MB") {
		t.Fatal(out.String())
	}
	if summarize(&out, "", []rssSample{{rssKB: -1}}, trace) {
		t.Fatal("accepted unavailable RSS")
	}
}
func TestResidentMemoryOfSelf(t *testing.T) {
	kb := residentKB(os.Getpid())
	if runtime.GOARCH == "wasm" {
		// The WebAssembly host has no subprocess support for ps. Report
		// the unavailable sentinel so it cannot be counted as a sample.
		if kb != -1 {
			t.Fatalf("unsupported working set = %d KB, want -1", kb)
		}
		return
	}
	if kb <= 0 {
		t.Fatalf("working set = %d KB", kb)
	}
}
func TestHeapTraceConcurrentSampling(t *testing.T) {
	trace := newHeapTrace(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			trace.line("gc 4 @1s: 3->4->2 MB")
		}
	}()
	for range 1000 {
		_ = trace.live()
	}
	<-done
	if trace.live() != 2 {
		t.Fatal(trace.live())
	}
}
