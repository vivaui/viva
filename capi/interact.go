//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"sort"
	"sync/atomic"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// focusValues is the pending VIVA_OP_FOCUS configuration for the next element
// declared in a scope.
type focusValues struct {
	mask       uint32
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// focusNode is one control's focus-change callback, retained for the lifetime
// of the declaration that registered it.
type focusNode struct {
	id         gfx.ID
	key        uint32
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// keyNode is one control's keyboard callback.
type keyNode struct {
	key        uint32
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// deferredEntry is one callback scheduled with VIVA_OP_AFTER.
type deferredEntry struct {
	token      uint64
	owner      uint64
	generation uint64
	callback   uintptr
	user       uintptr
}

var nextDeferred atomic.Uint64

// apiKey stores an explicit stable string key for the next element declared in
// the current scope. It follows ui.Key: the next Box, Button or Control takes
// the name, and a key left pending when the scope ends is rejected.
func apiKey(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaKeyArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeyArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if s.hasPendingKey {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	strPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaKeyArgsKey))
	key, code := readStr(strPtr, s)
	if code != statusOK {
		return code
	}
	if key == "" {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.pendingKey = key
	s.hasPendingKey = true
	stats.key.Add(1)
	return statusOK
}

// apiFocus stores a focus request, autofocus or focus-change callback for the
// next element declared in the current scope.
func apiFocus(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaFocusArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	mask := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsMask))
	if mask&^focusMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsReserved2)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	callback := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsOnFocus))
	user := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsUser))
	owner := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsOwner))
	generation := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaFocusArgsGeneration))
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if mask == 0 && callback == 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if s.hasFocus {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.pendingFocus = focusValues{
		mask:       mask,
		callback:   callback,
		user:       user,
		owner:      owner,
		generation: generation,
	}
	s.hasFocus = true
	stats.focus.Add(1)
	return statusOK
}

// applyFocus consumes a pending focus configuration for the element just
// declared. A plain container has no hit identity of its own; when focus is
// pending it is given a group hit identity, as a Go view gives one with
// Flow().HitWith(ui.ID(), "", gfx.HitOptions{Role: gfx.RoleGroup}), so the
// request and callback have an identity to name.
func (s *scope) applyFocus(box ui.Box, key uint32) (ui.Box, int32) {
	f, ok := s.takeFocus()
	if !ok {
		return box, statusOK
	}
	if f.owner != s.inst.owner || f.generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return box, statusStaleCtx
	}
	if box.N().ID.IsZero() {
		box = box.HitWith(ui.ID(), "", gfx.HitOptions{Role: gfx.RoleGroup})
	}
	id := box.N().ID
	if f.mask&focusRequest != 0 {
		box.RequestFocus()
	}
	if f.mask&focusAuto != 0 {
		box.AutoFocus()
	}
	if f.callback != 0 {
		s.inst.registerFocusNode(id, focusNode{
			id:         id,
			key:        key,
			callback:   f.callback,
			user:       f.user,
			owner:      f.owner,
			generation: f.generation,
		})
	}
	return box, statusOK
}

func roleFromC(value uint32) (gfx.Role, bool) {
	if value == 0 {
		return gfx.RoleGroup, true
	}
	if value > roleMax {
		return 0, false
	}
	return gfx.Role(value), true
}

// apiControl declares a focusable interactive control backed by ui.Control. Its
// role and label are exposed to accessibility, its keyboard callback receives
// key codes, modifiers and text, and its hover/press/focus state is written to
// out when the host gave one.
func apiControl(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	tip, hasTip := s.takeTooltip()
	draw, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaControlArgs || size > maxArgsSize || out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsKey))
	roleValue := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsRole))
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsFlags))
	if flags&^controlMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	role, ok := roleFromC(roleValue)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	cursorValue := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsCursor))
	if cursorValue > cursorMax {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsReserved2)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	textFlags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsTextFlags))
	if textFlags&^controlTextMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	owner := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOwner))
	generation := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsGeneration))
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	labelPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsLabel))
	label := ""
	if labelPtr != nil {
		label, code = readStr(labelPtr, s)
		if code != statusOK {
			return code
		}
	}
	onKey := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOnKey))
	keyUser := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsKeyUser))
	onPointer := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOnPointer))
	pointerUser := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsPointerUser))
	onScroll := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOnScroll))
	scrollUser := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsScrollUser))
	onText := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOnText))
	textUser := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsTextUser))
	onPaste := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsOnPaste))
	pasteUser := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaControlArgsPasteUser))
	if (textFlags != 0 || onText != 0 || onPaste != 0) && role != gfx.RoleTextField && role != gfx.RoleTerminal {
		// The platform text service is asked only for text fields and terminals.
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handlers := &ui.Handlers{Role: role, Cursor: gfx.PointerCursor(cursorValue)}
	if onKey != 0 {
		node := keyNode{
			key:        key,
			callback:   onKey,
			user:       keyUser,
			owner:      owner,
			generation: generation,
		}
		inst := s.inst
		handlers.Key = func(event gfx.KeyEvent) gfx.EventResult {
			return inst.invokeKey(node, event)
		}
	}
	if onPointer != 0 {
		node := keyNode{
			key:        key,
			callback:   onPointer,
			user:       pointerUser,
			owner:      owner,
			generation: generation,
		}
		inst := s.inst
		handlers.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
			return inst.invokePointer(node, event)
		}
	}
	if onScroll != 0 {
		node := keyNode{
			key:        key,
			callback:   onScroll,
			user:       scrollUser,
			owner:      owner,
			generation: generation,
		}
		inst := s.inst
		handlers.Scroll = func(event gfx.ScrollEvent) gfx.EventResult {
			return inst.invokeScroll(node, event)
		}
	}
	if onText != 0 || onPaste != 0 {
		inst := s.inst
		handlers.Text = func(ctx window.TextInputContext) *window.TextInput {
			node := inst.textNodeFor(ctx.ID)
			node.callback, node.user = onText, textUser
			node.paste, node.pasteUser = onPaste, pasteUser
			node.flags = textFlags
			node.owner, node.generation = owner, generation
			return node.input(inst)
		}
	}
	s.setKey(key)
	stats.control.Add(1)
	box := ui.Control(label, handlers)
	s.noteTarget(box)
	if flags&controlDisabled != 0 {
		box = box.Disabled(true)
	}
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	if box, code = s.applyTooltip(box, tip, hasTip); code != statusOK {
		return code
	}
	if flags&controlRequestFocus != 0 {
		box.RequestFocus()
	}
	if flags&controlAutoFocus != 0 {
		box.AutoFocus()
	}
	if box, code = s.applyFocus(box, key); code != statusOK {
		return code
	}
	box = s.applyDraw(box, draw, hasDraw)
	s.recordAnchor(key, box)
	state := box.State()
	var bits uint32
	if state.Hovered {
		bits |= stateHovered
	}
	if state.Pressed {
		bits |= statePressed
	}
	if state.Focused {
		bits |= stateFocused
	}
	if state.FocusVisible {
		bits |= stateFocusVisible
	}
	if state.Disabled {
		bits |= stateDisabled
	}
	*(*uint32)(out) = bits
	return statusOK
}

// invokeKey calls a control's keyboard callback with the event the page
// delivered. A nonzero return from the plugin marks the key handled.
func (i *Instance) invokeKey(node keyNode, event gfx.KeyEvent) gfx.EventResult {
	if node.callback == 0 {
		return gfx.EventResult{}
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	if !i.enter() {
		return gfx.EventResult{}
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	ev := new(keyEventC)
	ev.Size = abiSizeVivaKeyEvent
	ev.Key = uint32(event.Key)
	ev.Modifiers = uint32(event.Modifiers)
	if event.Repeat {
		ev.Flags |= keyRepeat
	}
	if event.Release {
		ev.Flags |= keyRelease
	}
	if event.AltGr {
		ev.Flags |= keyAltGr
	}
	if len(event.Text) > 0 {
		ev.Text.Data = uintptr(unsafe.Pointer(unsafe.StringData(event.Text)))
		ev.Text.Len = uint32(len(event.Text))
	}
	if len(event.Typed) > 0 {
		ev.Typed.Data = uintptr(unsafe.Pointer(unsafe.StringData(event.Typed)))
		ev.Typed.Len = uint32(len(event.Typed))
	}
	var pins runtime.Pinner
	pins.Pin(ev)
	defer pins.Unpin()
	stats.keyCallbacks.Add(1)
	result := callKey(node.callback, node.owner, node.generation, ev, node.user)
	runtime.KeepAlive(event.Text)
	runtime.KeepAlive(event.Typed)
	handled := result != 0
	return gfx.EventResult{Handled: handled, Repaint: handled}
}

// invokePointer calls a control's pointer callback with the event the page
// delivered. A nonzero return from the plugin marks the pointer event handled.
func (i *Instance) invokePointer(node keyNode, event gfx.PointerEvent) gfx.EventResult {
	if node.callback == 0 {
		return gfx.EventResult{}
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	if !i.enter() {
		return gfx.EventResult{}
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	ev := new(pointerEventC)
	ev.Size = abiSizeVivaPointerEvent
	ev.Kind = uint32(event.Kind)
	ev.Button = uint32(event.Button)
	ev.Modifiers = uint32(event.Modifiers)
	if event.Captured {
		ev.Flags |= pointerCaptured
	}
	if event.OnSurface {
		ev.Flags |= pointerOnSurface
	}
	ev.ClickCount = uint32(event.ClickCount)
	ev.PointerID = event.PointerID
	ev.Device = uint32(event.Device)
	ev.X = event.X
	ev.Y = event.Y
	ev.ScreenX = event.ScreenX
	ev.ScreenY = event.ScreenY
	ev.ViewportWidth = event.Viewport.Width
	ev.ViewportHeight = event.Viewport.Height
	var pins runtime.Pinner
	pins.Pin(ev)
	defer pins.Unpin()
	stats.pointerCallbacks.Add(1)
	result := callPointer(node.callback, node.owner, node.generation, ev, node.user)
	handled := result != 0
	return gfx.EventResult{Handled: handled, Repaint: handled}
}

// invokeScroll calls a control's scroll callback with the event the page
// delivered. A nonzero return from the plugin marks the scroll handled.
func (i *Instance) invokeScroll(node keyNode, event gfx.ScrollEvent) gfx.EventResult {
	if node.callback == 0 {
		return gfx.EventResult{}
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	if !i.enter() {
		return gfx.EventResult{}
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return gfx.EventResult{}
	}
	ev := new(scrollEventC)
	ev.Size = abiSizeVivaScrollEvent
	ev.Phase = uint32(event.Phase)
	ev.Modifiers = uint32(event.Modifiers)
	if event.Precise {
		ev.Flags |= scrollPrecise
	}
	ev.X = event.X
	ev.Y = event.Y
	ev.DeltaX = event.DeltaX
	ev.DeltaY = event.DeltaY
	ev.Pages = event.Pages
	ev.ViewportWidth = event.Viewport.Width
	ev.ViewportHeight = event.Viewport.Height
	var pins runtime.Pinner
	pins.Pin(ev)
	defer pins.Unpin()
	stats.scrollCallbacks.Add(1)
	result := callScroll(node.callback, node.owner, node.generation, ev, node.user)
	handled := result != 0
	return gfx.EventResult{Handled: handled, Repaint: handled}
}

// registerFocusNode records one element's focus-change callback for the draw
// currently running.
func (i *Instance) registerFocusNode(id gfx.ID, node focusNode) {
	i.focusMu.Lock()
	if i.nextFocus == nil {
		i.nextFocus = make(map[gfx.ID]focusNode)
	}
	i.nextFocus[id] = node
	i.focusMu.Unlock()
}

func (i *Instance) beginFocusDraw() {
	i.focusMu.Lock()
	i.nextFocus = nil // registerFocusNode allocates on the first actual binding.
	i.focusMu.Unlock()
}

func (i *Instance) commitFocusDraw(lifecycle uint64) {
	i.focusMu.Lock()
	if i.isActive() && i.lifecycleGen.Load() == lifecycle {
		i.focusNodes = i.nextFocus
	}
	i.nextFocus = nil
	i.focusMu.Unlock()
}

func (i *Instance) resetFocus() {
	i.focusMu.Lock()
	i.focusNodes = nil
	i.nextFocus = nil
	i.lastFocus = gfx.ID{}
	i.lastFocusNode = focusNode{}
	i.focusSeen = false
	i.focusMu.Unlock()
}

// checkFocus compares the page's current focus with what this slot saw last
// paint and reports the change to the registered callbacks. It runs at the
// start of every View/Draw, before MemoOn, so a focused slot that is memoised
// still hears about focus moving.
func (i *Instance) checkFocus() {
	generation := i.lifecycleGen.Load()
	if !i.isActive() {
		return
	}
	if _, ok := currentPage(); !ok {
		return
	}
	focused := ui.Canvas().Focused()
	var gained, lost focusNode
	var callGained, callLost bool
	i.focusMu.Lock()
	// This paint runs before the draw lease. Do not repopulate focus
	// after resetFocus or apply an old observation to a new generation.
	if !i.isActive() || i.lifecycleGen.Load() != generation {
		i.focusMu.Unlock()
		return
	}
	if !i.focusSeen {
		i.focusSeen = true
		i.lastFocus = focused
		if node, ok := i.focusNodes[focused]; ok {
			i.lastFocusNode = node
		}
		i.focusMu.Unlock()
		return
	}
	previous := i.lastFocus
	if focused != previous {
		if !previous.IsZero() && i.lastFocusNode.callback != 0 {
			lost = i.lastFocusNode
			callLost = true
		}
		if !focused.IsZero() {
			if node, ok := i.focusNodes[focused]; ok {
				gained = node
				callGained = true
				i.lastFocusNode = node
			} else {
				i.lastFocusNode = focusNode{}
			}
		} else {
			i.lastFocusNode = focusNode{}
		}
		i.lastFocus = focused
	}
	i.focusMu.Unlock()
	if callLost {
		i.invokeFocus(lost, false)
	}
	if callGained {
		i.invokeFocus(gained, true)
	}
}

// invokeFocus calls a registered focus-change callback with the owner and
// generation it was registered with. Stale generations and unloaded plugins
// are dropped.
func (i *Instance) invokeFocus(node focusNode, focused bool) {
	if node.callback == 0 {
		return
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return
	}
	if !i.enter() {
		return
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return
	}
	ev := new(focusEventC)
	ev.Size = abiSizeVivaFocusEvent
	ev.Key = node.key
	if focused {
		ev.Focused = 1
	}
	var pins runtime.Pinner
	pins.Pin(ev)
	defer pins.Unpin()
	stats.focusCallbacks.Add(1)
	callFocus(node.callback, node.owner, node.generation, ev, node.user)
}

// apiAfter schedules a cancellable deferred callback. Like request_redraw it is
// safe from any thread: it validates the owner and generation under a lease,
// stores the callback and moves the slot's revision once per pending batch.
func apiAfter(argsPtr, out unsafe.Pointer) int32 {
	if argsPtr == nil || out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaAfterArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaAfterArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	owner := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaAfterArgsOwner))
	generation := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaAfterArgsGeneration))
	callback := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaAfterArgsCallback))
	user := *(*uintptr)(unsafe.Add(argsPtr, abiOffsetVivaAfterArgsUser))
	if callback == 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	raw, ok := ownerRegistry.Load(owner)
	if !ok {
		stats.rejectedStale.Add(1)
		stats.afterDropped.Add(1)
		return statusStaleCtx
	}
	token, code := raw.(*Instance).scheduleDeferred(owner, generation, callback, user)
	if code != statusOK {
		return code
	}
	*(*uint64)(out) = token
	return statusOK
}

func (i *Instance) scheduleDeferred(owner, generation uint64, callback, user uintptr) (uint64, int32) {
	if !i.enter() {
		stats.rejectedStale.Add(1)
		stats.afterDropped.Add(1)
		return 0, statusStaleCtx
	}
	if i.owner != owner || i.lifecycleGen.Load() != generation {
		i.leave()
		stats.rejectedStale.Add(1)
		stats.afterDropped.Add(1)
		return 0, statusStaleCtx
	}
	token := nextDeferred.Add(1)
	entry := &deferredEntry{
		token:      token,
		owner:      owner,
		generation: generation,
		callback:   callback,
		user:       user,
	}
	i.deferredMu.Lock()
	if len(i.deferred) >= maxDeferredPending {
		i.deferredMu.Unlock()
		stats.rejectedLimit.Add(1)
		stats.afterDropped.Add(1)
		i.leave()
		return 0, statusLimit
	}
	if i.deferred == nil {
		i.deferred = make(map[uint64]*deferredEntry)
	}
	i.deferred[token] = entry
	i.deferredMu.Unlock()
	if !i.isActive() || i.lifecycleGen.Load() != generation {
		// Disable set active false between our check and the insert; make sure
		// the entry does not outlive the cancelAllDeferred that saw an empty map.
		i.deferredMu.Lock()
		delete(i.deferred, token)
		i.deferredMu.Unlock()
		stats.afterDropped.Add(1)
		i.leave()
		return 0, statusStaleCtx
	}
	stats.afterScheduled.Add(1)
	i.leave()
	// Coalesce the wake with request_redraw's pending batch: one revision
	// move and one wake per batch of work scheduled before the next draw.
	i.acceptRedraw(generation)
	return token, statusOK
}

// apiCancelAfter cancels a deferred callback by token. Cancelling a token that
// already ran, was already cancelled or never existed is a successful no-op;
// an owner or generation that is no longer current is rejected.
func apiCancelAfter(argsPtr unsafe.Pointer) int32 {
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaCancelAfterArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaCancelAfterArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	owner := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaCancelAfterArgsOwner))
	generation := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaCancelAfterArgsGeneration))
	token := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaCancelAfterArgsToken))
	raw, ok := ownerRegistry.Load(owner)
	if !ok {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	return raw.(*Instance).cancelDeferred(owner, generation, token)
}

func (i *Instance) cancelDeferred(owner, generation, token uint64) int32 {
	if !i.enter() {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	defer i.leave()
	if i.owner != owner || i.lifecycleGen.Load() != generation {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	i.deferredMu.Lock()
	if _, ok := i.deferred[token]; ok {
		delete(i.deferred, token)
		stats.afterCancelled.Add(1)
	}
	i.deferredMu.Unlock()
	return statusOK
}

// cancelAllDeferred drops every callback still pending for this slot. It runs
// when the slot starts draining, before stop and destroy, so a callback that
// has not been claimed can never reach a plugin that was unloaded. A claimed
// callback is no longer in the map; its call lease keeps disable waiting until
// it returns before stop and destroy run.
func (i *Instance) cancelAllDeferred() {
	i.deferredMu.Lock()
	n := len(i.deferred)
	i.deferred = nil
	i.deferredMu.Unlock()
	if n > 0 {
		stats.afterCancelled.Add(int64(n))
	}
}

// snapshotDeferredTokens copies only the tokens pending when a draw ends.
// Entries stay in the map until each is claimed, so cancelling one before it
// is reached removes it and the claim misses. The snapshot is bounded by
// maxDeferredPending.
func (i *Instance) snapshotDeferredTokens() []uint64 {
	i.deferredMu.Lock()
	defer i.deferredMu.Unlock()
	if len(i.deferred) == 0 {
		return nil
	}
	tokens := make([]uint64, 0, len(i.deferred))
	for token := range i.deferred {
		tokens = append(tokens, token)
	}
	return tokens
}

// claimDeferred moves one pending entry out of the map under the same lock
// that cancels entries. A token that was cancelled before its turn, or was
// drained by an earlier batch, is no longer present and returns false.
func (i *Instance) claimDeferred(token uint64) (*deferredEntry, bool) {
	i.deferredMu.Lock()
	defer i.deferredMu.Unlock()
	entry, ok := i.deferred[token]
	if !ok {
		return nil, false
	}
	delete(i.deferred, token)
	return entry, true
}

// runDeferred executes one claimed callback outside deferredMu, holding a
// call lease so Disable waits for it before stop and destroy. Claimed
// callbacks can no longer be cancelled; callers must keep user valid until the
// callback returns (see VivaDeferredCallback in viva.h).
func (i *Instance) runDeferred(entry *deferredEntry, lifecycle uint64) {
	if !i.isActive() || i.owner != entry.owner || i.lifecycleGen.Load() != lifecycle || i.lifecycleGen.Load() != entry.generation {
		stats.afterDropped.Add(1)
		return
	}
	if !i.enter() {
		stats.afterDropped.Add(1)
		return
	}
	if !i.isActive() || i.owner != entry.owner || i.lifecycleGen.Load() != lifecycle || i.lifecycleGen.Load() != entry.generation {
		i.leave()
		stats.afterDropped.Add(1)
		return
	}
	stats.afterRan.Add(1)
	func() {
		defer i.leave()
		callDeferred(entry.callback, entry.owner, entry.generation, entry.token, entry.user)
	}()
}

// drainDeferred runs the callbacks pending at the end of a draw, in token
// order. It snapshots tokens, claims each one under deferredMu just before it
// runs, and calls it outside the lock. Cancelling a token before its claim
// skips it; callbacks scheduled during the drain are not in the snapshot and
// wait for the next draw.
func (i *Instance) drainDeferred(lifecycle uint64) {
	tokens := i.snapshotDeferredTokens()
	if len(tokens) == 0 {
		return
	}
	sort.Slice(tokens, func(a, b int) bool { return tokens[a] < tokens[b] })
	for _, token := range tokens {
		entry, ok := i.claimDeferred(token)
		if !ok {
			// Cancelled or already claimed before this batch reached it.
			continue
		}
		i.runDeferred(entry, lifecycle)
	}
}
