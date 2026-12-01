//go:build darwin && vivahead && !ios

package darwin

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func cpuTestScene() ([]render.Rectangle, []platform.TextLabel) {
	rectangles := []render.Rectangle{{
		Bounds: scene.Rect{X: 0, Y: 0, Width: 60, Height: 30},
		Color:  scene.Color{Blue: 1, Alpha: 1},
		Layer:  0,
	}}
	labels := []platform.TextLabel{{
		Value: "Hi", X: 4, Y: 6, Width: 40, Height: 18, FontSize: 13,
		Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, Layer: 1,
	}}
	return rectangles, labels
}

// A machine with no Metal device renders a screenshot on the CPU: the shapes
// are the rasterizer's and the glyphs are CoreText's.
func TestCPUOffscreenRendersShapesAndText(t *testing.T) {
	offscreen, err := NewCPUOffscreen(60, 30, 1, Color{Alpha: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer offscreen.Close()
	rectangles, labels := cpuTestScene()
	if err := offscreen.Set(rectangles, labels, nil); err != nil {
		t.Fatal(err)
	}
	pixels, width, height, err := offscreen.Render()
	if err != nil {
		t.Fatal(err)
	}
	if width != 60 || height != 30 {
		t.Fatalf("render size %dx%d, want 60x30", width, height)
	}
	// A corner of the page outside the label is the rectangle's blue.
	corner := pixels[(2*width+50)*4:]
	if corner[0] != 255 || corner[2] != 0 {
		t.Fatalf("page pixel = %v, want the blue rectangle", corner[:4])
	}
	// The label's line has white ink over the page: some pixel in its box is
	// brighter than the page and the clear color.
	ink := 0
	for y := 6; y < 24; y++ {
		for x := 4; x < 44; x++ {
			offset := (y*width + x) * 4
			if pixels[offset] > 40 || pixels[offset+1] > 40 || pixels[offset+2] > 200 {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Fatal("the label left no ink on the page")
	}
}

// The native editor's picture is part of the screenshot: with an editor shown,
// its box differs from the same scene without one.
func TestCPUOffscreenDrawsTheEditorOverlay(t *testing.T) {
	render := func(input *TextInput) []byte {
		t.Helper()
		offscreen, err := NewCPUOffscreen(60, 30, 1, Color{Alpha: 1})
		if err != nil {
			t.Fatal(err)
		}
		defer offscreen.Close()
		rectangles, labels := cpuTestScene()
		if err := offscreen.Set(rectangles, labels, input); err != nil {
			t.Fatal(err)
		}
		pixels, _, _, err := offscreen.Render()
		if err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	plain := render(nil)
	editor := &TextInput{
		X: 4, Y: 2, Width: 40, Height: 18, FontSize: 13,
		Color: Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		State: TextState{Value: "M"},
		OnEvent: func(platform.TextEvent) (platform.TextState, error) {
			return platform.TextState{Value: "M"}, nil
		},
	}
	withInput := render(editor)
	differing := 0
	for offset := 0; offset+3 < len(withInput); offset += 4 {
		if withInput[offset] != plain[offset] || withInput[offset+1] != plain[offset+1] || withInput[offset+2] != plain[offset+2] || withInput[offset+3] != plain[offset+3] {
			differing++
		}
	}
	if differing == 0 {
		t.Fatal("the editor's picture changed no pixel")
	}
}

func cpuBenchmarkScene() ([]render.Rectangle, []platform.TextLabel) {
	rectangles := make([]render.Rectangle, 0, 200)
	for index := 0; index < 200; index++ {
		rectangles = append(rectangles, render.Rectangle{
			Bounds: scene.Rect{X: float32(index % 20 * 50), Y: float32(index / 20 * 70), Width: 40, Height: 30},
			Color:  scene.Color{Red: 0.2, Green: 0.4, Blue: 0.6, Alpha: 1},
			Layer:  uint16(index % 3),
		})
	}
	labels := make([]platform.TextLabel, 0, 20)
	for index := 0; index < 20; index++ {
		labels = append(labels, platform.TextLabel{
			Value: "Open host 192.168.1.20", X: 8, Y: float32(index*30 + 6), Width: 300, Height: 18,
			FontSize: 13, Color: platform.Color{Alpha: 1}, Layer: 3,
		})
	}
	return rectangles, labels
}

// cpuTerminalScene is a terminal-shaped page: one dark rectangle and forty
// fixed-pitch lines, the text a terminal repaint carries.
func cpuTerminalScene() ([]render.Rectangle, []platform.TextLabel) {
	rectangles := []render.Rectangle{{
		Bounds: scene.Rect{Width: 1000, Height: 700},
		Color:  scene.Color{Red: 0.05, Green: 0.05, Blue: 0.08, Alpha: 1},
	}}
	labels := make([]platform.TextLabel, 0, 40)
	line := "cogagent@host ~ % seq 1 30000 0123456789 abcdefghijklmnopqrstuvwxyz"
	for index := 0; index < 40; index++ {
		labels = append(labels, platform.TextLabel{
			Value: line, X: 8, Y: float32(index * 17), Width: 980, Height: 16,
			FontSize: 12, Mono: true, CellWidth: 7.2,
			Color: platform.Color{Red: 0.85, Green: 0.85, Blue: 0.85, Alpha: 1}, Layer: 1,
		})
	}
	return rectangles, labels
}

// A steady frame of the CPU offscreen renderer: the same scene again, as a
// screenshot loop draws it.
func BenchmarkCPUOffscreenSteadyFrame(b *testing.B) {
	offscreen, err := NewCPUOffscreen(1000, 700, 1, Color{Alpha: 1})
	if err != nil {
		b.Fatal(err)
	}
	defer offscreen.Close()
	rectangles, labels := cpuBenchmarkScene()
	if err := offscreen.Set(rectangles, labels, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for ben := 0; ben < b.N; ben++ {
		if err := offscreen.Set(rectangles, labels, nil); err != nil {
			b.Fatal(err)
		}
		if _, _, _, err := offscreen.Render(); err != nil {
			b.Fatal(err)
		}
	}
}

// A terminal-shaped frame of the CPU offscreen renderer.
func BenchmarkCPUOffscreenTerminalFrame(b *testing.B) {
	offscreen, err := NewCPUOffscreen(1000, 700, 1, Color{Alpha: 1})
	if err != nil {
		b.Fatal(err)
	}
	defer offscreen.Close()
	rectangles, labels := cpuTerminalScene()
	if err := offscreen.Set(rectangles, labels, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for ben := 0; ben < b.N; ben++ {
		if err := offscreen.Set(rectangles, labels, nil); err != nil {
			b.Fatal(err)
		}
		if _, _, _, err := offscreen.Render(); err != nil {
			b.Fatal(err)
		}
	}
}
