package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type regionRow struct {
	id      int
	version int
	name    ui.Var[string]
}

type regionModel struct {
	rows []regionRow
}

func newRegionModel(n int) *regionModel {
	m := &regionModel{rows: make([]regionRow, n)}
	for i := range m.rows {
		m.rows[i].id = i
		m.rows[i].version = 1
		m.rows[i].name.Set("row")
	}
	return m
}

func (m *regionModel) declared() {
	ui.Column().Fill().Children(func() {
		for i := range m.rows {
			ui.KeyInt(m.rows[i].id)
			ui.Text(m.rows[i].name.Get())
		}
	})
}

func (m *regionModel) memoOn() {
	ui.Column().Fill().Children(func() {
		for i := range m.rows {
			r := &m.rows[i]
			ui.KeyInt(r.id)
			ui.MemoOn(r.version, func() { ui.Text(r.name.Get()) })
		}
	})
}

func (m *regionModel) memo() {
	ui.Column().Fill().Children(func() {
		for i := range m.rows {
			r := &m.rows[i]
			ui.KeyInt(r.id)
			ui.Memo(func() { ui.Text(r.name.Get()) })
		}
	})
}

func benchmarkRows(b *testing.B, n int, makeView func(*regionModel) func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := newRegionModel(n)
	view := makeView(m)
	invalidator := new(app.Invalidator)
	driver, err := app.NewDriver(desktop.Configure(ui.NewPage(ui.PageConfig{View: view}), app.Config{Width: 1200, Height: 800, Invalidator: invalidator}), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.rows[n-1].version++
		m.rows[n-1].name.Set([]string{"a", "b"}[i%2])
		invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRowUpdateDeclared(b *testing.B) {
	benchmarkRows(b, 200, func(m *regionModel) func() { return m.declared })
}

func BenchmarkRowUpdateMemoOn(b *testing.B) {
	benchmarkRows(b, 200, func(m *regionModel) func() { return m.memoOn })
}

func BenchmarkRowUpdateMemo(b *testing.B) {
	benchmarkRows(b, 200, func(m *regionModel) func() { return m.memo })
}
