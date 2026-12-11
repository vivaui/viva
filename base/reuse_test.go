package base_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// reuseModel is a page of most kinds of control: a field that takes the focus
// as the page opens, buttons with a tooltip, a check box, a switch, radios, tabs,
// a select, a menu, a popover, a modal, rows a Memo copies in a scroll area, and
// a list.
type reuseModel struct {
	query            string
	check, on        bool
	radio, tab, pick int
	menu, pop, modal bool
	rows             []string
	list             ui.ListState
	clicks           int
	readsHover       bool // the page reads the hover as it declares
	noPad            bool // the page has no control of its own
	moves            int  // pointer moves the custom control took
	pad              ui.Handlers
}

func (m *reuseModel) view(c ui.C) {
	ui.Column(c).Fill().Pad(12).Gap(8).Children(func() {
		ui.TextField(c, &m.query, "Search", "Search").AutoFocus()
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "Add").Tooltip("Add a row").Clicked() {
				m.rows = append(m.rows, fmt.Sprintf("Added %d", len(m.rows)))
			}
			ui.Checkbox(c, &m.check, "Check")
			ui.Switch(c, &m.on, "Switch")
			// A control of the application's own that counts the moves over it and
			// asks for no repaint: the count shows at the next paint that declares.
			if !m.noPad && m.pad.Pointer == nil {
				m.pad.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
					if event.Kind == gfx.PointerMove {
						m.moves++
					}
					return gfx.EventResult{}
				}
			}
			if !m.noPad {
				ui.Control(c, "Pad", &m.pad).Size(60, 24).Children(func() {
					ui.Text(c, fmt.Sprint(m.moves))
				})
			}
			help := ui.Button(c, "Help")
			if m.readsHover && help.State().Hovered {
				ui.Text(c, "Opens the guide")
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			// A card whose inside follows the card's hover, and a box that fades
			// with its own: what is inside them changes with a hover of its parent.
			card := ui.Row(c).Pad(4).Hit(gfx.Item(7001), "Card")
			card.Children(func() {
				ui.Row(c).Size(24, 16).Background(gfx.RGB(220, 220, 220)).StateFrom(card).
					Hover(ui.Look{}.Background(gfx.RGB(40, 90, 200)))
			})
			ui.Row(c).Pad(4).Hit(gfx.Item(7002), "Fade").Hover(ui.Look{}.Opacity(0.4)).Children(func() {
				ui.Text(c, "faded")
			})
		})
		ui.RadioGroup(c).Children(func() {
			ui.Radio(c, &m.radio, 0, "First")
			ui.Radio(c, &m.radio, 1, "Second")
		})
		ui.Tabs(c, &m.tab, []int{0, 1}, func(i int) string { return []string{"General", "Advanced"}[i] })
		ui.Select(c, &m.pick, []int{0, 1, 2}, func(i int) string { return []string{"System", "Light", "Dark"}[i] })
		ui.Row(c).Gap(8).Children(func() {
			more := ui.Button(c, "More")
			if more.Clicked() {
				m.menu = true
			}
			ui.Menu(c, more, &m.menu, func(items *ui.MenuItems) {
				if items.Item("Rename").Clicked() {
					m.clicks++
				}
				items.Item("Delete")
			})
			info := ui.Button(c, "Info")
			if info.Clicked() {
				m.pop = !m.pop
			}
			ui.Popover(c, info, &m.pop, ui.PopoverSpec{}, func() {
				ui.Text(c, "Details")
				ui.Button(c, "Close")
			})
			if ui.Button(c, "Open dialog").Clicked() {
				m.modal = true
			}
			ui.Modal(c, &m.modal, "Dialog", ui.ModalSpec{}, func() {
				ui.Text(c, "Body")
			}, func() {
				if ui.Button(c, "Done").Clicked() {
					m.modal = false
				}
			})
		})
		ui.Scroll(c).FillWidth().Height(120).Children(func() {
			for i, row := range m.rows {
				ui.Memo(c.KeyInt(i), row, func() {
					ui.Row(c).Gap(8).Children(func() {
						ui.Text(c, row).Grow(1)
						ui.Button(c, "Open")
					})
				})
			}
		})
		ui.List(c, &m.list, 30, func(row ui.ListRow) {
			row.Element.PadX(8).Children(func() {
				ui.Text(row.C, fmt.Sprintf("Item %d", row.Index))
			})
		}).Label("Items").Height(120)
	})
}

// shown is what a frame shows and offers: its primitives, labels, texts, hits,
// focus and hover, and what assistive technology reads.
type shown struct {
	Primitives []app.Primitive
	Labels     []app.Label
	Texts      []gfx.Text
	Hits       []gfx.Hit
	HitTexts   []gfx.HitText
	Focused    gfx.ID
	Hovered    gfx.ID
	Access     []app.AccessNode
}

func shownBy(d *app.Driver) shown {
	s := d.Snapshot()
	return shown{s.Primitives, s.Labels, s.Texts, s.Hits, s.HitTexts, s.Focused, s.Hovered, d.Accessibility()}
}

// runReuseScript drives the page through hovering, clicking, typing, menus,
// popovers, a dialog and scrolling, and returns what every step shows.
func runReuseScript(t *testing.T, readsHover, noPad bool) ([]shown, []string, int) {
	t.Helper()
	m := &reuseModel{rows: []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta"}, readsHover: readsHover, noPad: noPad}
	page := ui.NewPage(ui.PageConfig{View: m.view})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 640, Height: 720}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var steps []shown
	var names []string
	record := func(name string) {
		steps, names = append(steps, shownBy(d)), append(names, name)
	}
	at := func(label string) (float32, float32, bool) {
		for _, hit := range d.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel && !hit.ID.IsZero() {
				return hit.Bounds.X + hit.Bounds.Width/2, hit.Bounds.Y + hit.Bounds.Height/2, true
			}
		}
		return 0, 0, false
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hover := func(label string) {
		if x, y, ok := at(label); ok {
			must(d.Move(x, y))
			record("hover " + label)
			must(d.Advance(700 * time.Millisecond)) // transitions settle, a tooltip shows
			record("dwell " + label)
		}
	}
	click := func(label string) {
		if x, y, ok := at(label); ok {
			must(d.Click(x, y))
			record("click " + label)
		}
	}
	record("open")
	for _, label := range []string{"Add", "Check", "Card", "Fade", "Card", "Switch", "Pad", "Help", "Pad", "First", "Second", "General", "Advanced", "More", "Info", "Open", "Search"} {
		hover(label)
	}
	click("Check")
	hover("Switch")
	click("Second")
	hover("First")
	click("First") // the dot moves: look at it on its way
	must(d.Advance(40 * time.Millisecond))
	record("radio dot moving")
	hover("Help")
	hover("Second")
	must(d.Key(gfx.KeyDown, 0)) // the arrow keys move the choice through the group
	record("arrow in group")
	hover("Help")
	must(d.Key(gfx.KeyUp, 0))
	record("arrow back in group")
	click("Add")
	hover("Add")
	click("Search")
	must(d.Type("ssh"))
	record("type")
	hover("Check")
	click("More")
	hover("Rename")
	hover("Delete")
	click("Rename")
	hover("Info")
	click("Info")
	hover("Close")
	hover("Details")
	click("Info")
	click("Open dialog")
	hover("Done")
	click("Done")
	if x, y, ok := at("Open"); ok {
		must(d.Move(x, y))
		must(d.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: 40}))
		record("scroll rows")
		must(d.Advance(time.Second))
		must(d.Paint()) // declared at rest: the Memo rows are copies now
		record("rows at rest")
		hover("Open")
	}
	if x, y, ok := at("Item 1"); ok {
		must(d.Move(x, y))
		record("hover item")
		must(d.Click(x, y))
		record("click item")
		must(d.Move(x, y+30))
		record("hover next item")
	}
	must(d.Leave())
	record("leave")
	return steps, names, base.ReusedPaints(page)
}

// compareReuse runs the script declaring every paint and then reusing the
// declarations it may, and fails at the first step where what the page shows or
// offers differs. It returns how many paints reused a declaration.
func compareReuse(t *testing.T, readsHover, noPad bool) int {
	t.Helper()
	base.DeclareEveryPaint(true)
	declared, names, never := runReuseScript(t, readsHover, noPad)
	base.DeclareEveryPaint(false)
	reused, _, count := runReuseScript(t, readsHover, noPad)
	if never != 0 {
		t.Fatalf("%d paints reused a declaration while every paint declares", never)
	}
	if len(declared) != len(reused) {
		t.Fatalf("%d steps declaring, %d reusing", len(declared), len(reused))
	}
	for i := range declared {
		a, b := declared[i], reused[i]
		for _, part := range []struct {
			name string
			a, b any
		}{
			{"primitives", a.Primitives, b.Primitives}, {"labels", a.Labels, b.Labels},
			{"texts", a.Texts, b.Texts}, {"hits", a.Hits, b.Hits}, {"hit texts", a.HitTexts, b.HitTexts},
			{"focus", a.Focused, b.Focused}, {"hover", a.Hovered, b.Hovered}, {"accessibility", a.Access, b.Access},
		} {
			if !reflect.DeepEqual(part.a, part.b) {
				t.Fatalf("step %d (%s): the %s differ when the declaration is reused", i, names[i], part.name)
			}
		}
	}
	return count
}

// A page that paints its last declaration again while only the pointer moves
// shows and offers, at every step, exactly what it shows and offers when it
// declares every paint: through hovers, clicks, typing, a radio's moving dot,
// the arrow keys in a group, menus, a popover, a dialog and scrolling.
// It holds with and without a control of the application's own, which asks to
// hear the pointer and so hides what the page alone asks of the canvas.
func TestReusedDeclarationShowsWhatDeclaringShows(t *testing.T) {
	for _, noPad := range []bool{false, true} {
		if paints := compareReuse(t, false, noPad); paints == 0 {
			t.Fatalf("no paint reused the page's declaration (no pad: %v): the comparison proves nothing", noPad)
		}
	}
}

// A page that reads the hover as it declares is declared for every hover: what
// it shows for the control under the pointer comes from its declaration.
func TestADeclarationThatReadsTheHoverIsNotReused(t *testing.T) {
	if count := compareReuse(t, true, false); count != 0 {
		t.Fatalf("%d paints reused a declaration that read the hover", count)
	}
}

// A pointer going back and forth over a page that reuses its declaration leaves
// the page's routes as one paint makes them: what a paint adds to them does not
// pile up paint after paint.
func TestReusedPaintsKeepTheRoutesOnePaintMakes(t *testing.T) {
	m := &reuseModel{rows: []string{"alpha", "beta"}}
	page := ui.NewPage(ui.PageConfig{View: m.view})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 640, Height: 720}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var points []gfx.Point
	for _, hit := range d.Snapshot().Hits {
		if (hit.Label == "First" || hit.Label == "Second") && !hit.IsLabel {
			points = append(points, gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2})
		}
	}
	if len(points) != 2 {
		t.Fatalf("found %d radios", len(points))
	}
	routes := base.PaintRoutes(page)
	if routes == 0 {
		t.Fatal("the page's paint added no route: the radio group is a focus group")
	}
	before := base.ReusedPaints(page)
	for i := range 40 {
		if err := d.Move(points[i%2].X, points[i%2].Y); err != nil {
			t.Fatal(err)
		}
		if got := base.PaintRoutes(page); got != routes {
			t.Fatalf("after %d hovers the paint's routes hold %d entries, one paint makes %d", i+1, got, routes)
		}
	}
	if base.ReusedPaints(page) == before {
		t.Fatal("the hovers did not reuse the declaration")
	}
}

// A declaration painted while delivering an event is not kept for the repaint
// that follows, even when the event is a held PointerMove that did not reach a
// Page.onPointer route before Canvas.DeliverPointer ran.
func TestEventPassDeclarationIsNotKept(t *testing.T) {
	split := ui.SplitterState{Pos: 200}
	var syncedPos float32
	var viewCalls int
	page := ui.NewPage(ui.PageConfig{
		View: func(c ui.C) {
			viewCalls++
			syncedPos = split.Pos
			ui.Row(c).Fill().Children(func() {
				ui.Column(c).Width(syncedPos).Children(func() { ui.Text(c, "left") })
				ui.Splitter(c, &split).Mins(80, 80).Label("Split")
				ui.Column(c).Grow(1).Children(func() { ui.Text(c, "right") })
			})
		},
	})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 480, Height: 320}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	var x, y float32
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == "Split" && !hit.IsLabel && !hit.ID.IsZero() {
			x, y = hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
			break
		}
	}
	if err := d.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	viewsBeforeMove := viewCalls
	if err := d.Move(x+50, y); err != nil {
		t.Fatal(err)
	}
	if split.Pos != 250 || syncedPos != 250 {
		t.Fatalf("after drag move split.Pos=%v syncedPos=%v, want 250", split.Pos, syncedPos)
	}
	if got := viewCalls - viewsBeforeMove; got < 2 {
		t.Fatalf("drag move ran View %d times (deliver + repaint), want >= 2", got)
	}
	if err := d.Release(x+50, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}
