package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// stickyPage is a Scroll of two groups, each a sticky header holding a toggle
// over three rows that each hold a button.
type stickyPage struct {
	scroll        Box
	groups        [2]Box
	headers       [2]Box
	toggles       [2]Box
	rows          [2][3]Box
	headerH, rowH float32
	viewport      float32
	plain         bool // the headers are ordinary rows, for comparison
}

func paintStickyPage(view *View, canvas *gfx.Canvas, offset float32) *stickyPage {
	page := &stickyPage{}
	page.paint(view, canvas, offset)
	return page
}

func (page *stickyPage) paint(view *View, canvas *gfx.Canvas, offset float32) {
	page.headerH, page.rowH, page.viewport = 24, 40, 100
	f := view.Begin(canvas, gfx.LightTheme(), gfx.Rect{Width: 200, Height: 300})
	page.scroll = f.Scroll(offset).Height(page.viewport).Children(func() {
		for g := range page.groups {
			page.groups[g] = f.Column().FillWidth().Children(func() {
				header := f.Row()
				if !page.plain {
					header = header.Sticky()
				}
				page.headers[g] = header.FillWidth().Height(page.headerH).Background(gfx.RGB(1, 2, 3)).Children(func() {
					page.toggles[g] = f.Slot().Size(20, 20).Hit(gfx.Item(100+g), "Collapse")
				})
				for r := range page.rows[g] {
					page.rows[g][r] = f.Slot().FillWidth().Height(page.rowH).Hit(gfx.Item(200+10*g+r), "Row")
				}
			})
		}
	})
	f.End()
}

func TestStickyHeaderHoldsAtTheTopAndIsPushedByTheNextGroup(t *testing.T) {
	var view View
	canvas := testCanvas()
	top := float32(0)
	for _, offset := range []float32{0, 30, 60, 100, 130, 200} {
		canvas.Reset()
		page := paintStickyPage(&view, canvas, offset)
		for g, header := range page.headers {
			group := page.groups[g].Rect()
			natural := group.Y // the header is the group's first child
			got := header.Rect()
			want := max(natural, min(top, group.Y+group.Height-page.headerH))
			if got.Y != want {
				t.Fatalf("offset %v: group %d header at %v, want %v (natural %v, group ends %v)",
					offset, g, got.Y, want, natural, group.Y+group.Height)
			}
			if got.Y < natural || got.Y+got.Height > group.Y+group.Height {
				t.Fatalf("offset %v: group %d header %+v leaves its group %+v", offset, g, got, group)
			}
			toggle := page.toggles[g].Rect()
			if toggle.Y < got.Y || toggle.Y+toggle.Height > got.Y+got.Height {
				t.Fatalf("offset %v: the toggle %+v did not move with its header %+v", offset, toggle, got)
			}
		}
		if a, b := page.headers[0].Rect(), page.headers[1].Rect(); a.Y+a.Height > b.Y {
			t.Fatalf("offset %v: the first header %+v overlaps the second %+v", offset, a, b)
		}
		if got := page.scroll.Content(); got != 2*(page.headerH+3*page.rowH) {
			t.Fatalf("offset %v: the Scroll's content is %v; holding a header must not change it", offset, got)
		}
	}
}

// A press on the band a held header covers reaches the header's control, not the
// row scrolled under it, and Tab still visits the header before its rows.
func TestStickyHeaderCoversItsGroupWithoutReorderingTab(t *testing.T) {
	var view View
	canvas := testCanvas()
	page := paintStickyPage(&view, canvas, 30)
	header, toggle := page.headers[0].Rect(), page.toggles[0].Rect()
	if header.Y != 0 {
		t.Fatalf("header at %v, want it held at the top", header.Y)
	}
	under := page.rows[0][0].Rect() // y -6..34: partly under the header
	if under.Y >= header.Y+header.Height || under.Y+under.Height <= header.Y {
		t.Fatalf("the first row %+v is not under the held header %+v", under, header)
	}
	x, y := toggle.X+toggle.Width/2, toggle.Y+toggle.Height/2
	if got := topHit(canvas, x, y); got != gfx.Item(100) {
		t.Fatalf("a press on the held header's toggle reaches %v", got)
	}
	if got := topHit(canvas, header.X+header.Width-2, header.Y+header.Height-2); got == gfx.Item(200) {
		t.Fatal("a press on the held header reaches the row scrolled under it")
	}
	if got := topHit(canvas, under.X+4, header.Y+header.Height+2); got != gfx.Item(200) {
		t.Fatalf("below the header the row is still pressable, got %v", got)
	}
	order := map[gfx.ID]int{}
	for index, hit := range canvas.Hits() {
		if _, seen := order[hit.ID]; !seen {
			order[hit.ID] = index
		}
	}
	if order[gfx.Item(100)] > order[gfx.Item(200)] {
		t.Fatal("the held header's toggle comes after its rows in paint order, which Tab follows")
	}
}

func TestStickyElementWithoutAScrollStaysInTheFlow(t *testing.T) {
	var view View
	var header, first Box
	f := view.Begin(testCanvas(), gfx.LightTheme(), gfx.Rect{Width: 200, Height: 300})
	f.Column().Children(func() {
		first = f.Slot().Height(30)
		header = f.Row().Sticky().Height(20)
	})
	f.End()
	if got := header.Rect().Y; got != first.Rect().Y+first.Rect().Height {
		t.Fatalf("a sticky row with no Scroll around it is at %v, want its place in the flow", got)
	}
}

func TestPopupHangsOffAHeldStickyHeader(t *testing.T) {
	var view View
	var header, popup Box
	f := view.Begin(testCanvas(), gfx.LightTheme(), gfx.Rect{Width: 200, Height: 300})
	f.Scroll(60).Height(100).Children(func() {
		f.Column().FillWidth().Children(func() {
			header = f.Row().Sticky().FillWidth().Height(20)
			f.Slot().Height(400)
		})
	})
	popup = f.Popup().Size(80, 40).BelowBox(header, 4, Start)
	f.End()
	if got, want := popup.Rect().Y, header.Rect().Y+header.Rect().Height+4; got != want {
		t.Fatalf("the popup opens at %v, want under the held header at %v", got, want)
	}
}

// Holding headers costs a warm page no allocation beyond what the same page with
// ordinary rows costs.
func TestStickyAddsNoAllocationToAWarmPaint(t *testing.T) {
	allocs := func(plain bool) float64 {
		var view View
		canvas := testCanvas()
		page := stickyPage{plain: plain}
		offset := float32(0)
		paint := func() {
			canvas.Reset()
			offset = 130 - offset // held, pushed and back
			page.paint(&view, canvas, offset)
		}
		for range 3 {
			paint()
		}
		return testing.AllocsPerRun(50, paint)
	}
	if sticky, plain := allocs(false), allocs(true); sticky > plain {
		t.Fatalf("a warm sticky page allocates %v times a paint, %v with ordinary rows", sticky, plain)
	}
}
