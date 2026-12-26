package ui_test

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// --- group rows that stay at the top while their hosts scroll under them ---

// stickyGroup is one group of a tree whose group row pins to the top: its hosts
// show while it is open.
type stickyGroup struct {
	Name  string
	open  bool
	hosts []string
}

type stickyEntry struct {
	group, host int // host -1 for the group's own row
}

type stickyTree struct {
	groups  []stickyGroup
	visible []stickyEntry
	state   ui.TreeState
	sel     ui.Selection
	chosen  string
	toggled string
	border  gfx.Color // the page's hairline colour, read while the page paints
}

func newStickyTree(groups int, hosts int) *stickyTree {
	m := &stickyTree{}
	for g := range groups {
		group := stickyGroup{Name: fmt.Sprintf("Group %d", g), open: true}
		for h := range hosts {
			group.hosts = append(group.hosts, fmt.Sprintf("G%d-%d", g, h))
		}
		m.groups = append(m.groups, group)
	}
	m.state.Node = m.Node
	m.state.Label = m.Name
	m.state.Key = func(i int) int { e := m.visible[i]; return e.group<<16 | (e.host + 1) }
	m.state.RowHeight = 24
	m.state.Indent = 16
	// The group rows head their sections, so the one at the top stays there while
	// its hosts scroll past it.
	m.state.Header = func(i int) bool { return m.visible[i].host < 0 }
	m.state.RowBackground = func(i int) gfx.Color {
		m.border = ui.PageTheme().Border
		if m.visible[i].host < 0 {
			return ui.PageTheme().Background // opaque: it hides what scrolls under it
		}
		return gfx.Color{}
	}
	m.flatten()
	return m
}

func (m *stickyTree) flatten() {
	m.visible = m.visible[:0]
	for g, group := range m.groups {
		m.visible = append(m.visible, stickyEntry{group: g, host: -1})
		if group.open {
			for h := range group.hosts {
				m.visible = append(m.visible, stickyEntry{group: g, host: h})
			}
		}
	}
}

func (m *stickyTree) Node(i int) ui.TreeNode {
	e := m.visible[i]
	if e.host < 0 {
		return ui.TreeNode{Branch: true, Expanded: m.groups[e.group].open}
	}
	return ui.TreeNode{Depth: 1}
}

func (m *stickyTree) Name(i int) string {
	e := m.visible[i]
	if e.host < 0 {
		return m.groups[e.group].Name
	}
	return m.groups[e.group].hosts[e.host]
}

func (m *stickyTree) page() {
	ui.Column().Fill().Pad(8).Children(func() {
		ui.Tree(&m.state, len(m.visible), m.Name, nil).Label("Hosts").Grow(1)
		if i, ok := m.state.Toggled(); ok {
			m.toggled = m.Name(i)
			group := &m.groups[m.visible[i].group]
			group.open = !group.open
			ui.After(m.flatten)
		}
		if i, ok := m.state.Chosen(); ok {
			m.chosen = m.Name(i)
		}
	})
}

// disclosureHit is the chevron hit of the row named label.
func (d *pageDriver) disclosureHit(label string) gfx.Hit {
	d.t.Helper()
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		hit := hits[i]
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop && hit.Expandable {
			return hit
		}
	}
	d.t.Fatalf("no chevron labeled %q", label)
	return gfx.Hit{}
}

// The group row at the top of the tree stays there while its hosts scroll under
// it, and the next group row pushes it up as it arrives.
func TestTreeGroupRowStaysAtTheTop(t *testing.T) {
	m := newStickyTree(3, 30) // a group row every 31 rows, 24 points each
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group 0").Bounds // the first row: the tree's top edge, unscrolled
	if got := d.textsNamed("Group 0"); len(got) != 1 {
		t.Fatalf("at the top Group 0 is painted %d times", len(got))
	}

	// Into group 1 (its row is row 31): its row is above the top and pinned there.
	d.wheel(area, 0, 33*24, 0)
	pinned := d.textsNamed("Group 1")
	if len(pinned) == 0 {
		t.Fatal("the group row at the top is not painted")
	}
	top := pinned[len(pinned)-1]
	if top.Y < area.Y-1 || top.Y > area.Y+16 {
		t.Fatalf("Group 1 is pinned at y=%v, the tree starts at %v", top.Y, area.Y)
	}
	if got := m.state.PinnedRow(); got != 31 {
		t.Fatalf("PinnedRow = %d, want 31", got)
	}
	if got := d.textsNamed("Group 0"); len(got) != 0 {
		t.Fatalf("the group row above is still painted: %v", got)
	}

	// The next group row (row 62) arrives 10 points below the top: the pinned one
	// is pushed up by what it overlaps.
	d.wheel(area, 0, 62*24-10-33*24, 0)
	pushed := d.textsNamed("Group 1")
	if len(pushed) == 0 {
		t.Fatal("the pinned group row went before the next one took its place")
	}
	if got := pushed[len(pushed)-1].Y; got >= top.Y-8 {
		t.Fatalf("Group 1 was not pushed up: y=%v (pinned at %v)", got, top.Y)
	}
	next := d.textsNamed("Group 2")
	if len(next) == 0 || next[0].Y < area.Y+6 {
		t.Fatalf("Group 2 arrives at %v", next)
	}
}

// A pinned group row is still a row: a click on it is Chosen, its chevron
// Toggled, and it is one press, though it is declared twice.
func TestTreePinnedRowTakesThePress(t *testing.T) {
	m := newStickyTree(3, 30)
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group 0").Bounds
	d.wheel(area, 0, 33*24, 0)
	if got := m.state.PinnedRow(); got != 31 {
		t.Fatalf("PinnedRow = %d, want 31", got)
	}

	d.click("Group 1") // the pinned declaration is the front one
	if m.chosen != "Group 1" {
		t.Fatalf("clicking the pinned group row chose %q", m.chosen)
	}
	if m.toggled != "" {
		t.Fatalf("clicking the pinned group row toggled %q", m.toggled)
	}

	if err := d.driver.Click(center(d.disclosureHit("Group 1").Bounds)); err != nil {
		t.Fatal(err)
	}
	if m.toggled != "Group 1" {
		t.Fatalf("the pinned chevron toggled %q", m.toggled)
	}
	if m.groups[1].open || d.has("G1-0") {
		t.Fatal("the pinned chevron did not close the group")
	}
}

// A Primary-click on a pinned row adds it to the choice once, though the row is
// declared twice while it is pinned: the press is one press.
func TestTreePinnedRowIsOneChoice(t *testing.T) {
	m := newStickyTree(3, 30)
	m.state.Selection = &m.sel
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group 0").Bounds
	d.wheel(area, 0, 33*24, 0)
	if got := m.state.PinnedRow(); got != 31 {
		t.Fatalf("PinnedRow = %d, want 31", got)
	}
	d.withModifier(primaryKey(), func() { d.click("Group 1") })
	if m.sel.Len() != 1 {
		t.Fatalf("Primary-clicking the pinned row chose %d rows, want 1", m.sel.Len())
	}
}

// The pinned group row ends at a hairline across the tree, so what scrolls under
// it stops at a visible edge.
func TestTreePinnedRowEndsAtAHairline(t *testing.T) {
	m := newStickyTree(3, 30)
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group 0").Bounds
	top := area // row 0 sits at the top: its right edge is the tree's
	d.wheel(area, 0, 33*24, 0)
	if got := m.state.PinnedRow(); got != 31 {
		t.Fatalf("PinnedRow = %d, want 31", got)
	}
	row := d.hit("Group 1").Bounds
	edge := row.Y + row.Height - 1
	for _, primitive := range d.driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Color != m.border {
			continue
		}
		if primitive.Bounds.Y == edge && primitive.Bounds.Height == 1 &&
			primitive.Bounds.X <= row.X && primitive.Bounds.X+primitive.Bounds.Width >= top.X+top.Width {
			return
		}
	}
	t.Fatalf("no hairline %v across y=%v under the pinned group row", m.border, edge)
}

// nestedTree is a tree whose groups nest: Group A holds Group A/B and three hosts
// of its own, so Group A's own rows sit below the rows of its child group.
type nestedTree struct {
	state  ui.TreeState
	labels []string
	depths []int
	branch []bool
}

func newNestedTree() *nestedTree {
	m := &nestedTree{}
	add := func(label string, depth int, branch bool) {
		m.labels = append(m.labels, label)
		m.depths = append(m.depths, depth)
		m.branch = append(m.branch, branch)
	}
	add("Group A", 0, true)
	add("Group A/B", 1, true)
	for h := range 40 {
		add(fmt.Sprintf("b%d", h), 2, false)
	}
	for h := range 3 {
		add(fmt.Sprintf("a%d", h), 1, false)
	}
	add("Group C", 0, true)
	for h := range 40 {
		add(fmt.Sprintf("c%d", h), 1, false)
	}
	m.state.Node = func(i int) ui.TreeNode {
		return ui.TreeNode{Depth: m.depths[i], Branch: m.branch[i], Expanded: m.branch[i]}
	}
	m.state.Label = func(i int) string { return m.labels[i] }
	m.state.Key = func(i int) int { return i + 1 }
	m.state.RowHeight = 24
	m.state.Indent = 16
	m.state.Header = func(i int) bool { return m.branch[i] }
	m.state.RowBackground = func(i int) gfx.Color {
		if m.branch[i] {
			return ui.PageTheme().Background
		}
		return gfx.Color{}
	}
	return m
}

func (m *nestedTree) page() {
	ui.Column().Fill().Pad(8).Children(func() {
		ui.Tree(&m.state, len(m.labels), m.state.Label, nil).Label("Nested").Grow(1)
	})
}

// A nested group's row heads its own rows only: a host filed in the parent, which
// sits below the child group's rows, pins the parent rather than the child group
// it happens to come after.
func TestTreePinnedRowHeadsItsOwnSubtree(t *testing.T) {
	m := newNestedTree()
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group A").Bounds

	// Row 43 is Group A's own host a1: Group A/B (row 1) is above it, but a1 is
	// not one of its rows.
	d.wheel(area, 0, 43*24, 0)
	if got := m.state.PinnedRow(); got != 0 {
		t.Fatalf("PinnedRow = %d, want the Group A row 0", got)
	}
	if got := d.textsNamed("Group A"); len(got) == 0 {
		t.Fatal("Group A is not pinned while its own host scrolls under it")
	}
	if got := d.textsNamed("Group A/B"); len(got) != 0 {
		t.Fatalf("Group A/B is pinned over a row of Group A: %v", got)
	}

	// Into Group A/B's own rows (row 3 at the top): the child group is pinned.
	d.wheel(area, 0, (3-43)*24, 0)
	if got := m.state.PinnedRow(); got != 1 {
		t.Fatalf("PinnedRow = %d, want the Group A/B row 1", got)
	}
	if got := d.textsNamed("Group A/B"); len(got) == 0 {
		t.Fatal("Group A/B is not pinned while its own hosts scroll under it")
	}
}

// The keys keep the row they move to clear of the pinned group row: the row that
// was under it is scrolled out from under it.
func TestTreePinnedRowDoesNotCoverTheRowTheKeysMoveTo(t *testing.T) {
	m := newStickyTree(3, 30)
	d := openPage(t, m.page)
	d.repaint()
	area := d.hit("Group 0").Bounds
	// Group 1's row is row 31; its first host (row 32) sits half under it.
	d.wheel(area, 0, 32*24+12, 0)
	if got := m.state.PinnedRow(); got != 31 {
		t.Fatalf("PinnedRow = %d, want 31", got)
	}

	d.click("G1-3")  // row 35
	d.key(gfx.KeyUp) // row 34
	d.key(gfx.KeyUp) // row 33
	d.key(gfx.KeyUp) // row 32, under the pinned group row before it is scrolled clear
	shown := d.textsNamed("G1-0")
	if len(shown) == 0 {
		t.Fatal("the row the keys moved to is not painted")
	}
	if got, header := shown[0].Y, d.textsNamed("Group 1"); got < area.Y+24-1 {
		t.Fatalf("G1-0 is at y=%v, under the pinned group row (top %v)", got, header)
	}
}
