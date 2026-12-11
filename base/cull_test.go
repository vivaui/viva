package base

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// cullPage is a Scroll of rows, each a button with a large shadow and a label;
// every seventh row holds an absolute badge that hangs above the row, so a row
// scrolled out below the viewport still shows its badge inside it.
func paintCullPage(view *View, canvas *gfx.Canvas, offset float32) {
	f := view.Begin(canvas, gfx.LightTheme(), gfx.Rect{Width: 300, Height: 400})
	f.Scroll(offset).Height(300).Children(func() {
		for i := range 200 {
			f.Row().FillWidth().Height(30).Gap(4).Children(func() {
				f.Slot().Size(80, 24).Background(gfx.RGB(200, 200, 255)).Shadow(gfx.ShadowLG).Hit(gfx.Item(1000+i), "Open")
				f.Text("row")
				if i%7 == 0 {
					f.Slot().Absolute().Top(-50).Left(120).Size(40, 40).Background(gfx.RGB(255, 0, 0)).Hit(gfx.Item(5000+i), "Badge")
				}
			})
		}
	})
	f.End()
}

// visible is what of a paint can show: every hit, and the primitives that
// reach inside their clip, without the paint order counter, which a culled
// paint numbers from fewer primitives.
type visible struct {
	Hits       []gfx.Hit
	Rectangles []gfx.Rectangle
	Texts      []gfx.Text
	Shadows    []gfx.Shadow
	Triangles  []gfx.Triangle
	Images     []gfx.Image
}

func visibleOf(canvas *gfx.Canvas) visible {
	var v visible
	for _, hit := range canvas.Hits() {
		// A control scrolled out of view is a stop of the keyboard, not
		// something shown; culling skips the rows far from the view, and Tab
		// reaches them through the rows next to it, which it keeps.
		if !hit.Offscreen {
			v.Hits = append(v.Hits, hit)
		}
	}
	for _, r := range canvas.Rectangles() {
		if shows(r.Bounds, r.ClipOf, r.HasClip, 0) {
			r.Order = 0
			v.Rectangles = append(v.Rectangles, r)
		}
	}
	for _, t := range canvas.Texts() {
		if shows(t.Bounds, t.ClipOf, t.HasClip, 0) {
			t.Order = 0
			v.Texts = append(v.Texts, t)
		}
	}
	for _, s := range canvas.Shadows() {
		if shows(s.Bounds, s.ClipOf, s.HasClip, s.Style.Extent()) {
			s.Order = 0
			v.Shadows = append(v.Shadows, s)
		}
	}
	for _, t := range canvas.Triangles() {
		b := gfx.Rect{X: t.Points[0].X, Y: t.Points[0].Y}
		for _, p := range t.Points[1:] {
			b = unionRect(b, gfx.Rect{X: p.X, Y: p.Y})
		}
		if shows(b, t.ClipOf, t.HasClip, 1) {
			t.Order = 0
			v.Triangles = append(v.Triangles, t)
		}
	}
	for _, m := range canvas.Images() {
		if shows(m.Bounds, m.ClipOf, m.HasClip, 0) {
			m.Order = 0
			v.Images = append(v.Images, m)
		}
	}
	return v
}

func shows(bounds, clip Rect, clipped bool, reach float32) bool {
	return !clipped || overlapping(inflated(bounds, reach), clip)
}

// A culled paint shows exactly what a whole paint shows, with the same hits, at
// every scroll offset: rows scrolled away are skipped, the shadows they cast
// into view and the badges they hang into view are not. The offsets go through
// every point of three rows near the bottom and the top, so some leave a button
// just out of view with its shadow in it and some a row just below the view with
// its badge in it, whatever the row aligns its button to.
func TestCulledPaintShowsWhatAWholePaintShows(t *testing.T) {
	offsets := []float32{0, 1000, 5700}
	for offset := float32(250); offset < 340; offset++ {
		offsets = append(offsets, offset)
	}
	for _, offset := range offsets {
		paint := func(all bool) (visible, int) {
			paintAll = all
			defer func() { paintAll = false }()
			var view View
			canvas := testCanvas()
			for range 2 {
				canvas.Reset()
				paintCullPage(&view, canvas, offset)
			}
			return visibleOf(canvas), len(canvas.Rectangles())
		}
		whole, wholeCount := paint(true)
		culled, culledCount := paint(false)
		if !reflect.DeepEqual(whole, culled) {
			t.Fatalf("offset %v: the culled paint shows something else than the whole one", offset)
		}
		if len(whole.Hits) == 0 || len(whole.Rectangles) == 0 {
			t.Fatalf("offset %v: the whole paint shows nothing", offset)
		}
		if culledCount >= wholeCount {
			t.Fatalf("offset %v: culling skipped nothing (%d rectangles, %d whole)", offset, culledCount, wholeCount)
		}
	}
}

// Rows a Memo copies are recorded where they are, culled or not: a row recorded
// while scrolled out of view and copied once it is scrolled in shows as it would
// have without culling.
func TestAMemoRowScrolledIntoViewShowsWhatItWouldWithoutCulling(t *testing.T) {
	paint := func(all bool) visible {
		paintAll = all
		defer func() { paintAll = false }()
		theme := gfx.LightTheme()
		page := NewPage(PageConfig{Theme: &theme})
		canvas := testCanvas()
		canvas.KeepPrevious(true)
		offset := float32(0)
		view := func() {
			area := Scroll().FillWidth().Height(300)
			area.ScrollState().ScrollTo(offset)
			area.Children(func() {
				for i := range 100 {
					KeyInt(i)
					MemoOn(i, func() {
						Row().FillWidth().Height(30).Background(gfx.RGB(240, 240, 240)).Children(func() {
							Text("row")
							Slot().Size(40, 20).Background(gfx.RGB(0, 0, 255)).Hit(gfx.Item(1000+i), "Open")
						})
					})
				}
			})
		}
		draw := func() {
			canvas.Reset()
			canvas.BeginFrame()
			page.Draw(canvas, gfx.Rect{Width: 300, Height: 400}, view)
			canvas.EndFrame()
		}
		for range 3 {
			draw()
		}
		offset = 1500 // rows recorded out of view come in, copied
		for range 3 {
			draw()
		}
		return visibleOf(canvas)
	}
	whole, culled := paint(true), paint(false)
	if len(whole.Hits) == 0 {
		t.Fatal("the whole paint shows no row")
	}
	if !reflect.DeepEqual(whole, culled) {
		t.Fatalf("the culled page shows %d hits and %d rectangles, the whole one %d and %d",
			len(culled.Hits), len(culled.Rectangles), len(whole.Hits), len(whole.Rectangles))
	}
}
