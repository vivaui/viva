//go:build darwin || linux || windows

package capi

import (
	"math"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

const (
	scrollDirectionVertical = uint32(0)
	scrollDirectionSideways = uint32(1)
	maxScrollOffset         = 1000000000
)

// scrollEntry is the host's bookkeeping for one Scroll area identity. It
// outlives a single draw, a gap in the declaration, and a disable/enable, so
// the view can restore where the user left the area. The offsets are written
// after each paint from the host's own ScrollState, never from plugin memory.
type scrollEntry struct {
	offset        float32
	offsetX       float32
	content       float32
	viewport      float32
	contentWidth  float32
	viewportWidth float32
	observed      uint32
	hasSaved      bool
	declaredDraw  uint64
	lifecycle     uint64
}

// scrollHandle is one Scroll area declared in this draw. It is reachable from
// the scope only while that draw runs; reveal and state point into the host's
// current paint and are never kept by a plugin.
type scrollHandle struct {
	entry    *scrollEntry
	state    *ui.ScrollState
	sideways bool
	reveal   *scrollReveal
}

type scrollReveal struct {
	key string
	set bool
}

type scrollValues struct {
	key       uint32
	flags     uint32
	direction uint32
	grow      float32
	gap       float32
	offset    float32
	offsetX   float32
	children  uintptr
	user      uintptr
}

func readScrollArgs(ptr unsafe.Pointer) (scrollValues, int32) {
	var a scrollValues
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaScrollArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsFlags))
	a.direction = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsDirection))
	a.grow = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsGrow)))
	a.gap = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsGap)))
	a.offset = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsOffset)))
	a.offsetX = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaScrollArgsOffsetX)))
	a.children = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaScrollArgsChildren))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaScrollArgsUser))
	if a.flags&^scrollFlagsAll != 0 || a.direction > scrollDirectionSideways {
		return a, statusInvalidArg
	}
	if !finiteInRange(a.grow, 0, 1000) || !finiteInRange(a.gap, 0, 10000) {
		return a, statusInvalidArg
	}
	if a.flags&scrollFlagSetOffset != 0 && !finiteInRange(a.offset, 0, maxScrollOffset) {
		return a, statusInvalidArg
	}
	if a.flags&scrollFlagSetOffsetX != 0 {
		if a.direction != scrollDirectionSideways || !finiteInRange(a.offsetX, 0, maxScrollOffset) {
			return a, statusInvalidArg
		}
	}
	return a, statusOK
}

func validScrollStateOut(out unsafe.Pointer) bool {
	if out == nil {
		return true
	}
	size := *(*uint32)(out)
	return size >= abiSizeVivaScrollState && size <= maxArgsSize
}

func putU32(ptr unsafe.Pointer, off uintptr, v uint32) {
	*(*uint32)(unsafe.Add(ptr, off)) = v
}

func putF32(ptr unsafe.Pointer, off uintptr, v float32) {
	*(*uint32)(unsafe.Add(ptr, off)) = math.Float32bits(v)
}

func writeScrollState(out unsafe.Pointer, e *scrollEntry, restored bool) {
	if out == nil {
		return
	}
	flags := e.observed
	if restored {
		flags |= scrollStateRestored
	}
	putU32(out, abiOffsetVivaScrollStateFlags, flags)
	putF32(out, abiOffsetVivaScrollStateOffset, e.offset)
	putF32(out, abiOffsetVivaScrollStateOffsetX, e.offsetX)
	putF32(out, abiOffsetVivaScrollStateContent, e.content)
	putF32(out, abiOffsetVivaScrollStateViewport, e.viewport)
	putF32(out, abiOffsetVivaScrollStateContentWidth, e.contentWidth)
	putF32(out, abiOffsetVivaScrollStateViewportWidth, e.viewportWidth)
}

// apiScroll declares a Scroll area. Its children callback and user are
// borrowed for the call only. The host keeps the offset under the area's
// stable element identity, reapplies it after a gap, disable or enable, and
// writes the observed state to out when out is non-NULL and the declaration
// succeeds.
func apiScroll(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	a, code := readScrollArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return code
	}
	if !validScrollStateOut(out) {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}
	rel := s.relativeScrollKey(a.key)
	if s.scrolls != nil && s.scrolls[rel] != nil {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}

	pathPart := s.elementKeyLabel(a.key)
	s.setKey(a.key)
	scrollPath := s.targetPath(a.key)
	stats.scroll.Add(1)
	id := s.scrollElementID(a.key)
	i := s.inst
	if i.scrolls == nil {
		i.scrolls = make(map[string]*scrollEntry, 8)
	}
	entry := i.scrolls[id]
	if entry == nil {
		entry = &scrollEntry{}
		i.scrolls[id] = entry
	}
	restore := entry.hasSaved && (entry.declaredDraw != i.drawSeq-1 || entry.lifecycle != s.lifecycle)
	entry.declaredDraw = i.drawSeq
	entry.lifecycle = s.lifecycle

	sideways := a.direction == scrollDirectionSideways
	box := ui.Scroll().Grow(a.grow).Gap(a.gap)
	if sideways {
		box = box.Sideways()
	}
	if a.flags&scrollFlagScrollbars != 0 {
		box = box.Scrollbars()
	}
	if a.flags&scrollFlagAlwaysScrollbars != 0 {
		box = box.AlwaysScrollbars()
	}
	if a.flags&scrollFlagFollow != 0 {
		box = box.Follow(true)
	}
	s.noteTarget(box)
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)

	if box, code = s.applyFocus(box, a.key); code != statusOK {
		return code
	}

	scroll := box.ScrollState()
	restored := false
	if a.flags&scrollFlagSetOffset != 0 {
		scroll.ScrollTo(a.offset)
	} else if restore {
		scroll.ScrollTo(entry.offset)
		restored = true
	}
	if sideways {
		if a.flags&scrollFlagSetOffsetX != 0 {
			scroll.ScrollToX(a.offsetX)
		} else if restore {
			scroll.ScrollToX(entry.offsetX)
			restored = true
		}
	}
	if restored {
		stats.scrollRestores.Add(1)
	}

	reveal := &scrollReveal{}
	handle := &scrollHandle{entry: entry, state: scroll, sideways: sideways, reveal: reveal}
	if s.scrolls == nil {
		s.scrolls = make(map[string]*scrollHandle, 4)
	}
	s.scrolls[rel] = handle
	lifecycle := s.lifecycle
	box = box.DrawOver(func(dc *ui.DrawContext) {
		i.finishScrollPaint(dc, entry, scroll, sideways, reveal, lifecycle, scrollPath)
	})

	var childStatus int32 = statusOK
	if a.children != 0 {
		s.pushPath(pathPart)
		box.Children(func() {
			childStatus = s.callChildren(a.children, a.user)
		})
		s.popPath()
	}
	if childStatus != statusOK {
		return childStatus
	}
	if out != nil {
		writeScrollState(out, entry, restored)
	}
	return statusOK
}

// finishScrollPaint runs during the paint of the Scroll area, after layout.
// It resolves a pending scroll-to-key request against the host's Boxes for
// the same paint, requests a relayout of the same Draw when the target had to
// move, and stores the observed offset and extents for the next declaration.
// It never calls into plugin code and does nothing once the slot is inactive
// or its generation moved.
func (i *Instance) finishScrollPaint(dc *ui.DrawContext, entry *scrollEntry, scroll *ui.ScrollState, sideways bool, reveal *scrollReveal, lifecycle uint64, scrollPath []uint32) {
	if !i.isActive() || i.lifecycleGen.Load() != lifecycle {
		return
	}
	if reveal != nil && reveal.set {
		reveal.set = false
		for _, t := range i.drawTargets[reveal.key] {
			if !pathHasPrefix(t.path, scrollPath) || !t.box.Valid() {
				continue
			}
			target := t.box
			area := dc.Rect
			tr := target.Rect()
			moved := false
			if tr.Y < area.Y {
				scroll.ScrollTo(max(scroll.Offset+tr.Y-area.Y, 0))
				moved = true
			} else if tr.Y+tr.Height > area.Y+area.Height {
				scroll.ScrollTo(max(scroll.Offset+tr.Y+tr.Height-area.Y-area.Height, 0))
				moved = true
			}
			if sideways {
				if tr.X < area.X {
					scroll.ScrollToX(max(scroll.OffsetX+tr.X-area.X, 0))
					moved = true
				} else if tr.X+tr.Width > area.X+area.Width {
					scroll.ScrollToX(max(scroll.OffsetX+tr.X+tr.Width-area.X-area.Width, 0))
					moved = true
				}
			}
			if moved {
				dc.Frame.RequestRelayout()
			}
			break
		}
	}
	entry.offset = scroll.Offset
	entry.offsetX = scroll.OffsetX
	entry.content = scroll.Content
	entry.viewport = scroll.Viewport
	entry.contentWidth = scroll.ContentWidth
	entry.viewportWidth = scroll.ViewportWidth
	var flags uint32
	if scroll.AtEnd() {
		flags |= scrollStateAtEnd
	}
	if sideways && scroll.OffsetX >= scroll.MaxX()-0.5 {
		flags |= scrollStateAtEndX
	}
	if scroll.Following() {
		flags |= scrollStateFollowing
	}
	entry.observed = flags
	entry.hasSaved = true
}

// apiScrollTo sets the vertical and/or horizontal offset of a Scroll area
// declared in the current scope during this draw. It applies immediately to
// the host-owned ScrollState and is clamped by the next layout.
func apiScrollTo(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	if size < abiSizeVivaScrollToArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToArgsKey))
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToArgsFlags))
	reserved := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToArgsReserved))
	offset := math.Float32frombits(*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToArgsOffset)))
	offsetX := math.Float32frombits(*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToArgsOffsetX)))
	if flags == 0 || flags&^scrollToAll != 0 || reserved != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if flags&scrollToY != 0 && !finiteInRange(offset, 0, maxScrollOffset) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if flags&scrollToX != 0 && !finiteInRange(offsetX, 0, maxScrollOffset) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	var handle *scrollHandle
	if s.scrolls != nil {
		handle = s.scrolls[s.relativeScrollKey(key)]
	}
	if handle == nil || (flags&scrollToX != 0 && !handle.sideways) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if flags&scrollToY != 0 {
		handle.state.ScrollTo(offset)
	}
	if flags&scrollToX != 0 {
		handle.state.ScrollToX(offsetX)
	}
	stats.scrollTo.Add(1)
	return statusOK
}

// apiScrollToKey queues a reveal of the element with target_key inside the
// Scroll area with key in the current scope. The target key is copied into
// host memory; the reveal is resolved during the paint of this declaration
// from the host's own Boxes, never from a plugin pointer. out receives 1 when
// the request was accepted.
func apiScrollToKey(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil || out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaScrollToKeyArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToKeyArgsKey))
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToKeyArgsFlags))
	reserved := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaScrollToKeyArgsReserved))
	if flags != 0 || reserved != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	var handle *scrollHandle
	if s.scrolls != nil {
		handle = s.scrolls[s.relativeScrollKey(key)]
	}
	if handle == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	targetPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaScrollToKeyArgsTargetKey))
	target, code := readStr(targetPtr, s)
	if code != statusOK {
		return code
	}
	if target == "" {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle.reveal.key = target
	handle.reveal.set = true
	stats.scrollToKey.Add(1)
	*(*uint32)(out) = 1
	return statusOK
}
