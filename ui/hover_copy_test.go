package ui_test

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A pointer moving over a list paints the rows it leaves and enters and copies
// the others from their last paint: at every step the page shows what a page
// declared afresh with the pointer there shows.
func TestAPointerMovingOverAListShowsWhatAFreshPaintShows(t *testing.T) {
	forms := []struct {
		name string
		rows func(items []string)
	}{
		{"memo", func(items []string) {
			for i, item := range items {
				ui.KeyInt(i)
				ui.MemoOn(item, func() {
					ui.Row().FillWidth().Height(30).Children(func() { ui.Text(item); ui.Button("Open " + item) })
				})
			}
		}},
		{"each", func(items []string) {
			ui.Each(items, func(item string) string { return item }, func(item string) {
				ui.Row().FillWidth().Height(30).Children(func() { ui.Text(item); ui.Button("Open " + item) })
			})
		}},
	}
	items := make([]string, 60)
	for i := range items {
		items[i] = "Item " + strconv.Itoa(i)
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			view := func() {
				ui.Scroll().Size(320, 300).Children(func() { form.rows(items) })
			}
			moving := openPage(t, view)
			// The pointer goes from button to button, to a row's text beside its
			// button, and back.
			for _, target := range []struct {
				label string
				dx    float32
			}{{"Open Item 1", 0}, {"Open Item 2", 0}, {"Open Item 4", -12}, {"Open Item 7", 0}, {"Open Item 2", 0}} {
				hit := moving.hit(target.label)
				x, y := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
				if target.dx != 0 {
					x = hit.Bounds.X + target.dx
				}
				fresh := openPage(t, view)
				for _, d := range []*pageDriver{moving, fresh} {
					if err := d.driver.Move(x, y); err != nil {
						t.Fatal(err)
					}
					for range 30 { // let the hover transition finish
						if err := d.driver.Pump(); err != nil {
							t.Fatal(err)
						}
					}
				}
				got, want := moving.driver.Snapshot(), fresh.driver.Snapshot()
				if got.Hovered != want.Hovered || !reflect.DeepEqual(got.Primitives, want.Primitives) || !reflect.DeepEqual(got.Labels, want.Labels) {
					t.Fatalf("over %q the page shows something else than a fresh one (%d primitives, want %d)",
						target.label, len(got.Primitives), len(want.Primitives))
				}
				fresh.driver.Close()
			}
		})
	}
}

// After a declaration that copied the rows (one a change or the focus asked
// for), the pointer moving from row to row has the page declared once, for the
// first row it comes over, not once for every row.
func TestHoverAfterADeclarationThatCopiedTheRowsDeclaresOnce(t *testing.T) {
	items := make([]string, 60)
	for i := range items {
		items[i] = "Item " + strconv.Itoa(i)
	}
	declarations := 0
	d := openPage(t, func() {
		declarations++
		ui.Scroll().Size(320, 300).Children(func() {
			ui.Each(items, func(item string) string { return item }, func(item string) {
				ui.Row().FillWidth().Height(30).Children(func() { ui.Text(item); ui.Button("Open " + item) })
			})
		})
	})
	d.repaint() // a declaration that copies every row
	before := declarations
	for round := range 3 {
		for _, i := range []int{1, 3, 5, 7} {
			hit := d.hit("Open Item " + strconv.Itoa(i))
			if err := d.driver.Move(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			for range 30 {
				if err := d.driver.Pump(); err != nil {
					t.Fatal(err)
				}
			}
			if got := d.driver.Snapshot().Hovered; got != hit.ID {
				t.Fatalf("round %d: the pointer over %q hovers another control", round, "Open Item "+strconv.Itoa(i))
			}
		}
	}
	if n := declarations - before; n > 1 {
		t.Fatalf("moving the pointer over 4 rows, 3 times, declared the page %d times, want at most 1", n)
	}
}
