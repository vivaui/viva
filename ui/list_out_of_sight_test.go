package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Select's and a Combobox's list hang off their field, and only while the field can be
// seen. A page that scrolls under an open list (a wheel outside the list is the page's)
// carries the list with its field as long as any of the field is in view; once none of
// it is, the list closes as a press outside closes it, instead of floating over content
// that is not its field and taking Enter for a choice no one sees.

// listUnder reports the list that hangs under field, with its rows, and whether a
// dismiss backdrop is painted.
func listUnder(hits []gfx.Hit, field gfx.Hit) (list gfx.Hit, rows int, backdrop bool) {
	for _, hit := range hits {
		switch {
		case hit.Backdrop:
			backdrop = true
		case hit.Role == gfx.RoleListBox && !hit.IsLabel:
			list = hit
		case hit.Role == gfx.RoleOption && !hit.IsLabel:
			rows++
		}
	}
	if rows == 0 || list.Bounds.Y < field.Bounds.Y+field.Bounds.Height || list.Bounds.Y > field.Bounds.Y+field.Bounds.Height+16 {
		return gfx.Hit{}, 0, backdrop
	}
	return list, rows, backdrop
}

// scrolledField is a field that scrolls under a fixed strip in the window, or out of
// the window when there is no strip.
type scrolledField struct {
	offset  float32
	striped bool
	area    ui.Box
	field   ui.Box
	declare func()
}

func (m *scrolledField) page() {
	ui.Column().Fill().Children(func() {
		if m.striped {
			ui.Slot().Height(60)
		}
		m.area = ui.ScrollAt(m.offset).Grow(1).FillWidth().Children(func() {
			ui.Column().FillWidth().Pad(16).Items(ui.Start).Children(func() {
				m.declare()
				for range 80 {
					ui.Slot().Height(40).Shrink(0)
				}
			})
		})
	})
}

// scrollBy moves the page by dy.
func (m *scrolledField) scrollBy(d *pageDriver, dy float32) {
	d.t.Helper()
	m.offset += dy
	d.repaint()
}

// halfUnder scrolls until half of the field is hidden.
func (m *scrolledField) halfUnder(d *pageDriver, field gfx.Hit) {
	d.t.Helper()
	m.scrollBy(d, field.Bounds.Y+field.Bounds.Height-m.area.Rect().Y-field.Bounds.Height/2)
}

// outOfSight scrolls until the field is hidden whole: behind the strip when there is
// one, above the window when there is not.
func (m *scrolledField) outOfSight(d *pageDriver, field gfx.Hit) {
	d.t.Helper()
	m.scrollBy(d, field.Bounds.Y+field.Bounds.Height-m.area.Rect().Y+1)
}

func TestComboboxListFollowsItsFieldAndClosesWhenItIsScrolledOutOfSight(t *testing.T) {
	for _, striped := range []bool{true, false} {
		t.Run(map[bool]string{true: "under a fixed strip", false: "out of the window"}[striped], func(t *testing.T) {
			var chosen zone
			m := &scrolledField{striped: striped}
			m.declare = func() {
				m.field = ui.Combobox(&chosen, zones, zone.String, "Time zone").Width(240)
			}
			d := openPage(t, m.page)
			d.click("Time zone")
			d.typeText("europe")
			field := d.hit("Time zone")
			if _, rows, backdrop := listUnder(d.driver.Snapshot().Hits, field); rows != 2 || !backdrop {
				t.Fatalf("the open list shows %d rows over backdrop %v, want the two Europe zones over one", rows, backdrop)
			}
			// Half hidden: the list moves with its field.
			m.halfUnder(d, field)
			rect, top := m.field.Rect(), m.area.Rect().Y
			if rect.Y >= top || rect.Y+rect.Height <= top {
				t.Fatalf("the field at %v is not half under the area's top edge %v", rect, top)
			}
			if list, rows, backdrop := listUnder(d.driver.Snapshot().Hits, gfx.Hit{Bounds: rect}); rows != 2 || !backdrop {
				t.Fatalf("half hidden, the list at %v shows %d rows over backdrop %v: want the two it had, under the field at %v", list.Bounds, rows, backdrop, rect)
			}
			// Out of sight: the list closes.
			m.outOfSight(d, field)
			rect = m.field.Rect()
			if d.page.Overlay() {
				t.Fatalf("the field at %v is out of sight and its list is open", rect)
			}
			if _, rows, backdrop := listUnder(d.driver.Snapshot().Hits, gfx.Hit{Bounds: rect}); rows != 0 || backdrop {
				t.Fatalf("the field at %v is out of sight and %d rows of its list over backdrop %v are still painted", rect, rows, backdrop)
			}
			if chosen != (zone{}) {
				t.Fatalf("the list chose %v on its way out", chosen)
			}
			// Back in view, the list stays closed until the field is pressed again; the
			// press lists every zone, so what was typed was dropped with the list.
			m.scrollBy(d, -m.offset)
			if d.page.Overlay() {
				t.Fatal("the list came back with its field")
			}
			d.click("Time zone")
			if _, rows, _ := listUnder(d.driver.Snapshot().Hits, d.hit("Time zone")); rows != len(zones) {
				t.Fatalf("a press on the field lists %d zones, want all %d: what was typed was not dropped", rows, len(zones))
			}
		})
	}
}

// A caller that is kept has no field of its own in the paint: the list is placed from
// where the field last lay in the part, and closes when that is out of sight all the same.
func TestMemoComboboxListClosesWhenItsFieldIsScrolledOutOfSight(t *testing.T) {
	value := ""
	m := &scrolledField{striped: true}
	m.declare = func() {
		ui.Memo(func() {
			ui.Combobox(&value, []string{"alpha", "beta"}, nil, "Choice").Width(240).InitiallyOpen(true)
		})
	}
	d := openPage(t, m.page)
	if _, rows, _ := listUnder(d.driver.Snapshot().Hits, d.hit("Choice")); rows != 2 {
		t.Fatalf("the kept caller's list shows %d rows, want 2", rows)
	}
	m.halfUnder(d, d.hit("Choice"))
	if _, rows, _ := listUnder(d.driver.Snapshot().Hits, d.hit("Choice")); rows != 2 {
		t.Fatalf("half hidden, the kept caller's list shows %d rows, want the 2 it had under its field", rows)
	}
	m.outOfSight(d, d.hit("Choice"))
	if d.page.Overlay() {
		t.Fatal("the kept caller's field is out of sight and its list is open")
	}
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleOption || hit.Backdrop {
			t.Fatalf("the kept caller's field is out of sight and its list still paints %v", hit)
		}
	}
	m.scrollBy(d, -m.offset)
	if d.page.Overlay() {
		t.Fatal("the list came back with its field")
	}
}

func TestSelectListFollowsItsTriggerAndClosesWhenItIsScrolledOutOfSight(t *testing.T) {
	for _, memo := range []bool{false, true} {
		t.Run(map[bool]string{true: "in a memo", false: "plain"}[memo], func(t *testing.T) {
			size := ""
			m := &scrolledField{striped: true}
			m.declare = func() {
				sizes := []string{"Small", "Medium", "Large"}
				declare := func() { m.field = ui.Select(&size, sizes, nil).Placeholder("Size") }
				if memo {
					ui.Memo(declare)
				} else {
					declare()
				}
			}
			d := openPage(t, m.page)
			d.click("Size")
			if _, rows, backdrop := listUnder(d.driver.Snapshot().Hits, d.hit("Size")); rows != 3 || !backdrop {
				t.Fatalf("the open list shows %d rows over backdrop %v, want three sizes over one", rows, backdrop)
			}
			// Half hidden: the list moves with its trigger.
			m.halfUnder(d, d.hit("Size"))
			if list, rows, backdrop := listUnder(d.driver.Snapshot().Hits, d.hit("Size")); rows != 3 || !backdrop {
				t.Fatalf("half hidden, the list at %v shows %d rows over backdrop %v: want the three it had under its trigger", list.Bounds, rows, backdrop)
			}
			// Out of sight: the list closes.
			m.outOfSight(d, d.hit("Size"))
			if d.page.Overlay() {
				t.Fatal("the trigger is out of sight and its list is open")
			}
			for _, hit := range d.driver.Snapshot().Hits {
				if hit.Role == gfx.RoleOption || hit.Role == gfx.RoleListBox || hit.Backdrop {
					t.Fatalf("the trigger is out of sight and its list still paints %v", hit)
				}
			}
			if size != "" {
				t.Fatalf("the list chose %q on its way out", size)
			}
			// Back in view, the list stays closed until the trigger is pressed again.
			m.scrollBy(d, -m.offset)
			if d.page.Overlay() {
				t.Fatal("the list came back with its trigger")
			}
			d.click("Size")
			if _, rows, _ := listUnder(d.driver.Snapshot().Hits, d.hit("Size")); rows != 3 {
				t.Fatalf("a press on the trigger lists %d sizes, want 3", rows)
			}
		})
	}
}

// What clips the field is what hides it: a field whole inside a clipped card keeps
// its list.
func TestAListStaysOpenWhileItsFieldIsInsideItsClips(t *testing.T) {
	choice := ""
	d := openPage(t, func() {
		ui.Row().Pad(40).Children(func() {
			ui.Column().Width(320).Clip().Pad(12).Items(ui.Start).Children(func() {
				ui.Combobox(&choice, []string{"alpha", "beta"}, nil, "Choice").Width(240)
			})
		})
	})
	d.click("Choice")
	if _, rows, _ := listUnder(d.driver.Snapshot().Hits, d.hit("Choice")); rows != 2 {
		t.Fatalf("a list inside a clipped card shows %d rows, want 2", rows)
	}
}
