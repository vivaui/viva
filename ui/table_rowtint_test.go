package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// tintedRows is a TableSource that tints one row, as a data grid marks a changed
// or an error row. Row 1 carries the tint; the others have none.
type tintedRows struct{ tint gfx.Color }

func (t tintedRows) Len() int { return 3 }
func (t tintedRows) Cell(row, column int) string {
	return []string{"alpha", "beta", "gamma"}[row] + []string{"", ":22"}[column]
}
func (t tintedRows) RowTint(row int) (gfx.Color, bool) {
	if row == 1 {
		return t.tint, true
	}
	return gfx.Color{}, false
}

// A source that implements base.TableRowTinter gives one row a background fill; a
// source that does not paint exactly as before. The tint is the row's own, so it
// appears under the row's state.
func TestTableSourceRowTintPaintsTheMarkedRow(t *testing.T) {
	tint := gfx.Color{Red: 0.9, Green: 0.2, Blue: 0.2, Alpha: 1}
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:  tintedRows{tint: tint},
			Columns: titledColumns(nil, []string{"Host", "Port"}, nil),
		}).Width(400).Height(200)
	})
	found := false
	for _, p := range d.driver.Snapshot().Primitives {
		if p.Kind == app.RectanglePrimitive && p.Color == tint {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("a source that tints row 1 painted no fill of the tint colour")
	}
}

// A source that does not implement TableRowTinter paints no tint fill: the
// interface is additive, so an ordinary source is unchanged.
func TestTableSourceWithoutTinterPaintsNoTint(t *testing.T) {
	tint := gfx.Color{Red: 0.9, Green: 0.2, Blue: 0.2, Alpha: 1}
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:  wholeRows{}, // no RowTint
			Columns: titledColumns(nil, []string{"Host", "Port"}, nil),
		}).Width(400).Height(200)
	})
	for _, p := range d.driver.Snapshot().Primitives {
		if p.Kind == app.RectanglePrimitive && p.Color == tint {
			t.Fatal("a source without RowTint painted a tint fill")
		}
	}
}
