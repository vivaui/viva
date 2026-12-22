//go:build darwin || linux || windows

package capi

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxTreeNodes           = 4096
	maxTreeDepth           = 31
	maxTreeLabelBytes      = 4096
	maxTreeLabelTotalBytes = 512 << 10
	maxTreesPerInstance    = 8
	maxTreeRowHeight       = 4096
	maxTreeIndent          = 1024
	maxTreeKey             = math.MaxInt32
)

var (
	errTreeInvalid = errors.New("capi: invalid tree model")
	errTreeLimit   = errors.New("capi: tree exceeds the size limit")
)

// TreeAlign is where a tree row is placed in the viewport by ScrollTo.
type TreeAlign uint8

const (
	TreeAlignStart   TreeAlign = TreeAlign(treeScrollStart)
	TreeAlignCenter  TreeAlign = TreeAlign(treeScrollCenter)
	TreeAlignEnd     TreeAlign = TreeAlign(treeScrollEnd)
	TreeAlignNearest TreeAlign = TreeAlign(treeScrollNearest)
)

// TreeNode is one node of a Tree's generic flat model. Key is a stable item
// number in 1..2^31-1; Parent is zero for a root or the key of another node;
// Height is a row height in logical pixels, or zero for the tree row height.
type TreeNode struct {
	Label    string
	Key      uint32
	Parent   uint32
	Expanded bool
	Selected bool
	Disabled bool
	Loading  bool
	Branch   bool
	Height   float32
}

// TreeUpdate selects the fields of one TreeNode that UpdateNode replaces.
type TreeUpdate struct {
	SetLabel  bool
	Label     string
	SetFlags  bool
	Expanded  bool
	Selected  bool
	Disabled  bool
	Loading   bool
	Branch    bool
	SetHeight bool
	Height    float32
}

// TreeSnapshot is the host-held state of one Tree: the events of the last
// declaration, its visible range and the current model's selected key.
type TreeSnapshot struct {
	HasFocus    bool
	ToggledKey  uint32
	ChosenKey   uint32
	FocusedKey  uint32
	SelectedKey uint32
	FirstRow    int
	LastRow     int
	VisibleRows int
	TotalNodes  int
}

// Tree is a host-held native ui.Tree resource of the C ABI. It owns a generic
// flat node model, expansion and selection state keyed by stable node keys, and
// the ui.TreeState native interaction state. The model is copied from its
// caller and never borrows plugin memory between calls.
type Tree struct {
	state ui.TreeState

	nodes      []TreeNode
	byKey      map[uint32]int
	children   map[uint32][]uint32
	depth      []int
	labelBytes int

	// visible holds the keys of the rows the latest declaration saw. Node and
	// Label read it during paint, so it changes only before ui.Tree declares.
	visible []uint32

	rowHeight          float32
	indent             float32
	selectedColor      colorValue
	selectedForeground colorValue

	pendingFocus       bool
	pendingFocusKey    uint32
	pendingFocusScroll bool
	pendingClearFocus  gfx.ID

	pendingScroll      bool
	pendingScrollKey   uint32
	pendingScrollAlign TreeAlign
}

// NewTree creates an empty tree resource whose native state is ready to
// declare with ui.Tree.
func NewTree() *Tree {
	t := &Tree{
		byKey:    make(map[uint32]int),
		children: make(map[uint32][]uint32),
	}
	t.state.Node = t.node
	t.state.Key = t.key
	return t
}

// Release drops the model and native state the tree holds.
func (t *Tree) Release() {
	if t == nil {
		return
	}
	t.state = ui.TreeState{}
	t.nodes = nil
	t.byKey = nil
	t.children = nil
	t.depth = nil
	t.labelBytes = 0
	t.visible = nil
	t.pendingFocus = false
	t.pendingFocusKey = 0
	t.pendingFocusScroll = false
	t.pendingScroll = false
	t.pendingScrollKey = 0
	t.pendingScrollAlign = 0
}

func (t *Tree) key(i int) int {
	if i < 0 || i >= len(t.visible) {
		return 0
	}
	return int(t.visible[i])
}

func (t *Tree) label(i int) string {
	if i < 0 || i >= len(t.visible) {
		return ""
	}
	key := t.visible[i]
	idx, ok := t.byKey[key]
	if !ok {
		return ""
	}
	return t.nodes[idx].Label
}

func (t *Tree) node(i int) ui.TreeNode {
	if i < 0 || i >= len(t.visible) {
		return ui.TreeNode{}
	}
	key := t.visible[i]
	idx, ok := t.byKey[key]
	if !ok {
		return ui.TreeNode{}
	}
	n := t.nodes[idx]
	depth := 0
	if idx < len(t.depth) {
		depth = t.depth[idx]
	}
	branch := n.Branch || len(t.children[key]) > 0 || n.Loading
	return ui.TreeNode{
		Depth:    depth,
		Branch:   branch,
		Expanded: n.Expanded,
		Selected: n.Selected,
		Disabled: n.Disabled,
		Loading:  n.Loading,
		Height:   n.Height,
	}
}

// flatten returns the keys of the visible rows in order, walking from roots
// through expanded branches. The tree is acyclic and depth-bounded, so the
// recursion is bounded by maxTreeDepth.
func (t *Tree) flatten() []uint32 {
	out := make([]uint32, 0, len(t.nodes))
	var walk func(parent uint32)
	walk = func(parent uint32) {
		for _, key := range t.children[parent] {
			out = append(out, key)
			if idx, ok := t.byKey[key]; ok && t.nodes[idx].Expanded {
				walk(key)
			}
		}
	}
	walk(0)
	return out
}

func (t *Tree) isVisible(key uint32) bool {
	idx, ok := t.byKey[key]
	if !ok {
		return false
	}
	for parent := t.nodes[idx].Parent; parent != 0; {
		pidx, ok := t.byKey[parent]
		if !ok {
			return false
		}
		if !t.nodes[pidx].Expanded {
			return false
		}
		parent = t.nodes[pidx].Parent
	}
	return true
}

func (t *Tree) selectedKey() uint32 {
	for _, n := range t.nodes {
		if n.Selected {
			return n.Key
		}
	}
	return 0
}

// SetNodes validates and copies a generic flat tree model, replacing the
// previous model atomically. Expansion and selection are host-held state keyed
// by node key: a key present in both models keeps its previous expansion and
// selection; a new key takes its flags from the input. Use SetExpanded and
// Select to change interaction state of an existing key.
func (t *Tree) SetNodes(nodes []TreeNode) error {
	if t == nil {
		return errTreeInvalid
	}
	if len(nodes) > maxTreeNodes {
		return errTreeLimit
	}
	byKey := make(map[uint32]int, len(nodes))
	total := 0
	selectedInput := 0
	for i, n := range nodes {
		if n.Key == 0 || n.Key > maxTreeKey {
			return errTreeInvalid
		}
		if _, dup := byKey[n.Key]; dup {
			return errTreeInvalid
		}
		if !finiteInRange(n.Height, 0, maxTreeRowHeight) {
			return errTreeInvalid
		}
		if len(n.Label) > maxTreeLabelBytes {
			return errTreeLimit
		}
		if !utf8.ValidString(n.Label) {
			return errTreeInvalid
		}
		total += len(n.Label)
		if total > maxTreeLabelTotalBytes {
			return errTreeLimit
		}
		if n.Selected {
			selectedInput++
			if selectedInput > 1 {
				return errTreeInvalid
			}
		}
		byKey[n.Key] = i
	}
	parentIdx := make([]int, len(nodes))
	for i, n := range nodes {
		if n.Parent == 0 {
			parentIdx[i] = -1
			continue
		}
		pidx, ok := byKey[n.Parent]
		if !ok {
			return errTreeInvalid
		}
		parentIdx[i] = pidx
	}
	depth := make([]int, len(nodes))
	state := make([]uint8, len(nodes)) // 0 unvisited, 1 visiting, 2 done
	for i := range nodes {
		if state[i] == 2 {
			continue
		}
		var path []int
		cur := i
		for cur != -1 {
			if state[cur] == 1 {
				return errTreeInvalid
			}
			if state[cur] == 2 {
				break
			}
			state[cur] = 1
			path = append(path, cur)
			cur = parentIdx[cur]
		}
		for j := len(path) - 1; j >= 0; j-- {
			idx := path[j]
			p := parentIdx[idx]
			if p == -1 {
				depth[idx] = 0
			} else {
				depth[idx] = depth[p] + 1
			}
			state[idx] = 2
		}
	}
	for _, d := range depth {
		if d > maxTreeDepth {
			return errTreeLimit
		}
	}

	final := make([]TreeNode, len(nodes))
	oldSelected := t.selectedKey()
	oldSelectedPresent := false
	for i, n := range nodes {
		final[i] = n
		if oldIdx, ok := t.byKey[n.Key]; ok && oldIdx < len(t.nodes) {
			old := t.nodes[oldIdx]
			final[i].Expanded = old.Expanded
			final[i].Selected = old.Selected
		}
	}
	if oldSelected != 0 {
		if _, ok := byKey[oldSelected]; ok {
			oldSelectedPresent = true
		}
	}
	selectedCount := 0
	for i := range final {
		if oldSelectedPresent {
			final[i].Selected = final[i].Key == oldSelected
		}
		if final[i].Selected {
			selectedCount++
		}
	}
	if selectedCount > 1 {
		return errTreeInvalid
	}

	children := make(map[uint32][]uint32)
	for _, n := range final {
		children[n.Parent] = append(children[n.Parent], n.Key)
	}
	t.nodes = final
	t.byKey = byKey
	t.children = children
	t.depth = depth
	t.labelBytes = total
	return nil
}

// UpdateNode replaces the masked fields of one node after validating them.
func (t *Tree) UpdateNode(key uint32, update TreeUpdate) error {
	if t == nil {
		return errTreeInvalid
	}
	idx, ok := t.byKey[key]
	if !ok || idx < 0 || idx >= len(t.nodes) {
		return errTreeInvalid
	}
	current := t.nodes[idx]
	if update.SetLabel {
		if len(update.Label) > maxTreeLabelBytes {
			return errTreeLimit
		}
		if !utf8.ValidString(update.Label) {
			return errTreeInvalid
		}
		if t.labelBytes-len(current.Label)+len(update.Label) > maxTreeLabelTotalBytes {
			return errTreeLimit
		}
	}
	if update.SetHeight && !finiteInRange(update.Height, 0, maxTreeRowHeight) {
		return errTreeInvalid
	}
	if update.SetLabel {
		t.labelBytes += len(update.Label) - len(current.Label)
		t.nodes[idx].Label = update.Label
	}
	if update.SetHeight {
		t.nodes[idx].Height = update.Height
	}
	if update.SetFlags {
		if update.Selected {
			for i := range t.nodes {
				t.nodes[i].Selected = false
			}
			t.nodes[idx].Selected = true
		} else {
			t.nodes[idx].Selected = false
		}
		t.nodes[idx].Expanded = update.Expanded
		t.nodes[idx].Disabled = update.Disabled
		t.nodes[idx].Loading = update.Loading
		t.nodes[idx].Branch = update.Branch
	}
	return nil
}

// SetExpanded sets whether one existing node is expanded.
func (t *Tree) SetExpanded(key uint32, expanded bool) error {
	if t == nil {
		return errTreeInvalid
	}
	idx, ok := t.byKey[key]
	if !ok || idx < 0 || idx >= len(t.nodes) {
		return errTreeInvalid
	}
	t.nodes[idx].Expanded = expanded
	return nil
}

// Select selects one existing node, or clears the selection when key is zero.
func (t *Tree) Select(key uint32) error {
	if t == nil {
		return errTreeInvalid
	}
	if key == 0 {
		for i := range t.nodes {
			t.nodes[i].Selected = false
		}
		return nil
	}
	idx, ok := t.byKey[key]
	if !ok || idx < 0 || idx >= len(t.nodes) {
		return errTreeInvalid
	}
	for i := range t.nodes {
		t.nodes[i].Selected = i == idx
	}
	return nil
}

// Focus records a pending native keyboard focus request for a currently
// visible node, applied at the next declaration. key zero clears the pending
// request and the list's choice.
func (t *Tree) Focus(key uint32, scroll bool) error {
	if t == nil {
		return errTreeInvalid
	}
	if key == 0 {
		if row := t.state.Selected(); row >= 0 && row < len(t.visible) {
			t.pendingClearFocus = t.state.RowID(row)
		}
		t.pendingFocus = false
		t.pendingFocusKey = 0
		t.pendingFocusScroll = false
		t.state.ListState.Select(-1)
		return nil
	}
	if !t.isVisible(key) {
		return errTreeInvalid
	}
	t.pendingFocus = true
	t.pendingFocusKey = key
	t.pendingFocusScroll = scroll
	return nil
}

// ScrollTo records a pending scroll request for a currently visible node,
// applied at the next declaration. key zero with TreeAlignEnd scrolls to the
// end.
func (t *Tree) ScrollTo(key uint32, align TreeAlign) error {
	if t == nil {
		return errTreeInvalid
	}
	if align > TreeAlignNearest {
		return errTreeInvalid
	}
	if key == 0 {
		if align != TreeAlignEnd {
			return errTreeInvalid
		}
		t.pendingScroll = true
		t.pendingScrollKey = 0
		t.pendingScrollAlign = align
		return nil
	}
	if !t.isVisible(key) {
		return errTreeInvalid
	}
	t.pendingScroll = true
	t.pendingScrollKey = key
	t.pendingScrollAlign = align
	return nil
}

// Snapshot reports the tree's host-held state without declaring it. Event keys
// are zero; the visible range is that of the latest declaration.
func (t *Tree) Snapshot() TreeSnapshot {
	if t == nil {
		return TreeSnapshot{FirstRow: 0, LastRow: -1}
	}
	var snap TreeSnapshot
	if t.state.HasFocus() {
		snap.HasFocus = true
		if row := t.focusedRow(); row >= 0 && row < len(t.visible) {
			if _, ok := t.byKey[t.visible[row]]; ok {
				snap.FocusedKey = t.visible[row]
			}
		}
	}
	first, last := t.state.Visible()
	snap.FirstRow = first
	snap.LastRow = last
	snap.VisibleRows = len(t.flatten())
	snap.TotalNodes = len(t.nodes)
	snap.SelectedKey = t.selectedKey()
	return snap
}

// beginDeclare flattens the current model, applies pending scroll and focus
// requests to the native state, and reports the row a pending focus request
// needs to focus after ui.Tree declares the rows.
func (t *Tree) beginDeclare() (focusRow int, hasFocus bool) {
	t.visible = t.flatten()
	focusRow = -1
	if t.pendingScroll {
		key := t.pendingScrollKey
		align := t.pendingScrollAlign
		t.pendingScroll = false
		if key == 0 && align == TreeAlignEnd {
			t.state.ListState.ScrollToEnd()
		} else {
			for row, k := range t.visible {
				if k != key {
					continue
				}
				if align == TreeAlignNearest {
					t.state.ListState.ScrollIntoView(row)
				} else {
					t.state.ListState.ScrollTo(row, base.ListAlign(align))
				}
				break
			}
		}
	}
	if t.pendingFocus {
		key := t.pendingFocusKey
		scroll := t.pendingFocusScroll
		t.pendingFocus = false
		for row, k := range t.visible {
			if k != key {
				continue
			}
			t.state.ListState.Select(row)
			if scroll {
				t.state.ListState.ScrollIntoView(row)
			}
			focusRow = row
			hasFocus = true
			break
		}
	}
	return focusRow, hasFocus
}

// focusedRow resolves the visible row that holds keyboard focus: the native
// list choice when the keys moved it, otherwise the row identity the canvas
// focused (a pointer click focuses the row without moving the list choice).
func (t *Tree) focusedRow() int {
	canvas := ui.Canvas()
	if canvas != nil {
		id := canvas.Focused()
		if !id.IsZero() && id.Scope() == t.state.GetRows() {
			for row := range t.visible {
				if t.state.RowID(row) == id {
					return row
				}
			}
		}
	}
	if row := t.state.Selected(); row >= 0 && row < len(t.visible) {
		return row
	}
	return -1
}

// finishDeclare reads the native declaration's events, applies Toggled and
// Chosen to the host-held state, and returns the declaration snapshot.
func (t *Tree) finishDeclare() TreeSnapshot {
	declared := t.visible
	var snap TreeSnapshot
	if row, ok := t.state.Toggled(); ok && row >= 0 && row < len(declared) {
		key := declared[row]
		if idx, exists := t.byKey[key]; exists && idx < len(t.nodes) {
			t.nodes[idx].Expanded = !t.nodes[idx].Expanded
			snap.ToggledKey = key
		}
	}
	if row, ok := t.state.Chosen(); ok && row >= 0 && row < len(declared) {
		key := declared[row]
		if idx, exists := t.byKey[key]; exists && idx < len(t.nodes) {
			for i := range t.nodes {
				t.nodes[i].Selected = i == idx
			}
			snap.ChosenKey = key
		}
	}
	if t.state.HasFocus() {
		snap.HasFocus = true
		if row := t.focusedRow(); row >= 0 && row < len(declared) {
			key := declared[row]
			if _, ok := t.byKey[key]; ok {
				snap.FocusedKey = key
			}
		}
	}
	first, last := t.state.Visible()
	snap.FirstRow = first
	snap.LastRow = last
	snap.VisibleRows = len(t.flatten())
	snap.TotalNodes = len(t.nodes)
	snap.SelectedKey = t.selectedKey()
	return snap
}

func (t *Tree) applyOptions(theme *ui.Theme) {
	t.state.RowHeight = t.rowHeight
	t.state.Indent = t.indent
	t.state.SelectedColor = resolveColor(t.selectedColor, theme)
	t.state.SelectedForeground = resolveColor(t.selectedForeground, theme)
}

type treeEntry struct {
	tree *Tree
	inst *Instance
	gen  uint64
}

var treeRegistry struct {
	mu       sync.Mutex
	byHandle map[uint64]*treeEntry
	next     atomic.Uint64
}

func registerTreeResource(s *scope, tree *Tree) (uint64, int32) {
	handle := treeRegistry.next.Add(1)
	if handle == 0 {
		handle = treeRegistry.next.Add(1)
	}
	entry := &treeEntry{tree: tree, inst: s.inst, gen: s.lifecycle}
	treeRegistry.mu.Lock()
	if treeRegistry.byHandle == nil {
		treeRegistry.byHandle = make(map[uint64]*treeEntry)
	}
	live := 0
	for _, existing := range treeRegistry.byHandle {
		if existing.inst == s.inst {
			live++
		}
	}
	if live >= maxTreesPerInstance {
		treeRegistry.mu.Unlock()
		tree.Release()
		return 0, statusLimit
	}
	treeRegistry.byHandle[handle] = entry
	treeRegistry.mu.Unlock()
	return handle, statusOK
}

func lookupTreeResource(s *scope, handle uint64) (*treeEntry, int32) {
	if handle == 0 {
		return nil, statusInvalidArg
	}
	treeRegistry.mu.Lock()
	entry := treeRegistry.byHandle[handle]
	treeRegistry.mu.Unlock()
	if entry == nil || entry.inst != s.inst || entry.gen != s.lifecycle {
		return nil, statusStaleCtx
	}
	return entry, statusOK
}

func releaseTreeResources(inst *Instance) {
	treeRegistry.mu.Lock()
	for handle, entry := range treeRegistry.byHandle {
		if entry.inst == inst {
			delete(treeRegistry.byHandle, handle)
			entry.tree.Release()
		}
	}
	treeRegistry.mu.Unlock()
}

func noteTreeError(code int32) {
	if code == statusLimit {
		stats.rejectedLimit.Add(1)
	} else {
		stats.rejectedInvalid.Add(1)
	}
}

// readTreeLabel copies a borrowed VivaStr label within the tree label budget.
func readTreeLabel(ptr unsafe.Pointer) (string, int32) {
	if ptr == nil {
		return "", statusInvalidArg
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	n := int(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen)))
	if n > maxTreeLabelBytes {
		return "", statusLimit
	}
	if n > 0 && data == nil {
		return "", statusInvalidArg
	}
	var bytes []byte
	if n > 0 {
		bytes = unsafe.Slice((*byte)(data), n)
	}
	label := string(bytes)
	if !utf8.ValidString(label) {
		return "", statusInvalidArg
	}
	return label, statusOK
}

func treeColorC(c colorValue) colorC {
	return colorC{R: c.r, G: c.g, B: c.b, A: c.a, Token: c.token}
}

func treeColorValue(c colorC) colorValue {
	return colorValue{r: c.R, g: c.G, b: c.B, a: c.A, token: c.Token}
}

func readTreeCreateArgs(ptr unsafe.Pointer) (treeCreateArgsC, int32) {
	var args treeCreateArgsC
	if ptr == nil {
		return args, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaTreeCreateArgs || size > maxArgsSize {
		return args, statusInvalidArg
	}
	args.Mask = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTreeCreateArgsMask))
	if args.Mask&^treeCreateMaskAll != 0 {
		return args, statusInvalidArg
	}
	if args.Mask&treeCreateMaskRowHeight != 0 {
		args.RowHeight = *(*float32)(unsafe.Add(ptr, abiOffsetVivaTreeCreateArgsRowHeight))
		if !finiteInRange(args.RowHeight, 0, maxTreeRowHeight) {
			return args, statusInvalidArg
		}
	}
	if args.Mask&treeCreateMaskIndent != 0 {
		args.Indent = *(*float32)(unsafe.Add(ptr, abiOffsetVivaTreeCreateArgsIndent))
		if !finiteInRange(args.Indent, 0, maxTreeIndent) {
			return args, statusInvalidArg
		}
	}
	if args.Mask&treeCreateMaskSelectedColor != 0 {
		c, ok := readColorAt(ptr, abiOffsetVivaTreeCreateArgsSelectedColor)
		if !ok {
			return args, statusInvalidArg
		}
		args.SelectedColor = treeColorC(c)
	}
	if args.Mask&treeCreateMaskSelectedForeground != 0 {
		c, ok := readColorAt(ptr, abiOffsetVivaTreeCreateArgsSelectedForeground)
		if !ok {
			return args, statusInvalidArg
		}
		args.SelectedForeground = treeColorC(c)
	}
	return args, statusOK
}

func readTreeHandleArgs(ptr unsafe.Pointer, wantSize, handleOffset uint32) (uint64, int32) {
	if ptr == nil {
		return 0, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < wantSize || size > maxArgsSize {
		return 0, statusInvalidArg
	}
	return *(*uint64)(unsafe.Add(ptr, handleOffset)), statusOK
}

func readTreeReserved(ptr unsafe.Pointer, offsets ...uint32) bool {
	for _, offset := range offsets {
		if *(*uint32)(unsafe.Add(ptr, offset)) != 0 {
			return false
		}
	}
	return true
}

func apiTreeCreate(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	args, code := readTreeCreateArgs(argsPtr)
	if code != statusOK {
		noteTreeError(code)
		return code
	}
	tree := NewTree()
	tree.rowHeight = args.RowHeight
	tree.indent = args.Indent
	tree.selectedColor = treeColorValue(args.SelectedColor)
	tree.selectedForeground = treeColorValue(args.SelectedForeground)
	handle, code := registerTreeResource(s, tree)
	if code != statusOK {
		noteTreeError(code)
		return code
	}
	*(*uint64)(out) = handle
	stats.treeCreate.Add(1)
	return statusOK
}

func apiTreeRelease(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr != nil {
		size := *(*uint32)(argsPtr)
		if size < abiSizeVivaTreeHandleArgs || size > maxArgsSize {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		if !readTreeReserved(argsPtr, abiOffsetVivaTreeHandleArgsReserved) {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
	}
	handle, code := readTreeHandleArgs(argsPtr, abiSizeVivaTreeHandleArgs, abiOffsetVivaTreeHandleArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	treeRegistry.mu.Lock()
	if current := treeRegistry.byHandle[handle]; current == entry {
		delete(treeRegistry.byHandle, handle)
	}
	treeRegistry.mu.Unlock()
	entry.tree.Release()
	stats.treeRelease.Add(1)
	return statusOK
}

func apiTreeSetNodes(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	handle, code := readTreeHandleArgs(argsPtr, abiSizeVivaTreeSetNodesArgs, abiOffsetVivaTreeSetNodesArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeSetNodesArgsReserved, abiOffsetVivaTreeSetNodesArgsReserved2) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	count := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeSetNodesArgsNodeCount))
	if count > maxTreeNodes {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	nodesPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTreeSetNodesArgsNodes))
	if count > 0 && nodesPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	nodes := make([]TreeNode, 0, int(count))
	for i := 0; i < int(count); i++ {
		at := unsafe.Add(nodesPtr, uintptr(i)*uintptr(abiSizeVivaTreeNode))
		labelPtr := *(*unsafe.Pointer)(unsafe.Add(at, abiOffsetVivaTreeNodeLabel))
		label, code := readTreeLabel(labelPtr)
		if code != statusOK {
			noteTreeError(code)
			return code
		}
		if *(*uint32)(unsafe.Add(at, abiOffsetVivaTreeNodeReserved)) != 0 {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		flags := *(*uint32)(unsafe.Add(at, abiOffsetVivaTreeNodeFlags))
		if flags&^treeNodeMaskAll != 0 {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		height := *(*float32)(unsafe.Add(at, abiOffsetVivaTreeNodeHeight))
		if !finiteInRange(height, 0, maxTreeRowHeight) {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		node := TreeNode{
			Label:    label,
			Key:      *(*uint32)(unsafe.Add(at, abiOffsetVivaTreeNodeKey)),
			Parent:   *(*uint32)(unsafe.Add(at, abiOffsetVivaTreeNodeParent)),
			Expanded: flags&treeNodeExpanded != 0,
			Selected: flags&treeNodeSelected != 0,
			Disabled: flags&treeNodeDisabled != 0,
			Loading:  flags&treeNodeLoading != 0,
			Branch:   flags&treeNodeBranch != 0,
			Height:   height,
		}
		nodes = append(nodes, node)
	}
	if err := entry.tree.SetNodes(nodes); err != nil {
		if errors.Is(err, errTreeLimit) {
			stats.rejectedLimit.Add(1)
			return statusLimit
		}
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	stats.treeSetNodes.Add(1)
	return statusOK
}

func apiTreeUpdateNode(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaTreeUpdateNodeArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeUpdateNodeArgsReserved) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	mask := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsMask))
	if mask&^treeUpdateMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsHandle))
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	update := TreeUpdate{}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsKey))
	if mask&treeUpdateMaskLabel != 0 {
		labelPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsLabel))
		label, code := readTreeLabel(labelPtr)
		if code != statusOK {
			noteTreeError(code)
			return code
		}
		update.SetLabel = true
		update.Label = label
	}
	if mask&treeUpdateMaskFlags != 0 {
		flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsFlags))
		if flags&^treeNodeMaskAll != 0 {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		update.SetFlags = true
		update.Expanded = flags&treeNodeExpanded != 0
		update.Selected = flags&treeNodeSelected != 0
		update.Disabled = flags&treeNodeDisabled != 0
		update.Loading = flags&treeNodeLoading != 0
		update.Branch = flags&treeNodeBranch != 0
	}
	if mask&treeUpdateMaskHeight != 0 {
		height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaTreeUpdateNodeArgsHeight))
		if !finiteInRange(height, 0, maxTreeRowHeight) {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		update.SetHeight = true
		update.Height = height
	}
	if err := entry.tree.UpdateNode(key, update); err != nil {
		if errors.Is(err, errTreeLimit) {
			stats.rejectedLimit.Add(1)
			return statusLimit
		}
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	stats.treeUpdateNode.Add(1)
	return statusOK
}

func apiTreeSetExpanded(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaTreeSetExpandedArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeSetExpandedArgsReserved) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTreeSetExpandedArgsHandle))
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	expanded := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeSetExpandedArgsExpanded))
	if expanded > 1 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeSetExpandedArgsKey))
	if err := entry.tree.SetExpanded(key, expanded == 1); err != nil {
		noteTreeError(mapTreeError(err))
		return mapTreeError(err)
	}
	stats.treeSetExpanded.Add(1)
	return statusOK
}

func mapTreeError(err error) int32 {
	if errors.Is(err, errTreeLimit) {
		return statusLimit
	}
	return statusInvalidArg
}

func apiTreeSelect(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaTreeSelectArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeSelectArgsReserved) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTreeSelectArgsHandle))
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeSelectArgsKey))
	if err := entry.tree.Select(key); err != nil {
		noteTreeError(mapTreeError(err))
		return mapTreeError(err)
	}
	stats.treeSelect.Add(1)
	return statusOK
}

func apiTreeFocus(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaTreeFocusArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeFocusArgsReserved) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeFocusArgsFlags))
	if flags&^treeFocusMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTreeFocusArgsHandle))
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeFocusArgsKey))
	if key == 0 && flags != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if err := entry.tree.Focus(key, flags&treeFocusScroll != 0); err != nil {
		noteTreeError(mapTreeError(err))
		return mapTreeError(err)
	}
	stats.treeFocus.Add(1)
	return statusOK
}

func apiTreeScrollTo(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaTreeScrollToArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if !readTreeReserved(argsPtr, abiOffsetVivaTreeScrollToArgsReserved) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	align := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeScrollToArgsAlign))
	if align > treeScrollNearest {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTreeScrollToArgsHandle))
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeScrollToArgsKey))
	if err := entry.tree.ScrollTo(key, TreeAlign(align)); err != nil {
		noteTreeError(mapTreeError(err))
		return mapTreeError(err)
	}
	stats.treeScroll.Add(1)
	return statusOK
}

func writeTreeState(out unsafe.Pointer, snap TreeSnapshot) {
	*(*uint32)(out) = abiSizeVivaTreeState
	var flags uint32
	if snap.HasFocus {
		flags |= treeStateHasFocus
	}
	if snap.ToggledKey != 0 {
		flags |= treeStateToggled
	}
	if snap.ChosenKey != 0 {
		flags |= treeStateChosen
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateFlags)) = flags
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateToggledKey)) = snap.ToggledKey
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateChosenKey)) = snap.ChosenKey
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateFocusedKey)) = snap.FocusedKey
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateSelectedKey)) = snap.SelectedKey
	*(*int32)(unsafe.Add(out, abiOffsetVivaTreeStateFirstRow)) = int32(snap.FirstRow)
	*(*int32)(unsafe.Add(out, abiOffsetVivaTreeStateLastRow)) = int32(snap.LastRow)
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateVisibleRows)) = uint32(snap.VisibleRows)
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTreeStateTotalNodes)) = uint32(snap.TotalNodes)
}

func apiTreeDeclare(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	_, hasTip := s.takeTooltip()
	draw, hasDraw := s.takeDraw()
	if hasTip {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}

	if code = s.beginElement(); code != statusOK {
		s.dropElementInputs()
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}
	handle, code := readTreeHandleArgs(argsPtr, abiSizeVivaTreeDeclareArgs, abiOffsetVivaTreeDeclareArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return code
	}
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		s.dropElementInputs()
		return code
	}
	if s.hasFocus {
		s.rejectPendingFocus()
		s.dropKey()
		return statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTreeDeclareArgsKey))
	entry.tree.applyOptions(currentTheme())
	focusRow, hasFocus := entry.tree.beginDeclare()
	if clearID := entry.tree.pendingClearFocus; !clearID.IsZero() {
		if !hasFocus {
			ui.Canvas().ReleaseFocus(clearID)
		}
		entry.tree.pendingClearFocus = gfx.ID{}
	}
	s.setKey(key)
	box := ui.Tree(&entry.tree.state, len(entry.tree.visible), entry.tree.label, nil)
	if hasFocus && focusRow >= 0 {
		if id := entry.tree.state.RowID(focusRow); !id.IsZero() {
			ui.Canvas().RequestFocusOnce(id)
		}
	}
	snap := entry.tree.finishDeclare()
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)

	stats.treeDeclare.Add(1)
	writeTreeState(out, snap)
	return statusOK
}

func apiTreeState(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if argsPtr != nil {
		size := *(*uint32)(argsPtr)
		if size < abiSizeVivaTreeHandleArgs || size > maxArgsSize {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		if !readTreeReserved(argsPtr, abiOffsetVivaTreeHandleArgsReserved) {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
	}
	handle, code := readTreeHandleArgs(argsPtr, abiSizeVivaTreeHandleArgs, abiOffsetVivaTreeHandleArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	entry, code := lookupTreeResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	stats.treeState.Add(1)
	writeTreeState(out, entry.tree.Snapshot())
	return statusOK
}
