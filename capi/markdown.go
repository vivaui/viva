//go:build darwin || linux || windows

package capi

import (
	"math"
	"net/url"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/markdown"
)

const (
	maxMarkdownSourceBytes = 256 * 1024
	maxMarkdownEntries     = 256
	maxMarkdownFontSize    = 512
)

type markdownValues struct {
	key        uint32
	fontSize   float32
	lineHeight float32
	sourcePtr  unsafe.Pointer
	labelPtr   unsafe.Pointer
}

type markdownEntry struct {
	state        markdown.State
	selection    ui.TextSelection
	id           gfx.ID
	press        gfx.Point
	moved        bool
	link         int
	pendingLink  string
	declaredDraw uint64
	inst         *Instance

	width float32
}

func (e *markdownEntry) measureAt(frame *ui.Frame, width float32) {
	width = max(width, 1)
	if e.width == width {
		return
	}
	e.width = width
	if e.inst.markdownMeasure == nil {
		e.inst.markdownMeasure = new(gfx.Canvas)
	}
	canvas := e.inst.markdownMeasure
	canvas.BeginEmbedded(frame.Surface, 0)
	e.state.Measure(canvas, width)
	canvas.EndFrame()
	e.selection.Clamp(1, e.textLen)
	e.state.Selection = e.selection.In(0)
}

func (e *markdownEntry) MeasureWidth(*ui.LayoutContext) float32 { return 0 }

func (e *markdownEntry) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	e.measureAt(ctx.Frame, bounds.Width)
	ctx.SetX(0, bounds.X)
	ctx.SetWidth(0, bounds.Width)
}

func (e *markdownEntry) MeasureHeight(*ui.LayoutContext) float32 { return e.state.Height() }

func (e *markdownEntry) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	ctx.SetY(0, bounds.Y)
	ctx.SetHeight(0, bounds.Height)
}

func readMarkdownArgs(ptr unsafe.Pointer) (markdownValues, int32) {
	var a markdownValues
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaMarkdownArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsFlags)) != 0 {
		return a, statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsReserved)) != 0 {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsKey))
	a.fontSize = *(*float32)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsFontSize))
	a.lineHeight = *(*float32)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsLineHeight))
	if !finiteInRange(a.fontSize, 0, maxMarkdownFontSize) || !finiteInRange(a.lineHeight, 0, maxMarkdownFontSize*4) {
		return a, statusInvalidArg
	}
	a.sourcePtr = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsSource))
	a.labelPtr = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaMarkdownArgsLabel))
	if a.sourcePtr == nil {
		return a, statusInvalidArg
	}
	return a, statusOK
}

func validMarkdownStateOut(out unsafe.Pointer) bool {
	if out == nil {
		return true
	}
	size := *(*uint32)(out)
	return size >= abiSizeVivaMarkdownState && size <= maxArgsSize
}

func readMarkdownSource(ptr unsafe.Pointer, s *scope, old string) (string, int32) {
	if ptr == nil || *(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrReserved)) != 0 {
		return "", statusInvalidArg
	}
	length := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen))
	if length == 0 {
		return "", statusOK
	}
	if length > maxMarkdownSourceBytes || s.textBytes+int(length) > maxFrameTextBytes {
		return "", statusLimit
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	if data == nil {
		return "", statusInvalidArg
	}
	// Compare while borrowed. Only a changed source needs a new Go copy.
	raw := unsafe.Slice((*byte)(data), int(length))
	if old != string(raw) {
		if !utf8.Valid(raw) {
			return "", statusInvalidArg
		}
		old = string(raw)
	}
	s.textBytes += int(length)
	return old, statusOK
}

func apiMarkdown(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	defer s.dropElementInputs()
	layout, hasLayout := s.takeLayout()
	styleMod, hasStyle := s.takeStyle()
	tip, hasTip := s.takeTooltip()
	drawMod, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	a, code := readMarkdownArgs(argsPtr)
	if code != statusOK || !validMarkdownStateOut(out) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	inst := s.inst
	key := s.formKey(a.key)
	entry := inst.markdowns[key]
	var old string
	if entry != nil {
		old = entry.state.Source
	} else if len(inst.markdowns) >= maxMarkdownEntries {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	source, code := readMarkdownSource(a.sourcePtr, s, old)
	if code != statusOK {
		if code == statusLimit {
			stats.rejectedLimit.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	label := "Markdown"
	if a.labelPtr != nil {
		label, code = readDisplayStr(a.labelPtr, s)
		if code != statusOK {
			return code
		}
		if label == "" {
			label = "Markdown"
		}
	}
	if entry == nil {
		if inst.markdowns == nil {
			inst.markdowns = make(map[string]*markdownEntry, 8)
		}
		entry = &markdownEntry{inst: inst, link: -1}
		entry.state.Cursor = gfx.PointerCursorText
		entry.state.Pointer = entry.pointer
		inst.markdowns[key] = entry
	}
	entry.declaredDraw = inst.drawSeq
	if a.fontSize == 0 {
		a.fontSize = currentTheme().Metrics.FontSizeS
	}
	if a.lineHeight == 0 {
		a.lineHeight = a.fontSize * 1.5
	}
	state := &entry.state
	if source != old || state.Style.Size != a.fontSize || state.Style.LineHeight != a.lineHeight {
		state.Source = source
		state.Style = markdown.Style{Size: a.fontSize, LineHeight: a.lineHeight}
		entry.link = -1 // a release must not open a replacement link
		width := entry.width
		entry.width = 0
		// A selection is reported to C before layout. Clamp against the new
		// rendered text now, not the source bytes or the previous frame.
		if width > 0 && !entry.selection.Empty() {
			entry.measureAt(ui.CurrentFrame(), width)
		}
	}

	s.setKey(a.key)
	var control ui.Box
	box := ui.CustomLayout(entry).FillWidth().MinWidth(0).Children(func() {
		ui.Part("body")
		control = markdown.View(label, state)
		entry.id = control.N().ID
	})
	s.noteTarget(box)
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, styleMod)
	}
	if control, code = s.applyTooltip(control, tip, hasTip); code != statusOK {
		return code
	}
	if control, code = s.applyFocus(control, a.key); code != statusOK {
		return code
	}
	box = s.applyDraw(box, drawMod, hasDraw)
	s.recordAnchor(a.key, control)
	if control.Shortcut(ui.Primary, "a") {
		entry.selection.SelectAll(1, entry.textLen)
		state.Selection = entry.selection.In(0)
	}
	if control.Shortcut(ui.Primary, "c") {
		if selected := state.SelectedText(); selected != "" {
			if clip := s.page.Clipboard(); clip != nil {
				_ = clip.SetClipboardText(selected)
			}
		}
	}
	if out != nil {
		link, code := s.borrows.snapshot(entry.pendingLink)
		if code != statusOK {
			return code
		}
		entry.pendingLink = ""
		result := (*markdownStateC)(out)
		result.Flags = 0
		result.ClickedLink = strC{Data: link.ptr(), Len: link.length()}
		if link != nil {
			result.Flags |= markdownFlagLinkClicked
		}
		if !entry.selection.Empty() {
			result.Flags |= markdownFlagHasSelection
		}
	}
	return statusOK
}

func (i *Instance) pruneMarkdowns() {
	for key, entry := range i.markdowns {
		if entry.declaredDraw != i.drawSeq {
			delete(i.markdowns, key)
		}
	}
	if len(i.markdowns) == 0 {
		i.markdownMeasure = nil
	}
}

func (e *markdownEntry) textLen(int) int { return e.state.TextLen() }

func (e *markdownEntry) pointer(event gfx.PointerEvent) gfx.EventResult {
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		e.press = gfx.Point{X: event.X, Y: event.Y}
		e.moved, e.link = false, -1
		if index, ok := e.state.LinkIndex(event.Target); ok && event.ClickCount <= 1 && event.Modifiers&gfx.ModifierShift == 0 {
			e.link = index
		}
	case gfx.PointerMove, gfx.PointerUp:
		if !e.selection.Dragging() {
			return gfx.EventResult{}
		}
		// Ignore pointer jitter on clicks, including a captured release.
		if math.Abs(float64(event.X-e.press.X)) >= 3 || math.Abs(float64(event.Y-e.press.Y)) >= 3 {
			e.moved = true
		}
		if !e.moved {
			event.X, event.Y = e.press.X, e.press.Y
		}
	}
	result := e.selection.PointerWithText(event, func(at gfx.Point) (ui.TextPoint, bool) {
		offset, ok := e.state.OffsetAt(at)
		return ui.TextPoint{Offset: offset}, ok
	}, func(int) string { return e.state.PlainText() })
	if !result.Handled {
		return gfx.EventResult{}
	}
	response := gfx.EventResult{Handled: true, Repaint: result.Changed}
	if event.Kind == gfx.PointerDown {
		response.Focus = e.id
	}
	if event.Kind == gfx.PointerUp && !e.moved && e.link >= 0 && event.ClickCount <= 1 {
		if index, ok := e.state.LinkIndex(event.Target); ok && index == e.link {
			if u, err := url.Parse(e.state.Link(index)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
				e.pendingLink = u.String()
			}
		}
	}
	if result.Changed {
		e.state.Selection = e.selection.In(0)
		e.inst.Invalidate()
	}
	return response
}
