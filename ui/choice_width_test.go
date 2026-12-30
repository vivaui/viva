package ui_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Choice paints equal segments. Even a disabled option needs its full
// share, and changing the selection must not move the hit targets.
func TestChoiceIntrinsicWidth(t *testing.T) {
	labels := []string{"X", "Use system default", "Off"}
	disabled := []bool{false, true, false}
	for _, density := range []gfx.Density{gfx.DensityCompact, gfx.DensityLarge} {
		theme := gfx.LightTheme()
		theme.Metrics = theme.Metrics.WithDensity(density)
		page, canvas := ui.NewPage(ui.PageConfig{Theme: &theme}), benchCanvas()
		m := theme.Metrics
		want := canvas.TextWidthWeight(labels[1], m.FontSizeM, gfx.WeightMedium) + 2*m.PadControlX
		value := labels[0]
		view := func() {
			ui.Row().FillWidth().Children(func() {
				ui.Choice(&value, labels, nil).DisabledOptions(disabled)
			})
		}
		for _, selected := range []string{labels[0], labels[2]} {
			value = selected
			drawPage(page, canvas, view)
			checkChoiceSegments(t, canvas, len(labels), want)
		}
	}
}

func TestChoiceWidthConstraints(t *testing.T) {
	theme := gfx.LightTheme()
	theme.Metrics.PadControlX = 1
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &theme}), benchCanvas()
	labels := []string{"A", "B"}
	value := labels[0]
	for _, test := range []struct {
		mode string
		want float32
	}{
		{"natural", theme.Metrics.ControlHeight}, {"explicit", 90}, {"fill", 150},
	} {
		drawPage(page, canvas, func() {
			ui.Row().Width(300).Children(func() {
				b := ui.Choice(&value, labels, nil)
				switch test.mode {
				case "explicit":
					b.Width(180)
				case "fill":
					b.FillWidth()
				}
			})
		})
		checkChoiceSegments(t, canvas, len(labels), test.want)
	}
}

func checkChoiceSegments(t *testing.T, canvas *gfx.Canvas, segments int, want float32) {
	t.Helper()
	count := 0
	for _, hit := range canvas.Hits() {
		if hit.Role != gfx.RoleRadio {
			continue
		}
		count++
		if math.Abs(float64(hit.Bounds.Width-want)) > 0.01 {
			t.Fatalf("segment %q is %g wide, want %g", hit.Label, hit.Bounds.Width, want)
		}
	}
	if count != segments {
		t.Fatalf("got %d segments, want %d", count, segments)
	}
}

func BenchmarkChoiceIntrinsicWidth(b *testing.B) {
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	labels := []string{"X", "Use system default", "Off"}
	value := labels[0]
	view := func() { ui.Row().Children(func() { ui.Choice(&value, labels, nil) }) }
	drawPage(page, canvas, view)
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}

func TestChoiceStyleUsesItsOwnMetricsAndPreservesTheme(t *testing.T) {
	theme := gfx.DarkTheme()
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &theme}), benchCanvas()
	labels := []string{"Alpha", "Beta"}
	picked := labels[0]
	look := ui.SegmentStyle{Track: gfx.RGB(30, 33, 38), Selected: gfx.RGB(58, 63, 71), Borderless: true}
	drawPage(page, canvas, func() {
		ui.Row().Children(func() { ui.Choice(&picked, labels, nil).FontSize(12).Radius(8).SegmentStyle(look) })
		ui.Row().Children(func() { ui.Choice(&picked, labels, nil) })
	})
	track, selected := false, false
	for _, r := range canvas.Rectangles() {
		if r.Color == look.Track && r.Radius == 8 {
			track = true
		}
		if r.Color == look.Selected {
			selected = true
		}
	}
	if !track || !selected {
		t.Fatalf("track %t, selected %t", track, selected)
	}
	texts := canvas.Texts()
	if len(texts) != 4 || texts[0].Style.Size != 12 || texts[2].Style.Size != theme.Metrics.FontSizeM {
		t.Fatalf("style leaked to adjacent control: %v", texts)
	}
	if got, want := canvas.Hits()[0].Bounds.Width, max(theme.Metrics.ControlHeight, 30+2*theme.Metrics.PadControlX); got != want {
		t.Fatalf("got %g, want %g", got, want)
	}
}
