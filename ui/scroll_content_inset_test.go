package ui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScrollContentInsetPlacementClipScrollAndScrollbarTrack(t *testing.T) {
	var area, first, last ui.Box
	insets := gfx.Insets{Top: 56, Bottom: 24}
	view := func() {
		ui.Column().Fill().Pad(10).Children(func() {
			area = ui.Scroll().Size(300, 200).ContentInset(insets).AlwaysScrollbars().Children(func() {
				first = ui.Slot().Height(100)
				for range 4 {
					ui.Slot().Height(100)
				}
				last = ui.Slot().Height(100)
			})
		})
	}
	d := openPage(t, view)
	ar := area.Rect()
	if first.Rect().Y != ar.Y+56 {
		t.Fatalf("initial content Y = %v, want %v", first.Rect().Y, ar.Y+56)
	}
	state := area.ScrollState()
	// 600 content in (200 - 56 - 24 = 120) unobscured viewport -> Max = 480.
	if state.Viewport != 120 || state.Max() != 480 {
		t.Fatalf("Viewport = %v Max = %v, want 120 and 480", state.Viewport, state.Max())
	}

	bar := d.hit("Vertical scrollbar")
	if bar.Bounds.Y != ar.Y+56 || bar.Bounds.Bottom() != ar.Bottom()-24 {
		t.Fatalf("Vertical scrollbar bounds = %+v, want Y=%v Bottom=%v", bar.Bounds, ar.Y+56, ar.Bottom()-24)
	}

	// Verify the scroll area's clip is the full n.Rect so scrolled content can pass under [Y, Y+56).
	state.ScrollTo(30)
	d.repaint()
	if first.Rect().Y != ar.Y+56-30 {
		t.Fatalf("scrolled content Y = %v, want %v (passing into [Y, Y+56))", first.Rect().Y, ar.Y+56-30)
	}
	// Check rendered rectangles/clip directly on a ui.Page.
	var pageArea, coloredSlot ui.Box
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Pad(10).Children(func() {
			pageArea = ui.Scroll().Size(300, 200).ContentInset(insets).AlwaysScrollbars().Children(func() {
				coloredSlot = ui.Slot().Height(100).Background(gfx.RGB(10, 20, 30))
				ui.Slot().Height(500)
			})
		})
	}})
	var c gfx.Canvas
	c.SetMeasurer(func(s string, size, weight float32) float32 { return float32(len(s)) * size / 2 })
	page.Paint(&c, gfx.Size{Width: 400, Height: 400})
	pageArea.ScrollState().ScrollTo(30)
	c.Reset()
	page.Paint(&c, gfx.Size{Width: 400, Height: 400})
	foundSlotRect := false
	for _, r := range c.Rectangles() {
		if r.Bounds == coloredSlot.Rect() {
			foundSlotRect = true
			if !r.HasClip || r.ClipOf != pageArea.Rect() {
				t.Fatalf("slot clip = (%v, %+v), want (true, %+v)", r.HasClip, r.ClipOf, pageArea.Rect())
			}
		}
	}
	if !foundSlotRect {
		t.Fatalf("did not find painted rectangle for slot %+v in %+v", coloredSlot.Rect(), c.Rectangles())
	}

	// ScrollToEnd lands the bottom of the last item clear of the Bottom inset.
	area.ScrollState().ScrollToEnd()
	d.repaint()
	if got, want := last.Rect().Bottom(), ar.Bottom()-24; got != want {
		t.Fatalf("ScrollToEnd last bottom = %v, want %v", got, want)
	}
}

func TestScrollContentInsetComposesWithPadAndFollowAndSideways(t *testing.T) {
	var area, first, last ui.Box
	insets := gfx.Insets{Top: 40, Right: 12, Bottom: 20, Left: 16}
	follow := true
	rows := 6
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(200, 200).Pad(10).ContentInset(insets).Sideways().Follow(follow).Children(func() {
				for i := range rows {
					b := ui.Slot().Width(300).Height(50)
					if i == 0 {
						first = b
					}
					last = b
				}
			})
		})
	}
	d := openPage(t, view)
	ar := area.Rect()
	// Unobscured viewport: Y = 200 - (10+40) - (10+20) = 120; X = 200 - (10+16) - (10+12) = 152.
	state := area.ScrollState()
	if state.Viewport != 120 || state.Max() != 180 {
		t.Fatalf("Viewport=%v Max=%v, want 120 and 180", state.Viewport, state.Max())
	}
	if state.ViewportWidth != 152 || state.MaxX() != 148 {
		t.Fatalf("ViewportWidth=%v MaxX=%v, want 152 and 148", state.ViewportWidth, state.MaxX())
	}
	if bars := state.BarGeometry(ar, 10); bars.MaxOffsetX != state.MaxX() || bars.MaxOffsetY != state.Max() {
		t.Fatalf("bar limits %v,%v differ from scroll range %v,%v", bars.MaxOffsetX, bars.MaxOffsetY, state.MaxX(), state.Max())
	}
	// Follow(true) starts at the end: last row ends at ar.Bottom() - 10 - 20.
	if got, want := last.Rect().Bottom(), ar.Bottom()-10-20; got != want {
		t.Fatalf("Follow last bottom = %v, want %v", got, want)
	}
	// Adding rows while Following keeps the last row clear of Pad + Bottom inset.
	rows = 8
	d.repaint()
	if got, want := last.Rect().Bottom(), ar.Bottom()-10-20; got != want {
		t.Fatalf("Follow after growth last bottom = %v, want %v", got, want)
	}
	// ScrollTo(0) places first child at ar.Y + 10 + 40 and ar.X + 10 + 16.
	state.ScrollTo(0)
	d.repaint()
	if first.Rect().Y != ar.Y+50 || first.Rect().X != ar.X+26 {
		t.Fatalf("initial composed placement = (%v, %v), want (%v, %v)", first.Rect().X, first.Rect().Y, ar.X+26, ar.Y+50)
	}
}

func TestStickyChildPinsBelowContentInsetTop(t *testing.T) {
	var area, header ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(300, 200).ContentInset(gfx.Insets{Top: 56}).Children(func() {
				ui.Column().FillWidth().Children(func() {
					header = ui.Row().Sticky().FillWidth().Height(24).Background(pageTheme.Card).Children(func() {
						ui.Text("Section A")
					})
					for range 10 {
						ui.Slot().FillWidth().Height(40)
					}
				})
			})
		})
	}
	d := openPage(t, view)
	ar := area.Rect()
	if header.Rect().Y != ar.Y+56 {
		t.Fatalf("at offset 0 header Y = %v, want %v", header.Rect().Y, ar.Y+56)
	}
	area.ScrollState().ScrollTo(80)
	d.repaint()
	if got, want := header.Rect().Y, ar.Y+56; got != want {
		t.Fatalf("sticky header pinned at %v, want %v", got, want)
	}
}

func TestRevealFocusClearsTopAndBottomContentInset(t *testing.T) {
	var area ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(300, 200).ContentInset(gfx.Insets{Top: 56, Bottom: 24}).Children(func() {
				for i := range 12 {
					ui.KeyInt(i)
					ui.Button("Item " + string(rune('A'+i))).Height(40)
				}
			})
		})
	}
	d := openPage(t, view)
	ar := area.Rect()
	visibleTop := ar.Y + 56
	visibleBottom := ar.Bottom() - 24

	// Focus Item A (at Y+56..Y+96).
	a := d.hit("Item A")
	if err := d.driver.Click(center(a.Bounds)); err != nil {
		t.Fatal(err)
	}
	// Tab down through items; each focused item must stay inside [visibleTop, visibleBottom].
	for k := 1; k < 10; k++ {
		if err := d.driver.Key(gfx.KeyTab, 0); err != nil {
			t.Fatal(err)
		}
		label := "Item " + string(rune('A'+k))
		b := d.hit(label).Bounds
		if b.Y < visibleTop || b.Bottom() > visibleBottom {
			t.Fatalf("Tab to %s: bounds %+v not inside unobscured [%v, %v]", label, b, visibleTop, visibleBottom)
		}
	}
	// Scroll past Item B so it sits under the top inset, then Shift+Tab up to it.
	area.ScrollState().ScrollTo(160)
	d.repaint()
	// Focus Item D (currently visible), then Shift+Tab to C, B.
	dHit := d.hit("Item D")
	if err := d.driver.Click(center(dHit.Bounds)); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Item C", "Item B", "Item A"} {
		if err := d.driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
			t.Fatal(err)
		}
		b := d.hit(label).Bounds
		if b.Y < visibleTop || b.Bottom() > visibleBottom {
			t.Fatalf("Shift+Tab to %s: bounds %+v not inside unobscured [%v, %v]", label, b, visibleTop, visibleBottom)
		}
	}
}

func TestScrollContentInsetPanicsOnNonScrollSanitizesAndAllocatesZero(t *testing.T) {
	t.Run("panics on non-scroll Box", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("expected ContentInset on a non-scroll Box to panic")
			}
			if msg, ok := r.(string); !ok || !strings.Contains(msg, "ContentInset") {
				t.Fatalf("unexpected panic value: %v", r)
			}
		}()
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Column().ContentInset(gfx.Insets{Top: 10})
		}})
		var c gfx.Canvas
		c.SetMeasurer(func(s string, size, weight float32) float32 { return float32(len(s)) * size / 2 })
		page.Paint(&c, gfx.Size{Width: 200, Height: 200})
	})

	t.Run("negative and NaN insets clamp to zero", func(t *testing.T) {
		nan := float32(math.NaN())
		var area, first ui.Box
		d := openPage(t, func() {
			area = ui.Scroll().Size(200, 200).ContentInset(gfx.Insets{Top: -20, Right: nan, Bottom: -10, Left: nan}).Children(func() {
				first = ui.Slot().Height(400)
			})
		})
		_ = d
		if first.Rect().Y != area.Rect().Y || first.Rect().X != area.Rect().X {
			t.Fatalf("sanitized placement = %+v, want origin %+v", first.Rect(), area.Rect())
		}
		if area.ScrollState().Viewport != 200 {
			t.Fatalf("Viewport = %v, want 200", area.ScrollState().Viewport)
		}
	})

	t.Run("warm paint allocates zero", func(t *testing.T) {
		var area ui.Box
		page := ui.NewPage(ui.PageConfig{View: func() {
			area = ui.Scroll().Size(300, 200).ContentInset(gfx.Insets{Top: 56, Bottom: 24}).AlwaysScrollbars().Children(func() {
				ui.Slot().Height(800)
			})
		}})
		var canvas gfx.Canvas
		canvas.SetMeasurer(func(s string, size, weight float32) float32 { return float32(len(s)) * size / 2 })
		bounds := gfx.Size{Width: 300, Height: 200}
		paint := func() {
			canvas.Reset()
			page.Paint(&canvas, bounds)
		}
		for range 3 {
			paint()
		}
		_ = area
		if allocs := testing.AllocsPerRun(50, paint); allocs != 0 {
			t.Fatalf("warm paint with ContentInset and Scrollbars allocated %v times", allocs)
		}
	})
}

func TestListContentInsetCoversFullClipAndPinsSectionHeaders(t *testing.T) {
	const totalRows = 30
	const rowH = float32(20)
	insets := gfx.Insets{Top: 80, Bottom: 24}

	var list ui.ListState
	list.Header = func(i int) bool { return i%10 == 0 }
	var area ui.Box
	var declared [totalRows]bool
	var headerBoxes [3]ui.Box
	var rowBoxes [totalRows]ui.Box
	labels := make([]string, totalRows)
	for i := range labels {
		labels[i] = fmt.Sprintf("Row %d", i)
	}

	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.List(&list, totalRows, func(row ui.ListRow) {
				declared[row.Index] = true
				row.Element.Height(rowH)
				row.Element.Children(func() {
					ui.Text(labels[row.Index])
				})
				if row.Index%10 == 0 {
					headerBoxes[row.Index/10] = row.Element
				}
				rowBoxes[row.Index] = row.Element
			}).Size(300, 200).ContentInset(insets)
		})
	}
	d := openPage(t, view)
	ar := area.Rect()
	scrollTo := func(y float32) {
		declared = [totalRows]bool{}
		headerBoxes = [3]ui.Box{}
		rowBoxes = [totalRows]ui.Box{}
		area.ScrollState().ScrollTo(y)
		d.repaint()
		declared = [totalRows]bool{}
		headerBoxes = [3]ui.Box{}
		rowBoxes = [totalRows]ui.Box{}
		d.repaint()
	}

	// Offset 0: Group 0 header sits at unobscured top (ar.Y + 80).
	scrollTo(0)
	if got, want := headerBoxes[0].Rect().Y, ar.Y+80; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 0 header 0 Y = %v, want %v", got, want)
	}

	// Offset 100: Group 0 header pins at ar.Y + 80.
	scrollTo(100)
	if got, want := headerBoxes[0].Rect().Y, ar.Y+80; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 100 pinned header 0 Y = %v, want %v", got, want)
	}

	// Offset 190: Group 1 header (row 10, content y=200) is at ar.Y + 90 and pushes Group 0 up to ar.Y + 70.
	scrollTo(190)
	if got, want := headerBoxes[0].Rect().Y, ar.Y+70; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 190 pushed header 0 Y = %v, want %v", got, want)
	}
	if got, want := rowBoxes[10].Rect().Y, ar.Y+90; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 190 header 1 Y = %v, want %v", got, want)
	}

	// Offset 200 (review scenario): full clip [120..320) covers indices 6..15.
	scrollTo(200)
	for i := 6; i <= 15; i++ {
		if !declared[i] {
			t.Fatalf("offset 200 did not declare row %d covering full clip [120..320)", i)
		}
	}
	if got, want := headerBoxes[1].Rect().Y, ar.Y+80; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 200 header 1 Y = %v, want %v", got, want)
	}

	// Offset 220: Group 1 header pins at ar.Y + 80.
	scrollTo(220)
	if got, want := headerBoxes[1].Rect().Y, ar.Y+80; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("offset 220 pinned header 1 Y = %v, want %v", got, want)
	}

	// Warm paint of grouped List with ContentInset allocates nothing.
	var pageArea ui.Box
	var warmList ui.ListState
	warmList.Header = func(i int) bool { return i%10 == 0 }
	page := ui.NewPage(ui.PageConfig{Theme: &pageTheme, View: func() {
		ui.Column().Fill().Children(func() {
			pageArea = ui.List(&warmList, totalRows, func(row ui.ListRow) {
				row.Element.Height(rowH).Children(func() {
					ui.Text(labels[row.Index])
				})
			}).Size(300, 200).ContentInset(insets)
		})
	}})
	var canvas gfx.Canvas
	canvas.SetMeasurer(func(s string, size, weight float32) float32 { return float32(len(s)) * size / 2 })
	paint := func() {
		canvas.Reset()
		page.Paint(&canvas, gfx.Size{Width: 300, Height: 200})
	}
	paint()
	pageArea.ScrollState().ScrollTo(220)
	paint()
	paint()
	_ = pageArea
	if allocs := testing.AllocsPerRun(50, paint); allocs != 0 {
		t.Fatalf("warm grouped List paint with ContentInset allocated %v times", allocs)
	}
}

func TestListRowWidthScrollsWithinContentInset(t *testing.T) {
	var list ui.ListState
	list.RowWidth = 300
	var area, firstRow ui.Box
	rightInset := float32(60)
	d := openPage(t, func() {
		area = ui.List(&list, 20, func(row ui.ListRow) {
			row.Element.Height(20)
			if row.Index == 0 {
				firstRow = row.Element
			}
		}).Size(300, 200).ContentInset(gfx.Insets{Right: rightInset})
	})
	wantOffset := func(want float32) {
		t.Helper()
		if got := list.ScrollX(); got != want {
			t.Fatalf("horizontal offset = %v, want %v", got, want)
		}
		if got, want := firstRow.Rect().Right(), area.Rect().Right()-want; got != want {
			t.Fatalf("first row ends at %v, want %v", got, want)
		}
	}

	d.wheel(area.Rect(), 25, 0, 0)
	wantOffset(25)
	list.ScrollToX(100)
	d.repaint()
	wantOffset(60)
	d.wheel(area.Rect(), -100, 0, 0)
	wantOffset(0)
	d.wheel(area.Rect(), 0, 100, gfx.ModifierShift)
	wantOffset(60)

	rightInset = 0
	d.repaint()
	wantOffset(0)
}

func TestTreeContentInsetCoversFullClip(t *testing.T) {
	const totalRows = 30
	const rowH = float32(20)
	insets := gfx.Insets{Top: 80, Bottom: 24}

	var tree ui.TreeState
	var declared [totalRows]bool
	tree.Node = func(i int) ui.TreeNode {
		return ui.TreeNode{Height: rowH}
	}
	labels := make([]string, totalRows)
	for i := range labels {
		labels[i] = fmt.Sprintf("Node %d", i)
	}
	labelOf := func(i int) string {
		declared[i] = true
		return labels[i]
	}

	d := openPage(t, func() {
		ui.Column().Fill().Children(func() {
			ui.Tree(&tree, totalRows, labelOf, nil).Size(300, 200).ContentInset(insets)
		})
	})
	declared = [totalRows]bool{}
	tree.Scroll.ScrollTo(200)
	d.repaint()
	declared = [totalRows]bool{}
	d.repaint()
	for i := 6; i <= 15; i++ {
		if !declared[i] {
			t.Fatalf("tree offset 200 did not declare row %d covering full clip [120..320)", i)
		}
	}
}

func TestScrollContentInsetScrollbarDragAvoidsFloatingBars(t *testing.T) {
	var area ui.Box
	insets := gfx.Insets{Top: 32, Right: 20, Bottom: 24}
	bottomClicks, rightClicks := 0, 0
	d := openPage(t, func() {
		ui.Stack().Size(300, 200).Children(func() {
			area = ui.Scroll().Fill().Sideways().ContentInset(insets).AlwaysScrollbars().ScrollbarSize(10).Children(func() {
				ui.Slot().Size(900, 900)
			})
			ui.Row().Absolute().Top(0).Right(0).Bottom(0).Width(20).Background(pageTheme.Card).Children(func() {
				if ui.Button("RightBar").Fill().Clicked() {
					rightClicks++
				}
			})
			ui.Row().Absolute().Left(0).Right(0).Bottom(0).Height(24).Background(pageTheme.Card).Children(func() {
				if ui.Button("BottomBar").Fill().Clicked() {
					bottomClicks++
				}
			})
		})
	})
	state := area.ScrollState()
	ar := area.Rect()
	g := state.BarGeometry(ar, 10)
	vBar := d.hit("Vertical scrollbar").Bounds
	hBar := d.hit("Horizontal scrollbar").Bounds
	if vBar != g.VerticalTrack {
		t.Fatalf("Vertical scrollbar bounds = %+v, want %+v", vBar, g.VerticalTrack)
	}
	if hBar != g.HorizontalTrack {
		t.Fatalf("Horizontal scrollbar bounds = %+v, want %+v", hBar, g.HorizontalTrack)
	}
	if vBar.Right() > ar.Right()-20 {
		t.Fatalf("Vertical scrollbar %+v overlaps right bar at x=%v", vBar, ar.Right()-20)
	}
	if hBar.Bottom() > ar.Bottom()-24 {
		t.Fatalf("Horizontal scrollbar %+v overlaps bottom bar at y=%v", hBar, ar.Bottom()-24)
	}

	// Drag vertical thumb downward by 40 px.
	vx, vy := center(g.VerticalThumb)
	if err := d.driver.Press(vx, vy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(vx, vy+40); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(vx, vy+40, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	wantY := g.VerticalOffsetForThumb(g.VerticalThumb.Y + 40)
	if state.Offset <= 0 || math.Abs(float64(state.Offset-wantY)) > 1 {
		t.Fatalf("after vertical drag Offset = %v, want ~%v", state.Offset, wantY)
	}

	// Drag horizontal thumb rightward by 60 px.
	hx, hy := center(g.HorizontalThumb)
	if err := d.driver.Press(hx, hy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(hx+60, hy); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(hx+60, hy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	wantX := g.HorizontalOffsetForThumb(g.HorizontalThumb.X + 60)
	if state.OffsetX <= 0 || math.Abs(float64(state.OffsetX-wantX)) > 1 {
		t.Fatalf("after horizontal drag OffsetX = %v, want ~%v", state.OffsetX, wantX)
	}

	// Clicks on the floating bottom and right bars reach those bars, not the scrollbars.
	if err := d.driver.Click(150, 190); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Click(290, 100); err != nil {
		t.Fatal(err)
	}
	if bottomClicks != 1 || rightClicks != 1 {
		t.Fatalf("floating bar clicks = bottom:%d right:%d, want 1/1", bottomClicks, rightClicks)
	}
}
