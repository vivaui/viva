package diagram_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/diagram"
)

// open shows two boxes on a surface of 420 by 220 in a window of the given size.
func open(t *testing.T, d *diagram.Diagram, width, height int) *app.Driver {
	t.Helper()
	spec := diagram.Spec{
		Label: "Plan", Margin: 20, Grid: 28,
		Nodes:   []diagram.Node{{Bounds: gfx.Rect{X: 20, Y: 20, Width: 100, Height: 40}, Label: "first"}, {Bounds: gfx.Rect{X: 300, Y: 160, Width: 100, Height: 40}, Label: "second"}},
		Edges:   []diagram.Edge{{From: 0, To: 1, Width: 2, Label: "12"}},
		Content: func(node int, zoom float32) { ui.Text([]string{"one", "two"}[node]).FontSize(12 * zoom) },
	}
	page := ui.NewPage(ui.PageConfig{View: func() { d.View(spec).Fill() }})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: width, Height: height}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint(t, driver)
	return driver
}

func paint(t *testing.T, driver *app.Driver) {
	t.Helper()
	for range 2 { // fitting waits for the size of the view
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
}

func bounds(t *testing.T, driver *app.Driver, label string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label {
			return hit.Bounds
		}
	}
	t.Fatalf("%s is not shown", label)
	return gfx.Rect{}
}

func TestAPressChoosesABox(t *testing.T) {
	var d diagram.Diagram
	driver := open(t, &d, 600, 400)
	if _, ok := d.Chosen(); ok {
		t.Error("a box is chosen at first")
	}
	if err := driver.Click(350, 180); err != nil {
		t.Fatal(err)
	}
	if node, ok := d.Chosen(); !ok || node != 1 {
		t.Errorf("box %d is chosen, %v", node, ok)
	}
	d.Reset()
	if _, ok := d.Chosen(); ok {
		t.Error("Reset keeps the choice")
	}
}

func TestFitShowsAllOfIt(t *testing.T) {
	var d diagram.Diagram
	driver := open(t, &d, 315, 400)
	d.Fit()
	paint(t, driver)
	if zoom := d.Zoom(); zoom != 0.75 {
		t.Errorf("a view three quarters as wide is zoomed by %v", zoom)
	}
	if at := bounds(t, driver, "second"); at.X != 225 || at.Width != 75 {
		t.Errorf("the second box is at %+v", at)
	}
	for range 20 {
		d.ZoomBy(0.15)
	}
	if d.Zoom() != diagram.MaxZoom {
		t.Errorf("the zoom went to %v", d.Zoom())
	}
}

func TestADragMovesTheSurface(t *testing.T) {
	var d diagram.Diagram
	driver := open(t, &d, 200, 100)
	before := bounds(t, driver, "first")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(driver.Press(150, 80, gfx.PointerButtonPrimary))
	must(driver.Move(140, 75))
	must(driver.Move(120, 50))
	paint(t, driver)
	// The view cuts its left and upper edges off.
	if after := bounds(t, driver, "first"); after.X+after.Width != before.X+before.Width-30 || after.Y+after.Height != before.Y+before.Height-30 {
		t.Errorf("the first box went from %+v to %+v", before, after)
	}
	must(driver.Move(900, 900)) // no further than the start
	must(driver.Release(900, 900, gfx.PointerButtonPrimary))
	must(driver.Move(100, 40))
	paint(t, driver)
	if after := bounds(t, driver, "first"); after != before {
		t.Errorf("the first box went from %+v to %+v", before, after)
	}
}
