//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxPaintOpsPerCallback = 16384
	maxPaintPathCommands   = 4096
	maxPaintExtent         = 1000000
	maxPaintRadius         = 10000
	maxPaintFontSize       = 512
	maxPaintWeight         = 1
	maxPaintViewBox        = 4096
	maxPaintStroke         = 4096
)

// drawValues is the pending VIVA_OP_DRAW callback for the next element
// declared in a scope. It is copied into the element's Draw hook when that
// element is declared, and retained only for the element's lifetime.
type drawValues struct {
	extended   bool
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// paintScope is the borrowed context a paint callback receives. It lives for
// exactly one VivaPaintCallback call: it is registered before the call and
// retired when the call returns, so an op quoting it afterwards is stale.
type paintScope struct {
	id        uint32
	gen       uint32
	ctx       uint64
	inst      *Instance
	thread    int64
	lifecycle uint64

	active atomic.Bool

	// UI thread only, while active.
	canvas       *gfx.Canvas
	theme        *ui.Theme
	originX      float32
	originY      float32
	opacity      float32
	ops          int
	pathCommands int
	gridLines    uint32
	gridRuns     uint32
	gridItems    map[uint64]bool
	textBytes    int
	clips        int
}

var paintContexts struct {
	mu   sync.RWMutex
	byID map[uint32]*paintScope
}

func registerPaintScope(p *paintScope) uint64 {
	p.id, p.gen, p.ctx = nextContextID()
	p.active.Store(true)
	paintContexts.mu.Lock()
	if paintContexts.byID == nil {
		paintContexts.byID = make(map[uint32]*paintScope, 4)
	}
	paintContexts.byID[p.id] = p
	paintContexts.mu.Unlock()
	return p.ctx
}

func unregisterPaintScope(p *paintScope) {
	if p == nil {
		return
	}
	p.active.Store(false)
	paintContexts.mu.Lock()
	delete(paintContexts.byID, p.id)
	paintContexts.mu.Unlock()
}

func paintContextLive(ctx uint64) bool {
	id, gen := uint32(ctx), uint32(ctx>>32)
	paintContexts.mu.RLock()
	p := paintContexts.byID[id]
	paintContexts.mu.RUnlock()
	return p != nil && p.gen == gen && p.active.Load()
}

func lookupPaintScope(ctx uint64) (*paintScope, int32) {
	id, gen := uint32(ctx), uint32(ctx>>32)
	paintContexts.mu.RLock()
	p := paintContexts.byID[id]
	paintContexts.mu.RUnlock()
	if p != nil && p.gen == gen && p.active.Load() {
		return p, statusOK
	}
	if scopeContextLive(ctx) || layoutContextLive(ctx) {
		stats.rejectedWrongPhase.Add(1)
		return nil, statusWrongPhase
	}
	return nil, statusStaleCtx
}

func (p *paintScope) check(callerThread int64) int32 {
	if !p.active.Load() {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if p.thread != 0 && callerThread != p.thread {
		stats.rejectedWrongThread.Add(1)
		return statusWrongThread
	}
	if !p.inst.isActive() || p.inst.lifecycleGen.Load() != p.lifecycle {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return statusNotActive
	}
	return statusOK
}

// lookupPaintCall resolves and checks a paint context and charges one paint
// operation against the per-callback budget.
func lookupPaintCall(ctx uint64, callerThread int64) (*paintScope, int32) {
	p, code := lookupPaintScope(ctx)
	if code != statusOK {
		return nil, code
	}
	if code = p.check(callerThread); code != statusOK {
		return nil, code
	}
	if p.ops >= maxPaintOpsPerCallback {
		stats.rejectedLimit.Add(1)
		return nil, statusLimit
	}
	p.ops++
	return p, statusOK
}

func rejectPaintInvalid(code int32) int32 {
	if code == statusLimit {
		stats.rejectedLimit.Add(1)
	} else {
		stats.rejectedInvalid.Add(1)
	}
	return code
}

// apiDraw stores a paint callback for the next element declared in the current
// scope. The callback is validated against the slot's owner and lifecycle
// generation now and checked again each time the host invokes it.
func apiDraw(ctx uint64, argsPtr unsafe.Pointer, callerThread int64, extended bool) int32 {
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
	if size < abiSizeVivaDrawArgs || size > maxArgsSize || (extended && size < abiSizeVivaDrawArgsEx) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	// Both declarations carry the same fields, but their callbacks take
	// different event types. Preserve the opcode through the deferred draw.
	var args drawArgsC
	if extended {
		args = drawArgsC(*(*drawArgsExC)(argsPtr))
	} else {
		args = *(*drawArgsC)(argsPtr)
	}
	if args.Reserved != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	callback, user := args.OnPaint, args.User
	owner, generation := args.Owner, args.Generation
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if callback == 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if s.hasPendingDraw {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.pendingDraw = drawValues{extended: extended, callback: callback, user: user, owner: owner, generation: generation}
	s.hasPendingDraw = true
	stats.draw.Add(1)
	return statusOK
}

// applyDraw consumes the pending paint callback for the element just declared.
// The host re-checks the slot's owner and lifecycle generation before every
// invocation, so a callback retained past its slot is refused, not called.
func (s *scope) applyDraw(box ui.Box, draw drawValues, ok bool) ui.Box {
	if !ok || draw.callback == 0 {
		return box
	}
	inst := s.inst
	node := draw
	return box.Draw(func(dc *ui.DrawContext) {
		inst.invokeDraw(node, dc)
	})
}

func paintStateBits(state gfx.State) uint32 {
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
	return bits
}

// invokeDraw runs one element's paint callback inside a borrowed paint
// context. Stale generations, an unloaded plugin and a disabled slot are
// rejected before the callback is entered.
func (i *Instance) invokeDraw(node drawValues, dc *ui.DrawContext) {
	if node.callback == 0 {
		return
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		stats.drawRejected.Add(1)
		return
	}
	if !i.enter() {
		stats.drawRejected.Add(1)
		return
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		stats.drawRejected.Add(1)
		return
	}
	p := &paintScope{
		inst:      i,
		thread:    appThreadID(),
		lifecycle: node.generation,
		canvas:    dc.Canvas,
		theme:     dc.Theme,
		originX:   dc.Rect.X,
		originY:   dc.Rect.Y,
		opacity:   dc.Opacity,
	}
	ctx := registerPaintScope(p)
	defer unregisterPaintScope(p)
	var pins runtime.Pinner
	defer pins.Unpin()
	stats.drawCallbacks.Add(1)
	state := paintStateBits(dc.State)
	var status int32
	if node.extended {
		info := &paintInfoExC{Size: abiSizeVivaPaintInfoEx, State: state, Width: dc.Rect.Width, Height: dc.Rect.Height, Opacity: dc.Opacity}
		if dc.Canvas.HasClock() {
			info.Flags |= paintFlagHasClock
			// The timestamp is metadata. Only an explicit frame request or
			// animation should make an otherwise static slot depend on time.
			info.NowNs = int64(dc.Canvas.ClockSnapshot())
		}
		if dc.Canvas.ReduceMotion() {
			info.Flags |= paintFlagReduceMotion
		}
		if themeIsDark(dc.Theme) {
			info.Flags |= paintFlagDark
		}
		pins.Pin(info)
		status = callPaintEx(node.callback, ctx, node.owner, node.generation, info, node.user)
	} else {
		info := &paintInfoC{Size: abiSizeVivaPaintInfo, State: state, Width: dc.Rect.Width, Height: dc.Rect.Height, Opacity: dc.Opacity}
		pins.Pin(info)
		status = callPaint(node.callback, ctx, node.owner, node.generation, info, node.user)
	}
	for ; p.clips > 0; p.clips-- {
		dc.Canvas.Unclip()
	}
	if status != statusOK {
		stats.drawCallbackErrors.Add(1)
	}
}

func paintArgsValid(ptr unsafe.Pointer, want uint32) bool {
	if ptr == nil {
		return false
	}
	size := *(*uint32)(ptr)
	return size >= want && size <= maxArgsSize
}

func (p *paintScope) localRect(x, y, width, height float32) gfx.Rect {
	return gfx.Rect{X: p.originX + x, Y: p.originY + y, Width: width, Height: height}
}

func (p *paintScope) paintColor(ptr unsafe.Pointer, base uint32) (gfx.Color, bool) {
	c, ok := readColorAt(ptr, base)
	if !ok {
		return gfx.Color{}, false
	}
	color := resolveColor(c, p.theme)
	color.Alpha *= p.opacity
	return color, true
}

func localBoundsValid(x, y, width, height float32) bool {
	return finite(x) && finite(y) && finiteInRange(width, 0, maxPaintExtent) && finiteInRange(height, 0, maxPaintExtent)
}

// apiPaintRect paints a solid rectangle in the element's local coordinates.
func apiPaintRect(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintRectArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRectArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRectArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRectArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRectArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRectArgsHeight))
	if !localBoundsValid(x, y, width, height) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	color, ok := p.paintColor(argsPtr, abiOffsetVivaPaintRectArgsColor)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.canvas.Fill(p.localRect(x, y, width, height), color)
	stats.paintRect.Add(1)
	return statusOK
}

// apiPaintRounded paints a rounded rectangle in the element's local coordinates.
func apiPaintRounded(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintRoundedArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsHeight))
	radius := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintRoundedArgsRadius))
	if !localBoundsValid(x, y, width, height) || !finiteInRange(radius, 0, maxPaintRadius) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	color, ok := p.paintColor(argsPtr, abiOffsetVivaPaintRoundedArgsColor)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.canvas.Rounded(p.localRect(x, y, width, height), radius, color)
	stats.paintRounded.Add(1)
	return statusOK
}

// apiPaintPath paints a filled and/or stroked vector path in the element's
// local coordinates.
func apiPaintPath(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintPathArgs) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	commandCount := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsCommandCount))
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsFlags))
	fillRule := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsFillRule))
	capValue := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsCap))
	join := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsJoin))
	if commandCount > maxIconCommands || flags&^paintPathDashed != 0 || fillRule > pathFillEvenOdd ||
		capValue > iconCapSquare || join > iconJoinBevel {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsHeight))
	viewBox := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsViewBox))
	viewHeight := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsViewHeight))
	strokeWidth := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsStrokeWidth))
	if !localBoundsValid(x, y, width, height) || !finite(viewBox) || viewBox <= 0 || viewBox > maxPaintViewBox ||
		!finiteInRange(viewHeight, 0, maxPaintViewBox) || !finiteInRange(strokeWidth, 0, maxPaintStroke) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if viewHeight == 0 {
		viewHeight = viewBox
	}
	fill, ok := p.paintColor(argsPtr, abiOffsetVivaPaintPathArgsFill)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	stroke, ok := p.paintColor(argsPtr, abiOffsetVivaPaintPathArgsStroke)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	commandsPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaPaintPathArgsCommands))
	if commandCount > 0 && commandsPtr == nil {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if int(commandCount) > maxPaintPathCommands-p.pathCommands {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	commands, ok := readPaintPathCommands(commandsPtr, commandCount)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.pathCommands += len(commands)
	path := gfx.NewPath(viewBox, viewHeight, commands...)
	style := gfx.PathStyle{
		Fill:        fill,
		Stroke:      stroke,
		StrokeWidth: strokeWidth,
		Dashed:      flags&paintPathDashed != 0,
		FillRule:    gfx.PathFillRule(fillRule),
		Cap:         gfx.StrokeCap(capValue),
		Join:        gfx.StrokeJoin(join),
	}
	p.canvas.DrawPath(path, p.localRect(x, y, width, height), style)
	stats.paintPath.Add(1)
	return statusOK
}

func readPaintPathCommands(ptr unsafe.Pointer, count uint32) ([]gfx.PathCommand, bool) {
	if count == 0 {
		return nil, true
	}
	commands := make([]gfx.PathCommand, 0, count)
	for i := uint32(0); i < count; i++ {
		cmd := (*pathCommandC)(unsafe.Add(ptr, uintptr(i)*abiSizeVivaPathCommand))
		switch cmd.Kind {
		case iconCommandMove:
			if !finitePair(cmd.X, cmd.Y) {
				return nil, false
			}
			commands = append(commands, gfx.MoveTo(cmd.X, cmd.Y))
		case iconCommandLine:
			if !finitePair(cmd.X, cmd.Y) {
				return nil, false
			}
			commands = append(commands, gfx.LineTo(cmd.X, cmd.Y))
		case iconCommandQuad:
			if !finitePair(cmd.X, cmd.Y) || !finitePair(cmd.C1X, cmd.C1Y) {
				return nil, false
			}
			commands = append(commands, gfx.QuadTo(cmd.C1X, cmd.C1Y, cmd.X, cmd.Y))
		case iconCommandCubic:
			if !finitePair(cmd.X, cmd.Y) || !finitePair(cmd.C1X, cmd.C1Y) || !finitePair(cmd.C2X, cmd.C2Y) {
				return nil, false
			}
			commands = append(commands, gfx.CubicTo(cmd.C1X, cmd.C1Y, cmd.C2X, cmd.C2Y, cmd.X, cmd.Y))
		case iconCommandClose:
			commands = append(commands, gfx.ClosePath())
		default:
			return nil, false
		}
	}
	return commands, true
}

func (p *paintScope) readText(ptr unsafe.Pointer) (string, int32) {
	if ptr == nil {
		return "", statusInvalidArg
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	n := int(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen)))
	if n < 0 || n > maxTextBytes {
		return "", statusLimit
	}
	if n > 0 && data == nil {
		return "", statusInvalidArg
	}
	if p.textBytes+n > maxTextBytes {
		return "", statusLimit
	}
	var bytes []byte
	if n > 0 {
		bytes = unsafe.Slice((*byte)(data), n)
	}
	text := string(bytes)
	if !utf8.ValidString(text) {
		return "", statusInvalidArg
	}
	p.textBytes += n
	return text, statusOK
}

// apiPaintText paints one line of text in the element's local coordinates.
func apiPaintText(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintTextArgs) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	alignValue := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsAlign))
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsHeight))
	fontSize := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsFontSize))
	weight := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsWeight))
	if !localBoundsValid(x, y, width, height) || !finiteInRange(fontSize, 0, maxPaintFontSize) ||
		!finiteInRange(weight, 0, maxPaintWeight) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	var alignment gfx.Alignment
	switch alignValue {
	case 0, 1: // 0 and VIVA_ALIGN_START
		alignment = gfx.AlignStart
	case 2: // VIVA_ALIGN_CENTER
		alignment = gfx.AlignCenter
	case 3: // VIVA_ALIGN_END
		alignment = gfx.AlignEnd
	default:
		return rejectPaintInvalid(statusInvalidArg)
	}
	color, ok := p.paintColor(argsPtr, abiOffsetVivaPaintTextArgsColor)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return rejectPaintInvalid(code)
	}
	if fontSize == 0 {
		fontSize = p.theme.Metrics.FontSizeM
	}
	p.canvas.LabelAligned(text, p.localRect(x, y, width, height),
		gfx.TextStyle{Size: fontSize, Weight: weight, Color: color}, alignment)
	stats.paintText.Add(1)
	return statusOK
}

// apiPaintImage paints a registered image handle in the element's local
// coordinates.
func apiPaintImage(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintImageArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsHandle))
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintImageArgsHeight))
	if !localBoundsValid(x, y, width, height) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	entry, code := lookupImageResourceFor(p.inst, p.lifecycle, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	p.canvas.DrawBitmap(entry.img.Bitmap(), p.localRect(x, y, width, height))
	stats.paintImage.Add(1)
	return statusOK
}
