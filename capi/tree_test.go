//go:build darwin || linux

package capi_test

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

const (
	treeNodeSelected  = 1 << 1
	treeFocusScroll   = 1 << 0
	treeScrollStart   = 0
	treeScrollEnd     = 2
	treeStateHasFocus = 1 << 0
	treeMaxTrees      = 8
)

var (
	treeOnce sync.Once
	treeLib  library
	treeErr  error
	treeSyms = map[string]uintptr{}
)

// buildTreeClient compiles testdata/viva_tree_client.c into its own shared
// library. When VIVA_CAPI_TREE_LIB names a prebuilt library (capi/test.sh),
// that binary is loaded instead so both backends share one file.
func buildTreeClient() (library, error) {
	if prebuilt := os.Getenv("VIVA_CAPI_TREE_LIB"); prebuilt != "" {
		return openLibrary(prebuilt)
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return library{}, fmt.Errorf("no shared library form implemented for %s", runtime.GOOS)
	}
	root, err := filepath.Abs(".")
	if err != nil {
		return library{}, err
	}
	dir, err := os.MkdirTemp("", "viva-capi-tree-")
	if err != nil {
		return library{}, err
	}
	name := "libviva_tree_client.so"
	if runtime.GOOS == "darwin" {
		name = "libviva_tree_client.dylib"
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
	}
	path := filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", "viva_tree_client.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return library{}, fmt.Errorf("build tree client: %v\n%s", err, out)
	}
	lib, err := openLibrary(path)
	os.RemoveAll(dir)
	if err != nil {
		return library{}, err
	}
	return lib, nil
}

func loadTreeLib(t *testing.T) library {
	t.Helper()
	treeOnce.Do(func() {
		treeLib, treeErr = buildTreeClient()
	})
	if treeErr != nil {
		t.Fatalf("tree client: %v", treeErr)
	}
	return treeLib
}

func treeSym(t *testing.T, name string) uintptr {
	t.Helper()
	if sym, ok := treeSyms[name]; ok {
		return sym
	}
	lib := loadTreeLib(t)
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	treeSyms[name] = sym
	return sym
}

func callTree(fn, instance uintptr, args ...uintptr) uintptr {
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, instance)
	all = append(all, args...)
	r1, _, _ := purego.SyscallN(fn, all...)
	return r1
}

func callTreeString(fn, instance uintptr, text string) uintptr {
	buf := append([]byte(text), 0)
	ret := callTree(fn, instance, uintptr(unsafe.Pointer(&buf[0])))
	runtime.KeepAlive(buf)
	return ret
}

func treeControl(t *testing.T, inst uintptr, name string, args ...uintptr) int32 {
	t.Helper()
	return int32(callTree(treeSym(t, name), inst, args...))
}

func mountTree(t *testing.T, scene uint32) *capi.Instance {
	t.Helper()
	lib := loadTreeLib(t)
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := treeControl(t, slot.InstancePointer(), "viva_tree_client_set_scene", uintptr(scene)); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
	return slot
}

type treeStateC struct {
	Size        uint32
	Flags       uint32
	ToggledKey  uint32
	ChosenKey   uint32
	FocusedKey  uint32
	SelectedKey uint32
	FirstRow    int32
	LastRow     int32
	VisibleRows uint32
	TotalNodes  uint32
}

func treeState(t *testing.T, inst uintptr) treeStateC {
	t.Helper()
	var st treeStateC
	ret := callTree(treeSym(t, "viva_tree_client_state"), inst, uintptr(unsafe.Pointer(&st)))
	runtime.KeepAlive(&st)
	if status := int32(ret); status != int32(capi.StatusOK) {
		t.Fatalf("tree state: status %s", capi.Status(status))
	}
	return st
}

func treeLastAction(t *testing.T, inst uintptr) int32 {
	t.Helper()
	return int32(callTree(treeSym(t, "viva_tree_client_last_action_status"), inst))
}

func openTreeClientView(t *testing.T, slot *capi.Instance) *app.Driver {
	t.Helper()
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	return driver
}

// ---- Go native reference model ------------------------------------------

type refTreeNode struct {
	label    string
	key      uint32
	parent   uint32
	height   float32
	expanded bool
	selected bool
	disabled bool
	loading  bool
	branch   bool
}

type refTree struct {
	state    ui.TreeState
	nodes    []refTreeNode
	byKey    map[uint32]int
	children map[uint32][]uint32
	depth    map[uint32]int
	visible  []uint32
}

func newNode(label string, key, parent uint32, flags uint32, height float32) refTreeNode {
	return refTreeNode{
		label: label, key: key, parent: parent, height: height,
		expanded: flags&1 != 0, selected: flags&2 != 0,
		disabled: flags&4 != 0, loading: flags&8 != 0, branch: flags&16 != 0,
	}
}

func newRefTree(variant uint32) *refTree {
	m := &refTree{
		byKey:    map[uint32]int{},
		children: map[uint32][]uint32{},
		depth:    map[uint32]int{},
	}
	if variant == 2 {
		for i := 1; i <= 60; i++ {
			var flags uint32
			if i == 1 {
				flags = 2
			}
			m.nodes = append(m.nodes, newNode(fmt.Sprintf("item %d", i), uint32(i), 0, flags, 0))
		}
	} else {
		specs := []refTreeNode{
			newNode("src", 1, 0, 1|16, 0),
			newNode("main.go", 2, 1, 0, 0),
			newNode("ui", 3, 1, 1|16, 0),
			newNode("tree.go", 4, 3, 2, 0),
			newNode("tree_paint.go", 5, 3, 0, 0),
			newNode("README.md", 6, 0, 0, 32),
			newNode("docs", 7, 0, 16, 0),
			newNode("guide.md", 8, 7, 0, 0),
			newNode("disabled.txt", 9, 0, 4, 0),
			newNode("loading", 10, 0, 16|8, 0),
		}
		if variant == 1 {
			specs = []refTreeNode{
				newNode("loading", 10, 0, 16|8, 0),
				newNode("docs", 7, 0, 16, 0),
				newNode("src", 1, 0, 1|16, 0),
				newNode("ui", 3, 1, 1|16, 0),
				newNode("new.go", 11, 3, 0, 0),
				newNode("main.go", 2, 1, 0, 0),
				newNode("tree.go", 4, 3, 2, 0),
				newNode("tree_paint.go", 5, 3, 0, 0),
				newNode("README.md", 6, 0, 0, 32),
				newNode("disabled.txt", 9, 0, 4, 0),
			}
		}
		m.nodes = specs
	}
	for i := range m.nodes {
		n := &m.nodes[i]
		m.byKey[n.key] = i
		m.children[n.parent] = append(m.children[n.parent], n.key)
	}
	var walk func(parent uint32, d int)
	walk = func(parent uint32, d int) {
		for _, key := range m.children[parent] {
			m.depth[key] = d
			walk(key, d+1)
		}
	}
	walk(0, 0)
	m.state.Node = func(i int) ui.TreeNode {
		n := m.nodeAt(i)
		branch := n.branch || len(m.children[n.key]) > 0 || n.loading
		return ui.TreeNode{
			Depth: m.depth[n.key], Branch: branch, Expanded: n.expanded,
			Selected: n.selected, Disabled: n.disabled, Loading: n.loading,
			Height: n.height,
		}
	}
	m.state.Key = func(i int) int { return int(m.visible[i]) }
	m.state.RowHeight = 24
	m.state.Indent = 18
	m.state.SelectedColor = ui.RGBA(50, 100, 200, 1)
	m.state.SelectedForeground = ui.RGBA(255, 255, 255, 1)
	m.flatten()
	return m
}

func (m *refTree) nodeAt(i int) *refTreeNode {
	return &m.nodes[m.byKey[m.visible[i]]]
}

func (m *refTree) label(i int) string {
	return m.nodeAt(i).label
}

func (m *refTree) flatten() {
	m.visible = m.visible[:0]
	var visit func(parent uint32)
	visit = func(parent uint32) {
		for _, key := range m.children[parent] {
			m.visible = append(m.visible, key)
			n := &m.nodes[m.byKey[key]]
			if n.expanded {
				visit(key)
			}
		}
	}
	visit(0)
}

func (m *refTree) applyEvents() {
	if row, ok := m.state.Toggled(); ok && row >= 0 && row < len(m.visible) {
		n := &m.nodes[m.byKey[m.visible[row]]]
		n.expanded = !n.expanded
	}
	if row, ok := m.state.Chosen(); ok && row >= 0 && row < len(m.visible) {
		key := m.visible[row]
		for i := range m.nodes {
			m.nodes[i].selected = m.nodes[i].key == key
		}
	}
}

func (m *refTree) view() {
	m.flatten()
	ui.Column().Width(300).Height(240).Children(func() {
		ui.Tree(&m.state, len(m.visible), m.label, nil).Grow(1)
		m.applyEvents()
	})
}

// ---- native scene parity ------------------------------------------------

func TestTreeMatchesGoReference(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	cDriver := openTreeClientView(t, slot)
	ref := newRefTree(0)
	goDriver := openPageView(t, ref.view)
	if err := goDriver.Paint(); err != nil {
		t.Fatalf("Go Paint: %v", err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())

	st := treeState(t, inst)
	if st.VisibleRows != 9 || st.TotalNodes != 10 || st.FirstRow != 0 || st.LastRow != 8 {
		t.Fatalf("initial state: %+v", st)
	}
	if st.SelectedKey != 4 || st.FocusedKey != 0 || st.Flags != 0 {
		t.Fatalf("initial selection/focus: %+v", st)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("initial action status: %s", capi.Status(got))
	}
	if got := treeControl(t, inst, "viva_tree_client_last_declare_status"); got != 0 {
		t.Fatalf("declare status: %s", capi.Status(got))
	}
	// The C model arrays and label spans were stack locals of that draw; a
	// few more paints must keep every row and label intact, proving the host
	// copied them instead of holding a C pointer across frames.
	for i := 0; i < 3; i++ {
		if err := cDriver.Paint(); err != nil {
			t.Fatalf("repaint %d: %v", i, err)
		}
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())

	// Clicking a row chooses it; the host applies the selection and both the
	// C plugin and the Go reference repaint identically.
	clickLabel(t, cDriver, "main.go")
	clickLabel(t, goDriver, "main.go")
	if err := goDriver.Paint(); err != nil {
		t.Fatalf("Go Paint after choose: %v", err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	st = treeState(t, inst)
	if st.SelectedKey != 2 {
		t.Fatalf("after choosing main.go: %+v", st)
	}
	if got := uint32(callTree(treeSym(t, "viva_tree_client_last_chosen_event"), inst)); got != 2 {
		t.Fatalf("chosen event key = %d, want 2", got)
	}

	// The chevron toggles the branch; guide.md appears in both snapshots.
	toggleBranch := func(t *testing.T, driver *app.Driver, label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Expandable && hit.Label == label {
				if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
					t.Fatalf("toggle %q: %v", label, err)
				}
				return
			}
		}
		t.Fatalf("no expandable hit %q", label)
	}
	toggleBranch(t, cDriver, "docs")
	toggleBranch(t, goDriver, "docs")
	if err := goDriver.Paint(); err != nil {
		t.Fatalf("Go Paint after toggle: %v", err)
	}
	st = treeState(t, inst)
	if st.VisibleRows != 10 {
		t.Fatalf("after toggling docs: %+v", st)
	}
	if got := uint32(callTree(treeSym(t, "viva_tree_client_last_toggled_event"), inst)); got != 7 {
		t.Fatalf("toggled event key = %d, want 7", got)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())

	// Clicking a disabled row must not choose it.
	disabledHit := hitOf(t, cDriver.Snapshot(), "disabled.txt")
	if err := cDriver.Click(disabledHit.Bounds.X+disabledHit.Bounds.Width/2, disabledHit.Bounds.Y+disabledHit.Bounds.Height/2); err != nil {
		t.Fatalf("click disabled: %v", err)
	}
	st = treeState(t, inst)
	if st.ChosenKey != 0 || st.SelectedKey != 2 {
		t.Fatalf("disabled row was chosen: %+v", st)
	}
}

// TestTreeKeyboardNavigation focuses the native tree through a click, then
// drives Right, Down, Enter, Left and Left through the real driver.
func TestTreeKeyboardNavigation(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openTreeClientView(t, slot)
	ref := newRefTree(0)
	goDriver := openPageView(t, ref.view)
	if err := goDriver.Paint(); err != nil {
		t.Fatalf("Go Paint: %v", err)
	}
	forEach := func(key gfx.Key) {
		t.Helper()
		if err := driver.Key(key, 0); err != nil {
			t.Fatalf("C Key(%v): %v", key, err)
		}
		if err := goDriver.Key(key, 0); err != nil {
			t.Fatalf("Go Key(%v): %v", key, err)
		}
	}
	// Choose src: it is selected and focused; Right closes it, Right again
	// moves to its first child, Down and Enter choose main.go, Left goes back
	// to the parent, Left closes it.
	clickTreeRow(t, driver, "src")
	clickTreeRow(t, goDriver, "src")
	st := treeState(t, inst)
	if st.SelectedKey != 1 || st.FocusedKey != 1 || st.Flags&treeStateHasFocus == 0 {
		t.Fatalf("after click src: %+v", st)
	}
	forEach(gfx.KeyLeft)
	st = treeState(t, inst)
	if st.VisibleRows != 5 {
		t.Fatalf("after Left close src: %+v", st)
	}
	forEach(gfx.KeyRight)
	st = treeState(t, inst)
	if st.VisibleRows != 9 {
		t.Fatalf("after Right open src: %+v", st)
	}
	forEach(gfx.KeyRight)
	forEach(gfx.KeyDown)
	forEach(gfx.KeyEnter)
	st = treeState(t, inst)
	if st.SelectedKey != 3 {
		t.Fatalf("after Right/Down/Enter: %+v", st)
	}
	forEach(gfx.KeyLeft)
	forEach(gfx.KeyLeft)
	st = treeState(t, inst)
	if st.VisibleRows != 7 || st.SelectedKey != 3 {
		t.Fatalf("after closing ui: %+v", st)
	}
	compareStyleSnapshots(t, driver.Snapshot(), goDriver.Snapshot())
}

// ---- state operations and redraw ---------------------------------------

func TestTreeActionsAndStableKeys(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openTreeClientView(t, slot)

	// Pending programmatic operations apply on the next declaration.
	if st := treeControl(t, inst, "viva_tree_client_set_expanded", 3, 0); st != 0 {
		t.Fatalf("set_expanded: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint set_expanded: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("set_expanded status: %s", capi.Status(got))
	}
	st := treeState(t, inst)
	if st.VisibleRows != 7 {
		t.Fatalf("after collapsing ui: %+v", st)
	}

	// Reordering the flat model keeps the expansion of src and selection of
	// tree.go by stable key; new.go appears under the still-expanded ui? ui
	// was collapsed above, so new.go stays hidden until set_model expands only
	// the input flags of existing keys and preserves the collapsed state.
	if st := treeControl(t, inst, "viva_tree_client_set_model", 1); st != 0 {
		t.Fatalf("set_model: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint set_model: %v", err)
	}
	st = treeState(t, inst)
	if st.TotalNodes != 10 || st.VisibleRows != 7 || st.SelectedKey != 4 {
		t.Fatalf("after reorder: %+v", st)
	}
	// ui is still collapsed: loading, docs, src, main.go, ui, README.md, disabled.txt.
	for _, label := range []string{"loading", "docs", "src", "main.go", "ui", "README.md", "disabled.txt"} {
		hitOf(t, driver.Snapshot(), label)
	}
	if hasHit(driver.Snapshot(), "new.go") {
		t.Fatal("new.go is visible under a collapsed ui branch")
	}
	snap := driver.Snapshot()
	loading := hitOf(t, snap, "loading")
	src := hitOf(t, snap, "src")
	if loading.Bounds.Y >= src.Bounds.Y {
		t.Fatalf("reordered rows: loading y=%v src y=%v", loading.Bounds.Y, src.Bounds.Y)
	}

	// Expand docs and update labels/flags/height without resetting the model.
	if st := treeControl(t, inst, "viva_tree_client_set_expanded", 7, 1); st != 0 {
		t.Fatalf("expand docs: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint expand docs: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("expand docs status: %s", capi.Status(got))
	}
	st = treeState(t, inst)
	if st.VisibleRows != 7 {
		t.Fatalf("after expanding docs in reordered model: %+v", st)
	}
	// Variant 1 has no guide node, so docs keeps no children; add label update
	// and height through the pending action path on main.go.
	labelBuf := append([]byte("renamed.go"), 0)
	if st := int32(callTree(treeSym(t, "viva_tree_client_update_label"), inst, 2, uintptr(unsafe.Pointer(&labelBuf[0])))); st != 0 {
		t.Fatalf("update_label: %s", capi.Status(st))
	}
	runtime.KeepAlive(labelBuf)
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint update_label: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("update_label status: %s", capi.Status(got))
	}
	hitOf(t, driver.Snapshot(), "renamed.go")

	bits := math.Float32bits(40)
	if st := treeControl(t, inst, "viva_tree_client_update_height", 2, uintptr(bits)); st != 0 {
		t.Fatalf("update_height: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint update_height: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("update_height status: %s", capi.Status(got))
	}
	renamed := hitOf(t, driver.Snapshot(), "renamed.go")
	if !approx(renamed.Bounds.Height, 40) {
		t.Fatalf("renamed.go height = %v, want 40", renamed.Bounds.Height)
	}
	nan := math.Float32bits(float32(math.NaN()))
	if st := treeControl(t, inst, "viva_tree_client_update_height", 2, uintptr(nan)); st != 0 {
		t.Fatalf("schedule invalid height: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint invalid height: %v", err)
	}
	if got := treeLastAction(t, inst); got != int32(capi.StatusInvalidArg) {
		t.Fatalf("invalid height status = %s", capi.Status(got))
	}
	renamed = hitOf(t, driver.Snapshot(), "renamed.go")
	if !approx(renamed.Bounds.Height, 40) {
		t.Fatalf("invalid height changed row: %v", renamed.Bounds.Height)
	}

	// Selected flag update clears the old selection.
	if st := treeControl(t, inst, "viva_tree_client_update_flags", 2, treeNodeSelected); st != 0 {
		t.Fatalf("update_flags: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint update_flags: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("update_flags status: %s", capi.Status(got))
	}
	st = treeState(t, inst)
	if st.SelectedKey != 2 {
		t.Fatalf("selected after flag update: %+v", st)
	}
}

func clickTreeRow(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop && !hit.Expandable {
			if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatalf("click row %q: %v", label, err)
			}
			return
		}
	}
	t.Fatalf("no row hit %q", label)
}

func hasHit(snap app.Snapshot, label string) bool {
	for _, hit := range snap.Hits {
		if hit.Label == label {
			return true
		}
	}
	return false
}

// ---- focus and scrolling -------------------------------------------------

func TestTreeFocusAndScroll(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openTreeClientView(t, slot)

	// Focusing a hidden collapsed child is refused.
	if st := treeControl(t, inst, "viva_tree_client_focus", 8, 1); st != 0 {
		t.Fatalf("schedule hidden focus: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint hidden focus: %v", err)
	}
	if got := treeLastAction(t, inst); got != int32(capi.StatusInvalidArg) {
		t.Fatalf("hidden focus status = %s", capi.Status(got))
	}

	// Focusing a visible row with VIVA_TREE_FOCUS_SCROLL makes it focused.
	if st := treeControl(t, inst, "viva_tree_client_focus", 2, treeFocusScroll); st != 0 {
		t.Fatalf("schedule focus: %s", capi.Status(st))
	}
	for i := 0; i < 2; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint focus %d: %v", i, err)
		}
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("focus status: %s", capi.Status(got))
	}
	st := treeState(t, inst)
	if st.FocusedKey != 2 || st.Flags&treeStateHasFocus == 0 {
		t.Fatalf("after focus: %+v", st)
	}
	if got := focusedLabel(driver.Snapshot()); got != "main.go" {
		t.Fatalf("focused label = %q, want main.go", got)
	}

	// Clear focus.
	if st := treeControl(t, inst, "viva_tree_client_focus", 0, 0); st != 0 {
		t.Fatalf("clear focus: %s", capi.Status(st))
	}
	for i := 0; i < 2; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint clear focus %d: %v", i, err)
		}
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("clear focus status: %s", capi.Status(got))
	}
	st = treeState(t, inst)
	if st.FocusedKey != 0 || st.Flags&treeStateHasFocus != 0 {
		t.Fatalf("after clear focus: %+v", st)
	}

	// A long flat model scrolls to a row and reports the visible range.
	if st := treeControl(t, inst, "viva_tree_client_set_model", 2); st != 0 {
		t.Fatalf("set_model long: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint long model: %v", err)
	}
	st = treeState(t, inst)
	if st.TotalNodes != 60 || st.FirstRow != 0 {
		t.Fatalf("long model initial: %+v", st)
	}
	if st := treeControl(t, inst, "viva_tree_client_scroll_to", 50, treeScrollEnd); st != 0 {
		t.Fatalf("scroll_to: %s", capi.Status(st))
	}
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint scroll %d: %v", i, err)
		}
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("scroll_to status: %s", capi.Status(got))
	}
	st = treeState(t, inst)
	if st.FirstRow <= 0 || st.LastRow < 50 {
		t.Fatalf("after scroll_to 50 end: %+v", st)
	}

	// key zero is valid only with END and scrolls to the end.
	if st := treeControl(t, inst, "viva_tree_client_scroll_to", 0, treeScrollStart); st != 0 {
		t.Fatalf("schedule invalid scroll: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint invalid scroll: %v", err)
	}
	if got := treeLastAction(t, inst); got != int32(capi.StatusInvalidArg) {
		t.Fatalf("scroll key0 start status = %s", capi.Status(got))
	}
	if st := treeControl(t, inst, "viva_tree_client_scroll_to", 0, treeScrollEnd); st != 0 {
		t.Fatalf("schedule scroll end: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint scroll end: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("scroll key0 end status: %s", capi.Status(got))
	}
}

// ---- probes -------------------------------------------------------------

func TestTreeValidationProbes(t *testing.T) {
	slot := mountTree(t, 0)
	inst := slot.InstancePointer()
	driver := openTreeClientView(t, slot)
	if st := treeControl(t, inst, "viva_tree_client_set_probe", 1); st != 0 {
		t.Fatalf("set probe: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint probe: %v", err)
	}
	want := []int32{
		1, 1, 1, 1, 1, 1, 1, 0, 1, 1, 1, 1, 0, 2, 1, 1, 2, 0, 1, 0,
		1, 1, 1, 1, 1, 1, 4, 0, 0, 1, 1, 1, 1, 4, 0, 4, 4, 0, 1, 1,
		1, 1, 1, 0, 1, 0, 1, 1, 1, 1, 1, 1, 1, 4, 0, 1, 0, 1, 1, 0,
		0, 1, 1, 1, 1, 1, 1, 0, 1, 1, 1, 1, 1, 0, 1, 1, 1, 1, 1, 1,
		1, 0, 0, 1, 1, 1, 1, 1, 0, 1, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
	}
	for i, expected := range want {
		got := int32(callTree(treeSym(t, "viva_tree_client_probe_status"), inst, uintptr(i)))
		if got != expected {
			t.Errorf("probe %d status = %s (%d), want %s (%d)", i, capi.Status(got), got, capi.Status(expected), expected)
		}
	}

	probeState := func(which uint32) treeStateC {
		t.Helper()
		var st treeStateC
		ret := callTree(treeSym(t, "viva_tree_client_probe_state"), inst, uintptr(which), uintptr(unsafe.Pointer(&st)))
		runtime.KeepAlive(&st)
		if status := int32(ret); status != 0 {
			t.Fatalf("probe state %d: %s", which, capi.Status(status))
		}
		return st
	}
	empty := probeState(0)
	if empty.TotalNodes != 0 || empty.VisibleRows != 0 || empty.FirstRow != 0 || empty.LastRow != -1 {
		t.Fatalf("empty snapshot: %+v", empty)
	}
	simple := probeState(1)
	if simple.TotalNodes != 2 || simple.VisibleRows != 1 || simple.SelectedKey != 0 {
		t.Fatalf("simple snapshot: %+v", simple)
	}
	atomic := probeState(2)
	if atomic.TotalNodes != 1 || atomic.VisibleRows != 1 {
		t.Fatalf("atomic snapshot after rejected duplicate: %+v", atomic)
	}
	declared := probeState(3)
	if declared.TotalNodes != 1 || declared.VisibleRows != 1 || declared.SelectedKey != 0 {
		t.Fatalf("probe declared snapshot: %+v", declared)
	}
}

// ---- resource lifecycle, cleanup and counters ---------------------------

func probeTree2(t *testing.T, slot *capi.Instance, driver *app.Driver, previous uint64) []int32 {
	t.Helper()
	inst := slot.InstancePointer()
	if st := int32(callTree(treeSym(t, "viva_tree_client_set_previous_handle"), inst, uintptr(previous))); st != 0 {
		t.Fatalf("set previous handle: %s", capi.Status(st))
	}
	if st := treeControl(t, inst, "viva_tree_client_set_probe", 2); st != 0 {
		t.Fatalf("set probe 2: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint stale probe: %v", err)
	}
	var got []int32
	for i := 0; i < 6; i++ {
		got = append(got, int32(callTree(treeSym(t, "viva_tree_client_probe_status"), inst, uintptr(i))))
	}
	return got
}

func TestTreeHandleGenerationAndInstanceInvalidation(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	handle := uint64(treeControl(t, inst, "viva_tree_client_handle"))
	if handle == 0 {
		t.Fatal("scene created no tree handle")
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	generation := slot.Generation()
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if slot.Generation() != generation+1 {
		t.Fatalf("generation after Enable = %d, want %d", slot.Generation(), generation+1)
	}
	got := probeTree2(t, slot, driver, handle)
	want := []int32{
		int32(capi.StatusStaleCtx), int32(capi.StatusStaleCtx),
		int32(capi.StatusStaleCtx), int32(capi.StatusStaleCtx),
		0, 0,
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("previous-generation probe %d = %s, want %s", i, capi.Status(got[i]), capi.Status(want[i]))
		}
	}
}

// TestTreeResourcesReleasedOnDisable repeats disable/enable more times than
// VIVA_TREE_MAX_TREES allows live. Every generation must regain a fresh
// capacity instead of accumulating old handles until creation fails.
func TestTreeResourcesReleasedOnDisable(t *testing.T) {
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	firstHandle := uint64(treeControl(t, inst, "viva_tree_client_handle"))
	if firstHandle == 0 {
		t.Fatal("first generation created no tree handle")
	}
	for cycle := 0; cycle < treeMaxTrees+3; cycle++ {
		if err := slot.Disable(); err != nil {
			t.Fatalf("Disable cycle %d: %v", cycle, err)
		}
		if err := slot.Enable(); err != nil {
			t.Fatalf("Enable cycle %d: %v", cycle, err)
		}
		newInst := slot.InstancePointer()
		if st := treeControl(t, newInst, "viva_tree_client_set_scene", 1); st != 0 {
			t.Fatalf("set scene cycle %d: %s", cycle, capi.Status(st))
		}
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint cycle %d: %v", cycle, err)
		}
		if got := treeControl(t, newInst, "viva_tree_client_last_declare_status"); got != 0 {
			t.Fatalf("declare cycle %d status: %s", cycle, capi.Status(got))
		}
		h := uint64(treeControl(t, newInst, "viva_tree_client_handle"))
		if h == 0 || h == firstHandle {
			t.Fatalf("cycle %d handle = %d (first %d)", cycle, h, firstHandle)
		}
	}
	got := probeTree2(t, slot, driver, firstHandle)
	if got[0] != int32(capi.StatusStaleCtx) || got[1] != int32(capi.StatusStaleCtx) ||
		got[2] != int32(capi.StatusStaleCtx) || got[3] != int32(capi.StatusStaleCtx) ||
		got[4] != 0 || got[5] != 0 {
		t.Fatalf("old handle probe after cycles: %v", got)
	}
}

func TestTreeExplicitReleaseAndCounters(t *testing.T) {
	before := capi.Stats()
	slot := mountTree(t, 1)
	inst := slot.InstancePointer()
	driver := openTreeClientView(t, slot)
	if handle := uint64(treeControl(t, inst, "viva_tree_client_handle")); handle == 0 {
		t.Fatal("scene created no tree handle")
	}
	// Exercise every tree operation on the live handle.
	if st := treeControl(t, inst, "viva_tree_client_set_expanded", 7, 1); st != 0 {
		t.Fatalf("set_expanded: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint expanded: %v", err)
	}
	if st := treeControl(t, inst, "viva_tree_client_select", 2); st != 0 {
		t.Fatalf("select: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint select: %v", err)
	}
	if st := treeControl(t, inst, "viva_tree_client_focus", 2, treeFocusScroll); st != 0 {
		t.Fatalf("focus: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint focus: %v", err)
	}
	if st := treeControl(t, inst, "viva_tree_client_scroll_to", 2, treeScrollEnd); st != 0 {
		t.Fatalf("scroll: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint scroll: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("scroll action status: %s", capi.Status(got))
	}
	labelBuf := append([]byte("live.go"), 0)
	if st := int32(callTree(treeSym(t, "viva_tree_client_update_label"), inst, 2, uintptr(unsafe.Pointer(&labelBuf[0])))); st != 0 {
		t.Fatalf("update_label: %s", capi.Status(st))
	}
	runtime.KeepAlive(labelBuf)
	bits := math.Float32bits(30)
	if st := treeControl(t, inst, "viva_tree_client_update_height", 2, uintptr(bits)); st != 0 {
		t.Fatalf("update_height: %s", capi.Status(st))
	}
	// One paint runs the scheduled label update, then the height update is
	// scheduled again on the next control call.
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint update: %v", err)
	}
	// Read a state snapshot through the ABI as well.
	if st := treeControl(t, inst, "viva_tree_client_query_state"); st != 0 {
		t.Fatalf("query_state: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint query_state: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("query_state status: %s", capi.Status(got))
	}

	if st := treeControl(t, inst, "viva_tree_client_release"); st != 0 {
		t.Fatalf("release: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint release: %v", err)
	}
	if got := treeLastAction(t, inst); got != 0 {
		t.Fatalf("release action status: %s", capi.Status(got))
	}
	if handle := uint64(treeControl(t, inst, "viva_tree_client_handle")); handle != 0 {
		t.Fatalf("handle after release = %d, want 0", handle)
	}
	snap := driver.Snapshot()
	if hasHit(snap, "src") || hasHit(snap, "main.go") {
		t.Fatal("released tree still painted rows")
	}
	after := capi.Stats()
	checks := []struct {
		name string
		got  int64
	}{
		{"TreeCreate", after.TreeCreate - before.TreeCreate},
		{"TreeRelease", after.TreeRelease - before.TreeRelease},
		{"TreeSetNodes", after.TreeSetNodes - before.TreeSetNodes},
		{"TreeUpdateNode", after.TreeUpdateNode - before.TreeUpdateNode},
		{"TreeSetExpanded", after.TreeSetExpanded - before.TreeSetExpanded},
		{"TreeSelect", after.TreeSelect - before.TreeSelect},
		{"TreeFocus", after.TreeFocus - before.TreeFocus},
		{"TreeScroll", after.TreeScroll - before.TreeScroll},
		{"TreeDeclare", after.TreeDeclare - before.TreeDeclare},
		{"TreeState", after.TreeState - before.TreeState},
	}
	for _, c := range checks {
		if c.got <= 0 {
			t.Errorf("%s counter delta = %d, want > 0", c.name, c.got)
		}
	}
}

// ---- headless renderer parity ------------------------------------------

func TestTreeHeadlessRendererMatchesGoReference(t *testing.T) {
	slot := mountTree(t, 1)
	warmHeadless(t)
	config := ui.PageConfig{}
	cSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, config, headless.Options{Scale: 1, ReferenceText: true})
	ref := newRefTree(0)
	goSession := openHeadlessView(t, ref.view, config, headless.Options{Scale: 1, ReferenceText: true})
	compareStyleSnapshots(t, cSession.Snapshot(), goSession.Snapshot())

	cImage, err := cSession.Image()
	if err != nil {
		if errors.Is(err, headless.ErrNoRenderer) {
			t.Skip("headless renderer unavailable (macOS needs -tags vivahead for pixel screenshots)")
		}
		t.Fatalf("C Image: %v", err)
	}
	goImage, err := goSession.Image()
	if err != nil {
		t.Fatalf("Go Image: %v", err)
	}
	compareImages(t, cImage, goImage)
}
