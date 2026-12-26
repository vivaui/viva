//go:build darwin || linux || windows

package capi

import (
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxPaintClips    = 64
	maxPaintTextRuns = 64
	maxFrameDelayNs  = int64(24 * time.Hour)
	maxTexturePixels = 16384
)

func validMonoFaceValue(face uint32) bool {
	if face <= uint32(gfx.MonoClassic) {
		return true
	}
	return int(face-2) < gfx.MonoFaceCount()
}

// apiPaintClip pushes a clip rectangle (optionally rounded) on the paint
// canvas in the current element's local coordinates.
func apiPaintClip(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintClipArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsFlags))
	if flags&^clipRounded != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsHeight))
	radius := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintClipArgsRadius))
	if !localBoundsValid(x, y, width, height) || !finiteInRange(radius, 0, maxPaintRadius) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if p.clips >= maxPaintClips {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	rect := p.localRect(x, y, width, height)
	if flags&clipRounded != 0 {
		p.canvas.ClipRounded(rect, radius)
	} else {
		p.canvas.Clip(rect)
	}
	p.clips++
	stats.paintClip.Add(1)
	return statusOK
}

// apiPaintUnclip pops the clip pushed by the matching VIVA_OP_PAINT_CLIP in the
// same paint callback.
func apiPaintUnclip(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintClipArgs) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if p.clips <= 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.canvas.Unclip()
	p.clips--
	stats.paintUnclip.Add(1)
	return statusOK
}

func readTextRuns(p *paintScope, ptr unsafe.Pointer, count uint32, textLen int) ([]gfx.TextRun, bool) {
	if count == 0 {
		return nil, textLen == 0
	}
	if ptr == nil || count > maxPaintTextRuns {
		return nil, false
	}
	runs := make([]gfx.TextRun, 0, count)
	var totalBytes, lastColumn int32
	for i := uint32(0); i < count; i++ {
		run := (*textRunC)(unsafe.Add(ptr, uintptr(i)*abiSizeVivaTextRun))
		if run.Column < 0 || run.Bytes < 0 || run.Cells < 0 || run.Flags&^textRunMaskAll != 0 ||
			!finiteInRange(run.Weight, 0, maxPaintWeight) ||
			*(*uint32)(unsafe.Add(unsafe.Pointer(run), abiOffsetVivaTextRunReserved)) != 0 {
			return nil, false
		}
		if i > 0 && run.Column < lastColumn {
			return nil, false
		}
		lastColumn = run.Column
		totalBytes += run.Bytes
		if int(totalBytes) > textLen {
			return nil, false
		}
		color, ok := readColorAt(unsafe.Pointer(run), abiOffsetVivaTextRunColor)
		if !ok {
			return nil, false
		}
		resolved := resolveColor(color, p.theme)
		resolved.Alpha *= p.opacity
		runs = append(runs, gfx.TextRun{
			Column:    run.Column,
			Bytes:     run.Bytes,
			Cells:     run.Cells,
			Color:     resolved,
			Weight:    run.Weight,
			Italic:    run.Flags&textRunItalic != 0,
			Underline: run.Flags&textRunUnderline != 0,
			Strike:    run.Flags&textRunStrike != 0,
			Ligatures: run.Flags&textRunLigatures != 0,
		})
	}
	if int(totalBytes) != textLen {
		return nil, false
	}
	return runs, true
}

// apiPaintTextRuns paints one fixed-pitch line on a cell grid with per-run
// colors and styles.
func apiPaintTextRuns(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintTextRunsArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsReserved)) != 0 ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsReserved2)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	flags := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsFlags))
	monoFace := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsMonoFace))
	runCount := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsRunCount))
	if flags&^(textMono|textItalic) != 0 || runCount > maxPaintTextRuns || !validMonoFaceValue(monoFace) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsHeight))
	fontSize := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsFontSize))
	weight := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsWeight))
	cellWidth := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsCellWidth))
	if !localBoundsValid(x, y, width, height) || !finiteInRange(fontSize, 0, maxPaintFontSize) ||
		!finiteInRange(weight, 0, maxPaintWeight) || !finiteInRange(cellWidth, 0, maxPaintExtent) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if fontSize == 0 {
		fontSize = p.theme.Metrics.FontSizeM
	}
	color, ok := p.paintColor(argsPtr, abiOffsetVivaPaintTextRunsArgsColor)
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	textPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsText))
	text, code := p.readText(textPtr)
	if code != statusOK {
		return rejectPaintInvalid(code)
	}
	runsPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsRuns))
	runs, ok := readTextRuns(p, runsPtr, runCount, len(text))
	if !ok {
		return rejectPaintInvalid(statusInvalidArg)
	}
	face := gfx.MonoFace(monoFace)
	if cellWidth == 0 {
		cellWidth, _ = p.canvas.MonoCellSize(fontSize, face)
	}
	identity := gfx.TextIdentity{}
	// A legacy caller chooses its own owner. Never let it impersonate a
	// host-assigned grid owner; an absent hint still draws the same pixels.
	if owner := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsIdentityOwner)); owner != 0 && owner&gridOwnerBit == 0 {
		identity = gfx.TextIdentity{Owner: owner, Item: *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextRunsArgsIdentityItem))}
	}
	style := gfx.TextStyle{
		Size:     fontSize,
		Weight:   weight,
		Italic:   flags&textItalic != 0,
		Color:    color,
		Mono:     flags&textMono != 0,
		MonoFace: face,
	}
	p.canvas.LabelRunsWithIdentity(identity, text, p.localRect(x, y, width, height), style, cellWidth, runs)
	stats.paintTextRuns.Add(1)
	return statusOK
}

// apiMonoCellSize writes one cell's size for the given fixed-pitch face.
func apiMonoCellSize(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaMonoCellArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaMonoCellArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	monoFace := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaMonoCellArgsMonoFace))
	fontSize := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaMonoCellArgsFontSize))
	if !validMonoFaceValue(monoFace) || !finiteInRange(fontSize, 0, maxPaintFontSize) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if out == nil || *(*uint32)(out) < abiSizeVivaMonoCellSize || *(*uint32)(out) > maxArgsSize {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if fontSize == 0 {
		fontSize = p.theme.Metrics.FontSizeM
	}
	width, height := p.canvas.MonoCellSize(fontSize, gfx.MonoFace(monoFace))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaMonoCellSizeReserved)) = 0
	*(*float32)(unsafe.Add(out, abiOffsetVivaMonoCellSizeWidth)) = width
	*(*float32)(unsafe.Add(out, abiOffsetVivaMonoCellSizeHeight)) = height
	stats.monoCell.Add(1)
	return statusOK
}

// apiRequestFrameIn asks the page clock to paint again after delay_ns.
func apiRequestFrameIn(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaRequestFrameArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaRequestFrameArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	delay := *(*int64)(unsafe.Add(argsPtr, abiOffsetVivaRequestFrameArgsDelayNs))
	if delay < 0 || delay > maxFrameDelayNs {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.canvas.RequestFrameIn(time.Duration(delay))
	stats.requestFrame.Add(1)
	return statusOK
}

func colorToC(c gfx.Color) colorC {
	toByte := func(v float32) uint8 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(v*255 + 0.5)
	}
	return colorC{R: toByte(c.Red), G: toByte(c.Green), B: toByte(c.Blue), A: toByte(c.Alpha)}
}

func themeIsDark(theme *ui.Theme) bool {
	luminance := 0.2126*theme.Background.Red + 0.7152*theme.Background.Green + 0.0722*theme.Background.Blue
	return luminance < 0.5
}

// apiTheme writes the current page theme snapshot into out.
func apiTheme(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaThemeArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaThemeArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	if out == nil || *(*uint32)(out) < abiSizeVivaThemeInfo || *(*uint32)(out) > maxArgsSize {
		return rejectPaintInvalid(statusInvalidArg)
	}
	theme := p.theme
	flags := uint32(0)
	if themeIsDark(theme) {
		flags |= themeDark
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaThemeInfoFlags)) = flags
	colors := [...]struct {
		offset uint32
		color  gfx.Color
	}{
		{abiOffsetVivaThemeInfoBackground, theme.Background},
		{abiOffsetVivaThemeInfoForeground, theme.Foreground},
		{abiOffsetVivaThemeInfoCard, theme.Card},
		{abiOffsetVivaThemeInfoCardForeground, theme.CardForeground},
		{abiOffsetVivaThemeInfoCardElevated, theme.CardElevated},
		{abiOffsetVivaThemeInfoPopover, theme.Popover},
		{abiOffsetVivaThemeInfoPopoverForeground, theme.PopoverForeground},
		{abiOffsetVivaThemeInfoMuted, theme.Muted},
		{abiOffsetVivaThemeInfoMutedForeground, theme.MutedForeground},
		{abiOffsetVivaThemeInfoBorder, theme.Border},
		{abiOffsetVivaThemeInfoHover, theme.Hover},
		{abiOffsetVivaThemeInfoInput, theme.Input},
		{abiOffsetVivaThemeInfoPrimary, theme.Primary},
		{abiOffsetVivaThemeInfoPrimaryForeground, theme.PrimaryForeground},
		{abiOffsetVivaThemeInfoSecondary, theme.Secondary},
		{abiOffsetVivaThemeInfoSecondaryForeground, theme.SecondaryForeground},
		{abiOffsetVivaThemeInfoAccent, theme.Accent},
		{abiOffsetVivaThemeInfoAccentForeground, theme.AccentForeground},
		{abiOffsetVivaThemeInfoRing, theme.Ring},
		{abiOffsetVivaThemeInfoSuccess, theme.Success},
		{abiOffsetVivaThemeInfoDanger, theme.Danger},
		{abiOffsetVivaThemeInfoDangerForeground, theme.DangerForeground},
		{abiOffsetVivaThemeInfoWarning, theme.WarningColor()},
		{abiOffsetVivaThemeInfoInfo, theme.InfoColor()},
	}
	for _, entry := range colors {
		c := colorToC(entry.color)
		*(*colorC)(unsafe.Add(out, entry.offset)) = c
	}
	stats.themeQuery.Add(1)
	return statusOK
}

// apiPaintTexture paints a GPU texture the plugin produced (an IOSurface on
// macOS, an NT shared handle on Windows) in the element's local coordinates.
func apiPaintTexture(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintTextureArgs) ||
		*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsReserved)) != 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}
	handle := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsHandle))
	textureID := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsTextureID))
	x := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsX))
	y := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsY))
	width := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsWidth))
	height := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsHeight))
	fade := *(*float32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsFade))
	version := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsVersion))
	pixelWidth := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsPixelWidth))
	pixelHeight := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaPaintTextureArgsPixelHeight))
	if handle == 0 || textureID == 0 ||
		!localBoundsValid(x, y, width, height) || !finiteInRange(fade, 0, 1) ||
		pixelWidth == 0 || pixelWidth > maxTexturePixels ||
		pixelHeight == 0 || pixelHeight > maxTexturePixels {
		return rejectPaintInvalid(statusInvalidArg)
	}
	p.canvas.DrawTexture(&gfx.NativeTexture{
		ID: textureID, Handle: uintptr(handle),
		Width: int(pixelWidth), Height: int(pixelHeight), Version: version,
	}, p.localRect(x, y, width, height), fade)
	stats.paintTexture.Add(1)
	return statusOK
}
