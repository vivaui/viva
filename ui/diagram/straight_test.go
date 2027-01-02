package diagram_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/diagram"
)

func apart(a, b gfx.Point) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }

func TestStraightLinesRunFromRimToRim(t *testing.T) {
	nodes := []diagram.Node{{Bounds: gfx.Rect{X: 0, Y: 0, Width: 40, Height: 40}}, {Bounds: gfx.Rect{X: 300, Y: 0, Width: 40, Height: 40}}}
	routes := diagram.StraightRoutes(nodes, []diagram.Edge{{From: 0, To: 1}})
	if got := routes[0]; len(got) != 2 || got[0] != (gfx.Point{X: 40, Y: 20}) || got[1] != (gfx.Point{X: 299, Y: 20}) {
		t.Errorf("the line runs %v", got)
	}
	if head := diagram.ArrowHead(routes[0], 10); head[0] != (gfx.Point{X: 299, Y: 20}) || head[1].X != 289 || head[1].Y == head[2].Y {
		t.Errorf("the arrow is %v", head)
	}
	routes = diagram.StraightRoutes(nodes, []diagram.Edge{{From: 0, To: 1}, {From: 1, To: 0}, {From: 0, To: 1}, {From: 1, To: 1}})
	var middles []gfx.Point
	for _, route := range routes {
		middles = append(middles, diagram.Along(route, 0.5))
	}
	for i := range middles {
		for j := range i {
			if apart(middles[i], middles[j]) < 20 {
				t.Errorf("the lines %d and %d run together at %v", i, j, middles[i])
			}
		}
	}
	if middles[3].Y >= 0 {
		t.Errorf("the loop is at %v, and not over its box", middles[3])
	}
}

func TestSpreadKeepsBoxesApartAndJoinedOnesClose(t *testing.T) {
	sizes := make([]gfx.Size, 30)
	for i := range sizes {
		sizes[i] = gfx.Size{Width: 40, Height: 40}
	}
	// Two stars, and some boxes alone.
	var edges [][2]int
	for i := 1; i < 10; i++ {
		edges = append(edges, [2]int{0, i}, [2]int{10, 10 + i})
	}
	places := diagram.Spread(nil, sizes, edges, nil, 120)
	for i := range places {
		for j := range i {
			if apart(places[i], places[j]) < 50 {
				t.Errorf("%d and %d are at %v and %v", i, j, places[i], places[j])
			}
		}
	}
	for _, edge := range edges {
		if far := apart(places[edge[0]], places[edge[1]]); far > 300 {
			t.Errorf("the joined boxes %v are %v apart", edge, far)
		}
	}
	again := diagram.Spread(nil, sizes, edges, nil, 120)
	for i := range again {
		if again[i] != places[i] {
			t.Fatalf("%d is at %v and then at %v", i, places[i], again[i])
		}
	}
	fixed := make([]bool, 30)
	fixed[3] = true
	if moved := diagram.Spread(places, sizes, edges[:4], fixed, 120); apart(moved[3], places[3]) > 0.01 {
		t.Errorf("a fixed box went from %v to %v", places[3], moved[3])
	}
}

func TestStraightLinesAreChosen(t *testing.T) {
	var d diagram.Diagram
	nodes := []diagram.Node{{Bounds: gfx.Rect{X: 20, Y: 20, Width: 40, Height: 40}, Label: "a"}, {Bounds: gfx.Rect{X: 320, Y: 220, Width: 40, Height: 40}, Label: "b"}}
	page := ui.NewPage(ui.PageConfig{View: func() {
		d.View(diagram.Spec{Label: "Graph", Margin: 20, Free: true, Straight: true, Nodes: nodes,
			Edges: []diagram.Edge{{From: 0, To: 1, Width: 2, Label: "KNOWS"}}, Content: func(int, float32) {}}).Fill()
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint(t, driver)
	if err := driver.Click(110, 90); err != nil { // on the line, far from any axis
		t.Fatal(err)
	}
	if edge, ok := d.ChosenEdge(); !ok || edge != 0 {
		t.Errorf("a click on the line chose %d, %v", edge, ok)
	}
	if err := driver.Click(300, 60); err != nil {
		t.Fatal(err)
	}
	if edge, ok := d.ChosenEdge(); ok {
		t.Errorf("a click beside the line chose %d", edge)
	}
}

func TestLabelsTurnWithTheirLines(t *testing.T) {
	// From the lower right to the upper left: the label rises to the right of its line, and
	// is not upside down.
	nodes := []diagram.Node{{Bounds: gfx.Rect{X: 320, Y: 220, Width: 40, Height: 40}, Label: "a"}, {Bounds: gfx.Rect{X: 20, Y: 20, Width: 40, Height: 40}, Label: "b"}}
	var d diagram.Diagram
	var turned []gfx.Text
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().DrawOver(func(context *ui.DrawContext) { turned = context.Canvas.Texts() }).Children(func() {
			d.View(diagram.Spec{Label: "Graph", Margin: 20, Free: true, Straight: true, TurnLabels: true, Nodes: nodes,
				Edges: []diagram.Edge{{From: 0, To: 1, Width: 2, Label: "KNOWS"}}, Content: func(int, float32) {}}).Fill()
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint(t, driver)
	for _, text := range turned {
		if text.Value != "KNOWS" {
			continue
		}
		top := gfx.Point{X: text.Quad[1].X - text.Quad[0].X, Y: text.Quad[1].Y - text.Quad[0].Y}
		if !text.HasQuad || top.X <= 0 || math.Abs(float64(top.Y/top.X)-2.0/3) > 0.05 {
			t.Errorf("the label is not along its line: %v", text.Quad)
		}
		return
	}
	t.Fatalf("no label among %d texts", len(turned))
}
