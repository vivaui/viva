//go:build darwin || linux || windows

package capi

import (
	"math"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

// memoArgs is the decoded form of VivaMemoArgs.
type memoArgs struct {
	key      uint32
	grow     float32
	gap      float32
	version  uint64
	children uintptr
	user     uintptr
}

// readMemoArgs reads a full VivaMemoArgs. A shorter struct is rejected instead
// of being read as zeroes, and grow/gap must be finite and in range, as for a
// container.
func readMemoArgs(ptr unsafe.Pointer) (memoArgs, int32) {
	var a memoArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaMemoArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMemoArgsKey))
	a.grow = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaMemoArgsGrow)))
	a.gap = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaMemoArgsGap)))
	a.version = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaMemoArgsVersion))
	a.children = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMemoArgsChildren))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMemoArgsUser))
	if !finiteInRange(a.grow, 0, 1000) || !finiteInRange(a.gap, 0, 10000) {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiMemo declares a Column subtree with the plugin's content version
// (ui.MemoOn). While the version is unchanged the host reuses the last
// declaration of the subtree and does not call its children callback again;
// bumping the version makes only this subtree declare again. The pending
// Layout, Style and Focus groups apply to the memo element itself, and its key
// names it among the parent scope's children.
func apiMemo(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	if code = s.beginElement(); code != statusOK {
		s.dropElementInputs()
		return code
	}
	args, code := readMemoArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return code
	}
	if hasTip {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}
	stats.memo.Add(1)
	pendingKey, hasPendingKey := s.pendingKey, s.hasPendingKey
	s.setKey(args.key)
	var childStatus int32 = statusOK
	declared := false
	box := ui.MemoOn(args.version, func() {
		declared = true
		if args.children == 0 {
			return
		}
		s.pushPath(elementKeyLabelValue(args.key, pendingKey, hasPendingKey))
		defer s.popPath()
		childStatus = s.callChildren(args.children, args.user)
	})
	if declared {
		stats.memoMiss.Add(1)
	} else {
		stats.memoHit.Add(1)
	}
	box = box.Grow(args.grow).Gap(args.gap)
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
	if box, code = s.applyFocus(box, args.key); code != statusOK {
		return code
	}
	box = s.applyDraw(box, draw, hasDraw)
	return childStatus
}
