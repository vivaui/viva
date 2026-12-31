package gfx

import (
	"strings"

	"github.com/vivaui/viva/internal/textmetrics"
)

// TextRow is one row of a wrapped text: the bytes value[Start:End], where Start
// is a place a row can begin and End is where it stops, before the line break
// that ends it or, where the text wrapped, at the start of the next row. The
// spaces a row ends with are part of it, left hanging past the edge as a browser
// does, so every byte of the text but its line breaks belongs to exactly one row
// and a text field can put its caret on any of them.
type TextRow struct{ Start, End int }

// WrapRow returns the row of value that begins at from, and where the next one
// begins (-1 when this is the last). from is 0 or the next of a previous call.
// Rows break where WrapLines breaks lines (see there), at font size size and
// weight, and at every newline in the text, which belongs to no row: a text
// ending in a newline ends with an empty row. A width of zero or less never
// wraps, so each paragraph is a row. Nothing is allocated, so a caller that
// needs only the rows in view can ask for them one at a time.
func (canvas *Canvas) WrapRow(value string, from int, size, weight, width float32) (row TextRow, next int) {
	return wrapRow(canvas, value, from, lineFont{size: size, weight: weight}, width)
}

// WrapRowEstimate is WrapRow with the widths taken from the reference metrics a canvas
// without a text engine measures with, instead of the platform's shaped text. It shapes
// nothing, so it costs a small part of WrapRow, and its rows are the platform's wherever
// the two agree on whether a line fits and near them elsewhere: what a view of a long text
// takes for the rows it does not show, wrapping the ones it shows with the canvas.
//
//	row, next := gfx.WrapRowEstimate(text, from, 13, gfx.WeightRegular, width)
func WrapRowEstimate(value string, from int, size, weight, width float32) (row TextRow, next int) {
	return wrapRow(referenceMeasure{}, value, from, lineFont{size: size, weight: weight}, width)
}

// WrapRowStyle is WrapRow with the font of style, including a fixed-pitch face.
func (canvas *Canvas) WrapRowStyle(value string, from int, style TextStyle, width float32) (row TextRow, next int) {
	return wrapRow(canvas, value, from, fontOf(style), width)
}

// WrapRowEstimateStyle uses reference metrics to estimate WrapRowStyle without shaping.
func WrapRowEstimateStyle(value string, from int, style TextStyle, width float32) (row TextRow, next int) {
	return wrapRow(referenceMeasure{}, value, from, fontOf(style), width)
}

func wrapRow(measure lineMeasure, value string, from int, font lineFont, width float32) (row TextRow, next int) {
	from = max(0, min(from, len(value)))
	end := len(value)
	if newline := strings.IndexByte(value[from:], '\n'); newline >= 0 {
		end = from + newline
	}
	next = -1
	if end < len(value) {
		next = end + 1
	}
	if end > from && value[end-1] == '\r' {
		end--
	}
	if width <= 0 {
		return TextRow{Start: from, End: end}, next
	}
	line := value[from:end]
	if _, estimate := measure.(referenceMeasure); estimate && !font.mono && !font.tabular {
		if n, ok := textmetrics.FitWords(line, font.size, font.weight, width); ok {
			if n < len(line) {
				next = from + n
			}
			return TextRow{Start: from, End: from + n}, next
		}
	}
	fit, all, _ := fitPrefix(measure, line, font, width)
	if all {
		return TextRow{Start: from, End: end}, next
	}
	cut := breakPoint(line, fit)
	cut += len(line[cut:]) - len(trimSpaceLeft(line[cut:])) // the spaces after the break hang on this row
	if from+cut >= end {
		return TextRow{Start: from, End: end}, next
	}
	return TextRow{Start: from, End: from + cut}, from + cut
}

// WrapRows appends the rows of value to dst (see WrapRow). Painting a text one
// row to a Label, with the rows in hand, is how an editor maps between a byte
// offset and a place on the screen.
func (canvas *Canvas) WrapRows(dst []TextRow, value string, size, weight, width float32) []TextRow {
	return canvas.WrapRowsStyle(dst, value, TextStyle{Size: size, Weight: weight}, width)
}

// WrapRowsStyle keeps WrapRows' source byte ranges while measuring each row in
// style, as TextWidthStyle does. It preserves line breaks and hanging spaces.
func (canvas *Canvas) WrapRowsStyle(dst []TextRow, value string, style TextStyle, width float32) []TextRow {
	for from := 0; from >= 0; {
		var row TextRow
		row, from = wrapRow(canvas, value, from, fontOf(style), width)
		dst = append(dst, row)
	}
	return dst
}
