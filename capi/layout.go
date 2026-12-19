//go:build darwin || linux || windows

package capi

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/ui"
)

// layoutValues is one validated VivaLayoutArgs copied into host memory. A set
// mask bit means the matching field was supplied by the plugin; an unset bit
// leaves the element's default untouched, which is what keeps an explicit zero
// different from an absent field.
type layoutValues struct {
	mask      uint32
	width     float32
	height    float32
	minWidth  float32
	maxWidth  float32
	minH      float32
	maxH      float32
	basis     float32
	grow      float32
	shrink    float32
	gap       float32
	padTop    float32
	padRight  float32
	padBottom float32
	padLeft   float32
	items     base.Align
	justify   base.Align
	self      base.Align
	clip      bool
}

const (
	maxLayoutExtent = 1000000
	maxLayoutGrow   = 1000
	maxLayoutSpace  = 10000
)

// apiLayout validates a grouped VivaLayoutArgs and records it for the next
// element declared in the current scope. All layout properties cross the
// boundary in one call, and the element's declaration consumes the group.
func apiLayout(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	layout, code := readLayoutArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if layout.mask == 0 {
		return statusOK
	}
	if s.hasPendingLayout {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.pendingLayout = layout
	s.hasPendingLayout = true
	stats.layout.Add(1)
	return statusOK
}

// layoutScope is the borrowed context a VivaLayoutCallback receives. It lives
// for exactly one callback invocation: it is registered before the call and
// retired when the call returns, so an op quoting it afterwards is stale.
// The Go base.LayoutContext pointer it wraps is itself only valid for the
// duration of that callback.
type layoutScope struct {
	id        uint32
	gen       uint32
	ctx       uint64
	inst      *Instance
	thread    int64
	lifecycle uint64

	active atomic.Bool

	// UI thread only, while active.
	lctx  *base.LayoutContext
	phase uint32
	ops   int
}

const maxLayoutOpsPerCallback = 4096

var layoutContexts struct {
	mu   sync.RWMutex
	byID map[uint32]*layoutScope
}

func registerLayoutScope(l *layoutScope) uint64 {
	l.id, l.gen, l.ctx = nextContextID()
	l.active.Store(true)
	layoutContexts.mu.Lock()
	if layoutContexts.byID == nil {
		layoutContexts.byID = make(map[uint32]*layoutScope, 4)
	}
	layoutContexts.byID[l.id] = l
	layoutContexts.mu.Unlock()
	return l.ctx
}

func unregisterLayoutScope(l *layoutScope) {
	if l == nil {
		return
	}
	layoutContexts.mu.Lock()
	l.active.Store(false)
	l.lctx = nil
	delete(layoutContexts.byID, l.id)
	layoutContexts.mu.Unlock()
}

// layoutContextLive reports whether ctx names a live layout callback context.
func layoutContextLive(ctx uint64) bool {
	id, gen := uint32(ctx), uint32(ctx>>32)
	layoutContexts.mu.RLock()
	l := layoutContexts.byID[id]
	live := l != nil && l.gen == gen && l.active.Load()
	layoutContexts.mu.RUnlock()
	return live
}

// Only the synchronous callback's owning thread may take a pointer past
// RUnlock. Reject foreign readers before unregister can recycle the scope.
func lookupLayoutScope(ctx uint64, callerThread int64) (*layoutScope, int32) {
	id, gen := uint32(ctx), uint32(ctx>>32)
	layoutContexts.mu.RLock()
	l := layoutContexts.byID[id]
	if l != nil && l.gen == gen && l.active.Load() {
		if l.thread != 0 && callerThread != l.thread {
			layoutContexts.mu.RUnlock()
			stats.rejectedWrongThread.Add(1)
			return nil, statusWrongThread
		}
		layoutContexts.mu.RUnlock()
		return l, statusOK
	}
	layoutContexts.mu.RUnlock()
	if scopeContextLive(ctx) || paintContextLive(ctx) {
		stats.rejectedWrongPhase.Add(1)
		return nil, statusWrongPhase
	}
	return nil, statusStaleCtx
}

func (l *layoutScope) check() int32 {
	if !l.active.Load() {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if !l.inst.isActive() || l.inst.lifecycleGen.Load() != l.lifecycle {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	return statusOK
}

// lookupLayoutCall resolves and checks a layout context and charges one
// layout operation against the per-callback budget.
func lookupLayoutCall(ctx uint64, callerThread int64) (*layoutScope, int32) {
	l, code := lookupLayoutScope(ctx, callerThread)
	if code != statusOK {
		return nil, code
	}
	if code = l.check(); code != statusOK {
		return nil, code
	}
	if l.ops >= maxLayoutOpsPerCallback {
		stats.rejectedLimit.Add(1)
		return nil, statusLimit
	}
	l.ops++
	if l.lctx == nil {
		stats.rejectedStale.Add(1)
		return nil, statusStaleCtx
	}
	return l, statusOK
}

func rejectLayoutInvalid(code int32) int32 {
	if code == statusLimit {
		stats.rejectedLimit.Add(1)
	} else {
		stats.rejectedInvalid.Add(1)
	}
	return code
}

// layoutNode is the plugin-provided layout callback retained for the lifetime
// of one declared CustomLayout element.
type layoutNode struct {
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// pluginLayout adapts a VivaLayoutCallback to base.Layout. The page keeps one
// per declared CustomLayout element; each of the four interface methods runs
// one layout phase with a fresh borrowed layout context. A stale generation or
// an inactive slot is never called and measures as zero / places nothing.
type pluginLayout struct {
	inst *Instance
	node layoutNode
}

// The adapter holds no element state. Adjacent virtual rows often share
// the same callback and user pointer. Never mutate an adapter: an older
// element may retain it even after the single-entry cache is replaced.
func (i *Instance) layoutAdapter(node layoutNode) *pluginLayout {
	if last := i.lastLayout.Load(); last != nil && last.node == node {
		return last
	}
	adapter := &pluginLayout{inst: i, node: node}
	i.lastLayout.Store(adapter)
	return adapter
}

func (l *pluginLayout) MeasureWidth(ctx *base.LayoutContext) float32 {
	return l.invoke(layoutPhaseMeasureWidth, ctx, base.Rect{})
}

func (l *pluginLayout) PlaceWidth(ctx *base.LayoutContext, bounds base.Rect) {
	l.invoke(layoutPhasePlaceWidth, ctx, bounds)
}

func (l *pluginLayout) MeasureHeight(ctx *base.LayoutContext) float32 {
	return l.invoke(layoutPhaseMeasureHeight, ctx, base.Rect{})
}

func (l *pluginLayout) PlaceHeight(ctx *base.LayoutContext, bounds base.Rect) {
	l.invoke(layoutPhasePlaceHeight, ctx, bounds)
}

// Keep the pointer-free ABI buffer in a separate allocation from Go state.
// Nested callbacks each borrow their own scratch until return and unpin.
type layoutScratch struct {
	scope layoutScope
	info  *layoutInfoC
}

var layoutScratchPool = sync.Pool{New: func() any {
	return &layoutScratch{info: new(layoutInfoC)}
}}

func (scratch *layoutScratch) release() {
	ls := &scratch.scope
	unregisterLayoutScope(ls)
	if ls.thread <= 0 { // Cannot establish exclusive thread ownership.
		return
	}
	ls.inst = nil
	ls.ops = 0
	*scratch.info = layoutInfoC{}
	layoutScratchPool.Put(scratch)
}

func (l *pluginLayout) invoke(phase uint32, ctx *base.LayoutContext, bounds base.Rect) float32 {
	if l.inst == nil || l.node.callback == 0 || ctx == nil {
		return 0
	}
	node := l.node
	inst := l.inst
	if !inst.isActive() || inst.lifecycleGen.Load() != node.generation || inst.owner != node.owner {
		stats.layoutRejected.Add(1)
		return 0
	}
	if !inst.enter() {
		stats.layoutRejected.Add(1)
		return 0
	}
	defer inst.leave()
	if !inst.isActive() || inst.lifecycleGen.Load() != node.generation || inst.owner != node.owner {
		stats.layoutRejected.Add(1)
		return 0
	}
	scratch := layoutScratchPool.Get().(*layoutScratch)
	ls := &scratch.scope
	ls.inst, ls.thread, ls.lifecycle = inst, appThreadID(), node.generation
	ls.lctx, ls.phase = ctx, phase
	cctx := registerLayoutScope(ls)
	defer scratch.release()
	info := scratch.info
	info.Size = abiSizeVivaLayoutInfo
	info.Phase = phase
	info.ChildCount = uint32(ctx.Count())
	if phase == layoutPhasePlaceWidth || phase == layoutPhasePlaceHeight {
		info.X = bounds.X
		info.Y = bounds.Y
		info.Width = bounds.Width
		info.Height = bounds.Height
	}
	info.ContentWidth = ctx.ContentWidth()
	var pins runtime.Pinner
	pins.Pin(info)
	defer pins.Unpin()
	stats.layoutCallbacks.Add(1)
	status := callLayout(node.callback, cctx, node.owner, node.generation, info, node.user)
	runtime.KeepAlive(info)
	if status != statusOK {
		stats.layoutCallbackErrors.Add(1)
		return 0
	}
	if phase == layoutPhaseMeasureWidth || phase == layoutPhaseMeasureHeight {
		v := info.Result
		if !finite(v) {
			stats.layoutCallbackErrors.Add(1)
			return 0
		}
		if v < 0 {
			v = 0
		}
		if v > maxLayoutExtent {
			v = maxLayoutExtent
		}
		return v
	}
	return 0
}

type customLayoutArgs struct {
	key          uint32
	children     uintptr
	childrenUser uintptr
	onLayout     uintptr
	layoutUser   uintptr
	owner        uint64
	generation   uint64
}

func readCustomLayoutArgs(ptr unsafe.Pointer) (customLayoutArgs, int32) {
	var a customLayoutArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaCustomLayoutArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsKey))
	a.children = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsChildren))
	a.childrenUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsChildrenUser))
	a.onLayout = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsOnLayout))
	a.layoutUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsLayoutUser))
	a.owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsOwner))
	a.generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaCustomLayoutArgsGeneration))
	if a.onLayout == 0 {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiCustomLayout declares a CustomLayout container backed by a plugin layout
// callback. The callback and its user pointer are retained for the element's
// lifetime; a stale owner or generation is rejected before anything is kept.
func apiCustomLayout(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	args, code := readCustomLayoutArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return code
	}
	if args.owner != s.inst.owner || args.generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		s.dropElementInputs()
		return statusStaleCtx
	}
	pathPart := s.elementKeyLabel(args.key)
	s.setKey(args.key)
	stats.customLayout.Add(1)
	impl := s.inst.layoutAdapter(layoutNode{
		callback:   args.onLayout,
		user:       args.layoutUser,
		owner:      args.owner,
		generation: args.generation,
	})
	box := ui.CustomLayout(impl)
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	if box, code = s.applyFocus(box, args.key); code != statusOK {
		return code
	}
	box = s.applyDraw(box, draw, hasDraw)
	if args.children == 0 {
		return statusOK
	}
	var childStatus int32 = statusOK
	s.pushPath(pathPart)
	box.Children(func() {
		childStatus = s.callChildren(args.children, args.childrenUser)
	})
	s.popPath()
	return childStatus
}

func readLayoutQueryArgs(ptr unsafe.Pointer) int32 {
	if ptr == nil {
		return statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaLayoutQueryArgs || size > maxArgsSize {
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaLayoutQueryArgsReserved)) != 0 {
		return statusInvalidArg
	}
	return statusOK
}

func readLayoutChildArgs(ptr unsafe.Pointer) (uint32, int32) {
	if ptr == nil {
		return 0, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaLayoutChildArgs || size > maxArgsSize {
		return 0, statusInvalidArg
	}
	return *(*uint32)(unsafe.Add(ptr, abiOffsetVivaLayoutChildArgsIndex)), statusOK
}

func readLayoutSetArgs(ptr unsafe.Pointer) (uint32, float32, int32) {
	if ptr == nil {
		return 0, 0, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaLayoutSetArgs || size > maxArgsSize {
		return 0, 0, statusInvalidArg
	}
	index := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaLayoutSetArgsIndex))
	value := math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaLayoutSetArgsValue)))
	if !finiteInRange(value, -maxLayoutExtent, maxLayoutExtent) {
		return 0, 0, statusInvalidArg
	}
	return index, value, statusOK
}

// apiLayoutCount writes the number of in-flow children of the custom layout
// container.
func apiLayoutCount(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	l, code := lookupLayoutCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || readLayoutQueryArgs(argsPtr) != statusOK {
		return rejectLayoutInvalid(statusInvalidArg)
	}
	*(*uint32)(out) = uint32(l.lctx.Count())
	stats.layoutQueries.Add(1)
	return statusOK
}

// apiLayoutContentWidth writes the content width the container was given.
func apiLayoutContentWidth(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	l, code := lookupLayoutCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || readLayoutQueryArgs(argsPtr) != statusOK {
		return rejectLayoutInvalid(statusInvalidArg)
	}
	*(*float32)(out) = l.lctx.ContentWidth()
	stats.layoutQueries.Add(1)
	return statusOK
}

// layoutChildFloat runs one child query op: the index must be in range so the
// Go LayoutContext never panics on a plugin argument.
func layoutChildFloat(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64,
	get func(*base.LayoutContext, int) float32) int32 {
	l, code := lookupLayoutCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil {
		return rejectLayoutInvalid(statusInvalidArg)
	}
	index, code := readLayoutChildArgs(argsPtr)
	if code != statusOK {
		return rejectLayoutInvalid(code)
	}
	if uint64(index) >= uint64(l.lctx.Count()) {
		return rejectLayoutInvalid(statusInvalidArg)
	}
	*(*float32)(out) = get(l.lctx, int(index))
	stats.layoutQueries.Add(1)
	return statusOK
}

// apiLayoutWidth writes the preferred width of child index.
func apiLayoutWidth(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return layoutChildFloat(ctx, argsPtr, out, callerThread,
		func(c *base.LayoutContext, i int) float32 { return c.Width(i) })
}

// apiLayoutHeight writes the preferred height of child index.
func apiLayoutHeight(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return layoutChildFloat(ctx, argsPtr, out, callerThread,
		func(c *base.LayoutContext, i int) float32 { return c.Height(i) })
}

// layoutSet applies one placement write in the phases Go allows for it.
func layoutSet(ctx uint64, argsPtr unsafe.Pointer, callerThread int64, allowed func(uint32) bool,
	set func(*base.LayoutContext, int, float32)) int32 {
	l, code := lookupLayoutCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !allowed(l.phase) {
		stats.rejectedWrongPhase.Add(1)
		return statusWrongPhase
	}
	index, value, code := readLayoutSetArgs(argsPtr)
	if code != statusOK {
		return rejectLayoutInvalid(code)
	}
	if uint64(index) >= uint64(l.lctx.Count()) {
		return rejectLayoutInvalid(statusInvalidArg)
	}
	set(l.lctx, int(index), value)
	stats.layoutSets.Add(1)
	return statusOK
}

func layoutPhasePlaceWidthOnly(phase uint32) bool { return phase == layoutPhasePlaceWidth }

func layoutPhasePlaceHeightOnly(phase uint32) bool { return phase == layoutPhasePlaceHeight }

func layoutPhaseWidthOrHeight(phase uint32) bool {
	return phase == layoutPhasePlaceWidth || phase == layoutPhasePlaceHeight
}

// apiLayoutSetWidth gives child index its width during PlaceWidth.
func apiLayoutSetWidth(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return layoutSet(ctx, argsPtr, callerThread, layoutPhasePlaceWidthOnly,
		func(c *base.LayoutContext, i int, v float32) { c.SetWidth(i, v) })
}

// apiLayoutSetX places the left edge of child index during PlaceWidth or
// PlaceHeight.
func apiLayoutSetX(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return layoutSet(ctx, argsPtr, callerThread, layoutPhaseWidthOrHeight,
		func(c *base.LayoutContext, i int, v float32) { c.SetX(i, v) })
}

// apiLayoutSetHeight gives child index its height during PlaceHeight.
func apiLayoutSetHeight(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return layoutSet(ctx, argsPtr, callerThread, layoutPhasePlaceHeightOnly,
		func(c *base.LayoutContext, i int, v float32) { c.SetHeight(i, v) })
}

// apiLayoutSetY places the top edge of child index during PlaceHeight.
func apiLayoutSetY(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return layoutSet(ctx, argsPtr, callerThread, layoutPhasePlaceHeightOnly,
		func(c *base.LayoutContext, i int, v float32) { c.SetY(i, v) })
}

// readLayoutArgs validates the struct size, the mask and every field the mask
// names. Fields the mask leaves clear are never read, so a plugin may leave
// them uninitialised.
func readLayoutArgs(ptr unsafe.Pointer) (layoutValues, int32) {
	var l layoutValues
	if ptr == nil {
		return l, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaLayoutArgs || size > maxArgsSize {
		return l, statusInvalidArg
	}
	mask := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaLayoutArgsMask))
	if mask&^layoutMaskAll != 0 {
		return l, statusInvalidArg
	}
	l.mask = mask
	floatField := func(offset uint32) float32 {
		return math.Float32frombits(*(*uint32)(unsafe.Add(ptr, offset)))
	}
	uintField := func(offset uint32) uint32 {
		return *(*uint32)(unsafe.Add(ptr, offset))
	}
	checkExtent := func(bit uint32, offset uint32) (float32, bool) {
		if mask&bit == 0 {
			return 0, true
		}
		v := floatField(offset)
		if !finiteInRange(v, 0, maxLayoutExtent) {
			return 0, false
		}
		return v, true
	}
	checkSpace := func(bit uint32, offset uint32) (float32, bool) {
		if mask&bit == 0 {
			return 0, true
		}
		v := floatField(offset)
		if !finiteInRange(v, 0, maxLayoutSpace) {
			return 0, false
		}
		return v, true
	}
	checkGrow := func(bit uint32, offset uint32) (float32, bool) {
		if mask&bit == 0 {
			return 0, true
		}
		v := floatField(offset)
		if !finiteInRange(v, 0, maxLayoutGrow) {
			return 0, false
		}
		return v, true
	}
	var ok bool
	if l.width, ok = checkExtent(layoutMaskWidth, abiOffsetVivaLayoutArgsWidth); !ok {
		return l, statusInvalidArg
	}
	if l.height, ok = checkExtent(layoutMaskHeight, abiOffsetVivaLayoutArgsHeight); !ok {
		return l, statusInvalidArg
	}
	if l.minWidth, ok = checkExtent(layoutMaskMinWidth, abiOffsetVivaLayoutArgsMinWidth); !ok {
		return l, statusInvalidArg
	}
	if l.maxWidth, ok = checkExtent(layoutMaskMaxWidth, abiOffsetVivaLayoutArgsMaxWidth); !ok {
		return l, statusInvalidArg
	}
	if l.minH, ok = checkExtent(layoutMaskMinHeight, abiOffsetVivaLayoutArgsMinHeight); !ok {
		return l, statusInvalidArg
	}
	if l.maxH, ok = checkExtent(layoutMaskMaxHeight, abiOffsetVivaLayoutArgsMaxHeight); !ok {
		return l, statusInvalidArg
	}
	if l.basis, ok = checkExtent(layoutMaskBasis, abiOffsetVivaLayoutArgsBasis); !ok {
		return l, statusInvalidArg
	}
	if l.grow, ok = checkGrow(layoutMaskGrow, abiOffsetVivaLayoutArgsGrow); !ok {
		return l, statusInvalidArg
	}
	if l.shrink, ok = checkGrow(layoutMaskShrink, abiOffsetVivaLayoutArgsShrink); !ok {
		return l, statusInvalidArg
	}
	if l.gap, ok = checkSpace(layoutMaskGap, abiOffsetVivaLayoutArgsGap); !ok {
		return l, statusInvalidArg
	}
	if l.padTop, ok = checkSpace(layoutMaskPadTop, abiOffsetVivaLayoutArgsPadTop); !ok {
		return l, statusInvalidArg
	}
	if l.padRight, ok = checkSpace(layoutMaskPadRight, abiOffsetVivaLayoutArgsPadRight); !ok {
		return l, statusInvalidArg
	}
	if l.padBottom, ok = checkSpace(layoutMaskPadBottom, abiOffsetVivaLayoutArgsPadBottom); !ok {
		return l, statusInvalidArg
	}
	if l.padLeft, ok = checkSpace(layoutMaskPadLeft, abiOffsetVivaLayoutArgsPadLeft); !ok {
		return l, statusInvalidArg
	}
	if mask&layoutMaskItems != 0 {
		v := uintField(abiOffsetVivaLayoutArgsItems)
		if v > uint32(base.Stretch) {
			return l, statusInvalidArg
		}
		l.items = base.Align(v)
	}
	if mask&layoutMaskJustify != 0 {
		v := uintField(abiOffsetVivaLayoutArgsJustify)
		if v > uint32(base.Between) || base.Align(v) == base.Baseline || base.Align(v) == base.Stretch {
			return l, statusInvalidArg
		}
		l.justify = base.Align(v)
	}
	if mask&layoutMaskSelf != 0 {
		v := uintField(abiOffsetVivaLayoutArgsSelf)
		if v > uint32(base.Stretch) || base.Align(v) == base.Baseline {
			return l, statusInvalidArg
		}
		l.self = base.Align(v)
	}
	if mask&layoutMaskClip != 0 {
		v := uintField(abiOffsetVivaLayoutArgsClip)
		if v > 1 {
			return l, statusInvalidArg
		}
		l.clip = v == 1
	}
	return l, statusOK
}

// applyLayout applies the masked fields to one element. Only the methods the
// mask names are called, so an explicit zero reaches Viva as a set value while
// an absent field keeps the element's default.
func applyLayout(box ui.Box, l layoutValues) ui.Box {
	if l.mask&layoutMaskWidth != 0 {
		box = box.Width(l.width)
	}
	if l.mask&layoutMaskHeight != 0 {
		box = box.Height(l.height)
	}
	if l.mask&layoutMaskMinWidth != 0 {
		box = box.MinWidth(l.minWidth)
	}
	if l.mask&layoutMaskMaxWidth != 0 {
		box = box.MaxWidth(l.maxWidth)
	}
	if l.mask&layoutMaskMinHeight != 0 {
		box = box.MinHeight(l.minH)
	}
	if l.mask&layoutMaskMaxHeight != 0 {
		box = box.MaxHeight(l.maxH)
	}
	if l.mask&layoutMaskBasis != 0 {
		box = box.Basis(l.basis)
	}
	if l.mask&layoutMaskGrow != 0 {
		box = box.Grow(l.grow)
	}
	if l.mask&layoutMaskShrink != 0 {
		box = box.Shrink(l.shrink)
	}
	if l.mask&layoutMaskGap != 0 {
		box = box.Gap(l.gap)
	}
	if l.mask&layoutMaskPadTop != 0 {
		box = box.PadTop(l.padTop)
	}
	if l.mask&layoutMaskPadRight != 0 {
		box = box.PadRight(l.padRight)
	}
	if l.mask&layoutMaskPadBottom != 0 {
		box = box.PadBottom(l.padBottom)
	}
	if l.mask&layoutMaskPadLeft != 0 {
		box = box.PadLeft(l.padLeft)
	}
	if l.mask&layoutMaskItems != 0 {
		box = box.Items(l.items)
	}
	if l.mask&layoutMaskJustify != 0 {
		box = box.Justify(l.justify)
	}
	if l.mask&layoutMaskSelf != 0 {
		box = box.Self(l.self)
	}
	if l.mask&layoutMaskClip != 0 && l.clip {
		box = box.Clip()
	}
	return box
}
