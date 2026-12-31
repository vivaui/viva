package diagram_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/diagram"
)

type tables struct {
	diagram.Diagram
	driver         *app.Driver
	nodes          []diagram.Node
	moved, doubled []int
	grip           gfx.Rect
}

func openTables(t *testing.T) *tables {
	t.Helper()
	m := &tables{grip: gfx.Rect{X: 20, Y: 260, Width: 200, Height: 30}, nodes: []diagram.Node{
		{Bounds: gfx.Rect{X: 20, Y: 20, Width: 100, Height: 80}, Label: "orders"},
		{Bounds: gfx.Rect{X: 300, Y: 160, Width: 100, Height: 80}, Label: "people"},
		{Bounds: gfx.Rect{X: 2000, Y: 20, Width: 100, Height: 80}, Label: "far"},
	}}
	page := ui.NewPage(ui.PageConfig{View: func() {
		m.View(diagram.Spec{
			Label: "Tables", Margin: 20, Free: true, MinZoom: 0.05, MaxZoom: 2, Nodes: m.nodes,
			Edges:    []diagram.Edge{{From: 0, To: 1, Width: 2, Start: "N", End: "1", Dashed: true}, {From: 1, To: 1, Width: 2, FromAt: 20, ToAt: 60}},
			Content:  func(node int, zoom float32) { ui.Text(m.nodes[node].Label).FontSize(12 * zoom) },
			Grips:    []diagram.Node{{Bounds: m.grip, Label: "grip"}},
			MoveGrip: func(_ int, to gfx.Point) { m.grip.X, m.grip.Y = to.X, to.Y },
			Move:     func(node int, to gfx.Point) { m.nodes[node].Bounds.X, m.nodes[node].Bounds.Y = to.X, to.Y },
			Moved:    func(node int) { m.moved = append(m.moved, node) },
			Open:     func(node int) { m.doubled = append(m.doubled, node) },
		}).Basis(0).Grow(1).FillWidth()
		m.Overview("Overview", diagram.OverviewColors{Node: gfx.RGB(200, 200, 200), Shade: gfx.RGBA(0, 0, 0, 0.2)}).Size(200, 100)
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	m.driver = driver
	paint(t, driver)
	return m
}

func (m *tables) drag(t *testing.T, x, y, toX, toY float32) {
	t.Helper()
	for _, err := range []error{
		m.driver.Press(x, y, gfx.PointerButtonPrimary), m.driver.Move((x+toX)/2, (y+toY)/2), m.driver.Move(toX, toY),
		m.driver.Release(toX, toY, gfx.PointerButtonPrimary),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	paint(t, m.driver)
}

func TestADragMovesABox(t *testing.T) {
	m := openTables(t)
	m.drag(t, 70, 60, 72, 61) // a click that shook
	if node, ok := m.Chosen(); !ok || node != 0 || len(m.moved) > 0 {
		t.Fatalf("box %d is chosen, %v were moved", node, m.moved)
	}
	m.ZoomTo(0.5)
	paint(t, m.driver)
	at := bounds(t, m.driver, "people")
	m.drag(t, at.X+20, at.Y+20, at.X+30, at.Y-10)
	if r := m.nodes[1].Bounds; r.X != 320 || r.Y != 100 || len(m.moved) != 1 {
		t.Fatalf("the box is at %+v, %v were moved", r, m.moved)
	}
	m.drag(t, 30, 30, -500, -500)
	if r := m.nodes[0].Bounds; r.X != 0 || r.Y != 0 {
		t.Fatalf("the box left the surface: %+v", r)
	}
}

func TestALineIsChosenAndDropped(t *testing.T) {
	m := openTables(t)
	if err := m.driver.Click(200, 62); err != nil { // near the first part of the line
		t.Fatal(err)
	}
	if edge, ok := m.ChosenEdge(); !ok || edge != 0 {
		t.Fatalf("line %d is chosen, %v", edge, ok)
	}
	if err := m.driver.Click(500, 280); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.ChosenEdge(); ok {
		t.Fatal("a press beside everything keeps the choice")
	}
	for _, hit := range m.driver.Snapshot().Hits {
		if hit.Label == "far" {
			t.Fatal("a box out of view is declared")
		}
	}
}

func TestTheWheelZoomsAroundThePointer(t *testing.T) {
	m := openTables(t)
	before := bounds(t, m.driver, "people")
	if err := m.driver.Scroll(gfx.ScrollEvent{X: before.X, Y: before.Y, DeltaY: -100}); err != nil {
		t.Fatal(err)
	}
	paint(t, m.driver)
	after := bounds(t, m.driver, "people")
	if m.Zoom() <= 1 || after.Width <= before.Width || max(after.X-before.X, before.X-after.X) > 1 { // there is nothing to scroll down to
		t.Fatalf("zoomed by %v, the box went from %+v to %+v", m.Zoom(), before, after)
	}
}

func TestLinesGoAroundBoxesAboveEachOther(t *testing.T) {
	nodes := []diagram.Node{{Bounds: gfx.Rect{Width: 100, Height: 40}}, {Bounds: gfx.Rect{X: 10, Y: 100, Width: 100, Height: 40}}, {Bounds: gfx.Rect{X: -300, Width: 100, Height: 40}}}
	edges := []diagram.Edge{{From: 0, To: 1}, {From: 0, To: 2}, {From: 0, To: 0, FromAt: 5, ToAt: 30}}
	if points := diagram.Route(nodes, edges, 0); points[0].X != 100 || points[3].X != 110 || points[1].X <= 110 {
		t.Errorf("above: %v", points)
	}
	if points := diagram.Route(nodes, edges, 1); len(points) != 2 || points[0].X != 0 || points[1].X != -200 {
		t.Errorf("to the left: %v", points)
	}
	if points := diagram.Route(nodes, edges, 2); points[0].Y != 5 || points[3].Y != 30 || points[1].X <= 100 {
		t.Errorf("to itself: %v", points)
	}
}

func TestLayoutRunsLinesToTheRight(t *testing.T) {
	size := gfx.Size{Width: 100, Height: 50}
	sizes := []gfx.Size{size, size, size, size, size, size}
	// 0 to 1 to 2 and back to 0, 0 to 2, and 3 to itself; 4 and 5 have no lines.
	places := diagram.Layout(sizes, [][2]int{{0, 1}, {1, 2}, {2, 0}, {0, 2}, {3, 3}}, diagram.Gaps{Across: 40, Down: 20, Margin: 10, Width: 250})
	if places[1].X <= places[0].X && places[2].X <= places[1].X {
		t.Errorf("no line runs to the right: %v", places)
	}
	for i := range places {
		for j := range i {
			a, b := places[i], places[j]
			if max(a.X-b.X, b.X-a.X) < 100 && max(a.Y-b.Y, b.Y-a.Y) < 50 {
				t.Errorf("%d and %d cover each other: %v", i, j, places)
			}
		}
	}
	if places[3].Y <= places[0].Y || places[5].Y <= places[4].Y {
		t.Errorf("the boxes without lines are not below in rows: %v", places)
	}
}

func TestAGripIsDragged(t *testing.T) {
	m := openTables(t)
	m.drag(t, 60, 270, 90, 250)
	if m.grip.X != 50 || m.grip.Y != 240 || len(m.moved) > 0 {
		t.Fatalf("the grip is at %+v, %v were moved", m.grip, m.moved)
	}
	if _, ok := m.Chosen(); ok {
		t.Fatal("a grip was chosen")
	}
}

func TestAPressOnTheOverviewMovesTheView(t *testing.T) {
	m := openTables(t)
	at := bounds(t, m.driver, "Overview")
	if err := m.driver.Click(at.X+at.Width-4, at.Y+at.Height/2); err != nil {
		t.Fatal(err)
	}
	paint(t, m.driver)
	bounds(t, m.driver, "far") // it is in view now
}

func TestLinesGoAroundWhatIsBetween(t *testing.T) {
	box := func(x, y float32) diagram.Node {
		return diagram.Node{Bounds: gfx.Rect{X: x, Y: y, Width: 100, Height: 100}}
	}
	nodes := []diagram.Node{box(0, 0), box(200, 0), box(400, 0), box(200, 160)}
	points := diagram.Route(nodes, []diagram.Edge{{From: 0, To: 2}}, 0)
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if a.X != b.X && a.Y != b.Y {
			t.Fatalf("the line is not along the axes: %v", points)
		}
		for _, r := range []gfx.Rect{nodes[1].Bounds, nodes[3].Bounds} {
			if max(a.X, b.X) > r.X && min(a.X, b.X) < r.X+r.Width && max(a.Y, b.Y) > r.Y && min(a.Y, b.Y) < r.Y+r.Height {
				t.Fatalf("the line runs through a box: %v", points)
			}
		}
	}
	if len(points) != 6 || points[2].Y >= 160 {
		t.Fatalf("it takes a detour: %v", points)
	}
}
