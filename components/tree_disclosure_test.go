package components

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// A tree that ships its own disclosure arrows keeps its rows in step: the column the
// arrow takes is the one the application asked for, and a leaf keeps only the indent.
func TestTreeDisclosureSlotMovesRowContent(t *testing.T) {
	var canvas gfx.Canvas
	tree := BeginTree(&canvas, gfx.LightTheme(), gfx.Rect{Width: 320, Height: 240}).RowHeight(24).Indent(20)
	tree = tree.Disclosure(TreeDisclosure{Slot: 17, Size: 16})
	branch := tree.Item(TreeItem{ID: gfx.Item(1), DisclosureID: gfx.Item(2), Label: "src", Branch: true, Expanded: true})
	if branch.Content.X != 17 {
		t.Fatalf("content X = %v, want the requested 17 point slot", branch.Content.X)
	}

	leaf := tree.Item(TreeItem{ID: gfx.Item(3), Label: "app.go", Depth: 1})
	if leaf.Content.X != 20 {
		t.Fatalf("leaf content X = %v, want one 20 point indent", leaf.Content.X)
	}
}

func TestTreeDisclosureUsesEachIconRepresentation(t *testing.T) {
	bitmap := gfx.Bitmap{Width: 2, Height: 2, Stride: 8, Pix: make([]byte, 16)}
	layer := gfx.Icon{ViewBox: 2, Layers: []gfx.IconLayer{{
		Fill:     gfx.Color{Red: 1, Alpha: 1},
		Commands: []gfx.PathCommand{gfx.MoveTo(0, 0), gfx.LineTo(2, 0), gfx.LineTo(0, 2), gfx.ClosePath()},
	}}}
	raster := gfx.Icon{ViewBox: 2, Bitmap: &bitmap}
	vector := gfx.Icon{ViewBox: 2, Commands: []gfx.PathCommand{
		gfx.MoveTo(0, 0), gfx.LineTo(2, 0), gfx.LineTo(0, 2), gfx.ClosePath(),
	}}
	for name, icon := range map[string]gfx.Icon{"layer": layer, "bitmap": raster, "vector": vector} {
		for _, expanded := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/collapsed", true: "/expanded"}[expanded], func(t *testing.T) {
				var actual, expected gfx.Canvas
				style := TreeDisclosure{Collapsed: icon, Expanded: icon}
				tree := BeginTree(&actual, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100}).Disclosure(style)
				bounds := gfx.Rect{X: 10, Y: 15, Width: 20, Height: 20}
				color := gfx.Color{Alpha: 1}
				tree.paintDisclosure(bounds, expanded, color)
				paintChevronSized(&expected, &icon, bounds, 16, color)
				if !reflect.DeepEqual(actual.Triangles(), expected.Triangles()) ||
					!reflect.DeepEqual(actual.Images(), expected.Images()) {
					t.Fatal("tree did not paint the custom disclosure icon")
				}
			})
		}
	}
	for _, expanded := range []bool{false, true} {
		var actual, expected gfx.Canvas
		tree := BeginTree(&actual, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100})
		bounds, color := (gfx.Rect{Width: 20, Height: 20}), (gfx.Color{Alpha: 1})
		tree.paintDisclosure(bounds, expanded, color)
		paintTreeChevron(&expected, bounds, expanded, color)
		if !reflect.DeepEqual(actual.Triangles(), expected.Triangles()) {
			t.Fatal("unset disclosure no longer paints the default chevron")
		}
	}
}

// Leaving the disclosure option out keeps Viva's own chevron column, so a tree that
// sets nothing looks and lays out as before.
func TestTreeDisclosureDefaultsToTheChevronColumn(t *testing.T) {
	var canvas gfx.Canvas
	tree := BeginTree(&canvas, gfx.LightTheme(), gfx.Rect{Width: 320, Height: 240}).RowHeight(24).Indent(20)
	branch := tree.Item(TreeItem{ID: gfx.Item(1), DisclosureID: gfx.Item(2), Label: "src", Branch: true})
	if branch.Content.X != 24 {
		t.Fatalf("content X = %v, want the 24 point chevron column", branch.Content.X)
	}
}

func TestTreeDisclosureCanBeHidden(t *testing.T) {
	var canvas gfx.Canvas
	tree := BeginTree(&canvas, gfx.LightTheme(), gfx.Rect{Width: 320, Height: 240}).RowHeight(24).Indent(20)
	tree = tree.Disclosure(TreeDisclosure{Hidden: true})
	branch := tree.Item(TreeItem{ID: gfx.Item(1), DisclosureID: gfx.Item(2), Label: "src", Branch: true, Depth: 1})
	if branch.Content.X != 20 || len(canvas.Triangles()) > 0 {
		t.Fatalf("content X = %v with %d triangles, want the indent alone", branch.Content.X, len(canvas.Triangles()))
	}
}
