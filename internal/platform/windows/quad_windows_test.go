//go:build windows

package windows

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

func TestLabelQuadScissorDamageAndFrame(t *testing.T) {
	quad := [4]gfx.Point{{X: 50, Y: 20}, {X: 90, Y: 40}, {X: 30, Y: 80}, {X: 70, Y: 100}}
	tint := [4]platform.Color{
		{Red: 1, Alpha: 1},
		{Green: 1, Alpha: 1},
		{Blue: 1, Alpha: 1},
		{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	label := platform.TextLabel{
		Value: "Hi", X: 0, Y: 0, Width: 20, Height: 10,
		HasQuad: true, Quad: quad, Tint: tint,
	}
	gotScissor, visible := labelScissor(label, 1, 200, 200)
	wantScissor := scissorRect{Left: 30, Top: 20, Right: 90, Bottom: 100}
	if !visible || gotScissor != wantScissor {
		t.Fatalf("unclipped quad scissor = %+v, %v; want %+v", gotScissor, visible, wantScissor)
	}
	if box := labelDamageBox(&label, 1, 200, 200); box != (render.Scissor{Left: 30, Top: 20, Right: 90, Bottom: 100}) {
		t.Fatalf("labelDamageBox = %+v, want quad bounds", box)
	}

	label.Clipped = true
	label.Clip = gfx.Rect{X: 40, Y: 30, Width: 40, Height: 50}
	gotScissor, visible = labelScissor(label, 1.5, 200, 200)
	wantScissor = scissorRect{Left: 60, Top: 45, Right: 120, Bottom: 120}
	if !visible || gotScissor != wantScissor {
		t.Fatalf("clipped quad scissor at 1.5x = %+v, %v; want %+v", gotScissor, visible, wantScissor)
	}

	mode, packedQuad, packedTint := quadTextFrame(label)
	if mode != 2 {
		t.Fatalf("convex quad mode = %d, want 2", mode)
	}
	if packedQuad[0] != [4]float32{50, 20, 0, 0} || packedQuad[3] != [4]float32{70, 100, 1, 1} {
		t.Fatalf("packedQuad = %v", packedQuad)
	}
	if packedTint[0] != [4]float32{1, 0, 0, 1} || packedTint[2] != [4]float32{0, 0, 1, 1} {
		t.Fatalf("packedTint = %v", packedTint)
	}

	// Concave dart flips diagonal to mode 3 matching label_geometry.h.
	label.Quad = [4]gfx.Point{{}, {X: 100}, {Y: 100}, {X: 20, Y: 20}}
	mode, _, _ = quadTextFrame(label)
	if mode != 3 {
		t.Fatalf("concave quad mode = %d, want 3", mode)
	}
}

func TestQuadKeepsSourceMargins(t *testing.T) {
	l := labelTexture{label: platform.TextLabel{HasQuad: true, Value: "x", FontSize: 16, Width: 200, Height: 20}}
	var r renderer
	if _, eligible := r.pictureKey(&l, 1, 0, 200, 20); eligible {
		t.Fatal("trimmed pictures cannot be stretched onto a quad")
	}
}
