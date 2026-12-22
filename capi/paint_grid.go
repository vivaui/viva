//go:build darwin || linux || windows

package capi

import (
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

const gridOwnerBit = 1 << 31

var nextGridOwner atomic.Uint64

type gridRow struct {
	identity gfx.TextIdentity
	bounds   gfx.Rect
	text     string
	runs     []gfx.TextRun
}

// apiPaintGrid stages all rows before touching the canvas. Apart from the
// dispatch itself, a rejected batch consumes no paint budget or identities.
func apiPaintGrid(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	p, code := lookupPaintCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !paintArgsValid(argsPtr, abiSizeVivaPaintGridArgs) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	a := (*paintGridArgsC)(argsPtr)
	if a.Reserved != 0 || !validMonoFaceValue(a.MonoFace) ||
		!finiteInRange(a.FontSize, 0, maxPaintFontSize) || !finiteInRange(a.CellWidth, 0, maxPaintExtent) {
		return rejectPaintInvalid(statusInvalidArg)
	}
	// The dispatch has already paid for the first row.
	extra := max(0, int(a.LineCount)-1)
	if a.LineCount > gridMaxLines-p.gridLines || extra > maxPaintOpsPerCallback-p.ops {
		return rejectPaintInvalid(statusLimit)
	}
	if a.LineCount != 0 && a.Lines == nil {
		return rejectPaintInvalid(statusInvalidArg)
	}
	lines := unsafe.Slice(a.Lines, a.LineCount)
	var count uint32
	remaining := uint32(maxTextBytes - p.textBytes)
	for i := range lines {
		line := &lines[i]
		if line.RunCount > gridMaxRuns-p.gridRuns-count || line.Text.Len > remaining {
			return rejectPaintInvalid(statusLimit)
		}
		if line.Reserved != 0 || line.Text.Reserved != 0 || (line.RunCount != 0 && line.Runs == nil) ||
			line.RunCount > line.Text.Len || (line.RunCount == 0 && line.Text.Len != 0) ||
			!localBoundsValid(line.X, line.Y, line.Width, line.Height) {
			return rejectPaintInvalid(statusInvalidArg)
		}
		remaining -= line.Text.Len
		count += line.RunCount
	}

	style := gfx.TextStyle{Size: a.FontSize, Mono: true, MonoFace: gfx.MonoFace(a.MonoFace), Color: p.theme.Foreground}
	if style.Size == 0 {
		style.Size = p.theme.Metrics.FontSizeM
	}
	cell := a.CellWidth
	if cell == 0 {
		cell, _ = p.canvas.MonoCellSize(style.Size, style.MonoFace)
	}
	if !finiteInRange(cell, 0, maxPaintExtent) || cell == 0 {
		return rejectPaintInvalid(statusInvalidArg)
	}

	rows := make([]gridRow, len(lines))
	runs := make([]gfx.TextRun, count)
	reader := paintScope{textBytes: p.textBytes}
	items := make(map[uint64]bool, len(lines))
	for i := range lines {
		line, row := &lines[i], &rows[i]
		if id := line.Item; id != 0 {
			if p.gridItems[id] || items[id] {
				return rejectPaintInvalid(statusInvalidArg)
			}
			items[id] = true
			row.identity = gfx.TextIdentity{Owner: p.inst.gridOwner, Item: id}
		}
		row.bounds = p.localRect(line.X, line.Y, line.Width, line.Height)
		row.text, code = reader.readText(unsafe.Pointer(&line.Text))
		if code != statusOK {
			return rejectPaintInvalid(code)
		}
		row.runs, runs = runs[:line.RunCount], runs[line.RunCount:]
		if !p.readGridRuns(line.Runs, row, cell) {
			return rejectPaintInvalid(statusInvalidArg)
		}
	}

	for _, row := range rows {
		p.canvas.LabelRunsWithIdentity(row.identity, row.text, row.bounds, style, cell, row.runs)
	}
	if p.gridItems == nil {
		p.gridItems = items
	} else {
		for id := range items {
			p.gridItems[id] = true
		}
	}
	p.ops += extra
	p.textBytes = reader.textBytes
	p.gridLines += uint32(len(rows))
	p.gridRuns += count
	stats.paintGrid.Add(1)
	stats.paintGridLines.Add(int64(len(rows)))
	stats.paintGridRuns.Add(int64(count))
	return statusOK
}

func (p *paintScope) readGridRuns(ptr *gridRunC, row *gridRow, cell float32) bool {
	var column, offset uint32
	for i, r := range unsafe.Slice(ptr, len(row.runs)) {
		if r.Column < column || r.Column >= gridMaxColumns || r.Cells == 0 || r.Cells > gridMaxColumns-r.Column ||
			r.Bytes == 0 || r.Bytes > uint32(len(row.text))-offset || r.Flags&^textRunMaskAll != 0 ||
			!finiteInRange(r.Weight, 0, maxPaintWeight) {
			return false
		}
		column = r.Column + r.Cells
		offset += r.Bytes
		// readText validated the whole string; a boundary cannot split a rune.
		if float32(column)*cell > maxPaintExtent || (int(offset) < len(row.text) && !utf8.RuneStart(row.text[offset])) {
			return false
		}
		c, ok := readColorAt(unsafe.Pointer(&r), abiOffsetVivaGridRunColor)
		if !ok {
			return false
		}
		color := resolveColor(c, p.theme)
		// The draw palette already carries inherited opacity. Only literal
		// colors bypass that palette and need the fade here.
		if c.token == 0 {
			color.Alpha *= p.opacity
		}
		row.runs[i] = gfx.TextRun{
			Column: int32(r.Column), Bytes: int32(r.Bytes), Cells: int32(r.Cells),
			Color: color, Weight: r.Weight, Italic: r.Flags&textRunItalic != 0,
			Underline: r.Flags&textRunUnderline != 0, Strike: r.Flags&textRunStrike != 0,
			Ligatures: r.Flags&textRunLigatures != 0,
		}
	}
	return int(offset) == len(row.text)
}
