//go:build darwin || linux || windows

package capi

import (
	"unsafe"

	"github.com/vivaui/viva/ui"
)

// containerKind selects which ui container an operation declares.
type containerKind uint8

const (
	containerColumn containerKind = iota
	containerRow
	containerFlow
	containerStack
)

// apiContainer declares Column, Row, Flow or Stack and runs its children
// callback synchronously. Whatever the callback returns, the host leaves the
// container declared normally, so the parent scope is restored.
func apiContainer(ctx uint64, kind containerKind, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	if code = s.beginElement(); code != statusOK {
		return code
	}
	args, code := readBoxArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if hasTip {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	switch kind {
	case containerColumn:
		stats.column.Add(1)
	case containerRow:
		stats.row.Add(1)
	case containerFlow:
		stats.flow.Add(1)
	case containerStack:
		stats.stack.Add(1)
	}
	pathPart := s.elementKeyLabel(args.key)
	s.setKey(args.key)
	var box ui.Box
	switch kind {
	case containerColumn:
		box = ui.Column()
	case containerRow:
		box = ui.Row()
	case containerFlow:
		box = ui.Flow()
	case containerStack:
		box = ui.Stack()
	}
	s.noteTarget(box)
	box = box.Grow(args.grow).Gap(args.gap)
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
	s.recordAnchor(args.key, box)
	if args.children == 0 {
		return statusOK
	}
	var childStatus int32 = statusOK
	s.pushPath(pathPart)
	box.Children(func() {
		childStatus = s.callChildren(args.children, args.user)
	})
	s.popPath()
	return childStatus
}

// apiFlow declares a wrapping row container and runs its children callback.
func apiFlow(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return apiContainer(ctx, containerFlow, argsPtr, callerThread)
}

// apiStack declares a container that paints its children over one another.
func apiStack(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return apiContainer(ctx, containerStack, argsPtr, callerThread)
}

// leafKind selects which leaf operation an element declares.
type leafKind uint8

const (
	leafSpacer leafKind = iota
	leafDivider
	leafSlot
)

// apiSpacer declares empty space that grows to take what its siblings leave.
func apiSpacer(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return apiLeaf(ctx, leafSpacer, argsPtr, callerThread)
}

// apiDivider declares a one-pixel divider line.
func apiDivider(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return apiLeaf(ctx, leafDivider, argsPtr, callerThread)
}

// apiSlot declares a slot that reserves room for the application to paint
// itself.
func apiSlot(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	return apiLeaf(ctx, leafSlot, argsPtr, callerThread)
}

// apiLeaf declares Spacer, Divider or Slot with the pending Layout and Style
// groups applied.
func apiLeaf(ctx uint64, kind leafKind, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	draw, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	if code = readLeafArgs(argsPtr); code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if code = s.declareKeyless(); code != statusOK {
		return code
	}
	var box ui.Box
	switch kind {
	case leafSpacer:
		box = ui.Spacer()
		stats.spacer.Add(1)
	case leafDivider:
		box = ui.Divider()
		stats.divider.Add(1)
	case leafSlot:
		box = ui.Slot()
		stats.slot.Add(1)
	}
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)
	return statusOK
}

// readLeafArgs validates a full VivaLeafArgs, whose reserved field is ignored.
func readLeafArgs(ptr unsafe.Pointer) int32 {
	if ptr == nil {
		return statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaLeafArgs || size > maxArgsSize {
		return statusInvalidArg
	}
	return statusOK
}
