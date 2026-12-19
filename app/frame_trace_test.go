package app

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

// tracedDriver opens a driver on a page with one button and traces it into out.
func tracedDriver(t *testing.T, config Config) (*Driver, *bytes.Buffer) {
	t.Helper()
	config.Title, config.Width, config.Height = "trace", 200, 80
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		components.BeginButton(canvas, gfx.LightTheme(), gfx.Item(1), gfx.Rect{X: 10, Y: 10, Width: 90}).Default("Save")
	}
	var canvas gfx.Canvas
	driver, err := NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	out := &bytes.Buffer{}
	driver.painter.trace = frametrace.NewWindow(out)
	return driver, out
}

// frameLines are the trace's frame lines.
func frameLines(out *bytes.Buffer) []string {
	var lines []string
	for line := range strings.Lines(out.String()) {
		if strings.Contains(line, " frame ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// An idle window writes nothing: no frame, no wake, however long it is left.
func TestFrameTraceOfAnIdleWindowIsEmpty(t *testing.T) {
	driver, out := tracedDriver(t, Config{})
	if err := driver.Advance(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("an idle window traced:\n%s", out)
	}
}

// A frame painted for a pointer event says so, after the event's own line.
func TestFrameTraceAttributesAFrameToTheInputThatCausedIt(t *testing.T) {
	driver, out := tracedDriver(t, Config{})
	if err := driver.Move(20, 20); err != nil {
		t.Fatal(err)
	}
	lines := frameLines(out)
	if len(lines) == 0 {
		t.Fatalf("hovering a button painted no traced frame:\n%s", out)
	}
	if !strings.Contains(lines[0], " reason=pointer ") {
		t.Fatalf("the hover frame is not attributed to the pointer: %q", lines[0])
	}
	event := strings.Index(out.String(), " event pointer move")
	if event < 0 || event > strings.Index(out.String(), lines[0]) {
		t.Fatalf("the pointer event is not traced before its frame:\n%s", out)
	}
}

// A frame an Invalidator asked for from another goroutine is attributed to it.
func TestFrameTraceAttributesAWakeToItsInvalidator(t *testing.T) {
	invalidator := &Invalidator{}
	driver, out := tracedDriver(t, Config{Invalidator: invalidator})
	done := make(chan struct{})
	go func() {
		invalidator.Invalidate()
		close(done)
	}()
	<-done
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	lines := frameLines(out)
	if len(lines) != 1 || !strings.Contains(lines[0], " reason=invalidate ") {
		t.Fatalf("an invalidated frame traced as %q", lines)
	}
	// The page did not change, which is what makes the frame redundant.
	if !strings.HasSuffix(strings.TrimSpace(lines[0]), " empty") {
		t.Fatalf("an unchanged frame is not marked empty: %q", lines[0])
	}
}

func TestFrameTraceCountsAReportedRetry(t *testing.T) {
	wasOn := frametrace.On
	frametrace.On = true
	t.Cleanup(func() { frametrace.On = wasOn })
	driver, out := tracedDriver(t, Config{})
	TraceFrameRetry()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	lines := frameLines(out)
	if len(lines) != 1 || !strings.Contains(lines[0], "retries=1") {
		t.Fatalf("frame retry traced as %q", lines)
	}
}

// The frame timer hands the reasons of the requests it answers to the wake-up
// it posts.
func TestFrameTimerCarriesTheReasonsOfItsRequests(t *testing.T) {
	woken := make(chan frametrace.Reason, 1)
	var noted frametrace.Reason
	frames := newFrameTimer(func() { woken <- noted })
	defer frames.stop()
	frames.note = func(reason frametrace.Reason) { noted |= reason }
	frames.request(0, frametrace.Animation)
	frames.request(time.Second, frametrace.Timer)
	select {
	case got := <-woken:
		if got != frametrace.Animation|frametrace.Timer {
			t.Fatalf("the wake-up carried %v, want animation and timer", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the frame timer never woke")
	}
}

// BenchmarkMidFlightFrame measures a frame of a running transition with the
// trace off and on.
func BenchmarkMidFlightFrame(b *testing.B) {
	for _, traced := range []bool{false, true} {
		name := "off"
		if traced {
			name = "on"
		}
		b.Run(name, func(b *testing.B) {
			harness := newMotionHarness(b)
			if traced {
				harness.painter.trace = frametrace.NewWindow(io.Discard)
			}
			harness.theme.Transition.Duration = 10 * time.Minute
			harness.click(b)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				harness.now += 8 * time.Millisecond
				if _, err := harness.painter.repaint(frametrace.Animation); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestTraceCountsOnlyStagedPixelsAndCurrentInput(t *testing.T) {
	driver, out := tracedDriver(t, Config{})
	p := driver.painter
	p.trace.Event(frametrace.Key, "down")
	p.trace.Note(frametrace.Key)
	p.traceFrame(platform.Frame{TextLabels: []platform.TextLabel{
		{Bitmap: make([]byte, 20), BitmapUpload: true}, {Bitmap: make([]byte, 40)},
		{Runs: make([]gfx.TextRun, 2), Value: "private"},
	}, Accessibility: []platform.AccessibilityNode{}}, time.Microsecond)
	p.trace.Note(frametrace.Key)
	p.traceFrame(platform.Frame{}, 0)
	p.trace.Event(frametrace.Key, "down")
	p.trace.Skipped(frametrace.Key)
	p.trace.Note(frametrace.Key)
	p.traceFrame(platform.Frame{}, 0)
	lines := frameLines(out)
	if len(lines) != 3 || !strings.Contains(lines[0], " input-age=") || !strings.Contains(lines[0], " labels=3 runs=2 bitmap-uploads=1 bitmap-bytes=20 accessibility nodes=0") || strings.Contains(out.String(), "private") {
		t.Fatalf("incorrect trace %s", out)
	}
	for _, line := range lines[1:] {
		if strings.Contains(line, "input-age=") || strings.Contains(line, "bitmap-") || !strings.Contains(line, " empty") {
			t.Fatalf("stale counters: %s", line)
		}
	}
}
