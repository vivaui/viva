//go:build darwin && vivahead && !ios

package darwin

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// BenchmarkRasterizeInterfaceLabels is the cost of drawing 60 interface labels (Latin,
// CJK and mixed, regular and semibold, 12 to 16 px) into textures from scratch: the first
// frame of a screen, or a theme change.
func BenchmarkRasterizeInterfaceLabels(b *testing.B) {
	words := []string{"Connect", "Cancel", "Settings", "host-01", "连接", "已连接 3 sessions", "New connection", "Preferences", "界面一致性", "12:45:07"}
	build := func(round int) []TextLabel {
		labels := make([]TextLabel, 60)
		for index := range labels {
			labels[index] = TextLabel{
				Value: fmt.Sprintf("%s %d", words[index%len(words)], round*1000+index),
				X:     float32(10 + index%4*150), Y: float32(8 + index/4*24), Width: 140, Height: 20,
				FontSize: float32(12 + index%3*2), Weight: float32(index % 2 * 3 / 5),
				Color: platform.Color{Red: 0.1, Green: 0.1, Blue: 0.1, Alpha: 1},
			}
		}
		return labels
	}
	for _, scale := range []float64{1, 2} {
		b.Run(fmt.Sprintf("rasterize@%gx", scale), func(b *testing.B) {
			offscreen, err := NewOffscreen(640, 400, scale, platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
			if err != nil {
				b.Skipf("no Metal device: %v", err)
			}
			defer offscreen.Close()
			round := 0
			b.ReportAllocs()
			for b.Loop() {
				round++
				if err := offscreen.Set(nil, build(round), nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// steadyLabels is a busy page: 80 terminal rows with colour runs over 320
// interface labels. Each round changes one row, as one keystroke does.
func steadyLabels(round int) []TextLabel {
	labels := make([]TextLabel, 0, 400)
	for row := range 80 {
		value := fmt.Sprintf("user@host:~/src/project$ ls -la --color=auto %04d", row)
		if row == 40 {
			value = fmt.Sprintf("user@host:~$ echo %d", round)
		}
		labels = append(labels, TextLabel{
			Value: value, X: 220, Y: float32(row * 18), Width: 900, Height: 18,
			FontSize: 13, Mono: true, CellWidth: 7.8, Baseline: 13,
			Color: platform.Color{Alpha: 1},
			Runs: []gfx.TextRun{
				{Column: 0, Bytes: 9, Cells: 9, Color: gfx.Color{Green: 0.6, Alpha: 1}},
				{Column: 9, Bytes: int32(len(value) - 9), Cells: int32(len(value) - 9), Color: gfx.Color{Alpha: 1}},
			},
		})
	}
	for index := range 320 {
		labels = append(labels, TextLabel{
			Value: fmt.Sprintf("Sidebar item %d", index), X: 10, Y: float32(index * 22), Width: 200, Height: 20,
			FontSize: 13, Color: platform.Color{Alpha: 1},
		})
	}
	return labels
}

// BenchmarkStageLabels is the Go side of handing a frame's labels to the
// native renderer: packing them into C memory and freeing it.
func BenchmarkStageLabels(b *testing.B) {
	labels := steadyLabels(0)
	b.ReportAllocs()
	for b.Loop() {
		staging, err := makeNativeTextLabels(labels)
		if err != nil {
			b.Fatal(err)
		}
		staging.free()
	}
}

// BenchmarkSetLabelsOneChanged is a keystroke on a busy page: 400 labels sent,
// one of them new. Every other label's texture is reused.
func BenchmarkSetLabelsOneChanged(b *testing.B) {
	offscreen, err := NewOffscreen(1280, 800, 2, platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
	if err != nil {
		b.Skipf("no Metal device: %v", err)
	}
	defer offscreen.Close()
	rounds := [2][]TextLabel{steadyLabels(0), steadyLabels(1)}
	for _, labels := range rounds {
		if err := offscreen.Set(nil, labels, nil); err != nil {
			b.Fatal(err)
		}
	}
	round := 0
	b.ReportAllocs()
	for b.Loop() {
		round++
		if err := offscreen.Set(nil, rounds[round%2], nil); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGridUpdate measures retained updates. Keeping unchanged rows
// alongside dirty ones distinguishes reuse from a full screen rebuild.
func BenchmarkGridUpdate(b *testing.B) {
	for _, kind := range []string{"ascii", "wide", "ligature"} {
		for _, n := range []int{0, 1, 40} {
			b.Run(fmt.Sprintf("%s/%d", kind, n), func(b *testing.B) {
				r, err := NewOffscreen(940, 640, 2, Color{Alpha: 1})
				if err != nil {
					b.Skipf("no Metal device: %v", err)
				}
				defer r.Close()
				a, c := gridLabels(kind == "wide"), gridLabels(kind == "wide")
				for i := range a {
					if kind == "ligature" {
						for j := range a[i].Runs {
							a[i].Runs[j].Ligatures = true
							c[i].Runs[j].Ligatures = true
						}
					}
					if i < n {
						c[i].Value = "Z" + c[i].Value[1:]
					}
				}
				if err := r.Set(nil, a, nil); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					v := a
					if i%2 == 0 {
						v = c
					}
					if err := r.Set(nil, v, nil); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
