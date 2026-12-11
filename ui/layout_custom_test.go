package ui_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/vivaui/viva/ui"
)

// masonry is the acceptance custom layout: it balances cards of known heights
// across columns, then stacks each column by the heights the page measured.
type masonry struct {
	columns int
	Gap     float32

	columnHeight []float32
	columnOf     []int
	placedHeight []float32
}

func newMasonry(columns int, Gap float32, cards int) *masonry {
	return &masonry{
		columns: columns, Gap: Gap,
		columnHeight: make([]float32, columns),
		columnOf:     make([]int, cards),
		placedHeight: make([]float32, columns),
	}
}

func (m *masonry) MeasureWidth(*ui.LayoutContext) float32 { return 0 } // FillWidth decides

func (m *masonry) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	width := (bounds.Width - m.Gap*float32(m.columns-1)) / float32(m.columns)
	for i := 0; i < ctx.Count(); i++ {
		ctx.SetWidth(i, width)
		ctx.SetX(i, bounds.X) // provisional; the column is chosen after heights are known
	}
}

func (m *masonry) MeasureHeight(ctx *ui.LayoutContext) float32 {
	if n := ctx.Count(); n > len(m.columnOf) {
		m.columnOf = append(m.columnOf, make([]int, n-len(m.columnOf))...)
	}
	for i := range m.columnHeight {
		m.columnHeight[i] = 0
	}
	for i := 0; i < ctx.Count(); i++ {
		column := 0
		for c := 1; c < m.columns; c++ {
			if m.columnHeight[c] < m.columnHeight[column] {
				column = c
			}
		}
		m.columnOf[i] = column
		m.columnHeight[column] += ctx.Height(i) + m.Gap
	}
	var tallest float32
	for _, height := range m.columnHeight {
		tallest = max(tallest, height-m.Gap)
	}
	return tallest
}

func (m *masonry) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	width := (bounds.Width - m.Gap*float32(m.columns-1)) / float32(m.columns)
	for i := range m.placedHeight {
		m.placedHeight[i] = 0
	}
	for i := 0; i < ctx.Count(); i++ {
		column := m.columnOf[i]
		height := ctx.Height(i)
		ctx.SetX(i, bounds.X+float32(column)*(width+m.Gap))
		ctx.SetHeight(i, height)
		ctx.SetY(i, bounds.Y+m.placedHeight[column])
		m.placedHeight[column] += height + m.Gap
	}
}

type masonryModel struct {
	layout    *masonry
	heights   []float32
	labels    []string
	overlay   bool
	menu      bool
	open      bool
	container ui.Box
	View      func()
}

func newMasonryModel(columns int, heights ...float32) *masonryModel {
	m := &masonryModel{heights: heights, layout: newMasonry(columns, 8, len(heights))}
	m.labels = make([]string, len(heights))
	for i := range heights {
		m.labels[i] = fmt.Sprintf("card %d", i)
	}
	m.View = m.page
	return m
}

func (m *masonryModel) page() {
	ui.Column().Fill().Pad(10).Children(func() {
		m.container = ui.CustomLayout(m.layout).FillWidth()
		m.container.Children(func() {
			for i, height := range m.heights {
				ui.Column().Height(height).Hit(ui.ID(), m.labels[i]).Children(func() {
					ui.Text(m.labels[i])
					if m.menu && i == 1 {
						more := ui.Button("More")
						ui.Menu(more, &m.open, func(menu *ui.MenuItems) {
							menu.Item("Rename")
						})
					}
				})
			}
			if m.overlay {
				ui.Row().Absolute().Inset(0).Hit(ui.ID(), "overlay").Children(func() {})
			}
		})
	})
}

// A custom layout measures its children, balances them into columns, and places
// them without the page's flow; identities, hits and dimensions survive.
func TestCustomLayoutMasonry(t *testing.T) {
	m := newMasonryModel(2, 40, 60, 30, 50, 20)
	d := openPage(t, m.View)
	container := m.container.Rect()
	gap := m.layout.Gap
	columnWidth := (container.Width - gap) / 2
	if columnWidth <= 0 {
		t.Fatalf("container width %v leaves no card width", container.Width)
	}
	bounds := make([]ui.Rect, len(m.heights))
	for i, label := range m.labels {
		bounds[i] = d.hit(label).Bounds
		if bounds[i].Width < columnWidth-0.5 || bounds[i].Width > columnWidth+0.5 {
			t.Fatalf("%s width %v, want the column width %v", label, bounds[i].Width, columnWidth)
		}
		if bounds[i].X < container.X-0.5 || bounds[i].X+bounds[i].Width > container.X+container.Width+0.5 {
			t.Fatalf("%s at %v is outside the container %v", label, bounds[i], container)
		}
		if bounds[i].Y < container.Y-0.5 || bounds[i].Y+bounds[i].Height > container.Y+container.Height+0.5 {
			t.Fatalf("%s at %v is outside the container %v", label, bounds[i], container)
		}
	}
	// The greedy balance with heights 40, 60, 30, 50, 20 puts cards 0, 2 and 4 in
	// the first column and 1 and 3 in the second.
	for _, pair := range [][2]int{{0, 2}, {2, 4}, {1, 3}} {
		a, b := bounds[pair[0]], bounds[pair[1]]
		if a.X != b.X {
			t.Fatalf("cards %d and %d are in different columns: %v, %v", pair[0], pair[1], a, b)
		}
	}
	if bounds[0].X == bounds[1].X {
		t.Fatalf("cards 0 and 1 did not go to different columns: %v", bounds[0])
	}
	for i, label := range m.labels {
		texts := d.textsNamed(label)
		if len(texts) == 0 {
			t.Fatalf("%s has no text", label)
		}
		text := texts[0]
		if text.X < bounds[i].X-0.5 || text.X > bounds[i].X+bounds[i].Width+0.5 {
			t.Fatalf("%s text at %v is not in its card %v: the child's subtree did not move with the column", label, text, bounds[i])
		}
	}
	for _, column := range [][]int{{0, 2, 4}, {1, 3}} {
		for j := 1; j < len(column); j++ {
			above, below := bounds[column[j-1]], bounds[column[j]]
			if got := below.Y - (above.Y + above.Height); got < gap-0.5 || got > gap+0.5 {
				t.Fatalf("cards %d and %d are %v apart, want %v", column[j-1], column[j], got, gap)
			}
		}
	}
	// The container is as tall as the tallest column.
	var tallest float32
	for _, b := range bounds {
		tallest = max(tallest, b.Y+b.Height)
	}
	if got := container.Y + container.Height; got < tallest-0.5 || got > tallest+0.5 {
		t.Fatalf("container bottom %v, tallest column %v", got, tallest)
	}
}

// The layout callbacks and the page paint allocate nothing once warm.
func TestCustomLayoutAllocatesNothing(t *testing.T) {
	m := newMasonryModel(3, 40, 60, 30, 50, 20, 70)
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	drawPage(page, canvas, m.View)
	if allocs := testing.AllocsPerRun(100, func() { drawPage(page, canvas, m.View) }); allocs != 0 {
		t.Fatalf("a warm custom layout allocates %v times a frame, want 0", allocs)
	}
}

func BenchmarkCustomLayoutMasonry(b *testing.B) {
	m := newMasonryModel(3, 40, 60, 30, 50, 20, 70)
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	drawPage(page, canvas, m.View)
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, m.View)
	}
}

// An absolute child is the page's, not the layout's: it takes no place in the
// layout's count or height, and fills the container after the layout places the
// in-flow children.
func TestCustomLayoutLeavesAbsoluteChildrenToThePage(t *testing.T) {
	m := newMasonryModel(2, 40, 60, 30)
	m.overlay = true
	d := openPage(t, m.View)
	container := m.container.Rect()
	overlay := d.hit("overlay").Bounds
	if overlay != container {
		t.Fatalf("the absolute child at %v does not fill the container %v", overlay, container)
	}
	if m.container.Rect().Height != 40+8+30 {
		t.Fatalf("the absolute child changed the layout height: %v", m.container.Rect())
	}
}

// A custom layout inside Scroll contributes its content height and scrolls as one.
func TestCustomLayoutInScroll(t *testing.T) {
	m := newMasonryModel(2, 40, 60, 30, 50)
	var area ui.Box
	page := func() {
		ui.Column().Fill().Pad(10).Children(func() {
			area = ui.ScrollAt(5).Width(220).Height(50)
			area.Children(func() {
				ui.CustomLayout(m.layout).FillWidth().Children(func() {
					for i, height := range m.heights {
						ui.Column().Height(height).Hit(ui.ID(), m.labels[i]).Children(func() {})
					}
				})
			})
		})
	}
	openPage(t, page)
	state := area.ScrollState()
	if state.Content < 90-0.5 {
		t.Fatalf("scroll content %v, want the custom layout's height", state.Content)
	}
	if state.Offset != 5 {
		t.Fatalf("scroll offset %v, want 5", state.Offset)
	}
	if state.Max() <= 0 {
		t.Fatalf("scroll area with content %v and viewport %v does not scroll", state.Content, state.Viewport)
	}
}

func TestCustomLayoutInAMemoMatchesFreshLayout(t *testing.T) {
	m := newMasonryModel(2, 40, 60, 30, 50, 20)
	version, runs := 0, 0
	view := func() {
		ui.MemoOn(version, func() {
			runs++
			m.page()
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	want := mp.output()
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("retaining a custom layout changed its geometry or output")
		}
	}
	if runs != 1 {
		t.Fatal("a stable custom layout redeclared")
	}
	m.heights[1] = 90
	version++
	mp.draw(view)
	cached := mp.output()
	fresh := newMemoPage()
	fresh.draw(view)
	if !reflect.DeepEqual(cached, fresh.output()) {
		t.Fatal("a changed custom layout differed from fresh measurement")
	}
}

// The context refuses a placement on the wrong axis: X is fixed before heights are
// measured, so a layout cannot move it from PlaceHeight.
func TestCustomLayoutRejectsTheWrongPhase(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a layout setting a height in PlaceWidth did not panic")
		}
	}()
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	drawPage(page, canvas, func() {
		ui.CustomLayout(wrongPhase{}).Children(func() { ui.Row() })
	})
}

type wrongPhase struct{}

func (wrongPhase) MeasureWidth(*ui.LayoutContext) float32 { return 0 }
func (wrongPhase) PlaceWidth(ctx *ui.LayoutContext, _ ui.Rect) {
	ctx.SetHeight(0, 1)
}
func (wrongPhase) MeasureHeight(*ui.LayoutContext) float32 { return 0 }
func (wrongPhase) PlaceHeight(*ui.LayoutContext, ui.Rect)  {}

// A popup declared inside a card follows the card when the layout chooses its
// column after measuring heights: End places it again from the final anchor.
func TestCustomLayoutMovesOverlaysWithReorderedChildren(t *testing.T) {
	m := newMasonryModel(2, 40, 60, 30, 50, 20)
	m.menu, m.open = true, true
	d := openPage(t, m.View)
	container := m.container.Rect()
	columnWidth := (container.Width - m.layout.Gap) / 2
	item := d.hit("Rename").Bounds
	if item.X <= container.X+columnWidth/2 {
		t.Fatalf("the menu at %v did not follow its card into the right column (container %v)", item, container)
	}
}
