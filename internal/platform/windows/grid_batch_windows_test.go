package windows

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func terminalLogLabels(light, dark gfx.Color, mixed bool) []platform.TextLabel {
	labels := make([]platform.TextLabel, 0, 24)
	cellWidth := float32(7.8)
	for row := 0; row < 24; row++ {
		prefix := fmt.Sprintf("2026-12-23T15:46:%02d.123Z ", row)
		mid := "INFO "
		rest := fmt.Sprintf("[worker-%d] req_id=abc123 path=/api/v1/orders status=200 => ok", row)
		text := prefix + mid + rest
		midColor := light
		if mixed && row%2 == 0 {
			midColor = dark
		} else if !mixed {
			midColor = light
		}
		runs := []gfx.TextRun{
			{Column: 0, Bytes: int32(len(prefix)), Cells: int32(len(prefix)), Color: light, Ligatures: true},
			{Column: int32(len(prefix)), Bytes: int32(len(mid)), Cells: int32(len(mid)), Color: midColor, Ligatures: true},
			{Column: int32(len(prefix) + len(mid)), Bytes: int32(len(rest)), Cells: int32(len(rest)), Color: light, Ligatures: true},
		}
		labels = append(labels, platform.TextLabel{
			Value:     text,
			X:         12,
			Y:         float32(row) * 20,
			Width:     float32(len(text))*cellWidth + 2,
			Height:    18,
			FontSize:  13,
			CellWidth: cellWidth,
			Mono:      true,
			Color:     platform.Color{Red: float64(light.Red), Green: float64(light.Green), Blue: float64(light.Blue), Alpha: float64(light.Alpha)},
			Runs:      runs,
			Identity:  gfx.TextIdentity{Owner: 1, Item: uint64(row + 1)},
		})
	}
	return labels
}

func TestBatchedGridLabelsMatchPerRow(t *testing.T) {
	light := gfx.Color{Red: 0.9, Green: 0.9, Blue: 0.9, Alpha: 1}
	dark := gfx.Color{Red: 0.1, Green: 0.1, Blue: 0.1, Alpha: 1}
	for _, test := range []struct {
		name  string
		clear platform.Color
		a, b  gfx.Color
		mixed bool
	}{
		{"all light runs", platform.Color{Red: 0.06, Green: 0.06, Blue: 0.07, Alpha: 1}, light, light, false},
		{"all dark runs", platform.Color{Red: 0.96, Green: 0.96, Blue: 0.96, Alpha: 1}, dark, dark, false},
		{"mixed light and dark runs", platform.Color{Red: 0.25, Green: 0.25, Blue: 0.28, Alpha: 1}, light, dark, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			labels := terminalLogLabels(test.a, test.b, test.mixed)
			perRow, want := renderPage(t, 1000, 520, test.clear, false, labels)
			defer perRow.Close()
			batched, got := renderPage(t, 1000, 520, test.clear, true, labels)
			defer batched.Close()
			comparePixels(t, want, got)
		})
	}
}
