package textview_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/textview"
)

func openWeightedOutput(t *testing.T, weight float32, bold string, lines ...string) *output {
	t.Helper()
	o := &output{t: t, lines: textview.Strings(lines), trail: -1, weight: weight, bold: bold}
	page := ui.NewPage(ui.PageConfig{View: o.declare})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 640, Height: 320}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	o.driver = driver
	o.must(driver.Paint())
	return o
}

// A plain row inherits the view's style weight, and a bold span keeps its own bold
// weight: output panels and the Git console draw with the style's weight like every
// other text, without flattening bold spans into it.
func TestRowTextInheritsTheStyleWeight(t *testing.T) {
	for _, tc := range []struct {
		name   string
		weight float32
	}{
		{"Medium", gfx.WeightMedium},
		{"Semibold", gfx.WeightSemibold},
	} {
		t.Run(tc.name, func(t *testing.T) {
			weight := tc.weight
			const line = "plain bold plain"
			o := openWeightedOutput(t, weight, "bold", line)
			snapshot := o.driver.Snapshot()
			for _, text := range snapshot.Texts {
				if text.Value != line {
					continue
				}
				runs := snapshot.TextRuns(text)
				if len(runs) != 3 {
					t.Fatalf("weight %v: runs = %+v, want plain, bold and plain", weight, runs)
				}
				want := []float32{weight, gfx.WeightBold, weight}
				for index, run := range runs {
					if run.Weight != want[index] {
						t.Errorf("weight %v: run %d (%q) weight = %v, want %v", weight, index, line[run.Column:], run.Weight, want[index])
					}
				}
				return
			}
			t.Fatalf("weight %v: the painted text %q was not found", weight, line)
		})
	}
}
