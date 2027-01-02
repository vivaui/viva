package ui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// folder is a tree of the application's: folders with files in them.
type folder struct {
	Name  string
	open  bool
	files []string
}

type treeModel struct {
	folders []folder
	Visible []treeEntry // the rows that show, flattened
	state   ui.TreeState
	Label   func(int) string // m.name, made once
	opened  string
}

type treeEntry struct {
	folder, file int // file -1 for the folder's own row
}

// A row's own height comes from the same Node description that names it, so a
// tree of compact and full rows needs no hidden per-row state.
func TestTreeRowsCanHaveTheirOwnHeights(t *testing.T) {
	heights := []float32{20, 40, 30}
	labels := []string{"compact", "full", "medium"}
	var state ui.TreeState
	state.Node = func(i int) ui.TreeNode { return ui.TreeNode{Height: heights[i]} }
	state.Label = func(i int) string { return labels[i] }
	d := openPage(t, func() {
		ui.Column().Fill().Children(func() {
			ui.Tree(&state, len(labels), state.Label, nil).Grow(1)
		})
	})
	for i, label := range labels {
		if got := d.hit(label).Bounds.Height; got != heights[i] {
			t.Fatalf("%s height = %v, want %v", label, got, heights[i])
		}
		if got := state.RowHeightAt(i); got != heights[i] {
			t.Fatalf("RowHeightAt(%d) = %v, want %v", i, got, heights[i])
		}
	}
}

func newTreeModel(folders []folder) *treeModel {
	m := &treeModel{folders: folders}
	m.state.Node, m.Label = m.Node, m.Name
	m.state.Key = func(i int) int { e := m.Visible[i]; return e.folder<<16 | (e.file + 1) }
	m.flatten()
	return m
}

func (m *treeModel) flatten() {
	m.Visible = m.Visible[:0]
	for i, f := range m.folders {
		m.Visible = append(m.Visible, treeEntry{i, -1})
		if f.open {
			for j := range f.files {
				m.Visible = append(m.Visible, treeEntry{i, j})
			}
		}
	}
}

func (m *treeModel) Node(i int) ui.TreeNode {
	e := m.Visible[i]
	if e.file < 0 {
		return ui.TreeNode{Branch: true, Expanded: m.folders[e.folder].open}
	}
	return ui.TreeNode{Depth: 1}
}

func (m *treeModel) Name(i int) string {
	e := m.Visible[i]
	if e.file < 0 {
		return m.folders[e.folder].Name
	}
	return m.folders[e.folder].files[e.file]
}

func (m *treeModel) page() {
	ui.Column().Fill().Pad(8).Children(func() {
		ui.Tree(&m.state, len(m.Visible), m.Label, nil).Grow(1)
		if i, ok := m.state.Toggled(); ok {
			f := &m.folders[m.Visible[i].folder]
			f.open = !f.open
			ui.After(m.flatten)
		}
		if i, ok := m.state.Chosen(); ok {
			m.opened = m.Name(i)
		}
	})
}

// A Tree names its rows by ListState.Key as a List does, so a key past 2^31-1
// panics there too rather than give the rows one identity.
func TestTreeKeyPastTheItemNumbersPanics(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", open: true, files: []string{"hosts", "passwd"}}})
	m.state.Key = func(i int) int { return math.MaxInt32 + 1 + i }
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("a Tree whose rows are keyed past 2^31-1 did not panic")
		}
		if message := fmt.Sprint(recovered); !strings.Contains(message, "outside 0 to 2^31-1") {
			t.Fatalf("a Tree keyed past 2^31-1 panicked with %q, want the key range named", message)
		}
	}()
	drawPage(ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas(), m.page)
}

// The chevron opens and closes a branch; the arrows move, open and close; Enter
// chooses.
func TestTreeOpensMovesAndChooses(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts", "passwd"}}, {Name: "var", files: []string{"log"}}})
	d := openPage(t, m.page)
	if d.has("hosts") {
		t.Fatal("a closed folder shows its files")
	}
	d.click("etc") // the row: chosen, focused
	if m.opened != "etc" {
		t.Fatalf("chose %q", m.opened)
	}
	d.key(gfx.KeyRight) // opens it
	if !m.folders[0].open || !d.has("hosts") {
		t.Fatal("Right did not open the branch")
	}
	d.key(gfx.KeyRight) // to its first child
	if d.Focused() != "hosts" {
		t.Fatalf("Right on an open branch went to %q", d.Focused())
	}
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if m.opened != "passwd" {
		t.Fatalf("Down and Enter chose %q", m.opened)
	}
	d.key(gfx.KeyLeft) // to the parent
	if d.Focused() != "etc" {
		t.Fatalf("Left on a leaf went to %q", d.Focused())
	}
	d.key(gfx.KeyLeft) // closes it
	if m.folders[0].open || d.has("hosts") {
		t.Fatal("Left did not close the branch")
	}
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Expandable && hit.Label == "var" {
			if err := d.driver.Click(center(hit.Bounds)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !m.folders[1].open || m.opened != "passwd" {
		t.Fatalf("the chevron: open %v, chose %q", m.folders[1].open, m.opened)
	}
}

// A tree of thousands of rows declares the ones on screen, and End reaches the last.
func TestTreeLarge(t *testing.T) {
	folders := make([]folder, 2000)
	for i := range folders {
		folders[i] = folder{Name: fmt.Sprintf("f%04d", i), files: []string{"a"}}
	}
	m := newTreeModel(folders)
	d := openPage(t, m.page)
	rows := 0
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleButton && !hit.Expandable && len(hit.Label) == 5 {
			rows++
		}
	}
	if rows == 0 || rows > 40 {
		t.Fatalf("%d rows declared for a window of about 15", rows)
	}
	d.click("f0000")
	d.key(gfx.KeyEnd)
	if d.Focused() != "f1999" {
		t.Fatalf("End went to %q", d.Focused())
	}
}

func BenchmarkTree(b *testing.B) {
	folders := make([]folder, 500)
	for i := range folders {
		folders[i] = folder{Name: fmt.Sprintf("f%04d", i), open: i%2 == 0, files: []string{"a", "b"}}
	}
	m := newTreeModel(folders)
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := m.page
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}

// dndModel is treeModel whose files can be dragged into another folder, and whose
// folders can be reordered; nothing goes into a file.
type dndModel struct {
	*treeModel
	moves []ui.TreeMove
}

func newDndModel() *dndModel {
	m := &dndModel{treeModel: newTreeModel([]folder{
		{Name: "src", open: true, files: []string{"main.go", "page.go"}},
		{Name: "docs", files: []string{"guide.md"}},
		{Name: "test", files: []string{"a_test.go"}},
	})}
	m.state.CanDrop = func(from, to int, where ui.TreeDrop) bool {
		f, t := m.Visible[from], m.Visible[to]
		if f.file >= 0 { // a file: into another folder
			return t.file < 0 && where == ui.TreeDropInside && t.folder != f.folder
		}
		return t.file < 0 && where != ui.TreeDropInside // a folder: beside another
	}
	return m
}

func (m *dndModel) page() {
	m.treeModel.page()
	if move, ok := m.state.Dropped(); ok {
		m.moves = append(m.moves, move)
		f, t := m.Visible[move.From], m.Visible[move.To]
		ui.After(func() { // the rows change after the paint that declared them
			if f.file >= 0 {
				from := &m.folders[f.folder]
				to := &m.folders[t.folder]
				to.files = append(to.files, from.files[f.file])
				from.files = append(from.files[:f.file], from.files[f.file+1:]...)
			}
			m.flatten()
		})
	}
}

func (d *pageDriver) drag(from string, to gfx.Rect, fraction float32) {
	d.t.Helper()
	start := d.hit(from).Bounds
	x, y := start.X+start.Width/2, start.Y+start.Height/2
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		d.t.Fatal(err)
	}
	tx, ty := to.X+to.Width/2, to.Y+to.Height*fraction
	for _, step := range []float32{0.5, 1} { // past the threshold, then onto the row
		if err := d.driver.Move(x+(tx-x)*step, y+(ty-y)*step); err != nil {
			d.t.Fatal(err)
		}
	}
}

func (d *pageDriver) release(at gfx.Rect, fraction float32) {
	d.t.Helper()
	if err := d.driver.Release(at.X+at.Width/2, at.Y+at.Height*fraction, gfx.PointerButtonPrimary); err != nil {
		d.t.Fatal(err)
	}
}

// A file dragged onto a folder goes into it, and the release is not also a click; a
// row CanDrop refuses takes nothing, and Escape lets go of a drag.
func TestTreeDragIntoAFolder(t *testing.T) {
	m := newDndModel()
	d := openPage(t, m.page)
	docs := d.hit("docs").Bounds
	d.drag("page.go", docs, 0.5)
	if !m.state.Dragging() {
		t.Fatal("the press that moved is not a drag")
	}
	d.release(docs, 0.5)
	want := ui.TreeMove{From: 2, To: 3, Where: ui.TreeDropInside}
	if len(m.moves) != 1 || m.moves[0] != want {
		t.Fatalf("drops %v, want [%v]", m.moves, want)
	}
	if m.opened != "" {
		t.Fatalf("the drag ended in a click on %q", m.opened)
	}
	if got := m.folders[1].files; len(got) != 2 || got[1] != "page.go" {
		t.Fatalf("docs holds %v", got)
	}

	// Onto a file: CanDrop takes nothing there.
	main := d.hit("main.go").Bounds
	d.drag("test", main, 0.5)
	d.release(main, 0.5)
	if len(m.moves) != 1 {
		t.Fatalf("a refused drop was reported: %v", m.moves[1:])
	}

	// Escape in the middle of a drag.
	d.drag("main.go", docs, 0.5)
	d.key(gfx.KeyEscape)
	if m.state.Dragging() {
		t.Fatal("Escape did not let go of the drag")
	}
	d.release(docs, 0.5)
	if len(m.moves) != 1 {
		t.Fatalf("a drag let go by Escape dropped: %v", m.moves[1:])
	}
}

// The top of a row drops before it and its bottom after it, and a press that does
// not move is still a click.
func TestTreeDragBeforeAndAfter(t *testing.T) {
	m := newDndModel()
	d := openPage(t, m.page)
	src := d.hit("src").Bounds
	d.drag("test", src, 0.1)
	d.release(src, 0.1)
	test := d.hit("test").Bounds
	d.drag("src", test, 0.9)
	d.release(test, 0.9)
	// The rows: src, main.go, page.go, docs, test.
	want := []ui.TreeMove{{From: 4, To: 0, Where: ui.TreeDropBefore}, {From: 0, To: 4, Where: ui.TreeDropAfter}}
	if len(m.moves) != 2 || m.moves[0] != want[0] || m.moves[1] != want[1] {
		t.Fatalf("drops %v, want %v", m.moves, want)
	}
	d.click("main.go")
	if m.opened != "main.go" || len(m.moves) != 2 {
		t.Fatalf("a click: opened %q, drops %v", m.opened, m.moves)
	}
}

// Typing the start of a row's name moves to the next row it begins, and a pause
// starts the word anew.
func TestTreeTypeahead(t *testing.T) {
	m := newDndModel()
	d := openPage(t, m.page)
	d.click("src")
	typed := func(letter rune, Want string) {
		t.Helper()
		if _, err := d.driver.ShortcutChord(0, letter); err != nil {
			t.Fatal(err)
		}
		if d.Focused() != Want {
			t.Fatalf("%q went to %q, not %q", letter, d.Focused(), Want)
		}
	}
	typed('t', "test")
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	typed('p', "page.go")
	typed('a', "page.go") // "pa"
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	typed('d', "docs")
}

// A drag that rests at the bottom edge of a tree scrolls it, and only while it rests
// there are frames asked for.
func TestTreeDragScrollsAtTheEdge(t *testing.T) {
	var folders []folder
	for i := range 40 {
		folders = append(folders, folder{Name: fmt.Sprintf("group %02d", i)})
	}
	m := newTreeModel(folders)
	m.state.CanDrop = func(from, to int, where ui.TreeDrop) bool { return where != ui.TreeDropInside }
	d := openPage(t, m.page)
	start := d.hit("group 00").Bounds
	x := start.X + start.Width/2
	if err := d.driver.Press(x, start.Y+4, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	bottom := float32(480 - 12) // the window's height less the column's padding, inside the last row
	if err := d.driver.Move(x, start.Y+40); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(x, bottom); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if d.has("group 00") {
		t.Fatal("a drag at the bottom edge did not scroll the tree")
	}
	if err := d.driver.Move(x, bottom-160); err != nil { // away from the edge
		t.Fatal(err)
	}
	if err := d.driver.Advance(100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if d.driver.Transitioning() {
		t.Fatal("frames are still asked for with the drag away from the edge")
	}
	if err := d.driver.Release(x, bottom-160, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

// A drag repaints without allocating.
func TestTreeDragRepaintAllocates(t *testing.T) {
	m := newDndModel()
	d := openPage(t, m.page)
	d.drag("page.go", d.hit("docs").Bounds, 0.5)
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

// A drag that comes back to the row it started on and is let go there drops nothing
// and is not a click on it; with both taken, a row's top is before it and its
// middle into it.
func TestTreeDragBackAndZones(t *testing.T) {
	m := newDndModel()
	m.state.CanDrop = func(from, to int, where ui.TreeDrop) bool { return m.Visible[to].file < 0 && where != ui.TreeDropAfter }
	d := openPage(t, m.page)
	main := d.hit("main.go").Bounds
	d.drag("main.go", d.hit("docs").Bounds, 0.5)
	if err := d.driver.Move(main.X+main.Width/2, main.Y+main.Height/2); err != nil {
		t.Fatal(err)
	}
	d.release(main, 0.5)
	if m.opened != "" || len(m.moves) != 0 {
		t.Fatalf("a drag back to its row: opened %q, drops %v", m.opened, m.moves)
	}
	docs := d.hit("docs").Bounds
	d.drag("main.go", docs, 0.1)
	d.release(docs, 0.1)
	d.drag("page.go", d.hit("test").Bounds, 0.5)
	d.release(d.hit("test").Bounds, 0.5)
	if len(m.moves) != 2 || m.moves[0].Where != ui.TreeDropBefore || m.moves[1].Where != ui.TreeDropInside {
		t.Fatalf("drops %v: want before docs, then into test", m.moves)
	}
}

// A row's and a chevron's identity are the ones the paint names, so the
// application can focus a row or find its hit without scanning the canvas.
func TestTreeRowAndDisclosureIDs(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts"}}, {Name: "var"}})
	if !m.state.RowID(0).IsZero() {
		t.Fatal("RowID names a row before the tree is declared")
	}
	d := openPage(t, m.page)
	var row, chevron bool
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.ID == m.state.RowID(0) && hit.Label == "etc" {
			row = true
		}
		if hit.ID == m.state.DisclosureID(0) && hit.Expandable {
			chevron = true
		}
	}
	if !row || !chevron {
		t.Fatalf("hits do not carry RowID(0) (%v) and DisclosureID(0) (%v)", row, chevron)
	}
	if m.state.RowID(0) == m.state.RowID(1) || m.state.RowID(0) == m.state.DisclosureID(0) {
		t.Fatal("identities collide")
	}
}

// labelTreeModel is a tree whose rows draw their name as a label of the row
// (LabelFor), and give the name the row's context menu.
type labelTreeModel struct {
	*treeModel
	Content func(int) // m.row, made once
	renamed string
}

func newLabelTreeModel(folders []folder) *labelTreeModel {
	m := &labelTreeModel{treeModel: newTreeModel(folders)}
	m.Content = m.row
	return m
}

func (m *labelTreeModel) row(i int) {
	name := m.Name(i)
	label := ui.Text(name).LabelFor(m.state.RowID(i))
	ui.ContextMenu(label, func(menu *ui.MenuItems) {
		if menu.Item("Rename").Clicked() {
			m.renamed = name
		}
	})
}

func (m *labelTreeModel) page() {
	ui.Column().Fill().Pad(8).Children(func() {
		ui.Tree(&m.state, len(m.Visible), m.Label, m.Content).Grow(1)
		if i, ok := m.state.Chosen(); ok {
			m.opened = m.Name(i)
		}
	})
}

// A row's name drawn as a label of the row is the row to the pointer: pressing it
// chooses and focuses the row, it hovers the row, and the context menu declared on
// it opens on the name and on the rest of the row. It is no tab stop of its own.
func TestTreeRowNameLabelsTheRow(t *testing.T) {
	m := newLabelTreeModel([]folder{{Name: "etc", files: []string{"hosts"}}, {Name: "var"}})
	d := openPage(t, m.page)
	row := d.hit("etc")
	var name gfx.Hit
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.IsLabel && hit.Label == "etc" {
			name = hit
		}
	}
	if name.ID != row.ID || name.Bounds.Width <= 0 || name.Bounds.Width >= row.Bounds.Width/2 {
		t.Fatalf("the name %v is not a label of its row %v", name, row)
	}
	if name.Focusable {
		t.Fatal("the name is a tab stop")
	}
	x, y := center(name.Bounds)
	if err := d.driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if hovered := d.driver.Snapshot().Hovered; hovered != row.ID {
		t.Fatal("the pointer over the name does not hover its row")
	}
	if err := d.driver.Click(x, y); err != nil {
		t.Fatal(err)
	}
	if m.opened != "etc" || d.driver.Snapshot().Focused != row.ID {
		t.Fatalf("a click on the name chose %q, focused %q", m.opened, d.Focused())
	}
	past := row.Bounds.X + row.Bounds.Width - 4
	for _, at := range [2]float32{x, past} {
		if err := d.driver.ClickButton(at, y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if !d.has("Rename") {
			t.Fatalf("a secondary click at x %v did not open the row's menu", at)
		}
		d.click("Rename")
		if m.renamed != "etc" {
			t.Fatalf("the menu at x %v renamed %q", at, m.renamed)
		}
		m.renamed = ""
	}
}

// TreeKeys(false) leaves the navigation keys to the application: the page neither
// moves the focus nor keeps the key from the host's OnKey.
func TestTreeKeysLeavesNavigationToTheApplication(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts", "passwd"}}, {Name: "var"}})
	var keys []gfx.Key
	d := openPageWith(t, ui.PageConfig{Theme: &pageTheme, View: func() {
		ui.Column().Fill().Pad(8).Children(func() {
			ui.Tree(&m.state, len(m.Visible), m.Label, nil).Grow(1).TreeKeys(false)
		})
	}}, app.Config{OnKey: func(event gfx.KeyEvent) gfx.EventResult {
		keys = append(keys, event.Key)
		return gfx.EventResult{Handled: true}
	}})
	d.click("etc")
	before := d.Focused()
	d.key(gfx.KeyRight)
	d.key(gfx.KeyDown)
	if d.Focused() != before {
		t.Fatalf("TreeKeys(false) moved the focus to %q", d.Focused())
	}
	if len(keys) != 2 || keys[0] != gfx.KeyRight || keys[1] != gfx.KeyDown {
		t.Fatalf("the application received %v, want Right then Down", keys)
	}
}

// The default keeps the navigation in the page: Right opens a branch and Down
// moves to its child, and the host's OnKey is not offered the keys.
func TestTreeKeysDefaultMovesTheFocus(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts", "passwd"}}, {Name: "var"}})
	var keys []gfx.Key
	d := openPageWith(t, ui.PageConfig{Theme: &pageTheme, View: m.page},
		app.Config{OnKey: func(event gfx.KeyEvent) gfx.EventResult {
			keys = append(keys, event.Key)
			return gfx.EventResult{Handled: true}
		}})
	d.click("etc")
	d.key(gfx.KeyRight)
	d.key(gfx.KeyDown)
	if d.Focused() != "hosts" {
		t.Fatalf("Right and Down focused %q, want hosts", d.Focused())
	}
	if len(keys) != 0 {
		t.Fatalf("the page left %v to the application", keys)
	}
}

// TreeKeys(false) costs nothing to repaint.
func TestTreeKeysRepaintAllocates(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts", "passwd"}}})
	d := openPage(t, func() {
		ui.Column().Fill().Pad(8).Children(func() {
			ui.Tree(&m.state, len(m.Visible), m.Label, nil).Grow(1).TreeKeys(false)
		})
	})
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

func TestListRowID(t *testing.T) {
	var state ui.ListState
	d := openPage(t, func() {
		ui.Column().Fill().Children(func() {
			ui.List(&state, 3, func(row ui.ListRow) {
				ui.Text(fmt.Sprint("row ", row.Index))
			}).Grow(1)
		})
	})
	found := false
	for _, hit := range d.driver.Snapshot().Hits {
		found = found || hit.ID == state.RowID(1)
	}
	if !found || state.RowID(1) == state.RowID(2) {
		t.Fatal("RowID(1) is not the identity of the second row's hit")
	}
}

// DisplayDepth changes only the indent: a tree that compresses deep rows still
// has its hierarchy, so Right on a branch moves the focus to its child.
func TestTreeCompressedIndentKeepsTheHierarchyForKeys(t *testing.T) {
	labels := []string{"branch", "child", "one", "two"}
	depths := []int{3, 4, 0, 1}
	var state ui.TreeState
	state.Node = func(i int) ui.TreeNode {
		return ui.TreeNode{Depth: depths[i], Branch: i == 0, Expanded: i == 0}
	}
	state.Label = func(i int) string { return labels[i] }
	state.DisplayDepth = func(int) int { return 0 }
	d := openPage(t, func() {
		ui.Column().Fill().Children(func() {
			ui.Tree(&state, len(labels), state.Label, nil).Grow(1)
		})
	})
	if x, y := d.hit("one").Bounds.X, d.hit("two").Bounds.X; x != y {
		t.Fatalf("the compressed leaf rows start at %v and %v, want the same indent", x, y)
	}
	d.click("branch")
	d.key(gfx.KeyRight)
	if got := d.Focused(); got != "child" {
		t.Fatalf("Right focused %q, want the branch's child", got)
	}
	d.key(gfx.KeyLeft)
	if got := d.Focused(); got != "branch" {
		t.Fatalf("Left focused %q, want the parent", got)
	}
}

// glideTree is a Tree whose rows glide, painted at a clock the test moves.
type glideTree struct {
	*treeModel
	canvas *gfx.Canvas
	page   *ui.Page
	now    time.Duration
}

func newGlideTree(folders []folder) *glideTree {
	g := &glideTree{treeModel: newTreeModel(folders), canvas: benchCanvas(), page: ui.NewPage(ui.PageConfig{Theme: &pageTheme})}
	g.state.Glide = gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}
	g.canvas.SetClock(func() time.Duration { return g.now })
	return g
}

func (g *glideTree) draw(at time.Duration) {
	g.now = at
	drawPage(g.page, g.canvas, g.treeModel.page)
}

// seen is the part of each row's text that is painted, by the text of the row, as
// its top and bottom: what the eye sees, with the clips the rows were painted
// under taken into account.
func (g *glideTree) seen(names ...string) map[string][2]float32 {
	out := map[string][2]float32{}
	for _, text := range g.canvas.Texts() {
		for _, name := range names {
			if text.Value != name {
				continue
			}
			top, bottom := text.Bounds.Y, text.Bounds.Y+text.Bounds.Height
			if text.HasClip {
				top, bottom = max(top, text.ClipOf.Y), min(bottom, text.ClipOf.Y+text.ClipOf.Height)
			}
			if bottom > top {
				out[name] = [2]float32{top, bottom}
			}
		}
	}
	return out
}

// Opening a folder puts its files in at once under it, and the folders below it
// slide down to make room. The files must not be painted over the folders that
// have not got out of the way yet: they show as the room opens.
func TestTreeOpeningAFolderRevealsItsFilesInsteadOfPaintingThemOverTheFoldersBelow(t *testing.T) {
	g := newGlideTree([]folder{
		{Name: "alpha", files: []string{"one", "two", "three"}},
		{Name: "zeta", files: []string{"last"}},
	})
	g.draw(0)
	g.draw(10 * time.Millisecond)
	g.folders[0].open = true
	g.flatten()
	g.draw(time.Second)
	names := []string{"alpha", "one", "two", "three", "zeta"}
	first := g.seen(names...)
	if _, ok := first["one"]; ok {
		t.Fatalf("a file shows %v before the folder below it has moved", first["one"])
	}
	if _, ok := first["zeta"]; !ok {
		t.Fatal("the folder below the one that opened is not painted")
	}
	g.draw(time.Second + 50*time.Millisecond)
	if !g.canvas.Animating() {
		t.Fatal("opening a folder does not animate")
	}
	middle := g.seen(names...)
	zeta := middle["zeta"][0]
	for _, name := range []string{"one", "two", "three"} {
		if seen, ok := middle[name]; ok && seen[1] > zeta+0.5 {
			t.Fatalf("%s is painted down to %v, over zeta which starts at %v", name, seen[1], zeta)
		}
	}
	g.draw(3 * time.Second)
	if g.canvas.Animating() {
		t.Fatal("the rows did not arrive")
	}
	end := g.seen(names...)
	for _, name := range names {
		if _, ok := end[name]; !ok {
			t.Fatalf("%s is not shown once the rows have arrived", name)
		}
	}
}

// A Tree whose rows glide costs nothing to repaint when nothing moves, and the row
// hold adds no allocation to the frames in which rows slide.
func TestTreeGlideRepaintAllocates(t *testing.T) {
	g := newGlideTree([]folder{{Name: "etc", files: []string{"hosts", "passwd"}}, {Name: "var", files: []string{"log"}}})
	g.draw(0)
	g.draw(time.Second)
	at := 2 * time.Second
	if allocs := testing.AllocsPerRun(100, func() { at += time.Second; g.draw(at) }); allocs != 0 {
		t.Fatalf("%v allocations a repaint at rest", allocs)
	}
	g.folders[0].open = true
	g.flatten()
	at += time.Second
	g.draw(at) // the frame that adds the rows allocates what a new row needs
	at += 10 * time.Millisecond
	if allocs := testing.AllocsPerRun(1, func() { g.draw(at) }); allocs > 4 {
		t.Fatalf("%v allocations in a frame where rows slide", allocs)
	}
}

func BenchmarkTreeGlide(b *testing.B) {
	folders := make([]folder, 500)
	for i := range folders {
		folders[i] = folder{Name: fmt.Sprintf("f%04d", i), open: i%2 == 0, files: []string{"a", "b"}}
	}
	g := newGlideTree(folders)
	g.draw(0)
	b.ReportAllocs()
	at := time.Second
	for b.Loop() {
		at += time.Second
		g.draw(at)
	}
}

// A sidebar's rows are bands of its own look: Highlight takes the place of the
// tree's fills, and a row with a chevron is hovered and pressed from the space
// before the chevron, and hovered from the chevron.
func TestTreeHighlightPaintsTheWholeRow(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts"}}, {Name: "var"}})
	bands, looks := map[int]ui.Rect{}, map[int]ui.TreeHighlight{}
	m.state.Inset = 6
	m.state.Highlight = func(_ *gfx.Canvas, row ui.Rect, i int, look ui.TreeHighlight) { bands[i], looks[i] = row, look }
	d := openPage(t, m.page)
	band := bands[1]
	if name := d.hit("var").Bounds; band.X+6+20 != name.X || band.X+band.Width != name.X+name.Width {
		t.Fatalf("var is pressed over %v in the row %v, want all of it after the inset chevron", name, band)
	}
	middle := band.Y + band.Height/2
	if err := d.driver.Move(band.X+2, middle); err != nil || !looks[1].Hovered || looks[0].Hovered {
		t.Fatalf("before the chevron of var the rows look like %v, %v", looks, err)
	}
	if err := d.driver.Move(band.X+16, middle); err != nil || !looks[1].Hovered {
		t.Fatalf("on the chevron of var the rows look like %v, %v", looks, err)
	}
	if err := d.driver.Click(band.X+2, middle); err != nil || m.opened != "var" || m.folders[1].open {
		t.Fatalf("a press before the chevron chose %q, %v", m.opened, err)
	}
}

// A branch without a disclosure starts where its row does, and the keys that open and
// close it still do.
func TestTreeWithoutADisclosure(t *testing.T) {
	m := newTreeModel([]folder{{Name: "etc", files: []string{"hosts"}}})
	m.state.Disclosure = &components.TreeDisclosure{Hidden: true}
	d := openPage(t, m.page)
	if row := d.hit("etc").Bounds; row.X != 8 {
		t.Fatalf("the row starts at %v, not where the tree does", row.X)
	}
	d.click("etc")
	d.key(gfx.KeyRight)
	if !m.folders[0].open || !d.has("hosts") {
		t.Fatal("Right did not open the branch")
	}
	d.key(gfx.KeyLeft)
	if m.folders[0].open {
		t.Fatal("Left did not close the branch")
	}
}
