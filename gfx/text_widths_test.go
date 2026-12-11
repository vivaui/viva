package gfx

import (
	"strconv"
	"testing"
)

// countingEngine is the reference engine, counting the lines it measures.
type countingEngine struct {
	referenceEngine
	widths     int
	generation uint32
}

func (e *countingEngine) Width(value string, size, weight float32) float32 {
	e.widths++
	return e.referenceEngine.Width(value, size, weight)
}
func (e *countingEngine) SetFontFamily(string)   {}
func (e *countingEngine) FontGeneration() uint32 { return e.generation }

// A page that lays out more lines in each paint than the engine keeps shaped
// has each measured once: later paints take the widths kept. New fonts measure
// again, and the widths of lines no paint measures any more are let go.
func TestTextWidthsAreMeasuredOnceWhileThePagesMeasureThem(t *testing.T) {
	engine := &countingEngine{}
	var canvas Canvas
	canvas.SetTextEngine(engine)
	lines := make([]string, 5000)
	for i := range lines {
		lines[i] = "Row " + strconv.Itoa(i)
	}
	paint := func(lines []string) {
		canvas.Reset()
		canvas.BeginLayout()
		for _, line := range lines {
			if canvas.TextWidthWeight(line, 13, WeightRegular) != engine.referenceEngine.Width(line, 13, WeightRegular) {
				t.Fatalf("%q measures another width than the engine's", line)
			}
		}
	}
	paint(lines)
	first := engine.widths
	for range 5 {
		paint(lines)
	}
	if engine.widths != first {
		t.Fatalf("five more paints of the same lines measured %d of them again", engine.widths-first)
	}
	engine.generation++
	paint(lines)
	if engine.widths != 2*first {
		t.Fatalf("new fonts measured %d lines again, want all %d", engine.widths-first, first)
	}
	// Paints that only draw a label, however many, age nothing.
	for range 4 * textWidthAge {
		canvas.Reset()
		canvas.TextWidthWeight(lines[0], 13, WeightRegular)
	}
	paint(lines)
	if engine.widths != 2*first {
		t.Fatalf("paints between layouts let %d lines go", engine.widths-2*first)
	}
	// Layouts of a few lines between layouts of all keep them all.
	for range 4 {
		for range textWidthAge - 4 {
			paint(lines[:10])
		}
		paint(lines)
	}
	if engine.widths != 2*first {
		t.Fatalf("paints of a few lines between paints of all let %d of them go", engine.widths-2*first)
	}
	for range 3 * textWidthAge {
		paint(lines[:10])
	}
	if kept := len(canvas.widths.widths); kept > 2*10+64 {
		t.Fatalf("a page down to 10 lines keeps the widths of %d", kept)
	}
}

// A paint that measures its lines allocates nothing once their widths are kept.
func TestKeptTextWidthsAllocateNothing(t *testing.T) {
	var canvas Canvas
	canvas.SetTextEngine(&countingEngine{})
	lines := []string{"Open", "Close", "Row 12"}
	paint := func() {
		canvas.Reset()
		canvas.BeginLayout()
		for _, line := range lines {
			canvas.TextWidthWeight(line, 13, WeightRegular)
		}
	}
	paint()
	if allocs := testing.AllocsPerRun(100, paint); allocs != 0 {
		t.Fatalf("a paint of kept widths allocated %v times", allocs)
	}
}
