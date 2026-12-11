package ui_test

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/app"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The pointer moves from one row's button to the next on a page of 200 rows: the
// most frequent frame a desktop page paints. Only the two buttons' looks change,
// so a frame should cost what those two buttons paint, not the page.
func BenchmarkRows200HoverMove(b *testing.B) {
	m := newMemoModel(200)
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.Row().Children(func() { m.row(r) })
			}
		})
	}
	drawPage(page, canvas, view)
	var buttons []gfx.ID
	for _, hit := range canvas.Hits() {
		if hit.Role == gfx.RoleButton {
			buttons = append(buttons, hit.ID)
		}
	}
	if len(buttons) < 2 {
		b.Fatalf("the page declared %d buttons", len(buttons))
	}
	hover := func(id gfx.ID) {
		canvas.Reset()
		canvas.SetInteraction(id, gfx.ID{}, gfx.ID{}, false)
		canvas.BeginFrame()
		page.Draw(canvas, gfx.Rect{Width: 600, Height: 400}, view)
		canvas.EndFrame()
	}
	b.ReportAllocs()
	at := 0
	for b.Loop() {
		at = (at + 1) % 2
		hover(buttons[at])
	}
}

// scrolledRows is a page of n rows, none virtualized, each a label and a
// button, in a Scroll under a text field: a long settings or host page that is
// not a List. Only the rows in view can show.
type scrolledRows struct {
	labels []string
	query  string
}

func (m *scrolledRows) view() {
	ui.Column().Fill().Children(func() {
		ui.TextField(&m.query, "Search", "Search")
		ui.Scroll().Fill().Children(func() {
			for i := range m.labels {
				ui.KeyInt(i)
				ui.Row().Gap(8).PadSides(4, 8, 4, 8).Children(func() {
					ui.Text(m.labels[i]).Grow(1)
					ui.Button("Open")
				})
			}
		})
	})
}

func openScrolledRows(b *testing.B, n int) (*scrolledRows, *app.Driver, *app.Invalidator) {
	m := &scrolledRows{}
	for i := range n {
		m.labels = append(m.labels, fmt.Sprintf("Row %d", i))
	}
	invalidator := new(app.Invalidator)
	driver, err := app.NewDriver(desktop.Configure(ui.NewPage(ui.PageConfig{View: m.view}), app.Config{Width: 800, Height: 600, Invalidator: invalidator}), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(driver.Close)
	return m, driver, invalidator
}

// One label of 3,000 scrolled rows changes, out of view.
func BenchmarkScrolledRows3000Change(b *testing.B) {
	m, driver, invalidator := openScrolledRows(b, 3000)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.labels[1500] = labelsOf[i%2]
		invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			b.Fatal(err)
		}
	}
}

// The pointer moves from button to button over 3,000 scrolled rows.
func BenchmarkScrolledRows3000Hover(b *testing.B) {
	_, driver, _ := openScrolledRows(b, 3000)
	var points []gfx.Point
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Open" && !hit.IsLabel && len(points) < 5 {
			x, y := center(hit.Bounds)
			points = append(points, gfx.Point{X: x, Y: y})
		}
	}
	if len(points) < 5 {
		b.Fatalf("found %d buttons in view", len(points))
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if err := driver.Move(points[i%5].X, points[i%5].Y); err != nil {
			b.Fatal(err)
		}
	}
}

var labelsOf = [2]string{"Changed 0", "Changed 1"}
