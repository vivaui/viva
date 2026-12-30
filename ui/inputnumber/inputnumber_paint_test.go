package inputnumber_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/inputnumber"
)

func TestStepButtonsShareTheFieldSurface(t *testing.T) {
	for _, density := range []gfx.Density{gfx.DensityCompact, gfx.DensityRegular, gfx.DensityLarge} {
		theme := gfx.LightTheme()
		theme.Metrics = theme.Metrics.WithDensity(density)
		width := float32(130)
		if density == gfx.DensityLarge {
			width = 160
		}
		value := -123.45
		id := gfx.Item(1)
		n := inputnumber.New().Step(0.01).FieldID(id)
		var box ui.Box
		view := func() { box = n.View("Amount", &value).Width(width) }
		page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
		var c gfx.Canvas
		c.SetMeasurer(func(s string, size, weight float32) float32 { return float32(len(s)) * size / 2 })
		c.BeginFrame()
		c.SetInteraction(gfx.ID{}, gfx.ID{}, id, true)
		page.Draw(&c, gfx.Rect{Width: 360, Height: 100}, view)
		c.EndFrame()

		if r := c.Rectangles(); len(r) == 0 || r[0].Bounds != box.Rect() || r[0].Color != theme.Ring.Over(theme.Background) {
			t.Fatalf("density %v: want one focus border around %v, got %+v", density, box.Rect(), r)
		}
		hits := c.Hits()
		if len(hits) != 3 || hits[0].ID != id || hits[1].Label != "Decrease" || hits[2].Label != "Increase" {
			t.Fatalf("want field, decrease, increase in tab order, got %+v", hits)
		}
		field, minus, plus := hits[0].Bounds, hits[1].Bounds, hits[2].Bounds
		if field.Right() > minus.X || minus.Right() > plus.X || plus.Right() > box.Rect().Right() ||
			min(minus.Width, minus.Height, plus.Width, plus.Height) < 24 {
			t.Fatalf("density %v: field %v, decrease %v, increase %v", density, field, minus, plus)
		}
		text, ok := c.HitText(&hits[0])
		if !ok || text.Scroll != 0 || text.Bounds.Right() > minus.X || text.Bounds.Width < c.TextWidthWeight(hits[0].Value, text.Size, text.Weight) {
			t.Fatalf("density %v: %v should fit before the buttons, got %+v", density, value, text)
		}
	}
}

func TestWarmPaintAllocatesNothing(t *testing.T) {
	value := 12.5
	n := inputnumber.New().Step(0.5).Min(0).Max(100)
	view := func() { n.View("Port", &value).Width(200) }
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	canvas := &gfx.Canvas{}
	canvas.SetReduceMotion(true)
	draw := func() {
		canvas.BeginFrame()
		canvas.Reset()
		page.Draw(canvas, gfx.Rect{Width: 360, Height: 200}, view)
		canvas.EndFrame()
	}
	draw()
	if allocations := testing.AllocsPerRun(100, draw); allocations != 0 {
		t.Fatalf("warm paint allocated %v times, want 0", allocations)
	}
}

func BenchmarkViewPaint(b *testing.B) {
	value := 12.5
	n := inputnumber.New().Step(0.5).Min(0).Max(100)
	view := func() { n.View("Port", &value).Width(200) }
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	canvas := &gfx.Canvas{}
	canvas.SetReduceMotion(true)
	b.ReportAllocs()
	for range b.N {
		canvas.BeginFrame()
		canvas.Reset()
		page.Draw(canvas, gfx.Rect{Width: 360, Height: 200}, view)
		canvas.EndFrame()
	}
}
