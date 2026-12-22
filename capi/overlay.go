//go:build darwin || linux || windows

package capi

import (
	"math"
	"strconv"
	"unsafe"

	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

const (
	maxOverlayStates = 64
	maxOverlayFloat  = 4096
)

// overlayState returns the host-owned open bool for one menu, popover or
// dialog key. Viva stores the pointer to it across paints, so the host keeps
// the storage and the plugin sees the current state through the operation's
// out word.
func (i *Instance) overlayState(kind overlayKind, key uint32) (*overlayState, int32) {
	i.overlayMu.Lock()
	defer i.overlayMu.Unlock()
	if i.overlays == nil {
		i.overlays = make(map[overlayKey]*overlayState, 4)
	}
	k := overlayKey{kind: kind, key: key}
	if st := i.overlays[k]; st != nil {
		return st, statusOK
	}
	if len(i.overlays) >= maxOverlayStates {
		stats.rejectedLimit.Add(1)
		return nil, statusLimit
	}
	st := &overlayState{}
	i.overlays[k] = st
	return st, statusOK
}

func (i *Instance) clearOverlays() {
	i.overlayMu.Lock()
	i.overlays = nil
	i.overlayMu.Unlock()
}

func overlayOut(open, dismissed bool) uint32 {
	var out uint32
	if open {
		out |= overlayStateOpen
	}
	if dismissed {
		out |= overlayStateDismissed
	}
	return out
}

func readOptionalStr(ptr unsafe.Pointer, s *scope) (string, int32) {
	if ptr == nil {
		return "", statusOK
	}
	return readStr(ptr, s)
}

func readTooltipArgs(ptr unsafe.Pointer) (uint32, unsafe.Pointer, int32) {
	if ptr == nil {
		return 0, nil, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaTooltipArgs || size > maxArgsSize {
		return 0, nil, statusInvalidArg
	}
	side := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTooltipArgsSide))
	if side > tooltipSideMax {
		return 0, nil, statusInvalidArg
	}
	text := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaTooltipArgsText))
	return side, text, statusOK
}

// apiTooltip copies a tooltip and optional side into the scope's pending
// tooltip for the next element declared in the same scope.
func apiTooltip(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	side, textPtr, code := readTooltipArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	text, code := readStr(textPtr, s)
	if code != statusOK {
		return code
	}
	if text == "" || s.hasTip {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	t := tooltipValues{text: text}
	switch side {
	case 1:
		t.side, t.setSide = ui.TooltipTop, true
	case 2:
		t.side, t.setSide = ui.TooltipRight, true
	case 3:
		t.side, t.setSide = ui.TooltipBottom, true
	case 4:
		t.side, t.setSide = ui.TooltipLeft, true
	}
	s.pendingTip = t
	s.hasTip = true
	stats.tooltip.Add(1)
	return statusOK
}

type menuArgs struct {
	key       uint32
	anchorKey uint32
	flags     uint32
	align     uint32
	open      uint32
	items     uintptr
	user      uintptr
}

func readMenuArgs(ptr unsafe.Pointer) (menuArgs, int32) {
	var a menuArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaMenuArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuArgsKey))
	a.anchorKey = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuArgsAnchorKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuArgsFlags))
	a.align = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuArgsAlign))
	a.open = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuArgsOpen))
	a.items = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMenuArgsItems))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMenuArgsUser))
	if a.flags&^menuMaskAll != 0 || a.open > 1 || a.align > 3 {
		return a, statusInvalidArg
	}
	if a.flags&menuFlagAbove != 0 && a.flags&menuFlagBeside != 0 {
		return a, statusInvalidArg
	}
	if a.items == 0 {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiMenu declares a Menu hanging off an element declared earlier in the same
// scope. The open bool lives in the host per overlay key, so Viva can clear it
// on selection or dismissal and the out word reports the resulting state.
func apiMenu(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	a, code := readMenuArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	anchor, ok := s.anchor(a.anchorKey)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	st, code := s.inst.overlayState(overlayMenu, a.key)
	if code != statusOK {
		return code
	}
	desired := a.open != 0
	st.open = desired
	menuStatus := int32(statusOK)
	ui.Menu(anchor, &st.open, func(items *ui.MenuItems) {
		if a.flags&menuFlagAbove != 0 {
			items.Above()
		}
		if a.flags&menuFlagBeside != 0 {
			items.Beside()
		}
		items.Align(ui.Align(a.align))
		menuStatus = s.callMenuBody(a.items, a.user, items)
	})
	closed := desired && !st.open
	*(*uint32)(out) = overlayOut(st.open, closed)
	if menuStatus != statusOK {
		return menuStatus
	}
	stats.menu.Add(1)
	return statusOK
}

type contextMenuArgs struct {
	targetKey uint32
	flags     uint32
	reserved  uint32
	items     uintptr
	user      uintptr
}

func readContextMenuArgs(ptr unsafe.Pointer) (contextMenuArgs, int32) {
	var a contextMenuArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaContextMenuArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.targetKey = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaContextMenuArgsTargetKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaContextMenuArgsFlags))
	a.reserved = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaContextMenuArgsReserved))
	a.items = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaContextMenuArgsItems))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaContextMenuArgsUser))
	if a.flags != 0 || a.reserved != 0 || a.items == 0 {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiContextMenu attaches a ContextMenu to an element declared earlier in the
// same scope. Its open state belongs to Viva and its rows are declared by the
// same VIVA_OP_MENU_ROW operation as a Menu's.
func apiContextMenu(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	a, code := readContextMenuArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	target, ok := s.anchor(a.targetKey)
	if !ok || target.N().ID.IsZero() {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	menuStatus := int32(statusOK)
	ui.ContextMenu(target, func(items *ui.MenuItems) {
		menuStatus = s.callMenuBody(a.items, a.user, items)
	})
	if menuStatus != statusOK {
		return menuStatus
	}
	stats.contextMenu.Add(1)
	return statusOK
}

type menuRowArgs struct {
	kind    uint32
	flags   uint32
	label   unsafe.Pointer
	submenu uintptr
	user    uintptr
}

func readMenuRowArgs(ptr unsafe.Pointer) (menuRowArgs, int32) {
	var a menuRowArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaMenuRowArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.kind = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsKind))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsFlags))
	reserved := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsReserved))
	a.label = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsLabel))
	a.submenu = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsSubmenu))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaMenuRowArgsUser))
	if reserved != 0 || a.kind > menuRowMax {
		return a, statusInvalidArg
	}
	if a.kind == menuRowItem {
		if a.flags&^menuItemMaskAll != 0 {
			return a, statusInvalidArg
		}
		if a.flags&menuItemChecked != 0 && a.flags&menuItemUnchecked != 0 {
			return a, statusInvalidArg
		}
		if a.flags&menuItemChosen != 0 && a.flags&menuItemUnchosen != 0 {
			return a, statusInvalidArg
		}
	} else if a.flags != 0 || a.submenu != 0 {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiMenuRow declares one menu row inside the rows callback of a Menu or
// ContextMenu. Item rows report selection through out; label and separator
// rows ignore it.
func apiMenuRow(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.menu == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	a, code := readMenuRowArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	label := ""
	switch a.kind {
	case menuRowItem, menuRowLabel:
		label, code = readStr(a.label, s)
		if code != statusOK {
			return code
		}
	case menuRowSeparator:
		// no label is read
	}
	var rowStatus int32 = statusOK
	switch a.kind {
	case menuRowSeparator:
		s.menu.Separator()
		return statusOK
	case menuRowLabel:
		s.menu.Label(label)
		return statusOK
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	applyItemFlags := func(item ui.MenuItem) ui.MenuItem {
		if a.flags&menuItemDisabled != 0 {
			item = item.Disabled(true)
		}
		if a.flags&menuItemDestructive != 0 {
			item = item.Destructive()
		}
		if a.flags&menuItemChecked != 0 {
			item = item.Checked(true)
		} else if a.flags&menuItemUnchecked != 0 {
			item = item.Checked(false)
		}
		if a.flags&menuItemChosen != 0 {
			item = item.Chosen(true)
		} else if a.flags&menuItemUnchosen != 0 {
			item = item.Chosen(false)
		}
		return item
	}
	var item ui.MenuItem
	if a.submenu != 0 {
		item = s.menu.Sub(label, func(sub *ui.MenuItems) {
			rowStatus = s.callMenuBody(a.submenu, a.user, sub)
		})
	} else {
		item = s.menu.Item(label)
	}
	item = applyItemFlags(item)
	clicked := uint32(0)
	if a.submenu == 0 && item.Clicked() {
		clicked = 1
	}
	*(*uint32)(out) = clicked
	if rowStatus != statusOK {
		return rowStatus
	}
	stats.menuRow.Add(1)
	return statusOK
}

type popoverArgs struct {
	key         uint32
	anchorKey   uint32
	flags       uint32
	side        uint32
	align       uint32
	open        uint32
	offset      float32
	alignOffset float32
	width       float32
	padding     float32
	margin      float32
	titleWeight float32
	title       unsafe.Pointer
	description unsafe.Pointer
	body        uintptr
	user        uintptr
}

func readPopoverArgs(ptr unsafe.Pointer) (popoverArgs, int32) {
	var a popoverArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaPopoverArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	f32 := func(off uint32) float32 {
		return math.Float32frombits(*(*uint32)(unsafe.Add(ptr, off)))
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsKey))
	a.anchorKey = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsAnchorKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsFlags))
	a.side = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsSide))
	a.align = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsAlign))
	a.open = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsOpen))
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsReserved)) != 0 {
		return a, statusInvalidArg
	}
	a.offset = f32(abiOffsetVivaPopoverArgsOffset)
	a.alignOffset = f32(abiOffsetVivaPopoverArgsAlignOffset)
	a.width = f32(abiOffsetVivaPopoverArgsWidth)
	a.padding = f32(abiOffsetVivaPopoverArgsPadding)
	a.margin = f32(abiOffsetVivaPopoverArgsMargin)
	a.titleWeight = f32(abiOffsetVivaPopoverArgsTitleWeight)
	a.title = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsTitle))
	a.description = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsDescription))
	a.body = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsBody))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaPopoverArgsUser))
	if a.flags&^popoverMaskAll != 0 || a.side > popoverSideMax || a.align > 3 || a.open > 1 {
		return a, statusInvalidArg
	}
	if !finiteInRange(a.offset, 0, maxOverlayFloat) ||
		!finiteInRange(a.alignOffset, -maxOverlayFloat, maxOverlayFloat) ||
		!finiteInRange(a.width, 0, maxOverlayFloat) ||
		!finiteInRange(a.padding, 0, maxOverlayFloat) ||
		!finiteInRange(a.margin, 0, maxOverlayFloat) ||
		!finiteInRange(a.titleWeight, 0, 1) {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiPopover declares a Popover hanging off an element declared earlier in the
// same scope. Escape, an outside press and a press on the anchor close it
// through Viva, which also returns focus to where it was.
func apiPopover(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	a, code := readPopoverArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	anchor, ok := s.anchor(a.anchorKey)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	title, code := readOptionalStr(a.title, s)
	if code != statusOK {
		return code
	}
	description, code := readOptionalStr(a.description, s)
	if code != statusOK {
		return code
	}
	st, code := s.inst.overlayState(overlayPopover, a.key)
	if code != statusOK {
		return code
	}
	desired := a.open != 0
	st.open = desired
	spec := ui.PopoverSpec{
		Side:                style.PopoverSide(a.side),
		Align:               ui.Align(a.align),
		Offset:              a.offset,
		AlignOffset:         a.alignOffset,
		Title:               title,
		Description:         description,
		TitleWeight:         a.titleWeight,
		Width:               a.width,
		MatchAnchorWidth:    a.flags&popoverFlagMatchAnchorWidth != 0,
		Padding:             a.padding,
		Margin:              a.margin,
		Instant:             a.flags&popoverFlagInstant != 0,
		NoDismiss:           a.flags&popoverFlagNoDismiss != 0,
		ConsumeOutsidePress: a.flags&popoverFlagConsumeOutsidePress != 0,
		KeepOpenOnAnchor:    a.flags&popoverFlagKeepOpenOnAnchor != 0,
	}
	bodyStatus := int32(statusOK)
	popPath := "pop:" + strconv.FormatUint(uint64(a.key), 10)
	body := func() {
		if a.body != 0 {
			s.pushPath(popPath)
			defer s.popPath()
			bodyStatus = s.callChildren(a.body, a.user)
		}
	}
	dismissed := ui.Popover(anchor, &st.open, spec, body)
	closed := (desired && !st.open) || dismissed
	*(*uint32)(out) = overlayOut(st.open, closed)
	if bodyStatus != statusOK {
		return bodyStatus
	}
	stats.popover.Add(1)
	return statusOK
}

type dialogArgs struct {
	key         uint32
	flags       uint32
	width       float32
	height      float32
	open        uint32
	title       unsafe.Pointer
	description unsafe.Pointer
	body        uintptr
	bodyUser    uintptr
	footer      uintptr
	footerUser  uintptr
}

func readDialogArgs(ptr unsafe.Pointer) (dialogArgs, int32) {
	var a dialogArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaDialogArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsFlags))
	open := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsOpen))
	a.open = open
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsReserved2)) != 0 {
		return a, statusInvalidArg
	}
	a.width = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsWidth)))
	a.height = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaDialogArgsHeight)))
	a.title = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaDialogArgsTitle))
	a.description = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaDialogArgsDescription))
	a.body = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDialogArgsBody))
	a.bodyUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDialogArgsBodyUser))
	a.footer = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDialogArgsFooter))
	a.footerUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDialogArgsFooterUser))
	if a.flags&^dialogMaskAll != 0 || a.open > 1 ||
		!finiteInRange(a.width, 0, maxOverlayFloat) ||
		!finiteInRange(a.height, 0, maxOverlayFloat) {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// apiDialog declares a modal Dialog over the page. Escape, a press on the scrim
// and the close button set the host open bool false; Viva moves focus to the
// first control and returns it to where it was when the dialog closes.
func apiDialog(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	a, code := readDialogArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if a.title == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	title, code := readStr(a.title, s)
	if code != statusOK {
		return code
	}
	if title == "" {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	description, code := readOptionalStr(a.description, s)
	if code != statusOK {
		return code
	}
	st, code := s.inst.overlayState(overlayDialog, a.key)
	if code != statusOK {
		return code
	}
	desired := a.open != 0
	st.open = desired
	var bodyFn, footerFn func()
	bodyStatus, footerStatus := int32(statusOK), int32(statusOK)
	if a.body != 0 {
		bodyPath := "dlg-body:" + strconv.FormatUint(uint64(a.key), 10)
		bodyFn = func() {
			s.pushPath(bodyPath)
			defer s.popPath()
			bodyStatus = s.callChildren(a.body, a.bodyUser)
		}
	}
	if a.footer != 0 {
		footerPath := "dlg-footer:" + strconv.FormatUint(uint64(a.key), 10)
		footerFn = func() {
			s.pushPath(footerPath)
			defer s.popPath()
			footerStatus = s.callChildren(a.footer, a.footerUser)
		}
	}
	spec := ui.ModalSpec{
		Description: description,
		Width:       a.width,
		Height:      a.height,
		NoClose:     a.flags&dialogFlagNoClose != 0,
	}
	dismissed := ui.Modal(&st.open, title, spec, bodyFn, footerFn)
	closed := dismissed || (desired && !st.open)
	*(*uint32)(out) = overlayOut(st.open, closed)
	if bodyStatus != statusOK {
		return bodyStatus
	}
	if footerStatus != statusOK {
		return footerStatus
	}
	stats.dialog.Add(1)
	return statusOK
}
