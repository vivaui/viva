//go:build darwin || linux || windows

package capi

import (
	"math"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

const (
	maxListRows      = 1000000
	maxListRowHeight = 100000
)

// listEntry is the host-owned virtualized list state for one stable list
// identity. It survives declaration gaps and disable/enable just as a native
// application's ListState does: measured row heights, the row range the last
// paint showed and the scroll area's state all live on the host side, never in
// plugin memory.
type listEntry struct {
	state        ui.ListState
	offset       float32
	hasSaved     bool
	declaredDraw uint64
	lifecycle    uint64
}

type listValues struct {
	key         uint32
	flags       uint32
	rowCount    uint32
	grow        float32
	rowHeight   float32
	reserved    uint32
	rowCallback uintptr
	user        uintptr
}

func readListArgs(ptr unsafe.Pointer) (listValues, int32) {
	var a listValues
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaListArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsFlags))
	a.rowCount = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsRowCount))
	a.grow = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsGrow)))
	a.rowHeight = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsRowHeight)))
	a.reserved = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaListArgsReserved))
	a.rowCallback = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaListArgsRowCallback))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaListArgsUser))
	if a.flags != 0 || a.reserved != 0 || a.rowCallback == 0 {
		return a, statusInvalidArg
	}
	if a.rowCount > maxListRows {
		return a, statusLimit
	}
	if !finiteInRange(a.grow, 0, 1000) {
		return a, statusInvalidArg
	}
	if a.rowHeight <= 0 || !finiteInRange(a.rowHeight, 0, maxListRowHeight) {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiList declares a virtualized List. The row callback and user pointer are
// borrowed for this call only: the host invokes the callback synchronously for
// the rows the visible range and prefetch need, never stores the callback or
// user pointer, and never calls either after VIVA_OP_LIST returns. All row
// identity, measured heights, selection and scroll position stay in the
// host's own ListState keyed by the list's stable element identity.
func apiList(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	focus, hasFocus := s.takeFocus()
	if hasTip {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}

	if code = s.beginElement(); code != statusOK {
		s.dropElementInputs()
		return code
	}
	a, code := readListArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return code
	}
	// The persistent key includes the entire numeric path. Use the entry
	// itself for draw-local duplicate checks; a nested draw has its own set.
	i := s.inst
	var buf [128]byte
	id := s.appendElementID(buf[:0], "/list", a.key)
	entry := i.lists[string(id)]
	if entry == nil {
		if i.lists == nil {
			i.lists = make(map[string]*listEntry, 4)
		}
		entry = &listEntry{}
		i.lists[string(id)] = entry
	}
	if s.firstList == nil {
		s.firstList = entry
	} else {
		if _, seen := s.moreLists[entry]; seen || entry == s.firstList {
			stats.rejectedInvalid.Add(1)
			s.dropElementInputs()
			return statusInvalidArg
		}
		if s.moreLists == nil {
			s.moreLists = make(map[*listEntry]struct{})
		}
		s.moreLists[entry] = struct{}{}
	}
	pathPart := s.elementKeyLabel(a.key)
	s.setKey(a.key)
	targetKey := s.takeStringKey()
	stats.list.Add(1)

	var rowStatus int32 = statusOK
	var box ui.Box
	func() {
		s.keyPath = append(s.keyPath, a.key)
		s.pushPath(pathPart)
		defer func() {
			s.popPath()
			s.keyPath = s.keyPath[:len(s.keyPath)-1]
		}()
		box = ui.List(&entry.state, int(a.rowCount), func(row ui.ListRow) {
			row.Element.MinHeight(a.rowHeight)
			if rowStatus != statusOK {
				return
			}
			st := s.callListRow(a.rowCallback, a.user, uint32(row.Index), uint32(row.Key))
			if st != statusOK {
				rowStatus = st
			}
		}).Grow(a.grow)
	}()
	if targetKey != "" {
		s.recordTarget(targetKey, box)
	}
	// The List's own scroll area is host-owned: its offset is saved after
	// every paint and reapplied when the list reappears after a gap, disable
	// or enable. The rows the first declaration chose for the old offset are
	// corrected by a same-paint relayout when the restored offset differs.
	scroll := box.ScrollState()
	restore := entry.hasSaved && (entry.declaredDraw != i.drawSeq-1 || entry.lifecycle != s.lifecycle)
	entry.declaredDraw = i.drawSeq
	entry.lifecycle = s.lifecycle
	relayout := false
	if restore {
		if d := scroll.Offset - entry.offset; d > 0.01 || d < -0.01 {
			scroll.ScrollTo(entry.offset)
			relayout = true
		}
	}
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	if hasFocus {
		s.pendingFocus = focus
		s.hasFocus = true
	}
	if box, code = s.applyFocus(box, a.key); code != statusOK {
		return code
	}
	box = s.applyDraw(box, draw, hasDraw)

	lifecycle := s.lifecycle
	box = box.DrawOver(func(dc *ui.DrawContext) {
		if !i.isActive() || i.lifecycleGen.Load() != lifecycle {
			return
		}
		if relayout {
			i.revision.Add(1)
			dc.Frame.RequestRelayout()
		}
		entry.offset = scroll.Offset
		entry.hasSaved = true
	})
	return rowStatus
}
