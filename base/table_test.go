package base_test

import (
	"fmt"
	"testing"

	. "github.com/vivaui/viva/base"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

var (
	tableScope  = tree.Sub(page, tree.Name("table-rows"))
	headerScope = tree.Sub(page, tree.Name("table-headers"))
)

var (
	tableTitles  = []string{"A", "B", "C"}
	allSortable  = []bool{true, true, true}
	tableColumns = []components.TableColumn{{Width: 120}, {Width: 90, Alignment: components.TableAlignCenter}, {Alignment: components.TableAlignRight}}
)

func sameCanvas(t *testing.T, Name string, flexed, direct *gfx.Canvas) {
	t.Helper()
	// A fully transparent rectangle is a paint record, not a pixel: the engine
	// skips one where a component records it (a line strip's empty fill, say).
	visible := func(in []gfx.Rectangle) []gfx.Rectangle {
		out := make([]gfx.Rectangle, 0, len(in))
		for _, rect := range in {
			if rect.Color.Alpha > 0 {
				out = append(out, rect)
			}
		}
		return out
	}
	if a, b := visible(flexed.Rectangles()), visible(direct.Rectangles()); len(a) != len(b) {
		t.Fatalf("%s: ui painted %d rectangles, the component %d", Name, len(a), len(b))
	} else {
		for i := range a {
			if a[i].Bounds != b[i].Bounds || a[i].Color != b[i].Color {
				t.Errorf("%s: rectangle %d is %+v, the component's %+v", Name, i, a[i], b[i])
			}
		}
	}
	if a, b := flexed.Texts(), direct.Texts(); len(a) != len(b) {
		t.Fatalf("%s: ui painted %d texts, the component %d", Name, len(a), len(b))
	} else {
		for i := range a {
			if a[i].Value != b[i].Value || a[i].Bounds != b[i].Bounds || a[i].Style != b[i].Style || a[i].ClipOf != b[i].ClipOf {
				t.Errorf("%s: text %d is %+v, the component's %+v", Name, i, a[i], b[i])
			}
		}
	}
	interactiveHits := func(canvas *gfx.Canvas) []gfx.Hit {
		out := make([]gfx.Hit, 0, len(canvas.Hits()))
		for _, hit := range canvas.Hits() {
			if hit.Container && hit.Role == gfx.RoleListBox {
				continue
			}
			out = append(out, hit)
		}
		return out
	}
	if a, b := interactiveHits(flexed), interactiveHits(direct); len(a) != len(b) {
		t.Fatalf("%s: ui declared %d hits, the component %d", Name, len(a), len(b))
	} else {
		for i := range a {
			if a[i].ID != b[i].ID || a[i].Bounds != b[i].Bounds || a[i].Label != b[i].Label {
				t.Errorf("%s: hit %d is %+v, the component's %+v", Name, i, a[i], b[i])
			}
		}
	}
	// Triangles are compared without Layer, as the rectangles are: the caller picks
	// the layer a component paints its overlay on (ui raises a select's list one
	// above the page's widget layer; a direct call names its own).
	if a, b := flexed.Triangles(), direct.Triangles(); len(a) != len(b) {
		t.Fatalf("%s: ui painted %d triangles, the component %d", Name, len(a), len(b))
	} else {
		for i := range a {
			x, y := a[i], b[i]
			if x.Points != y.Points || x.Color != y.Color || x.Shaded != y.Shaded || x.Shade != y.Shade ||
				x.EdgeMask != y.EdgeMask || x.ClipOf != y.ClipOf || x.HasClip != y.HasClip || x.Order != y.Order {
				t.Errorf("%s: triangle %d is %+v, the component's %+v", Name, i, x, y)
			}
		}
	}
}

// A Table looks exactly like the components.Table it is painted by: the same
// rectangles, texts and hit regions as the calls an application would make, in a
// table that is exactly as tall as its rows and in one that is taller.
func TestTableIsPaintedLikeTheComponent(t *testing.T) {
	theme := gfx.LightTheme()
	titles := []string{"Name", "State", "Total"}
	data := TableRows{{"Ada", "Active", "$42"}, {"Grace", "Idle", "$7"}, {"Linus", "Active", "$1,000"}, {"Ken", "Away", "$0"}}
	for _, height := range []float32{components.TableHeaderHeight(theme) + 4*components.TableRowHeight(theme), 300} {
		for _, hovered := range []int{-1, 1} {
			var state TableState
			state.Select(2)
			flexed, direct := testCanvas(), testCanvas()
			if hovered >= 0 {
				flexed.SetInteraction(tableScope.At(hovered), gfx.ID{}, gfx.ID{}, false)
				direct.SetInteraction(tableScope.At(hovered), gfx.ID{}, gfx.ID{}, false)
			}
			var view View
			view.Draw(flexed, theme, gfx.Rect{Width: 320, Height: height}, func(f *Frame) {
				f.Column().Children(func() {
					f.Table(&state, TableSpec{Rows: tableScope, Columns: titledColumns(tableColumns, titles, nil), Source: &data}).Height(height)
				})
			})
			table := components.BeginTable(direct, theme, gfx.Rect{Width: 320, Height: height}, tableColumns)
			table.Header(titles)
			for i, row := range data {
				table.Row(tableScope.At(i), row, i == 2)
			}
			sameCanvas(t, fmt.Sprintf("height %v hovered %d", height, hovered), flexed, direct)
		}
	}
}

// The typography options reach both the body rows and the header: ui paints the
// same cells as a component table given the same size and padding.
func TestTableSpecTypographyMatchesTheComponent(t *testing.T) {
	theme := gfx.LightTheme()
	const size, padding = float32(12.5), float32(12)
	titles := []string{"Name", "State"}
	data := TableRows{{"Ada", "Active"}, {"Grace", "Idle"}}
	columns := []components.TableColumn{{Width: 140}, {Width: 100}}
	height := components.TableHeaderHeight(theme) + 2*components.TableRowHeight(theme)

	flexed, direct := testCanvas(), testCanvas()
	var state TableState
	var view View
	view.Draw(flexed, theme, gfx.Rect{Width: 240, Height: height}, func(f *Frame) {
		f.Column().Children(func() {
			f.Table(&state, TableSpec{
				Rows:        tableScope,
				Columns:     titledColumns(columns, titles, nil),
				Source:      &data,
				FontSize:    size,
				CellPadding: padding,
			}).Height(height)
		})
	})
	table := components.BeginTable(direct, theme, gfx.Rect{Width: 240, Height: height}, columns).
		FontSize(size).CellPadding(padding)
	table.Header(titles)
	for i, row := range data {
		table.Row(tableScope.At(i), row, false)
	}
	sameCanvas(t, "typography", flexed, direct)
}

func TestTableSpecFontSizeSizesTheSortArrow(t *testing.T) {
	theme := gfx.LightTheme()
	const size = float32(12.5)
	data := TableRows{{"b", "2"}, {"a", "1"}}
	columns := []components.TableColumn{{Width: 140}, {Width: 100}}
	cells := []string{"Name", "N"}
	sortable := []bool{true, false}
	var state TableState
	state.SortBy(0)
	canvas := testCanvas()
	var view View
	view.Draw(canvas, theme, gfx.Rect{Width: 240, Height: 160}, func(f *Frame) {
		f.Column().Children(func() {
			f.Table(&state, TableSpec{
				Rows:     tableScope,
				Header:   headerScope,
				Columns:  titledColumns(columns, cells, sortable),
				Source:   &data,
				FontSize: size,
			}).Height(160)
		})
	})

	arrow := false
	for _, text := range canvas.Texts() {
		if text.Value != "↑" {
			continue
		}
		arrow = true
		if text.Style.Size != size {
			t.Fatalf("sort arrow is painted at %v px, want the table's %v", text.Style.Size, size)
		}
	}
	if !arrow {
		t.Fatal("the sorted header painted no arrow")
	}
}

type countingRows struct {
	n     int
	reads int
}

func (c *countingRows) Len() int { return c.n }
func (c *countingRows) Cell(row, column int) string {
	c.reads++
	return "r"
}

// Ten thousand rows inside a ScrollArea cost the rows on screen: they are the only
// ones read and painted, wherever the area is scrolled to.
func TestTableInAScrollAreaPaintsOnlyTheRowsOnScreen(t *testing.T) {
	theme := gfx.LightTheme()
	rows := &countingRows{n: 10000}
	var view View
	var table Box
	var state TableState
	draw := func(Surface *gfx.Canvas) {
		view.Draw(Surface, theme, gfx.Rect{Width: 400, Height: 300}, func(f *Frame) {
			f.Column().Fill().Children(func() {
				f.ScrollArea(listID).Grow(1).Children(func() {
					table = f.Table(&state, TableSpec{Rows: tableScope, Columns: titledColumns(tableColumns[:2], []string{"A", "B"}, nil), Source: rows})
				})
			})
		})
	}
	rowH, headH := components.TableRowHeight(theme), components.TableHeaderHeight(theme)
	total := headH + 10000*rowH
	for _, offset := range []float32{0, 5000 * rowH, total - 300} {
		view.ScrollState(listID).Offset = offset
		rows.reads = 0
		canvas := testCanvas()
		draw(canvas)
		if content := view.ScrollState(listID).Content; content < 10000*rowH {
			t.Fatalf("the area's content is %v, want the 10001 rows of the table", content)
		}
		visible := 0
		for _, hit := range canvas.Hits() {
			if id := hit.ID; id.Scope() == tableScope {
				visible++
			}
		}
		if visible == 0 || visible > 10 || rows.reads > 10*2 {
			t.Errorf("at offset %v: %d rows on screen, %d cells read, want under 10 rows", offset, visible, rows.reads)
		}
	}
	if table.Rect().Height != total {
		t.Errorf("the table is %v tall, want header and rows", table.Rect().Height)
	}
}

// A table given a height of its own keeps its header and scrolls its rows under it.
func TestTableWithAHeightScrollsItsRowsUnderTheHeader(t *testing.T) {
	theme := gfx.LightTheme()
	rows := &countingRows{n: 100}
	var state TableState
	draw := func() *gfx.Canvas {
		canvas := testCanvas()
		var view View
		view.Draw(canvas, theme, gfx.Rect{Width: 300, Height: 200}, func(f *Frame) {
			f.Column().Children(func() {
				f.Table(&state, TableSpec{Rows: tableScope, Columns: titledColumns(tableColumns[:2], []string{"A", "B"}, nil), Source: rows}).Height(200)
			})
		})
		return canvas
	}
	draw()
	content, viewport := 100*components.TableRowHeight(theme), 200-components.TableHeaderHeight(theme)
	if state.Scroll.Content != content || state.Scroll.Viewport != viewport {
		t.Fatalf("content %v viewport %v, want %v and %v", state.Scroll.Content, state.Scroll.Viewport, content, viewport)
	}
	state.Scroll.Wheel(gfx.ScrollEvent{DeltaY: 1e9})
	canvas := draw()
	if state.Scroll.Offset != content-viewport {
		t.Errorf("scrolled to %v, want the end %v", state.Scroll.Offset, content-viewport)
	}
	last := -1
	for _, hit := range canvas.Hits() {
		if index, ok := hit.ID.In(tableScope); ok {
			last = max(last, index)
		}
	}
	if last != 99 {
		t.Errorf("the last visible row is %d, want 99", last)
	}
	header := false
	for _, text := range canvas.Texts() {
		header = header || text.Value == "A" && text.Bounds.Y == 0
	}
	if !header {
		t.Error("the header is not at the top")
	}
}

func TestTableHeaderClicksSortAndShowTheArrow(t *testing.T) {
	theme := gfx.LightTheme()
	data := TableRows{{"b", "2"}, {"a", "1"}}
	var state TableState
	draw := func(Surface *gfx.Canvas) (column, row int) {
		column, row = -1, -1
		var view View
		view.Draw(Surface, theme, gfx.Rect{Width: 300, Height: 200}, func(f *Frame) {
			f.Column().Children(func() {
				tbl := f.Table(&state, TableSpec{Rows: tableScope, Header: headerScope, Columns: titledColumns(tableColumns[:2], []string{"Name", "N"}, []bool{true, false}), Source: &data})
				if c, ok := tbl.HeaderClicked(); ok {
					column = c
				}
				if r, ok := tbl.RowClicked(); ok {
					row = r
				}
			})
		})
		return
	}
	canvas := testCanvas()
	draw(canvas)
	headers := 0
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == headerScope {
			headers++
		}
	}
	if headers != 1 {
		t.Fatalf("%d sortable header cells, want 1", headers)
	}
	for _, text := range canvas.Texts() {
		if text.Value == "↑" || text.Value == "↓" {
			t.Fatal("an arrow is shown before anything is sorted")
		}
	}
	canvas = testCanvas()
	canvas.BeginEventPass(headerScope.At(0), gfx.ClickInfo{})
	if column, _ := draw(canvas); column != 0 {
		t.Fatalf("the click on the Name header reported column %d", column)
	}
	state.SortBy(0)
	canvas = testCanvas()
	draw(canvas)
	arrows := 0
	for _, text := range canvas.Texts() {
		if text.Value == "↑" {
			arrows++
		}
	}
	if arrows != 1 {
		t.Errorf("an ascending sort shows %d arrows, want 1", arrows)
	}
	state.SortBy(0)
	if column, descending, ok := state.Sort(); column != 0 || !descending || !ok {
		t.Errorf("a second click gives %d %v %v, want a descending sort of column 0", column, descending, ok)
	}
	state.SortBy(0)
	if _, _, ok := state.Sort(); ok {
		t.Error("a third click on the sorted column left it sorted; it unsorts the rows")
	}
	state.SortBy(0)
	if column, descending, ok := state.Sort(); column != 0 || descending || !ok {
		t.Errorf("a fourth click gives %d %v %v, want an ascending sort of column 0 again", column, descending, ok)
	}
	state.SortBy(1)
	if column, descending, ok := state.Sort(); column != 1 || descending || !ok {
		t.Errorf("a click on another column gives %d %v %v, want it sorted ascending", column, descending, ok)
	}
	state.ClearSort()
	canvas = testCanvas()
	canvas.BeginEventPass(tableScope.At(1), gfx.ClickInfo{})
	if _, row := draw(canvas); row != 1 {
		t.Errorf("the click on the second row reported %d", row)
	}
}

func TestTableAllocatesNothingOnceWarm(t *testing.T) {
	var view View
	canvas := testCanvas()
	theme := gfx.LightTheme()
	rows := &countingRows{n: 10000}
	var state TableState
	state.SortBy(1)
	// A table that chooses several rows paints the same: the rows it shows ask
	// the Selection whether they are chosen.
	var chosen Selection
	for _, row := range []int{3, 500, 501, 9999} {
		chosen.Add(row)
	}
	state.Selection = &chosen
	state.Select(500)
	columns := titledColumns(tableColumns, tableTitles, allSortable)
	run := func() {
		canvas.Reset()
		view.Draw(canvas, theme, gfx.Rect{Width: 500, Height: 400}, func(f *Frame) {
			f.Column().Fill().Children(func() {
				f.ScrollArea(listID).Grow(1).Children(func() {
					f.Table(&state, TableSpec{Rows: tableScope, Header: headerScope, Columns: columns, Striped: true, Source: rows})
				})
			})
		})
	}
	run()
	view.ScrollState(listID).Offset = 20000
	run()
	if allocs := testing.AllocsPerRun(200, run); allocs != 0 {
		t.Fatalf("a warm table of ten thousand rows allocates %v times a frame, want 0", allocs)
	}
}

func BenchmarkTenThousandRowTable(b *testing.B) {
	var view View
	canvas := testCanvas()
	theme := gfx.LightTheme()
	rows := &countingRows{n: 10000}
	var state TableState
	view.ScrollState(listID).Offset = 50000
	b.ReportAllocs()
	for b.Loop() {
		canvas.Reset()
		view.Draw(canvas, theme, gfx.Rect{Width: 800, Height: 600}, func(f *Frame) {
			f.Column().Fill().Children(func() {
				f.ScrollArea(listID).Grow(1).Children(func() {
					f.Table(&state, TableSpec{Rows: tableScope, Columns: titledColumns(tableColumns, tableTitles, nil), Source: rows})
				})
			})
		})
	}
}

// With a row focused, the arrow, page, Home and End keys move the selection and the
// keyboard focus, keep the selected row on screen, and do nothing for other focus.
func TestTableKeysMoveTheSelectionAndScrollItIntoView(t *testing.T) {
	theme := gfx.LightTheme()
	rows := &countingRows{n: 100}
	var state TableState
	state.Select(0)
	draw := func() *gfx.Canvas {
		canvas := testCanvas()
		var view View
		view.Draw(canvas, theme, gfx.Rect{Width: 300, Height: 200}, func(f *Frame) {
			f.Column().Children(func() {
				f.Table(&state, TableSpec{Rows: tableScope, Columns: titledColumns(tableColumns[:2], []string{"A", "B"}, nil), Source: rows}).Height(200)
			})
		})
		return canvas
	}
	draw()
	press := func(key gfx.Key, Focused int) gfx.EventResult {
		t.Helper()
		result := state.Key(gfx.KeyEvent{Key: key, Target: tableScope.At(Focused)})
		draw()
		return result
	}
	if got := state.Key(gfx.KeyEvent{Key: gfx.KeyDown, Target: omit}); got.Handled || state.Selected() != 0 {
		t.Fatal("a key for another control moved the selection")
	}
	result := press(gfx.KeyDown, 0)
	if state.Selected() != 1 || !result.Handled || result.Focus != tableScope.At(1) {
		t.Errorf("Down: selected %d, result %+v, want row 1 selected and focused", state.Selected(), result)
	}
	press(gfx.KeyUp, 0)
	press(gfx.KeyUp, 0)
	if state.Selected() != 0 {
		t.Errorf("Up at the top selected %d, want to stay at 0", state.Selected())
	}
	if result := press(gfx.KeyUnknown, 0); result.Handled {
		t.Error("a key the table does not use was reported handled")
	}
	press(gfx.KeyEnd, 0)
	if state.Selected() != 99 || state.Scroll.Offset != state.Scroll.Max() {
		t.Errorf("End: selected %d scrolled to %v, want row 99 and the end %v", state.Selected(), state.Scroll.Offset, state.Scroll.Max())
	}
	press(gfx.KeyPageUp, 99)
	rowH := components.TableRowHeight(theme)
	if page := int(state.Scroll.Viewport / rowH); state.Selected() > 99-2 || state.Selected() < 99-page-1 {
		t.Errorf("PageUp from the last row selected %d, want about one screenful (%d rows) up", state.Selected(), page)
	}
	selected := state.Selected()
	if top := float32(selected) * rowH; top < state.Scroll.Offset || top+rowH > state.Scroll.Offset+state.Scroll.Viewport {
		t.Errorf("row %d is outside the viewport at offset %v", selected, state.Scroll.Offset)
	}
	press(gfx.KeyHome, selected)
	if state.Selected() != 0 || state.Scroll.Offset != 0 {
		t.Errorf("Home: selected %d offset %v, want row 0 at the top", state.Selected(), state.Scroll.Offset)
	}
}

// A table as tall as its rows in a ScrollArea keeps its header at the top of the
// area as the rows scroll under it, and a key that selects a row below the fold
// scrolls the area to it.
func TestTableInAScrollAreaKeepsItsHeaderAndKeysScrollTheArea(t *testing.T) {
	theme := gfx.LightTheme()
	rows := &countingRows{n: 1000}
	var state TableState
	var view View
	draw := func() *gfx.Canvas {
		canvas := testCanvas()
		view.Draw(canvas, theme, gfx.Rect{Width: 300, Height: 200}, func(f *Frame) {
			f.Column().Fill().Children(func() {
				f.ScrollArea(listID).Grow(1).Children(func() {
					f.Text("above the table").Height(40)
					f.Table(&state, TableSpec{Rows: tableScope, Header: headerScope, Columns: titledColumns(tableColumns[:2], []string{"A", "B"}, []bool{true, true}), Source: rows})
				})
			})
		})
		return canvas
	}
	canvas := draw()
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == headerScope && hit.Bounds.Y != 40 {
			t.Errorf("before scrolling the header is at %v, want where the table starts, 40", hit.Bounds.Y)
		}
	}
	view.ScrollState(listID).Offset = 5000
	canvas = draw()
	headers := 0
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == headerScope {
			headers++
			if hit.Bounds.Y != 0 {
				t.Errorf("a scrolled table's header is at %v, want the top of the area", hit.Bounds.Y)
			}
		}
		if _, ok := hit.ID.In(tableScope); ok && hit.Bounds.Y < components.TableHeaderHeight(theme) {
			t.Errorf("row hit %+v reaches under the header", hit.Bounds)
		}
	}
	if headers != 2 {
		t.Errorf("%d header cells while scrolled, want 2", headers)
	}

	view.ScrollState(listID).Offset = 0
	draw()
	state.Select(10)
	state.Key(gfx.KeyEvent{Key: gfx.KeyPageDown, Target: tableScope.At(10)})
	draw()
	draw() // the area follows one frame after the table asked
	selected := state.Selected()
	rowH, headH := components.TableRowHeight(theme), components.TableHeaderHeight(theme)
	rowY := 40 + headH + float32(selected)*rowH - view.ScrollState(listID).Offset
	if selected <= 10 || rowY < headH || rowY+rowH > 200 {
		t.Errorf("selected row %d is at y=%v in a 200 tall area scrolled to %v, want it fully visible below the header", selected, rowY, view.ScrollState(listID).Offset)
	}
}

// The header of a sortable column is a column header that says how the rows are
// sorted, as a header click cycles it: by it ascending, descending, then not.
func TestTableHeaderReportsItsSort(t *testing.T) {
	theme := gfx.LightTheme()
	data := TableRows{{"b", "2"}, {"a", "1"}}
	var state TableState
	header := func() gfx.Hit {
		t.Helper()
		canvas := testCanvas()
		var view View
		view.Draw(canvas, theme, gfx.Rect{Width: 300, Height: 200}, func(f *Frame) {
			f.Column().Children(func() {
				f.Table(&state, TableSpec{Rows: tableScope, Header: headerScope, Columns: titledColumns(tableColumns[:2], []string{"Name", "N"}, []bool{true, true}), Source: &data})
			})
		})
		for _, hit := range canvas.Hits() {
			if hit.ID == headerScope.At(0) {
				return hit
			}
		}
		t.Fatal("no header hit for the Name column")
		return gfx.Hit{}
	}
	for step, want := range []gfx.SortDirection{gfx.SortNone, gfx.SortAscending, gfx.SortDescending, gfx.SortNone} {
		if step > 0 {
			state.SortBy(0)
		}
		hit := header()
		if hit.Role != gfx.RoleColumnHeader || !hit.Focusable {
			t.Fatalf("step %d: the header is role %v, focusable %v; want a focusable column header", step, hit.Role, hit.Focusable)
		}
		if hit.Sort != want {
			t.Fatalf("after %d clicks the header reports sort %v, want %v", step, hit.Sort, want)
		}
	}
}
