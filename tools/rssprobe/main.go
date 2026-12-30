// Command rssprobe measures what a Viva application keeps resident: it runs a
// child binary, samples the process's resident set size on a cadence, and
// reads the Go heap's live size out of the child's own GC trace. The two
// numbers together separate what the program retains (heap live) from what
// the runtime and the platform hold on to (the rest of RSS), which is the
// split a resident-memory investigation needs and neither number gives alone.
//
// It links nothing into the application: the child is started with
// GODEBUG=gctrace=1 and observed from outside, so the same procedure works on
// a debug build, a release build and another repository's application.
//
// Usage:
//
//	go run ./tools/rssprobe [flags] -- command [args...]
//
// Flags:
//
//	-settle    how long to wait before the first sample (default 2s)
//	-duration  how long to sample (default 10s)
//	-interval  time between samples (default 1s)
//	-out       also write samples as CSV (seconds,rss_kb,heap_live_mb)
//	-label     a scenario name echoed in the summary
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rssprobe:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("rssprobe", flag.ContinueOnError)
	settle := flags.Duration("settle", 2*time.Second, "how long to wait before the first sample")
	duration := flags.Duration("duration", 10*time.Second, "how long to sample")
	interval := flags.Duration("interval", time.Second, "time between samples")
	out := flags.String("out", "", "write samples as CSV to this path")
	label := flags.String("label", "", "a scenario name echoed in the summary")
	if err := flags.Parse(args); err != nil {
		return err
	}
	rest := flags.Args()
	if len(rest) == 0 {
		return errors.New("no command: rssprobe [flags] -- command [args...]")
	}
	if *interval <= 0 || *duration <= 0 {
		return errors.New("interval and duration must be positive")
	}

	// The GC trace goes to the child's stderr; keep the last heap-live figure.
	trace, traceErr := io.Pipe()
	command := exec.Command(rest[0], rest[1:]...)
	command.Stdout = nil
	command.Stderr = io.MultiWriter(os.Stderr, traceErr)
	command.Env = append(os.Environ(), "GODEBUG=gctrace=1")
	if err := command.Start(); err != nil {
		return err
	}
	heap := newHeapTrace(trace)
	drained := make(chan struct{})
	go func() { defer close(drained); heap.read() }()

	samples := sample(command.Process.Pid, heap, *settle, *duration, *interval)
	if err := command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		fmt.Fprintln(os.Stderr, "rssprobe: killing the child:", err)
	}
	command.Wait()
	traceErr.Close()
	<-drained

	if *out != "" {
		if err := writeCSV(*out, samples); err != nil {
			return err
		}
	}
	if !summarize(os.Stdout, *label, samples, heap) {
		return errors.New("no valid resident memory samples")
	}
	return nil
}

type rssSample struct {
	at    time.Duration
	rssKB int64
	heap  float64 // heap live in MB, or the last known value; -1 before the first GC
}

func sample(pid int, heap *heapTrace, settle, duration, interval time.Duration) []rssSample {
	var samples []rssSample
	start := time.Now()
	for {
		until := start.Add(settle + duration)
		if left := time.Until(until); left > 0 {
			time.Sleep(min(left, interval))
		}
		at := time.Since(start)
		if at < settle {
			continue
		}
		if at >= settle+duration {
			return samples
		}
		samples = append(samples, rssSample{at: at, rssKB: residentKB(pid), heap: heap.live()})
	}
}

// summarize prints the numbers a report keeps: resident memory at its steadiest
// and at its worst, and the heap the program actually lives on.
func summarize(out io.Writer, label string, samples []rssSample, heap *heapTrace) bool {
	if label != "" {
		fmt.Fprintf(out, "label %s\n", label)
	}
	if len(samples) == 0 {
		fmt.Fprintln(out, "no samples")
		return false
	}
	rss := make([]int64, 0, len(samples))
	for _, at := range samples {
		if at.rssKB >= 0 {
			rss = append(rss, at.rssKB)
		}
	}

	fmt.Fprintf(out, "samples %d/%d valid over %s\n", len(rss), len(samples), samples[len(samples)-1].at.Round(time.Second))
	if len(rss) > 0 {
		final := rss[len(rss)-1]
		sort.Slice(rss, func(i, j int) bool { return rss[i] < rss[j] })
		fmt.Fprintf(out, "rss min %d KB, median %d KB, max %d KB, final %d KB\n",
			rss[0], rss[len(rss)/2], rss[len(rss)-1], final)
	} else {
		fmt.Fprintln(out, "rss unavailable")
	}
	if mb := heap.live(); mb >= 0 {
		fmt.Fprintf(out, "heap live %.1f MB\n", mb)
	} else {
		fmt.Fprintln(out, "heap live unknown: the child has not run a GC")
		fmt.Fprintln(out, "  (a settled idle window may never allocate one; the burst and")
		fmt.Fprintln(out, "   close scenarios do, and the figure appears from their first GC)")
	}
	return len(rss) > 0
}

func writeCSV(path string, samples []rssSample) error {
	var b strings.Builder
	b.WriteString("seconds,rss_kb,heap_live_mb\n")
	for _, at := range samples {
		fmt.Fprintf(&b, "%.6f,%d,%.1f\n", at.at.Seconds(), at.rssKB, at.heap)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// heapTrace keeps the last heap-live figure out of a stream of GC trace lines.
type heapTrace struct {
	source      io.Reader
	livePlusOne atomic.Uint64 // zero until the first GC, which may itself report 0 MB
}

func newHeapTrace(reader io.Reader) *heapTrace {
	return &heapTrace{source: reader}
}

var heapTriple = regexp.MustCompile(`(\d+)->(\d+)->(\d+) MB`)

func (trace *heapTrace) read() {
	buf := make([]byte, 4096)
	var pending []byte
	for {
		n, err := trace.source.Read(buf)
		if n > 0 {
			pending = append(pending, buf[:n]...)
			for {
				lineEnd := bytes.IndexByte(pending, '\n')
				if lineEnd < 0 {
					break
				}
				trace.line(string(pending[:lineEnd]))
				pending = pending[lineEnd+1:]
			}
			// A program that writes no newlines at all cannot be a GC trace;
			// do not grow without bound waiting for one.
			if len(pending) > 64<<10 {
				pending = pending[len(pending)-4096:]
			}
		}
		if err != nil {
			return
		}
	}
}

// line reads one GC trace line: `gc 8 @2.163s 2%: ... 17->20->12 MB, 20 MB
// goal, ...`, whose third figure is the heap that survived the collection.
func (trace *heapTrace) line(text string) {
	if !strings.HasPrefix(text, "gc ") {
		return
	}
	match := heapTriple.FindStringSubmatch(text)
	if match == nil {
		return
	}
	if mb, err := strconv.ParseUint(match[3], 10, 63); err == nil {
		trace.livePlusOne.Store(mb + 1)
	}
}

// live reports the most recent heap-live figure. Between the child's GCs the
// last figure stands: the sampler copies it into each sample it takes.
func (trace *heapTrace) live() float64 {
	return float64(trace.livePlusOne.Load()) - 1
}
