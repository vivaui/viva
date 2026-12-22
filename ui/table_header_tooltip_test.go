package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A table whose columns carry HeaderTooltips shows each column's hint as a
// tooltip while the pointer rests on that column's heading: a data grid says what
// a column HOLDS, which the title alone cannot.
func TestTableHeaderTooltipsShowOnHeading(t *testing.T) {
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:         wholeRows{},
			Columns:        titledColumns(nil, []string{"Host", "Port"}, []bool{true, true}),
			HeaderTooltips: []string{"the server name", "the TCP port"},
		}).Width(400).Height(200)
	})
	d.rest("Host", 2*time.Second)
	if got := textTooltip(d); got != "the server name" {
		t.Fatalf("tooltip over the Host heading = %q, want %q", got, "the server name")
	}
	d.rest("Port", 2*time.Second)
	if got := textTooltip(d); got != "the TCP port" {
		t.Fatalf("tooltip over the Port heading = %q, want %q", got, "the TCP port")
	}
}

// A table without HeaderTooltips shows no tooltip on its heading: the field is
// additive, so a table that does not set it behaves exactly as before.
func TestTableWithoutHeaderTooltipsShowsNone(t *testing.T) {
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:  wholeRows{},
			Columns: titledColumns(nil, []string{"Host", "Port"}, []bool{true, true}),
		}).Width(400).Height(200)
	})
	d.rest("Host", 2*time.Second)
	if got := textTooltip(d); got != "" {
		t.Fatalf("a table without HeaderTooltips showed tooltip %q on its heading", got)
	}
}

// A page owns its hints even when its canvas is shared with a host frame.
// The host must neither duplicate them nor replace their requested side.
func TestEmbeddedPageOwnsItsTooltips(t *testing.T) {
	ui.InstallPainters()
	for _, heading := range []bool{false, true} {
		t.Run(map[bool]string{false: "button", true: "heading"}[heading], func(t *testing.T) {
			m := newPaneModel()
			var state ui.TableState
			m.pageView = func() {
				ui.Column().Pad(20).Children(func() {
					if heading {
						ui.Table(&state, ui.TableSpec{Source: wholeRows{}, Columns: titledColumns(nil, []string{"Host"}, []bool{true}), HeaderTooltips: []string{"embedded hint"}}).Width(300).Height(160)
					} else {
						ui.Button("Info").Tooltip("embedded hint").TooltipOn(ui.TooltipRight)
					}
				})
			}
			inv := new(app.Invalidator)
			driver, err := app.NewDriver(app.Config{Width: 640, Height: 480, Tree: &m.tree, Invalidator: inv, Paint: func(c *gfx.Canvas, s gfx.Size) {
				m.View.Draw(c, pageTheme, gfx.Rect{Width: s.Width, Height: s.Height}, func(f *ui.Frame) {
					f.Row().Fill().Children(func() {
						f.Button(m.sidebar.ID(1), "Outer").Tooltip("outer hint")
						pageSlot(f, m.page, m.pageView).Grow(1).FillHeight()
					})
				})
			}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			d := &pageDriver{t: t, driver: driver, page: m.page, invalidator: inv}
			label := "Info"
			if heading {
				label = "Host"
			}
			d.rest(label, 2*time.Second)
			if got := textTooltip(d); got != "embedded hint" {
				t.Fatalf("tooltip = %q, want one embedded hint", got)
			}
			if !heading {
				if tip := tipBounds(t, d); !beside(tip, d.hit(label).Bounds, ui.TooltipRight) {
					t.Fatalf("tooltip %v is not right of its child control", tip)
				}
			}
		})
	}
}

func BenchmarkTableHeadingTooltipOwnership(b *testing.B) {
	ui.InstallPainters()
	var tree gfx.Tree
	var view ui.View
	var state ui.TableState
	var frame *ui.Frame
	heads := tree.Feature("heads")
	canvas := benchCanvas()
	view.Draw(canvas, pageTheme, gfx.Rect{Width: 640, Height: 480}, func(f *ui.Frame) {
		frame = f
		f.Table(&state, ui.TableSpec{Header: heads, Source: wholeRows{}, Columns: titledColumns(nil, []string{"Host", "Port"}, []bool{true, true}), HeaderTooltips: []string{"server name", "TCP port"}}).Width(400).Height(200)
	})
	id := heads.At(1)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if !frame.HasTooltip(id) {
			b.Fatal("lost heading ownership")
		}
	}
}

// A Frame without a Page or another Tooltip must still paint its table hints.
func TestFrameTableOwnsItsHeadingTooltip(t *testing.T) {
	ui.InstallPainters()
	var tree gfx.Tree
	var view ui.View
	var state ui.TableState
	rows, heads := tree.Feature("rows"), tree.Feature("heads")
	inv := new(app.Invalidator)
	driver, err := app.NewDriver(app.Config{Width: 640, Height: 480, Tree: &tree, Invalidator: inv, Paint: func(c *gfx.Canvas, size gfx.Size) {
		view.Draw(c, pageTheme, gfx.Rect{Width: size.Width, Height: size.Height}, func(f *ui.Frame) {
			f.Table(&state, ui.TableSpec{Rows: rows, Header: heads, Source: wholeRows{}, Columns: titledColumns(nil, []string{"Host"}, []bool{true}), HeaderTooltips: []string{"server name"}}).Width(400).Height(200)
		})
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	d := &pageDriver{t: t, driver: driver, invalidator: inv}
	d.rest("Host", 2*time.Second)
	if got := textTooltip(d); got != "server name" {
		t.Fatalf("tooltip = %q", got)
	}
}
