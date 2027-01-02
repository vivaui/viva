//go:build darwin || linux || windows

package capi

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

const (
	maxTextSelectionSpans = 128
	maxTextWrapLines      = 64
	maxTextListBytes      = 256 * 1024
)

// textStyle reads the VivaTextStyle embedded at base in a text measurement
// argument struct. It answers the style the matching paint op would draw with:
// font_size 0 takes the theme body size, as the paint ops do.
func (p *paintScope) textStyle(argsPtr unsafe.Pointer, base uint32) (gfx.TextStyle, bool) {
	flags := *(*uint32)(unsafe.Add(argsPtr, base+abiOffsetVivaTextStyleFlags))
	monoFace := *(*uint32)(unsafe.Add(argsPtr, base+abiOffsetVivaTextStyleMonoFace))
	fontSize := *(*float32)(unsafe.Add(argsPtr, base+abiOffsetVivaTextStyleFontSize))
	weight := *(*float32)(unsafe.Add(argsPtr, base+abiOffsetVivaTextStyleWeight))
	if flags&^(textMono|textItalic) != 0 || !validMonoFaceValue(monoFace) ||
		!finiteInRange(fontSize, 0, maxPaintFontSize) || !finiteInRange(weight, 0, maxPaintWeight) {
		return gfx.TextStyle{}, false
	}
	if fontSize == 0 {
		fontSize = p.theme.Metrics.FontSizeM
	}
	return gfx.TextStyle{
		Size:     fontSize,
		Weight:   weight,
		Italic:   flags&textItalic != 0,
		Mono:     flags&textMono != 0,
		MonoFace: gfx.MonoFace(monoFace),
	}, true
}

// writeTextList writes items into the caller buffer as a VivaTextList payload:
// for each item a native uint32_t byte length, that many UTF-8 bytes, then
// zero padding to the next 4-byte boundary. A missing or too-small buffer
// reports the item count and required payload size with VIVA_ERR_LIMIT.
func writeTextList(out, buffer unsafe.Pointer, capacity uint32, items []string, outSize uint32) int32 {
	if out == nil {
		return rejectPaintInvalid(statusInvalidArg)
	}
	size := *(*uint32)(out)
	if size < outSize || size > maxArgsSize {
		return rejectPaintInvalid(statusInvalidArg)
	}
	var total uint64
	for _, item := range items {
		n := uint64(4 + len(item))
		total += (n + 3) &^ 3
	}
	if total > maxTextListBytes {
		return rejectPaintInvalid(statusLimit)
	}
	payload := uint32(total)
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextListCount)) = uint32(len(items))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextListBytes)) = payload
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextListReserved)) = 0
	if payload == 0 {
		return statusOK
	}
	if buffer == nil || capacity < payload {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	dst := unsafe.Slice((*byte)(buffer), payload)
	off := uint32(0)
	for _, item := range items {
		n := uint32(len(item))
		copy(dst[off:off+4], unsafe.Slice((*byte)(unsafe.Pointer(&n)), 4))
		off += 4
		copy(dst[off:], item)
		off += n
		for off%4 != 0 {
			dst[off] = 0
			off++
		}
	}
	return statusOK
}

// apiTextWidth writes the width of one styled line in logical pixels.
func apiTextWidth(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || !paintArgsValid(argsPtr, abiSizeVivaTextWidthArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextWidthArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	style, ok := p.textStyle(argsPtr, abiOffsetVivaTextWidthArgsStyle)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextWidthArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return code
	}
	*(*float32)(out) = p.canvas.TextWidthStyle(text, style)
	stats.textWidth.Add(1)
	return statusOK
}

// apiTextCaret writes the x of the caret at a byte offset of one styled line.
func apiTextCaret(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || !paintArgsValid(argsPtr, abiSizeVivaTextCaretArgs) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	offset := *(*int32)(unsafe.Add(argsPtr, abiOffsetVivaTextCaretArgsOffset))
	if offset < 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	style, ok := p.textStyle(argsPtr, abiOffsetVivaTextCaretArgsStyle)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextCaretArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return code
	}
	*(*float32)(out) = p.canvas.TextCaretStyle(text, style, int(offset))
	stats.textCaret.Add(1)
	return statusOK
}

// apiTextHit hit-tests one styled line at x.
func apiTextHit(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || !paintArgsValid(argsPtr, abiSizeVivaTextHitArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextHitArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextHitArgsReserved2)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if size := *(*uint32)(out); size < abiSizeVivaTextHit || size > maxArgsSize {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaTextHitArgsX))
	if !finite(x) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	style, ok := p.textStyle(argsPtr, abiOffsetVivaTextHitArgsStyle)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextHitArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return code
	}
	hit := p.canvas.TextHitAtStyle(text, style, x)
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextHitOffset)) = uint32(hit.Offset)
	*(*float32)(unsafe.Add(out, abiOffsetVivaTextHitX)) = hit.X
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextHitReserved)) = 0
	stats.textHit.Add(1)
	return statusOK
}

// apiTextSelection writes the horizontal extents of a selection of one styled
// line into the caller's span array.
func apiTextSelection(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil || !paintArgsValid(argsPtr, abiSizeVivaTextSelectionArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsReserved2)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if size := *(*uint32)(out); size < abiSizeVivaTextSpans || size > maxArgsSize {
		return rejectPaintInvalid(statusInvalidArg)
	}
	start := *(*int32)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsStart))
	end := *(*int32)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsEnd))
	capacity := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsCapacity))
	if start < 0 || end < 0 || capacity > maxTextSelectionSpans {
		return rejectPaintInvalid(statusInvalidArg)
	}
	style, ok := p.textStyle(argsPtr, abiOffsetVivaTextSelectionArgsStyle)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return code
	}
	spans := p.canvas.TextSelectionStyle(nil, text, style, int(start), int(end))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextSpansCount)) = uint32(len(spans))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextSpansReserved)) = 0
	*(*uint32)(unsafe.Add(out, abiOffsetVivaTextSpansReserved2)) = 0
	if len(spans) == 0 {
		stats.textSelection.Add(1)
		return statusOK
	}
	spanPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextSelectionArgsSpans))
	if spanPtr == nil || capacity < uint32(len(spans)) {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	for i, span := range spans {
		at := unsafe.Add(spanPtr, uintptr(i)*abiSizeVivaTextSpan)
		*(*float32)(unsafe.Add(at, abiOffsetVivaTextSpanX)) = span.X
		*(*float32)(unsafe.Add(at, abiOffsetVivaTextSpanWidth)) = span.Width
	}
	stats.textSelection.Add(1)
	return statusOK
}

// apiTextWrap breaks one styled paragraph into lines and writes them as a
// VivaTextList.
func apiTextWrap(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaTextWrapArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsReserved2)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	maxLines := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsMaxLines))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsWidth))
	if maxLines == 0 || maxLines > maxTextWrapLines || !finiteInRange(width, 0, maxPaintExtent) || width == 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	style, ok := p.textStyle(argsPtr, abiOffsetVivaTextWrapArgsStyle)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return code
	}
	lines := p.canvas.WrapLinesStyle(nil, text, style, width, int(maxLines), nil)
	buffer := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsBuffer))
	capacity := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaTextWrapArgsCapacity))
	if code = writeTextList(out, buffer, capacity, lines, abiSizeVivaTextList); code != statusOK {
		return code
	}
	stats.textWrap.Add(1)
	return statusOK
}
