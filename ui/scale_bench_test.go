package ui_test

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The scale benchmarks run one page at 100, 1,000 and 10,000 rows, each row a
// label and a button in a scroll area, through the app driver: what a frame
// costs as the page grows is the curve the engine is judged by. A frame that
// costs what changed, not what the page holds, is flat across the sizes.
//
//   - Change: one row's label changes, the window is woken and paints.
//   - Hover: the pointer moves between buttons, nothing else changes.
//
// Each form is the way a page is written: declared (a plain loop), Each (the
// list's rows keep themselves while their item is unchanged), Memo (a part per
// row reading its own tracked value).

var scaleSizes = []int{100, 1000, 10000}

type scaleRow struct {
	ID    int
	Label string
}

type scaleModel struct {
	rows   []scaleRow
	labels []ui.Var[string] // the Memo form reads its label as a tracked value
}

func newScaleModel(n int) *scaleModel {
	m := &scaleModel{rows: make([]scaleRow, n), labels: make([]ui.Var[string], n)}
	for i := range m.rows {
		label := "Row " + strconv.Itoa(i)
		m.rows[i] = scaleRow{ID: i, Label: label}
		m.labels[i].Set(label)
	}
	return m
}

func scaleRowKey(r scaleRow) int { return r.ID }

func (m *scaleModel) declared() {
	ui.Scroll().Fill().Children(func() {
		for i := range m.rows {
			ui.KeyInt(m.rows[i].ID)
			ui.Row().Gap(8).Children(func() {
				ui.Text(m.rows[i].Label).Grow(1)
				ui.Button("Open")
			})
		}
	})
}

func (m *scaleModel) each() {
	ui.Scroll().Fill().Children(func() {
		ui.Each(m.rows, scaleRowKey, func(r scaleRow) {
			ui.Row().Gap(8).Children(func() {
				ui.Text(r.Label).Grow(1)
				ui.Button("Open")
			})
		})
	})
}

func (m *scaleModel) lazy() {
	ui.Scroll().Lazy().Fill().Children(func() {
		ui.Each(m.rows, scaleRowKey, func(r scaleRow) {
			ui.Row().Gap(8).Children(func() {
				ui.Text(r.Label).Grow(1)
				ui.Button("Open")
			})
		})
	})
}

func (m *scaleModel) memo() {
	ui.Scroll().Fill().Children(func() {
		for i := range m.rows {
			label := &m.labels[i]
			ui.KeyInt(i)
			ui.Memo(func() {
				ui.Row().Gap(8).Children(func() {
					ui.Text(label.Get()).Grow(1)
					ui.Button("Open")
				})
			})
		}
	})
}

type scaleForm struct {
	name string
	view func(*scaleModel) func()
	// change makes one row's label different, as the form's model holds it.
	change func(m *scaleModel, row int, label string)
}

var scaleForms = []scaleForm{
	{"Declared", func(m *scaleModel) func() { return m.declared }, func(m *scaleModel, row int, label string) { m.rows[row].Label = label }},
	{"Each", func(m *scaleModel) func() { return m.each }, func(m *scaleModel, row int, label string) { m.rows[row].Label = label }},
	{"Memo", func(m *scaleModel) func() { return m.memo }, func(m *scaleModel, row int, label string) { m.labels[row].Set(label) }},
	{"LazyEach", func(m *scaleModel) func() { return m.lazy }, func(m *scaleModel, row int, label string) { m.rows[row].Label = label }},
}

func openScale(b *testing.B, form scaleForm, n int) (*scaleModel, *app.Driver, *app.Invalidator) {
	b.Helper()
	m := newScaleModel(n)
	invalidator := new(app.Invalidator)
	driver, err := app.NewDriver(desktop.Configure(ui.NewPage(ui.PageConfig{View: form.view(m)}), app.Config{Width: 800, Height: 600, Invalidator: invalidator}), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		b.Fatal(err)
	}
	return m, driver, invalidator
}

var scaleLabels = [2]string{"Changed 0", "Changed 1"}

func BenchmarkScaleChange(b *testing.B) {
	for _, form := range scaleForms {
		for _, n := range scaleSizes {
			b.Run(form.name+"/"+strconv.Itoa(n), func(b *testing.B) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				m, driver, invalidator := openScale(b, form, n)
				row := 3 // in view: the change is painted, not only declared
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					form.change(m, row, scaleLabels[i%2])
					invalidator.Invalidate()
					if err := driver.Pump(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkScaleHover(b *testing.B) {
	for _, form := range scaleForms {
		for _, n := range scaleSizes {
			b.Run(form.name+"/"+strconv.Itoa(n), func(b *testing.B) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				_, driver, _ := openScale(b, form, n)
				var points []gfx.Point
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label == "Open" && !hit.IsLabel && len(points) < 5 {
						points = append(points, gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2})
					}
				}
				if len(points) < 2 {
					b.Fatalf("found %d buttons in view", len(points))
				}
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if err := driver.Move(points[i%len(points)].X, points[i%len(points)].Y); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
