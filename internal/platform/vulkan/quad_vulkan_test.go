//go:build linux

package vulkan

import (
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestLabelQuadVerticesAndScissor(t *testing.T) {
	if size := unsafe.Sizeof(vulkanLabelVertex{}); size != vkLabelVertexBytes {
		t.Fatalf("vulkanLabelVertex size = %d, want %d", size, vkLabelVertexBytes)
	}
	if unsafe.Offsetof(vulkanLabelVertex{}.UV) != 8 || unsafe.Offsetof(vulkanLabelVertex{}.Tint) != 16 {
		t.Fatal("vulkanLabelVertex attribute offsets mismatch")
	}
	if pushBytes := unsafe.Sizeof(vulkanScratch{}.textFrame) + 32; pushBytes > 128 {
		t.Fatalf("text push constants = %d bytes, exceeds Vulkan 128-byte minimum", pushBytes)
	}

	quad := [4]gfx.Point{{X: 50, Y: 20}, {X: 90, Y: 40}, {X: 30, Y: 80}, {X: 70, Y: 100}}
	tint := [4]platform.Color{
		{Red: 1, Alpha: 1},
		{Green: 1, Alpha: 1},
		{Blue: 1, Alpha: 1},
		{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	label := platform.TextLabel{
		Value: "Hi", X: 0, Y: 0, Width: 20, Height: 10, Mono: true,
		Runs:    []gfx.TextRun{{Column: 0, Cells: 2}},
		HasQuad: true, Quad: quad, Tint: tint,
	}
	extent := vkExtent2D{Width: 200, Height: 200}
	got, visible := labelScissor(label, 1, extent)
	want := vkRect2D{Offset: [2]int32{30, 20}, Extent: vkExtent2D{Width: 60, Height: 80}}
	if !visible || got != want {
		t.Fatalf("quad scissor (ignoring Runs clamp) = %+v, %v; want %+v", got, visible, want)
	}

	var verts [vkLabelVertices]vulkanLabelVertex
	writeLabelVertices(&verts, label, [4]float32{0, 0, 20, 10})
	if verts[0].Pixel != [2]float32{50, 20} || verts[2].Pixel != [2]float32{30, 80} || verts[4].Pixel != [2]float32{70, 100} {
		t.Fatalf("convex vertex order = %+v", verts)
	}
	if verts[0].Tint != [4]float32{1, 0, 0, 1} || verts[1].Tint != [4]float32{0, 1, 0, 1} {
		t.Fatalf("vertex tints = %+v", verts)
	}

	// Concave dart flips diagonal to {0, 1, 3, 0, 3, 2} matching label_geometry.h.
	label.Quad = [4]gfx.Point{{}, {X: 100}, {Y: 100}, {X: 20, Y: 20}}
	if order := labelVertexOrder(label.Quad); order != [6]int{0, 1, 3, 0, 3, 2} {
		t.Fatalf("concave diagonal order = %v, want [0 1 3 0 3 2]", order)
	}

	// Transitioning HasQuad triggers textureContentChanged; animating Quad/Tint does not.
	plain := label
	plain.HasQuad = false
	if !textureContentChanged(plain, label) {
		t.Fatal("HasQuad transition did not invalidate texture content")
	}
	moved := label
	moved.Quad[0].X += 10
	if textureContentChanged(label, moved) {
		t.Fatal("animating Quad invalidated texture content")
	}
}

func TestQuadKeepsMonoSourceWidth(t *testing.T) {
	l := platform.TextLabel{HasQuad: true, Mono: true, Value: "x", FontSize: 16, Width: 200, Height: 20}
	if got := LabelRasterWidth(l, 1, 20); got != 200 {
		t.Fatalf("shortened quad texture to %d", got)
	}
}
