package gfx

import (
	"strconv"
	"strings"
	"testing"
	"unsafe"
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

func TestWidthKeysNeverBorrowDocumentStorage(t *testing.T) {
	var c Canvas
	c.SetTextEngine(&countingEngine{})
	a := strings.Repeat("x", 1<<20)[:20]
	b := strings.Repeat("x", 1<<20)[:20]
	for _, s := range []string{a, b} {
		c.BeginLayout()
		c.TextWidth(s, 12)
		if len(c.widths.widths) != 1 {
			t.Fatal("lost the live width")
		}
		for key := range c.widths.widths {
			if unsafe.StringData(key.value) == unsafe.StringData(s) {
				t.Fatal("a width kept the document behind a substring")
			}
		}
	}
}

func TestWidthTableKeepsActiveLinesThroughTurnover(t *testing.T) {
	var c Canvas
	e := &countingEngine{}
	c.SetTextEngine(e)
	for i := range 4 * textWidthAge {
		c.BeginLayout()
		c.TextWidth(strconv.Itoa(i), 12)
		c.TextWidth("same", 12)
	}
	if e.widths != 4*textWidthAge+1 {
		t.Fatalf("measured %d lines", e.widths)
	}
	if len(c.widths.slots) > 2*textWidthAge+1 {
		t.Fatal("expired slots not reused")
	}
	huge := strings.Repeat("w", maxWidthBytes+1)
	c.TextWidth(huge, 12)
	if c.widths.bytes > maxWidthBytes {
		t.Fatalf("kept %d bytes", c.widths.bytes)
	}
	before := e.widths
	c.TextWidth("same", 12)
	if e.widths != before {
		t.Fatal("an oversized line displaced a live width")
	}
}

func TestStyleWidthsReuseOnlyEquivalentMeasurements(t *testing.T) {
	var c Canvas
	italic := &italicEngine{}
	c.SetTextEngine(italic)
	style := TextStyle{Size: 10, Italic: true}
	for range 3 {
		c.BeginLayout()
		if c.TextWidthStyle("abc", style) != 30 || c.TextWidth("abc", 10) != 15 {
			t.Fatal("styles shared a measurement")
		}
	}
	if italic.styledWidths != 1 || italic.widths != 1 {
		t.Fatalf("remeasured unchanged styles: %+v", italic)
	}
	e := &faceWrapEngine{}
	c.SetTextEngine(e)
	for range 3 {
		c.BeginLayout()
		for _, face := range []FontFace{1, 2} {
			style.Face = face
			if got := c.TextWidthStyle("abc", style); got != 15*(1+float32(face)) {
				t.Fatalf("face %d width %g", face, got)
			}
		}
	}
	if e.widths != 2 {
		t.Fatalf("measured %d times", e.widths)
	}
	c.SetMeasurer(func(string, float32, float32) float32 { return 9 })
	if c.TextWidthStyle("abc", style) != 9 {
		t.Fatal("cached width masked custom measurer")
	}
}

func TestEmbeddedWidthsFollowHostFontsAndEngine(t *testing.T) {
	var host, child Canvas
	e := &factorEngine{factor: 1}
	host.SetTextEngine(e)
	mount := testMount(&host, 1)
	check := func(want float32) {
		child.BeginEmbedded(&host, mount)
		defer child.EndFrame()
		if got := child.TextWidth("a", 12); got != want {
			t.Fatalf("width %g want %g", got, want)
		}
	}
	check(12)
	e.change(2)
	check(24)
	host.SetTextEngine(&factorEngine{factor: 3, generation: e.generation})
	check(36)
}

func BenchmarkStyledWidthLayout(b *testing.B) {
	var c Canvas
	e := &italicEngine{}
	c.SetTextEngine(e)
	style := TextStyle{Size: 13, Italic: true}
	lines := make([]string, 3000)
	for i := range lines {
		lines[i] = "Row " + strconv.Itoa(i)
	}
	paint := func() {
		c.BeginLayout()
		for _, s := range lines {
			c.TextWidthStyle(s, style)
		}
	}
	paint()
	b.ReportAllocs()
	for b.Loop() {
		paint()
	}
	if e.styledWidths != len(lines) {
		b.Fatalf("shaped %d lines", e.styledWidths)
	}
}

// batchEngine is the reference engine measuring many lines at once, counting both kinds of call.
type batchEngine struct {
	countingEngine
	batches, batched int
}

func (e *batchEngine) Widths(widths []float32, values []string, size, weight float32, italic bool) {
	e.batches++
	e.batched += len(values)
	for i, value := range values {
		widths[i] = e.referenceEngine.Width(value, size, weight)
	}
}

// Lines measured together are each measured once and then answered as if
// measured one by one; what the canvas knows, repeats and a style with too few
// new lines to be worth it are left out.
func TestPrefetchedWidthsAreTheOnesALayoutAsksFor(t *testing.T) {
	engine := &batchEngine{}
	var canvas Canvas
	canvas.SetTextEngine(engine)
	canvas.BeginLayout()
	canvas.TextWidthWeight("Row 0", 13, WeightRegular)
	var lines []TextWidthLine
	for i := range 300 {
		lines = append(lines, TextWidthLine{Value: "Row " + strconv.Itoa(i%200), Size: 13, Weight: WeightRegular})
	}
	for i := range prefetchFloor - 1 {
		lines = append(lines, TextWidthLine{Value: "Bold " + strconv.Itoa(i), Size: 13, Weight: WeightBold})
	}
	if canvas.TextWidthMisses() != 1 {
		t.Fatalf("one line measured, %d misses counted", canvas.TextWidthMisses())
	}
	canvas.PrefetchTextWidths(lines)
	if engine.batches != 1 || engine.batched != 199 {
		t.Fatalf("%d batches of %d lines, want 1 of the 199 new regular lines", engine.batches, engine.batched)
	}
	if canvas.TextWidthMisses() != 0 {
		t.Fatal("measuring together left misses counted")
	}
	single := engine.widths
	for _, line := range lines[:300] {
		if got, want := canvas.TextWidthWeight(line.Value, line.Size, line.Weight), engine.referenceEngine.Width(line.Value, line.Size, line.Weight); got != want {
			t.Fatalf("%q measures %v, the engine says %v", line.Value, got, want)
		}
	}
	if engine.widths != single {
		t.Fatalf("%d prefetched lines were measured again", engine.widths-single)
	}
}

// A canvas whose measurer stands in for the engine measures nothing ahead.
func TestPrefetchLeavesAMeasurerAlone(t *testing.T) {
	engine := &batchEngine{}
	var canvas Canvas
	canvas.SetTextEngine(engine)
	canvas.SetMeasurer(func(value string, size, weight float32) float32 { return 1 })
	lines := make([]TextWidthLine, 2*prefetchFloor)
	for i := range lines {
		lines[i] = TextWidthLine{Value: strconv.Itoa(i), Size: 13}
	}
	canvas.PrefetchTextWidths(lines)
	if engine.batches != 0 {
		t.Fatal("lines were measured ahead past the canvas's measurer")
	}
}
