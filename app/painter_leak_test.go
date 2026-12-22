package app

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
)

// Showing a busy page and then an empty one must give back what the page held: the
// retained scene, the semantic tree, the hit regions, the renderer's rectangles.
// A page that is shown and removed over and over must not leave a little behind
// each time.
func TestAPageThatIsRemovedLeavesNothingRetained(t *testing.T) {
	var tree gfx.Tree
	page := tree.Feature("leak")
	rows := tree.Sub(page, tree.Name("rows"))
	theme := gfx.LightTheme()
	rowCount := 0
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, Config{Title: "leak", Width: 400, Height: 600, Tree: &tree,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			for i := 0; i < rowCount; i++ {
				components.BeginButton(canvas, theme, rows.At(i), gfx.Rect{X: 10, Y: float32(10 + i*40), Width: 200, Height: 32}).Default("Row")
				canvas.Label("text", gfx.Rect{X: 220, Y: float32(10 + i*40), Width: 100, Height: 20}, gfx.TextStyle{Size: 13})
			}
		}})
	settle := func(count int) {
		t.Helper()
		rowCount = count
		if _, err := painter.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
	}

	settle(0)
	scenes, nodes, rectangles := painter.frame.Graph().Len(), len(painter.accessibility), len(painter.frame.Rectangles())
	for round := 0; round < 5; round++ {
		settle(12)
		if painter.frame.Graph().Len() <= scenes || len(painter.accessibility) <= nodes {
			t.Fatal("the busy page retained nothing; the test is not exercising what it claims")
		}
		settle(0)
		if got := painter.frame.Graph().Len(); got != scenes {
			t.Fatalf("round %d: the scene holds %d nodes after the page was removed, %d before it was shown", round, got, scenes)
		}
		if got := len(painter.accessibility); got != nodes {
			t.Fatalf("round %d: the accessibility payload holds %d nodes after the page was removed, %d before", round, got, nodes)
		}
		if got := len(painter.frame.Rectangles()); got != rectangles {
			t.Fatalf("round %d: the renderer holds %d rectangles after the page was removed, %d before", round, got, rectangles)
		}
	}
}

func TestALargePageThenASmallOneReleasesSlots(t *testing.T) {
	var canvas gfx.Canvas
	rowCount := 0
	painter := newTestPainter(t, &canvas, Config{Title: "trim", Width: 400, Height: 600,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			for i := 0; i < rowCount; i++ {
				bounds := gfx.Rect{X: 10, Y: float32(i * 10), Width: 100, Height: 8}
				canvas.Fill(bounds, gfx.Color{Alpha: 1})
				canvas.Hit(gfx.Item(i+1), bounds)
			}
		}})
	settle := func(count int) {
		t.Helper()
		rowCount = count
		if _, err := painter.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
	}
	settle(5000)
	if painter.frame.Graph().Slots() < 5000 || cap(painter.accessibility) < 5000 {
		t.Fatalf("the large page did not allocate its slots: graph=%d accessibility=%d", painter.frame.Graph().Slots(), cap(painter.accessibility))
	}
	settle(1)
	if painter.frame.Graph().Slots() > 64 || cap(painter.accessibility) > 4096 {
		t.Fatalf("the small page kept the large page's slots: graph=%d accessibility=%d", painter.frame.Graph().Slots(), cap(painter.accessibility))
	}
}

// A labelled form has two hits but only one accessible node per field. Its
// hit storage can shrink before the node slice reaches its own trim threshold.
// The platform keeps the last published slice, even after the paint returns.
func TestPlatformGetsTrimmedAccessibilityWhenAFormShrinks(t *testing.T) {
	for _, initial := range []int{4000, 5000} {
		count := initial
		p := labelledPainter(t, func(c *gfx.Canvas) {
			bounds := gfx.Rect{Width: 20, Height: 20}
			for i := range count {
				id := gfx.Item(i + 1)
				c.HitWithLabel(id, bounds, "control")
				c.HitLabel(id, bounds, "label", false)
			}
		})
		count = 5
		frame, err := p.repaint(frametrace.Invalidate)
		if err != nil {
			t.Fatal(err)
		}
		if len(frame.Accessibility) != count || cap(frame.Accessibility) > cap(p.publishedHits) || &frame.Accessibility[0] != &p.accessibility[0] {
			t.Fatalf("form of %d left %d node slots for %d hits", initial, cap(frame.Accessibility), cap(p.publishedHits))
		}
		count = 0
		frame, err = p.repaint(frametrace.Invalidate)
		if err != nil || frame.Accessibility == nil || len(frame.Accessibility) != 0 {
			t.Fatalf("missing explicit clear: %v", err)
		}
		frame, err = p.repaint(frametrace.Invalidate)
		if err != nil || frame.Accessibility != nil {
			t.Fatalf("unchanged page republished its tree: %v", err)
		}
	}
}
