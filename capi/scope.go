//go:build darwin || linux || windows

package capi

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// scope is one borrowed draw context handed to a plugin. A plugin holds it as
// an opaque VivaCtx; the host keeps the state. The scope lives for exactly one
// plugin draw call: it is registered before the call and retired when the call
// returns, so a context kept past the call is rejected as stale.
type scope struct {
	id        uint32
	gen       uint32
	ctx       uint64
	inst      *Instance
	page      *ui.Page
	thread    int64  // backend identity of the thread that owns the draw
	lifecycle uint64 // the slot's lifecycle generation when the draw started
	draw      uint64 // this slot's draw epoch, used to prune stale records

	active atomic.Bool

	// UI thread only, while active.
	depth        int
	textBytes    int
	displayText  *displayTextCache
	displayCount int
	iconCache    *iconCommandCache
	iconCommands int
	elements     int

	// pendingLayout is the grouped layout a plugin submitted for the next
	// element declared in this scope. It is consumed by that declaration and
	// must never leak out of a children callback.
	pendingLayout    layoutValues
	hasPendingLayout bool
	pendingStyle     styleValues
	hasPendingStyle  bool

	// pendingKey is the explicit stable string key set by VIVA_OP_KEY for the
	// next element declared in this scope. pendingFocus is the focus request
	// and callback set by VIVA_OP_FOCUS for that same element.
	pendingKey     string
	hasPendingKey  bool
	pendingFocus   focusValues
	hasFocus       bool
	pendingDraw    drawValues
	hasPendingDraw bool
	pendingTip     tooltipValues
	hasTip         bool

	// path names the containers enclosing the current declaration, so a form
	// control's host-owned state follows its place in the tree rather than a
	// raw numeric key that may repeat in sibling scopes.
	path       []string
	inlinePath [4]string
	inlineKeys [8]uint32

	// borrows owns the pinned read-only snapshots returned to C during this
	// outer draw callback. They stay valid across later VivaCall calls and
	// children callbacks until draw returns, then are released together.
	borrows borrowArena

	// anchors remembers the Box of every keyed element declared at each
	// depth in this draw, so a Menu, ContextMenu or Popover can attach to an
	// element declared earlier in the same scope.
	anchors map[anchorKey]ui.Box

	// menu is the MenuItems currently being declared by VIVA_OP_MENU_ROW.
	menu *ui.MenuItems

	// keyPath is the numeric element keys from the slot root to this scope,
	// and lastKey is the key of the element most recently named by setKey.
	// scrolls maps a Scroll key declared in this scope during this draw to its
	// handle, so VIVA_OP_SCROLL_TO and VIVA_OP_SCROLL_TO_KEY can address it.
	keyPath []uint32
	// pendingTable is the table builder between VIVA_OP_TABLE_BEGIN and
	// VIVA_OP_TABLE_END. tableKeys are the table keys committed in this draw.
	pendingTable *tableBuilder
	tableKeys    map[uint32]struct{}

	lastKey       uint32
	lastStringKey string
	scrolls       map[string]*scrollHandle
	firstList     *listEntry
	moreLists     map[*listEntry]struct{}
}

type anchorKey struct {
	depth uint32 // bounded by maxDepth; keep the map key at eight bytes
	key   uint32
}

type tooltipValues struct {
	text    string
	side    ui.TooltipSide
	setSide bool
}

var scopes struct {
	mu   sync.RWMutex
	byID map[uint32]*scope
}

// contextSeq hands out one identity sequence for every kind of borrowed
// context (declaration scope, paint scope, layout scope). The low half is the
// slot and the high half the generation, so a context number is unique across
// all registries and a reused slot never matches an old context.
var contextSeq atomic.Uint64

func nextContextID() (id, gen uint32, ctx uint64) {
	n := contextSeq.Add(1)
	return uint32(n), uint32(n >> 32), n
}

// registerScope publishes s and returns the opaque context value the plugin
// receives.
func registerScope(s *scope) uint64 {
	s.id, s.gen, s.ctx = nextContextID()
	s.active.Store(true)
	scopes.mu.Lock()
	if scopes.byID == nil {
		scopes.byID = make(map[uint32]*scope, 4)
	}
	scopes.byID[s.id] = s
	scopes.mu.Unlock()
	stats.activeScopes.Add(1)
	return s.ctx
}

func unregisterScope(s *scope) {
	if s == nil {
		return
	}
	s.displayText = nil // discard unpublished copies on errors and panics
	s.iconCache = nil
	s.releaseAnchors()
	s.abortTable()
	if s.active.Swap(false) {
		stats.activeScopes.Add(-1)
	}
	scopes.mu.Lock()
	delete(scopes.byID, s.id)
	scopes.mu.Unlock()
}

func lookupScope(ctx uint64) (*scope, int32) {
	id := uint32(ctx)
	gen := uint32(ctx >> 32)
	scopes.mu.RLock()
	s := scopes.byID[id]
	scopes.mu.RUnlock()
	if s != nil && s.gen == gen && s.active.Load() {
		return s, statusOK
	}
	if activeOtherContext(ctx) {
		stats.rejectedWrongPhase.Add(1)
		return nil, statusWrongPhase
	}
	return nil, statusStaleCtx
}

// activeOtherContext reports whether ctx names a live paint or layout context,
// so a declaration call made during the paint or layout phase reads as the
// wrong phase rather than a stale context.
func activeOtherContext(ctx uint64) bool {
	return paintContextLive(ctx) || layoutContextLive(ctx)
}

// scopeContextLive reports whether ctx names a live declaration scope, without
// the wrong-phase translation lookupScope applies.
func scopeContextLive(ctx uint64) bool {
	id, gen := uint32(ctx), uint32(ctx>>32)
	scopes.mu.RLock()
	s := scopes.byID[id]
	scopes.mu.RUnlock()
	return s != nil && s.gen == gen && s.active.Load()
}

// check answers whether a call may declare UI right now: the context must be
// live, the call must come from the thread that owns the draw, the page must
// still be the page that mounted the slot, and the slot must still be active
// at the same lifecycle generation.
func (s *scope) check(callerThread int64) int32 {
	if !s.active.Load() {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if s.thread != 0 && callerThread != s.thread {
		stats.rejectedWrongThread.Add(1)
		return statusWrongThread
	}
	page, ok := currentPage()
	if !ok || page != s.page {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if !s.inst.isActive() || s.inst.lifecycleGen.Load() != s.lifecycle {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	return statusOK
}

// currentPage is the page being declared. It panics outside a declaration, so
// a call from a plugin's own thread reads as "not this page" rather than
// crashing the host.
func currentPage() (page *ui.Page, ok bool) {
	defer func() {
		if recover() != nil {
			page, ok = nil, false
		}
	}()
	return ui.CurrentPage(), true
}

// guard turns a panic inside host code into a status, so a plugin never sees a
// Go panic unwind through its frame.
func guard(status *int32, where string) {
	if r := recover(); r != nil {
		stats.panics.Add(1)
		noteError(fmt.Errorf("capi: panic in %s: %v", where, r))
		*status = statusCallback
	}
}

func (s *scope) takeLayout() (layoutValues, bool) {
	if !s.hasPendingLayout {
		return layoutValues{}, false
	}
	l := s.pendingLayout
	s.pendingLayout = layoutValues{}
	s.hasPendingLayout = false
	return l, true
}

func (s *scope) rejectPendingLayout() bool {
	if !s.hasPendingLayout {
		return false
	}
	s.pendingLayout = layoutValues{}
	s.hasPendingLayout = false
	stats.rejectedInvalid.Add(1)
	return true
}

func (s *scope) takeStyle() (styleValues, bool) {
	if !s.hasPendingStyle {
		return styleValues{}, false
	}
	st := s.pendingStyle
	s.pendingStyle = styleValues{}
	s.hasPendingStyle = false
	return st, true
}

func (s *scope) rejectPendingStyle() bool {
	if !s.hasPendingStyle {
		return false
	}
	s.pendingStyle = styleValues{}
	s.hasPendingStyle = false
	stats.rejectedInvalid.Add(1)
	return true
}

// dropKey consumes a pending VIVA_OP_KEY for an element that has no identity
// in Viva (text, icons, images and leaves), so it cannot leak to a sibling.
func (s *scope) dropKey() {
	s.pendingKey = ""
	s.hasPendingKey = false
}

// declareKeyless prepares an element that has no identity in Viva: a pending
// string key is consumed and ignored, while a pending focus configuration or
// tooltip has nothing to apply to and is rejected.
func (s *scope) declareKeyless() int32 {
	s.dropKey()
	if _, hasFocus := s.takeFocus(); hasFocus {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if _, hasTip := s.takeTooltip(); hasTip {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	return statusOK
}

func (s *scope) rejectPendingKey() bool {
	if !s.hasPendingKey {
		return false
	}
	s.pendingKey = ""
	s.hasPendingKey = false
	stats.rejectedInvalid.Add(1)
	return true
}

func (s *scope) takeDraw() (drawValues, bool) {
	if !s.hasPendingDraw {
		return drawValues{}, false
	}
	d := s.pendingDraw
	s.pendingDraw = drawValues{}
	s.hasPendingDraw = false
	return d, true
}

func (s *scope) rejectPendingDraw() bool {
	if !s.hasPendingDraw {
		return false
	}
	s.pendingDraw = drawValues{}
	s.hasPendingDraw = false
	stats.rejectedInvalid.Add(1)
	return true
}

func (s *scope) takeFocus() (focusValues, bool) {
	if !s.hasFocus {
		return focusValues{}, false
	}
	f := s.pendingFocus
	s.pendingFocus = focusValues{}
	s.hasFocus = false
	return f, true
}

func (s *scope) callListRow(fn, user uintptr, index, key uint32) (status int32) {
	if s.depth >= maxDepth {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	if !s.inst.enter() {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	s.depth++
	s.keyPath = append(s.keyPath, key)
	s.pushPath(rowPathLabel(key))
	defer func() {
		s.popPath()
		s.keyPath = s.keyPath[:len(s.keyPath)-1]
	}()
	if d := int64(s.depth); d > stats.maxDepth.Load() {
		stats.maxDepth.Store(d)
	}
	stats.listRows.Add(1)
	func() {
		defer guard(&status, "list row")
		status = callListRow(fn, s.ctx, user, index, key)
	}()
	dangling := s.rejectPendingLayout()
	if s.rejectPendingStyle() {
		dangling = true
	}
	if s.rejectPendingKey() {
		dangling = true
	}
	if s.rejectPendingFocus() {
		dangling = true
	}
	if s.rejectPendingTooltip() {
		dangling = true
	}
	if s.rejectPendingDraw() {
		dangling = true
	}
	if dangling && status == statusOK {
		status = statusInvalidArg
	}
	s.depth--
	s.inst.leave()
	return status
}

func (s *scope) rejectPendingFocus() bool {
	if !s.hasFocus {
		return false
	}
	s.pendingFocus = focusValues{}
	s.hasFocus = false
	stats.rejectedInvalid.Add(1)
	return true
}

func (s *scope) takeTooltip() (tooltipValues, bool) {
	if !s.hasTip {
		return tooltipValues{}, false
	}
	t := s.pendingTip
	s.pendingTip = tooltipValues{}
	s.hasTip = false
	return t, true
}

func (s *scope) rejectPendingTooltip() bool {
	if !s.hasTip {
		return false
	}
	s.pendingTip = tooltipValues{}
	s.hasTip = false
	stats.rejectedInvalid.Add(1)
	return true
}

// applyTooltip attaches a consumed tooltip to an element that has a Hit
// identity. An element without an identity cannot show a tooltip.
func (s *scope) applyTooltip(box ui.Box, t tooltipValues, has bool) (ui.Box, int32) {
	if !has {
		return box, statusOK
	}
	if box.N().ID.IsZero() {
		stats.rejectedInvalid.Add(1)
		return box, statusInvalidArg
	}
	box = box.Tooltip(t.text)
	if t.setSide {
		box = box.TooltipOn(t.side)
	}
	return box, statusOK
}

// A Box is valid for one declaration only. Recycle only empty, small tables;
// nested scopes never share a table and large pages do not set the high-water mark.
var anchorTables = sync.Pool{New: func() any { return make(map[anchorKey]ui.Box, 8) }}

func (s *scope) releaseAnchors() {
	anchors := s.anchors
	s.anchors = nil
	if anchors != nil && len(anchors) <= 64 {
		clear(anchors)
		anchorTables.Put(anchors)
	}
}

// recordAnchor remembers the Box of a keyed element at the current depth.
func (s *scope) recordAnchor(key uint32, box ui.Box) {
	if s.anchors == nil {
		s.anchors = anchorTables.Get().(map[anchorKey]ui.Box)
	}
	s.anchors[anchorKey{depth: uint32(s.depth), key: key}] = box
}

func (s *scope) anchor(key uint32) (ui.Box, bool) {
	if s.anchors == nil {
		return ui.Box{}, false
	}
	box, ok := s.anchors[anchorKey{depth: uint32(s.depth), key: key}]
	return box, ok
}

func (s *scope) beginElement() int32 {
	if s.menu != nil || s.pendingTable != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.elements++
	if s.elements > maxElementsPerFrame {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	return statusOK
}

// setKey names the next declared element. A top-level element is named under
// the slot's stable mount key, so two instances of the same plugin never share
// a key and a slot keeps its identity across paints. A nested element is named
// among its parent's children, where the key is already unique, so the numeric
// key goes straight to ui.KeyInt without building a string per declaration.
func (s *scope) setKey(key uint32) {
	s.lastKey = key
	s.lastStringKey = ""
	if s.hasPendingKey {
		name := s.pendingKey
		s.dropKey()
		s.lastStringKey = name
		if s.depth == 0 {
			name = s.inst.mountKey + ":" + name
		}
		ui.Key(name)
		return
	}
	if s.depth == 0 {
		ui.Key(s.inst.mountKey + ":" + strconv.FormatUint(uint64(key), 10))
		return
	}
	ui.KeyInt(int(key))
}

var smallKeyLabels = [...]string{"n:0", "n:1", "n:2", "n:3", "n:4", "n:5", "n:6", "n:7", "n:8", "n:9"}
var smallRowLabels = [...]string{"r:0", "r:1", "r:2", "r:3", "r:4", "r:5", "r:6", "r:7", "r:8", "r:9"}

func rowPathLabel(key uint32) string {
	if key < uint32(len(smallRowLabels)) {
		return smallRowLabels[key]
	}
	var buf [12]byte
	copy(buf[:], "r:")
	return string(strconv.AppendUint(buf[:2], uint64(key), 10))
}

// elementKeyLabel is the key of the next element as a path component: the
// pending VIVA_OP_KEY string when one is set, otherwise the numeric key. It
// must be read before setKey consumes the pending key.
func (s *scope) elementKeyLabel(key uint32) string {
	return elementKeyLabelValue(key, s.pendingKey, s.hasPendingKey)
}

func elementKeyLabelValue(key uint32, pendingKey string, hasPendingKey bool) string {
	if hasPendingKey {
		// Byte length makes string keys self-delimiting even when they contain
		// path separators or labels used by numeric, row and overlay scopes.
		return "k:" + strconv.Itoa(len(pendingKey)) + ":" + pendingKey
	}
	// Small sibling indices recur in every list row.
	if key < uint32(len(smallKeyLabels)) {
		return smallKeyLabels[key]
	}
	var buf [12]byte
	copy(buf[:], "n:")
	return string(strconv.AppendUint(buf[:2], uint64(key), 10))
}

// formKey names one form control's host-owned state within the slot: the
// enclosing container keys plus the control's own key.
func (s *scope) formKey(key uint32) string {
	if len(s.path) == 0 {
		return s.elementKeyLabel(key)
	}
	out := ""
	for _, part := range s.path {
		out += part + "/"
	}
	return out + s.elementKeyLabel(key)
}

// setIdentityKey names the next declared element under a string unique to the
// slot: used for the options of a RadioGroup, which are not capi controls.
func (s *scope) setIdentityKey(name string) {
	s.dropKey()
	ui.Key(s.inst.mountKey + ":" + name)
}

func (s *scope) pushPath(part string) { s.path = append(s.path, part) }

func (s *scope) popPath() {
	if len(s.path) > 0 {
		s.path = s.path[:len(s.path)-1]
	}
}

// noteTarget remembers the Box and enclosing path of an element named by an
// explicit string key in this draw, so a pending VIVA_OP_SCROLL_TO_KEY can
// find it while the paint still has valid Boxes. The map is cleared at the
// next draw.
func (s *scope) noteTarget(box ui.Box) {
	if s.lastStringKey == "" {
		return
	}
	name := s.lastStringKey
	s.lastStringKey = ""
	s.recordTarget(name, box)
}

// recordTarget stores a target under a key captured before a nested callback
// could overwrite lastStringKey (a List declares its rows inside its call).
func (s *scope) recordTarget(name string, box ui.Box) {
	if name == "" {
		return
	}
	if s.inst.drawTargets == nil {
		s.inst.drawTargets = make(map[string][]drawTarget, 8)
	}
	path := append([]uint32(nil), s.keyPath...)
	s.inst.drawTargets[name] = append(s.inst.drawTargets[name], drawTarget{box: box, path: path})
}

// takeStringKey consumes the explicit string key just applied by setKey.
func (s *scope) takeStringKey() string {
	name := s.lastStringKey
	s.lastStringKey = ""
	return name
}

// targetPath is the numeric path of the element with key below the current
// scope, matching the prefix recordTarget stores for targets inside it.
func (s *scope) targetPath(key uint32) []uint32 {
	path := make([]uint32, 0, len(s.keyPath)+1)
	path = append(path, s.keyPath...)
	return append(path, key)
}

func pathHasPrefix(path, prefix []uint32) bool {
	if len(path) < len(prefix) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}

// dropElementInputs consumes a pending key and focus when an element call is
// rejected before it becomes an element, so they cannot leak to a sibling.
func (s *scope) dropElementInputs() {
	s.dropKey()
	s.pendingFocus = focusValues{}
	s.hasFocus = false
}

// scrollElementID is the host-owned identity of a Scroll area declared in this
// scope with key. It depends only on the slot's stable mount key and the numeric
// element keys on the path, so it is stable across paints, Memo copies and
// disable/enable.
func (s *scope) scrollElementID(key uint32) string {
	var buf [128]byte
	return string(s.appendElementID(buf[:0], "/scroll", key))
}

func (s *scope) appendElementID(dst []byte, kind string, key uint32) []byte {
	dst = append(dst, s.inst.mountKey...)
	dst = append(dst, kind...)
	for _, k := range s.keyPath {
		dst = strconv.AppendUint(append(dst, '/'), uint64(k), 10)
	}
	return strconv.AppendUint(append(dst, '/'), uint64(key), 10)
}

// relativeScrollKey names a Scroll area by the numeric element keys on the path
// from the slot root, so nested areas with the same local key never collide in
// the current scope's scroll declarations.
func (s *scope) relativeScrollKey(key uint32) string {
	var b strings.Builder
	for _, k := range s.keyPath {
		b.WriteString(strconv.FormatUint(uint64(k), 10))
		b.WriteByte('/')
	}
	b.WriteString(strconv.FormatUint(uint64(key), 10))
	return b.String()
}

// callChildren runs a plugin's children callback inside the container being
// declared. It never lets a failure escape: the container's Children callback
// returns normally, so the host's parent scope is restored whatever the plugin
// did.
func (s *scope) callChildren(children, user uintptr) (childStatus int32) {
	if children == 0 {
		return statusOK
	}
	if s.depth >= maxDepth {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	if !s.inst.enter() {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	s.depth++
	s.keyPath = append(s.keyPath, s.lastKey)
	defer func() { s.keyPath = s.keyPath[:len(s.keyPath)-1] }()
	if d := int64(s.depth); d > stats.maxDepth.Load() {
		stats.maxDepth.Store(d)
	}
	stats.childCallbacks.Add(1)
	func() {
		defer guard(&childStatus, "children")
		childStatus = callChildren(children, s.ctx, user)
	}()
	dangling := s.rejectPendingTable()
	if s.rejectPendingLayout() {
		dangling = true
	}
	if s.rejectPendingStyle() {
		dangling = true
	}
	if s.rejectPendingKey() {
		dangling = true
	}
	if s.rejectPendingFocus() {
		dangling = true
	}
	if s.rejectPendingTooltip() {
		dangling = true
	}
	if s.rejectPendingDraw() {
		dangling = true
	}
	if dangling && childStatus == statusOK {
		childStatus = statusInvalidArg
	}
	s.depth--
	s.inst.leave()
	return childStatus
}

// callMenuBody runs a menu rows callback with the menu being declared active.
// Unlike a container children callback, element declarations are refused while
// it runs; only VIVA_OP_MENU_ROW is allowed.
func (s *scope) callMenuBody(items, user uintptr, menu *ui.MenuItems) (childStatus int32) {
	if items == 0 {
		return statusOK
	}
	if s.depth >= maxDepth {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	if !s.inst.enter() {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	s.depth++
	if d := int64(s.depth); d > stats.maxDepth.Load() {
		stats.maxDepth.Store(d)
	}
	stats.childCallbacks.Add(1)
	saved := s.menu
	s.menu = menu
	func() {
		defer guard(&childStatus, "menu")
		childStatus = callChildren(items, s.ctx, user)
	}()
	s.menu = saved
	dangling := s.rejectPendingLayout()
	if s.rejectPendingStyle() {
		dangling = true
	}
	if s.rejectPendingKey() {
		dangling = true
	}
	if s.rejectPendingFocus() {
		dangling = true
	}
	if s.rejectPendingTooltip() {
		dangling = true
	}
	if s.rejectPendingDraw() {
		dangling = true
	}
	if dangling && childStatus == statusOK {
		childStatus = statusInvalidArg
	}
	s.depth--
	s.inst.leave()
	return childStatus
}

// A backend chooses a single identity source at init, before any scopes exist.
// Each call must query the current thread, never reuse a previous caller.
var appThreadID = app.ThreadID
