package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type contentWidthList struct {
	list     ui.ListState
	area     ui.Box
	rows     int
	minWidth float32
	rowWidth float32
	sideways bool
	omitMin  bool
}

func (m *contentWidthList) view(c ui.C) {
	ui.Column(c).Fill().Children(func() {
		m.area = ui.List(c, &m.list, m.rows, func(row ui.ListRow) {
			row.Element.Width(m.rowWidth).Height(24)
		}).Grow(1).AlwaysScrollbars()
		if !m.omitMin {
			m.area.MinContentWidth(m.minWidth)
		}
		if m.sideways {
			m.area.Sideways()
		}
	})
}

func TestListMinimumContentWidthSurvivesEmptyRows(t *testing.T) {
	m := &contentWidthList{minWidth: 2000, rowWidth: 2400, sideways: true}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	draw := func() { drawPage(page, canvas, m.view) }
	draw()
	scroll := m.area.ScrollState()
	if scroll.MaxX() <= 0 {
		t.Fatal("empty list did not retain the declared content width")
	}
	if result := page.Wheel(gfx.ScrollEvent{X: 10, Y: 10, DeltaX: 100, Precise: true}); !result.Handled {
		t.Fatal("empty list did not handle a horizontal wheel")
	}
	draw()
	if scroll.OffsetX <= 0 {
		t.Fatal("empty list did not scroll")
	}

	m.rows = 1
	draw()
	if scroll.ContentWidth < m.rowWidth || scroll.OffsetX <= 0 {
		t.Fatalf("wider row or scroll position lost: %+v", scroll)
	}
	m.rows = 0
	draw()
	if scroll.ContentWidth < m.minWidth || scroll.OffsetX <= 0 {
		t.Fatalf("empty list lost width or scroll position: %+v", scroll)
	}
	m.omitMin = true
	draw()
	if scroll.MaxX() != 0 || scroll.OffsetX != 0 {
		t.Fatalf("removing minimum width did not clamp scroll: %+v", scroll)
	}
	m.omitMin = false
	m.sideways = false
	draw()
	if scroll.MaxX() != 0 {
		t.Fatalf("non-sideways list unexpectedly scrolls horizontally: %+v", scroll)
	}
}

func BenchmarkEmptyListMinimumContentWidth(b *testing.B) {
	m := &contentWidthList{minWidth: 2000, sideways: true}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	drawPage(page, canvas, m.view)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		drawPage(page, canvas, m.view)
	}
}
