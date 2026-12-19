//go:build darwin || linux || windows

package capi

import (
	"math"
	"net/url"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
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
	source       string
	doc          markdown.Document
	view         components.MarkdownView
	style        components.MarkdownStyle
	input        ui.Handlers
	draw         func(*ui.DrawContext)
	sizer        markdownSizer
	canvas       *gfx.Canvas
	width        float32
	height       float32
	laid         bool
	selection    ui.TextRange
	pressed      bool
	moved        bool
	press        gfx.Point
	link         int
	id           gfx.ID
	pendingLink  string
	declaredDraw uint64
}

type markdownSizer struct {
	entry *markdownEntry
}

func (s *markdownSizer) MeasureWidth(*ui.LayoutContext) float32 { return 0 }

func (s *markdownSizer) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	e := s.entry
	if e.width != bounds.Width || !e.laid {
		e.width, e.laid = bounds.Width, true
		e.height = e.view.Layout(e.canvas, e.style, &e.doc, max(bounds.Width, 1))
	}
	ctx.SetX(0, bounds.X)
	ctx.SetWidth(0, bounds.Width)
}

func (s *markdownSizer) MeasureHeight(*ui.LayoutContext) float32 {
	return s.entry.height
}

func (s *markdownSizer) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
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
	if math.IsNaN(float64(a.fontSize)) || math.IsInf(float64(a.fontSize), 0) || a.fontSize < 0 || a.fontSize > maxMarkdownFontSize {
		return a, statusInvalidArg
	}
	if math.IsNaN(float64(a.lineHeight)) || math.IsInf(float64(a.lineHeight), 0) || a.lineHeight < 0 || a.lineHeight > maxMarkdownFontSize*4 {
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

func readMarkdownSource(ptr unsafe.Pointer, s *scope) (string, int32) {
	if ptr == nil {
		return "", statusInvalidArg
	}
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrReserved)) != 0 {
		return "", statusInvalidArg
	}
	length := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen))
	if length == 0 {
		return "", statusOK
	}
	if int(length) > maxMarkdownSourceBytes {
		return "", statusLimit
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	if data == nil {
		return "", statusInvalidArg
	}
	raw := unsafe.Slice((*byte)(data), int(length))
	if !utf8.Valid(raw) {
		return "", statusInvalidArg
	}
	return string(raw), statusOK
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
	layout, hasLayout := s.takeLayout()
	styleMod, hasStyle := s.takeStyle()
	drawMod, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	a, code := readMarkdownArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if !validMarkdownStateOut(out) {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	source, code := readMarkdownSource(a.sourcePtr, s)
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
		var lcode int32
		label, lcode = readDisplayStr(a.labelPtr, s)
		if lcode != statusOK {
			return lcode
		}
		if label == "" {
			label = "Markdown"
		}
	}
	s.setKey(a.key)

	id := s.scrollElementID(a.key)
	inst := s.inst
	if inst.markdowns == nil {
		inst.markdowns = make(map[string]*markdownEntry, 8)
	}
	entry := inst.markdowns[id]
	if entry == nil {
		if len(inst.markdowns) >= maxMarkdownEntries {
			pruneStaleMarkdowns(inst)
		}
		entry = &markdownEntry{link: -1}
		entry.sizer.entry = entry
		entry.input = ui.Handlers{
			Role: gfx.RoleGroup,
			Pointer: func(event gfx.PointerEvent) gfx.EventResult {
				return handleMarkdownPointer(entry, event)
			},
		}
		inst.markdowns[id] = entry
	}
	entry.declaredDraw = inst.drawSeq

	if entry.source != source {
		entry.source = source
		entry.doc = markdown.Document{}
		entry.doc.Parse(source)
		entry.laid = false
		entry.selection = ui.TextRange{}
		entry.pressed = false
		entry.moved = false
		entry.link = -1
	}

	theme := currentTheme()
	fontSize := a.fontSize
	if fontSize == 0 {
		fontSize = theme.Metrics.FontSizeS
	}
	lineHeight := a.lineHeight
	if lineHeight == 0 {
		lineHeight = fontSize * 1.5
	}
	mdStyle := components.MarkdownStyle{
		Size:       fontSize,
		LineHeight: lineHeight,
	}
	if entry.style.Size != mdStyle.Size || entry.style.LineHeight != mdStyle.LineHeight {
		entry.style = mdStyle
		entry.laid = false
	}
	entry.draw = func(dc *ui.DrawContext) {
		clip := dc.Rect
		for _, parent := range dc.Canvas.Clips() {
			b := parent.Bounds
			x, y := max(clip.X, b.X), max(clip.Y, b.Y)
			clip = gfx.Rect{
				X:      x,
				Y:      y,
				Width:  max(min(clip.X+clip.Width, b.X+b.Width)-x, 0),
				Height: max(min(clip.Y+clip.Height, b.Y+b.Height)-y, 0),
			}
		}
		if clip.Width <= 0 || clip.Height <= 0 {
			return
		}
		look := components.MarkdownLookFor(*theme)
		entry.view.Paint(dc.Canvas, components.MarkdownPaint{
			Look:      look,
			X:         dc.Rect.X,
			Y:         dc.Rect.Y,
			Clip:      clip,
			Links:     entry.input.Parts(),
			Selection: entry.selection,
		})
	}

	entry.canvas, entry.id = ui.Canvas(), ui.ID()
	var control ui.Box
	box := ui.CustomLayout(&entry.sizer).FillWidth().MinWidth(0).Children(func() {
		ui.Part("body")
		control = ui.Control(label, &entry.input).
			HitWith(entry.id, label, gfx.HitOptions{Role: gfx.RoleGroup, Cursor: gfx.PointerCursorText}).
			Draw(entry.draw)
	})
	if control.Shortcut(ui.Primary, "a") {
		entry.selection = ui.TextRange{Focus: entry.view.TextLen()}
	}
	if control.Shortcut(ui.Primary, "c") {
		if selected := entry.view.SelectedText(entry.selection); selected != "" {
			if clip := s.page.Clipboard(); clip != nil {
				_ = clip.SetClipboardText(selected)
			}
		}
	}
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, styleMod)
	}
	box = s.applyDraw(box, drawMod, hasDraw)

	if out != nil {
		var flags uint32
		if entry.selection.Anchor != entry.selection.Focus {
			flags |= markdownFlagHasSelection
		}
		linkOff := abiOffsetVivaMarkdownStateClickedLink
		*(*uintptr)(unsafe.Add(out, linkOff+abiOffsetVivaStrData)) = 0
		*(*uint32)(unsafe.Add(out, linkOff+abiOffsetVivaStrLen)) = 0
		*(*uint32)(unsafe.Add(out, linkOff+abiOffsetVivaStrReserved)) = 0
		if entry.pendingLink != "" {
			link := entry.pendingLink
			entry.pendingLink = ""
			linkSnap, bcode := s.borrows.snapshot(link)
			if bcode != statusOK {
				return bcode
			}
			flags |= markdownFlagLinkClicked
			if linkSnap != nil {
				*(*uintptr)(unsafe.Add(out, linkOff+abiOffsetVivaStrData)) = linkSnap.ptr()
				*(*uint32)(unsafe.Add(out, linkOff+abiOffsetVivaStrLen)) = linkSnap.length()
			}
		}
		*(*uint32)(unsafe.Add(out, abiOffsetVivaMarkdownStateFlags)) = flags
	}
	return statusOK
}

func pruneStaleMarkdowns(inst *Instance) {
	for k, e := range inst.markdowns {
		if e.declaredDraw+2 < inst.drawSeq {
			delete(inst.markdowns, k)
		}
	}
	if len(inst.markdowns) >= maxMarkdownEntries {
		for k := range inst.markdowns {
			delete(inst.markdowns, k)
			if len(inst.markdowns) < maxMarkdownEntries {
				break
			}
		}
	}
}

func handleMarkdownPointer(entry *markdownEntry, event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		entry.pressed, entry.moved, entry.press, entry.link = true, false, at, -1
		if index, ok := event.Target.In(entry.input.Parts()); ok {
			entry.link = index
		}
		if offset, ok := entry.view.OffsetAt(at); ok {
			switch {
			case event.ClickCount >= 3:
				entry.selection = markdownLineRangeAt(entry.view.PlainText(), offset)
			case event.ClickCount == 2:
				entry.selection = markdownWordRangeAt(entry.view.PlainText(), offset)
			case event.Modifiers&gfx.ModifierShift != 0:
				entry.selection.Focus, entry.moved = offset, true
			default:
				entry.selection = ui.TextRange{Anchor: offset, Focus: offset}
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true, Focus: entry.id}
	case gfx.PointerMove:
		if !entry.pressed {
			return gfx.EventResult{}
		}
		if math.Abs(float64(at.X-entry.press.X)) >= 3 || math.Abs(float64(at.Y-entry.press.Y)) >= 3 {
			entry.moved = true
		}
		if entry.moved {
			if offset, ok := entry.view.OffsetAt(at); ok {
				entry.selection.Focus = offset
			}
		}
		return gfx.EventResult{Handled: true, Repaint: entry.moved}
	case gfx.PointerUp:
		if !entry.pressed {
			return gfx.EventResult{}
		}
		entry.pressed = false
		if !entry.moved && event.ClickCount <= 1 && entry.link >= 0 {
			if index, ok := event.Target.In(entry.input.Parts()); ok && index == entry.link {
				if parsed, err := url.Parse(entry.view.Link(index)); err == nil &&
					(parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
					entry.pendingLink = parsed.String()
				}
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func markdownIsWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func markdownWordRangeAt(text string, offset int) ui.TextRange {
	if len(text) == 0 {
		return ui.TextRange{}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	if offset == len(text) && offset > 0 {
		_, size := utf8.DecodeLastRuneInString(text)
		offset -= size
	}
	r, size := utf8.DecodeRuneInString(text[offset:])
	if size == 0 {
		return ui.TextRange{Anchor: offset, Focus: offset}
	}
	wantWord := markdownIsWordRune(r)
	start := offset
	for start > 0 {
		pr, ps := utf8.DecodeLastRuneInString(text[:start])
		if ps == 0 || markdownIsWordRune(pr) != wantWord || pr == '\n' {
			break
		}
		start -= ps
	}
	end := offset + size
	for end < len(text) {
		nr, ns := utf8.DecodeRuneInString(text[end:])
		if ns == 0 || markdownIsWordRune(nr) != wantWord || nr == '\n' {
			break
		}
		end += ns
	}
	return ui.TextRange{Anchor: start, Focus: end}
}

func markdownLineRangeAt(text string, offset int) ui.TextRange {
	if len(text) == 0 {
		return ui.TextRange{}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	start := offset
	for start > 0 && text[start-1] != '\n' {
		start--
	}
	end := offset
	for end < len(text) && text[end] != '\n' {
		end++
	}
	return ui.TextRange{Anchor: start, Focus: end}
}
