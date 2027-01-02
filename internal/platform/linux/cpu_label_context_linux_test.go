package linux

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestCPULabelContextIsCreatedWhenGridTextNeedsIt(t *testing.T) {
	useSystemFonts(t, fontSettings{Antialias: cairoAntialiasSubpixel, HintStyle: cairoHintSlight, SubpixelOrder: cairoSubpixelRGB})
	lazy, err := newLabelTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer lazy.close()
	eager, err := newTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer eager.close()
	proportional := platform.TextLabel{
		Value: "终端 Hello", FontSize: 15, Width: 160, Height: 32,
		Color: platform.Color{Red: .2, Green: .4, Blue: .6, Alpha: 1},
	}
	grid := platform.TextLabel{
		Value: "AB", FontSize: 15, Width: 160, Height: 32, Mono: true, CellWidth: 9,
		Runs: []gfx.TextRun{
			{Column: 0, Bytes: 1, Cells: 1, Color: gfx.RGB(255, 0, 0)},
			{Column: 1, Bytes: 1, Cells: 1, Color: gfx.RGB(0, 0, 255)},
		},
	}
	for _, entry := range []struct {
		label       platform.TextLabel
		haveContext bool
	}{
		{label: proportional},
		{label: grid, haveContext: true},
		{label: proportional, haveContext: true},
	} {
		for _, allowLCD := range []bool{true, false} {
			got, gotLCD, err := lazy.rasterizeWindow(entry.label, 1.25, 0, 200, 40, allowLCD, nil)
			if err != nil {
				t.Fatal(err)
			}
			if (lazy.context != 0) != entry.haveContext {
				t.Fatalf("private Pango context allocation for %q does not match its need", entry.label.Value)
			}
			want, wantLCD, err := eager.rasterizeWindow(entry.label, 1.25, 0, 200, 40, allowLCD, nil)
			if err != nil {
				t.Fatal(err)
			}
			if gotLCD != wantLCD || !bytes.Equal(got, want) {
				t.Fatalf("different raster output for %q, LCD=%t", entry.label.Value, allowLCD)
			}
		}
	}
}
