package ui_test

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/ui"
)

// talkRows is a conversation: two short lines, then a long reply, over and over, so
// the rows a List has not measured are far from the average of those it has.
type talkRows struct {
	list ui.ListState
	n    int
}

func (m *talkRows) height(i int) float32 {
	if i%3 == 2 {
		return 300
	}
	return 30
}

func (m *talkRows) page(c ui.C) {
	ui.Column(c).Fill().Children(func() {
		ui.List(c, &m.list, m.n, func(row ui.ListRow) {
			row.Element.Height(m.height(row.Index)).Children(func() {
				ui.Text(row.C, "row "+strconv.Itoa(row.Index))
			})
		}).Label("Talk").Grow(1)
	})
}

// rowTop is where the row named label starts on screen.
func (d *pageDriver) rowTop(label string) (float32, bool) {
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop {
			return hit.Bounds.Y, true
		}
	}
	return 0, false
}

// Read upward from the end, a List brings in rows it has never measured. Their heights,
// and the average it estimates the rows above them by, change where the list computes
// every row above to start; the rows on screen must still move by what the wheel moved
// them, as on a page, not jump by the difference (which here is more than the viewport).
func TestListKeepsTheRowsOnScreenAsRowsAboveAreMeasured(t *testing.T) {
	m := &talkRows{n: 600}
	m.list.Label = func(i int) string { return "row " + strconv.Itoa(i) }
	d := openPage(t, m.page)
	d.repaint()
	m.list.ScrollToEnd()
	for range 12 {
		d.repaint()
	}
	area := d.ListArea("Talk")
	for step := range 300 {
		// A short row well inside the viewport, so its bounds are not clipped.
		label := ""
		var before float32
		first, last := m.list.Visible()
		for i := first; i <= last && label == ""; i++ {
			if y, ok := d.rowTop("row " + strconv.Itoa(i)); ok && i%3 != 2 && y > 100 && y < 300 {
				label, before = "row "+strconv.Itoa(i), y
			}
		}
		if label == "" {
			d.wheel(area, 0, -24, 0)
			continue
		}
		d.wheel(area, 0, -24, 0)
		after, ok := d.rowTop(label)
		if !ok {
			t.Fatalf("step %d: a wheel of 24 took %s at %v off the screen", step, label, before)
		}
		if moved := after - before; moved < 23 || moved > 25 {
			t.Fatalf("step %d: a wheel of 24 moved %s by %v", step, label, moved)
		}
	}
}
