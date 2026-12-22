//go:build darwin || linux || windows

package capi

import (
	"bytes"
	"math"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxParagraphLines    = 1000
	maxTextFontSize      = 512
	maxTextWeight        = 1
	maxIconViewBox       = 4096
	maxIconStroke        = 4096
	maxIconCommands      = 512
	maxFrameIconCommands = 4096
	maxCachedIcons       = 128
	iconCommandMove      = uint32(gfx.PathCommandMove)
	iconCommandLine      = uint32(gfx.PathCommandLine)
	iconCommandQuad      = uint32(gfx.PathCommandQuad)
	iconCommandCubic     = uint32(gfx.PathCommandCubic)
	iconCommandClose     = uint32(gfx.PathCommandClose)
	iconCapSquare        = uint32(gfx.CapSquare)
	iconJoinBevel        = uint32(gfx.JoinBevel)
)

// paragraphValues is one validated VivaParagraphArgs copied into host memory.
type paragraphValues struct {
	mask     uint32
	maxLines int32
	fontSize float32
	weight   float32
	color    colorValue
}

// apiParagraph declares a Text or Paragraph with the masked font size, weight,
// semantic color and wrapping applied. Without VIVA_TEXT_MAX_LINES it is one
// clipped line, as ui.Text; with it, ui.Paragraph wraps and caps the lines.
func apiParagraph(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	strPtr, p, code := readParagraphArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	text, code := readDisplayStr(strPtr, s)
	if code != statusOK {
		return code
	}
	if code = s.declareKeyless(); code != statusOK {
		return code
	}
	var box ui.Box
	if p.mask&textMaskMaxLines != 0 {
		box = ui.Paragraph(text, int(p.maxLines))
	} else {
		box = ui.Text(text)
	}
	if p.mask&textMaskFontSize != 0 {
		box = box.FontSize(p.fontSize)
	}
	if p.mask&textMaskWeight != 0 {
		box = box.Weight(p.weight)
	}
	if p.mask&textMaskColor != 0 {
		box = box.Color(resolveColor(p.color, currentTheme()))
	}
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)
	stats.paragraph.Add(1)
	return statusOK
}

// readParagraphArgs validates a full VivaParagraphArgs and returns its borrowed
// text pointer and masked values. A shorter struct is rejected.
func readParagraphArgs(ptr unsafe.Pointer) (unsafe.Pointer, paragraphValues, int32) {
	var p paragraphValues
	if ptr == nil {
		return nil, p, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaParagraphArgs || size > maxArgsSize {
		return nil, p, statusInvalidArg
	}
	mask := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsMask))
	if mask&^textMaskAll != 0 {
		return nil, p, statusInvalidArg
	}
	p.mask = mask
	_ = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsKey)) // reserved and ignored
	if mask&textMaskMaxLines != 0 {
		p.maxLines = *(*int32)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsMaxLines))
		if p.maxLines < 0 || p.maxLines > maxParagraphLines {
			return nil, p, statusInvalidArg
		}
	}
	if mask&textMaskFontSize != 0 {
		p.fontSize = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsFontSize)))
		if !finiteInRange(p.fontSize, 0, maxTextFontSize) {
			return nil, p, statusInvalidArg
		}
	}
	if mask&textMaskWeight != 0 {
		p.weight = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsWeight)))
		if !finiteInRange(p.weight, 0, maxTextWeight) {
			return nil, p, statusInvalidArg
		}
	}
	if mask&textMaskColor != 0 {
		color, ok := readColorAt(ptr, abiOffsetVivaParagraphArgsColor)
		if !ok {
			return nil, p, statusInvalidArg
		}
		p.color = color
	}
	text := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaParagraphArgsText))
	return text, p, statusOK
}

// iconCacheKey identifies one validated icon payload by its metadata and raw
// command bytes hash. Collisions are resolved by exact byte comparison against
// the host-owned copy, so repeated declarations of the same icon reuse the same
// stable []gfx.PathCommand backing array and hit gfx's pointer-keyed icon cache.
type iconCacheKey struct {
	viewBox uint32
	viewH   uint32
	stroke  uint32
	cap     uint32
	join    uint32
	count   uint32
	hash    uint64
}

type iconCacheEntry struct {
	raw      []byte
	commands []gfx.PathCommand
}

type iconCommandCache struct {
	byKey map[iconCacheKey][]iconCacheEntry
	total int
}

func (s *scope) finishIconCache() {
	cache := s.iconCache
	s.iconCache = nil
	if cache != nil && cache.total > 0 {
		s.inst.iconCache.Store(cache)
	}
}

func hashBytesFNV64a(b []byte) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for _, c := range b {
		h ^= uint64(c)
		h *= prime64
	}
	return h
}

// iconValues is one validated VivaIconArgs copied into host memory.
type iconValues struct {
	viewBox  float32
	viewH    float32
	stroke   float32
	cap      uint32
	join     uint32
	commands []gfx.PathCommand
}

// apiIcon declares an Icon from a copied array of compiled vector path
// commands. The path vocabulary and stroke metadata match gfx.Icon.
func apiIcon(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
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
	icon, code := readIconArgs(argsPtr, s)
	if code != statusOK {
		if code == statusLimit {
			stats.rejectedLimit.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	if len(icon.commands) > 0 {
		s.iconCommands += len(icon.commands)
	}
	if code = s.declareKeyless(); code != statusOK {
		return code
	}
	box := ui.Icon(gfx.Icon{
		ViewBox:    icon.viewBox,
		ViewHeight: icon.viewH,
		Stroke:     icon.stroke,
		Cap:        gfx.StrokeCap(icon.cap),
		Join:       gfx.StrokeJoin(icon.join),
		Commands:   icon.commands,
	})
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)
	stats.icon.Add(1)
	return statusOK
}

// readIconArgs validates a full VivaIconArgs and returns a stable host-owned
// slice of path commands, reusing a cached validated slice when the icon
// metadata and command bytes match a previous declaration on this instance.
func readIconArgs(ptr unsafe.Pointer, s *scope) (iconValues, int32) {
	var icon iconValues
	if ptr == nil {
		return icon, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaIconArgs || size > maxArgsSize {
		return icon, statusInvalidArg
	}
	icon.viewBox = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsViewBox)))
	if !finite(icon.viewBox) || icon.viewBox <= 0 || icon.viewBox > maxIconViewBox {
		return icon, statusInvalidArg
	}
	icon.viewH = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsViewHeight)))
	if !finiteInRange(icon.viewH, 0, maxIconViewBox) {
		return icon, statusInvalidArg
	}
	icon.stroke = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsStroke)))
	if !finiteInRange(icon.stroke, 0, maxIconStroke) {
		return icon, statusInvalidArg
	}
	icon.cap = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsCap))
	if icon.cap > iconCapSquare {
		return icon, statusInvalidArg
	}
	icon.join = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsJoin))
	if icon.join > iconJoinBevel {
		return icon, statusInvalidArg
	}
	count := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaIconArgsCommandCount))
	if count > maxIconCommands {
		return icon, statusInvalidArg
	}
	commands := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaIconArgsCommands))
	if count > 0 && commands == nil {
		return icon, statusInvalidArg
	}
	if count == 0 {
		return icon, statusOK
	}
	if s != nil && s.iconCommands+int(count) > maxFrameIconCommands {
		return iconValues{}, statusLimit
	}
	raw := unsafe.Slice((*byte)(commands), uintptr(count)*abiSizeVivaPathCommand)
	key := iconCacheKey{
		viewBox: math.Float32bits(icon.viewBox),
		viewH:   math.Float32bits(icon.viewH),
		stroke:  math.Float32bits(icon.stroke),
		cap:     icon.cap,
		join:    icon.join,
		count:   count,
		hash:    hashBytesFNV64a(raw),
	}
	if s != nil && s.iconCache != nil {
		for _, entry := range s.iconCache.byKey[key] {
			if bytes.Equal(entry.raw, raw) {
				icon.commands = entry.commands
				return icon, statusOK
			}
		}
	}
	cmds := make([]gfx.PathCommand, 0, count)
	for i := uint32(0); i < count; i++ {
		cmd := (*pathCommandC)(unsafe.Add(commands, uintptr(i)*abiSizeVivaPathCommand))
		switch cmd.Kind {
		case iconCommandMove:
			if !finitePair(cmd.X, cmd.Y) {
				return iconValues{}, statusInvalidArg
			}
			cmds = append(cmds, gfx.MoveTo(cmd.X, cmd.Y))
		case iconCommandLine:
			if !finitePair(cmd.X, cmd.Y) {
				return iconValues{}, statusInvalidArg
			}
			cmds = append(cmds, gfx.LineTo(cmd.X, cmd.Y))
		case iconCommandQuad:
			if !finitePair(cmd.X, cmd.Y) || !finitePair(cmd.C1X, cmd.C1Y) {
				return iconValues{}, statusInvalidArg
			}
			cmds = append(cmds, gfx.QuadTo(cmd.C1X, cmd.C1Y, cmd.X, cmd.Y))
		case iconCommandCubic:
			if !finitePair(cmd.X, cmd.Y) || !finitePair(cmd.C1X, cmd.C1Y) || !finitePair(cmd.C2X, cmd.C2Y) {
				return iconValues{}, statusInvalidArg
			}
			cmds = append(cmds, gfx.CubicTo(cmd.C1X, cmd.C1Y, cmd.C2X, cmd.C2Y, cmd.X, cmd.Y))
		case iconCommandClose:
			cmds = append(cmds, gfx.ClosePath())
		default:
			return iconValues{}, statusInvalidArg
		}
	}
	if s != nil {
		if s.iconCache == nil {
			s.iconCache = &iconCommandCache{byKey: make(map[iconCacheKey][]iconCacheEntry, 8)}
		} else if s.iconCache.total >= maxCachedIcons {
			clear(s.iconCache.byKey)
			s.iconCache.total = 0
		}
		rawCopy := append([]byte(nil), raw...)
		s.iconCache.byKey[key] = append(s.iconCache.byKey[key], iconCacheEntry{
			raw:      rawCopy,
			commands: cmds,
		})
		s.iconCache.total++
	}
	icon.commands = cmds
	return icon, statusOK
}

func finite(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func finitePair(x, y float32) bool { return finite(x) && finite(y) }

// apiButtonVariant declares a Button with a theme variant and reports through
// `out` whether it was clicked in this frame.
func apiButtonVariant(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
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
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key, variant, strPtr, code := readButtonVariantArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	label, code := readDisplayStr(strPtr, s)
	if code != statusOK {
		return code
	}
	s.setKey(key)
	button := ui.Button(label).Variant(ui.ButtonVariant(variant))
	s.noteTarget(button)
	if hasLayout {
		button = applyLayout(button, layout)
	}
	if hasStyle {
		button = applyStyle(button, style)
	}
	if button, code = s.applyTooltip(button, tip, hasTip); code != statusOK {
		return code
	}
	if button, code = s.applyFocus(button, key); code != statusOK {
		return code
	}
	button = s.applyDraw(button, draw, hasDraw)
	s.recordAnchor(key, button)
	stats.buttonVariant.Add(1)
	clicked := uint32(0)
	if button.Clicked() {
		clicked = 1
	}
	*(*uint32)(out) = clicked
	return statusOK
}

// readButtonVariantArgs validates a full VivaButtonVariantArgs and returns its
// key, variant and borrowed label pointer.
func readButtonVariantArgs(ptr unsafe.Pointer) (uint32, uint32, unsafe.Pointer, int32) {
	if ptr == nil {
		return 0, 0, nil, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaButtonVariantArgs || size > maxArgsSize {
		return 0, 0, nil, statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaButtonVariantArgsKey))
	variant := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaButtonVariantArgsVariant))
	if variant > buttonVariantMax {
		return 0, 0, nil, statusInvalidArg
	}
	label := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaButtonVariantArgsLabel))
	return key, variant, label, statusOK
}
