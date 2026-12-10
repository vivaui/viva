package gfx

import (
	"cmp"
	"slices"

	"github.com/vivaui/viva/internal/textmetrics"
)

// FittedMonoLine holds the shaped geometry of one bidirectional fixed-pitch line.
// Its zero value is ready to use; it is not safe for concurrent use.
type FittedMonoLine struct {
	carets []FittedMonoCaret
	value  string
	cell   float32
	cells  int
}

// Fit prepares the same fitted line for painting and geometry. False leaves the
// caller to use its normal, unfitted presentation.
func (line *FittedMonoLine) Fit(canvas *Canvas, value string, style TextStyle) bool {
	line.value, line.carets = "", line.carets[:0]
	if canvas == nil || !style.Mono || value == "" || int64(len(value)) > 1<<31-1 || !textmetrics.Bidirectional(value) {
		return false
	}
	cell, _ := canvas.MonoCellSize(style.Size, style.MonoFace)
	cells := monoTextCells(value)
	if cell <= 0 || cells <= 0 || int64(cells) > int64(1<<31-1) {
		return false
	}
	carets, ok := canvas.FittedBidiMonoCarets(line.carets, value, style, float32(cells)*cell)
	if !ok || len(carets) < 2 || carets[0].Offset != 0 || carets[len(carets)-1].Offset != len(value) {
		return false
	}
	line.value, line.cell, line.cells, line.carets = value, cell, cells, carets
	return true
}

// Label paints the complete fitted line, preserving shaping across selection clips.
// Canvas and font style must match the successful Fit; the color may differ.
func (line *FittedMonoLine) Label(canvas *Canvas, bounds Rect, style TextStyle) {
	run := TextRun{Bytes: int32(len(line.value)), Cells: int32(line.cells), Color: style.Color, Weight: style.Weight, Italic: style.Italic, Ligatures: true}
	canvas.LabelRuns(line.value, bounds, style, line.cell, []TextRun{run})
}

// Caret returns the primary visual edge of the byte boundary.
func (line *FittedMonoLine) Caret(offset int) float32 {
	at, exact := slices.BinarySearchFunc(line.carets, offset, func(c FittedMonoCaret, offset int) int {
		return cmp.Compare(c.Offset, offset)
	})
	if !exact {
		at = max(0, at-1)
	}
	if at == 0 {
		return line.carets[0].Leading
	}
	return line.carets[at].Trailing
}

// Hit returns both the byte boundary and the visual edge nearest x.
func (line *FittedMonoLine) Hit(x float32) TextHit {
	best := TextHit{Offset: line.carets[0].Offset, X: line.carets[0].Leading}
	gap := float32(-1)
	for i := 0; i+1 < len(line.carets); i++ {
		leading, trailing := line.carets[i].Leading, line.carets[i+1].Trailing
		left, right := min(leading, trailing), max(leading, trailing)
		if left == right {
			continue
		}
		distance := max(left-x, x-right, 0)
		if gap >= 0 && distance >= gap {
			continue
		}
		position, boundary := leading, i
		if max(x-trailing, trailing-x) < max(x-leading, leading-x) {
			position, boundary = trailing, i+1
		}
		best, gap = TextHit{Offset: line.carets[boundary].Offset, X: position}, distance
		if gap == 0 {
			break
		}
	}
	return best
}

// Selection appends the visual spans of the byte range [start, end).
func (line *FittedMonoLine) Selection(dst []TextSpan, start, end int) []TextSpan {
	if start > end {
		start, end = end, start
	}
	if start == end {
		return dst
	}
	first := len(dst)
	for i := 0; i+1 < len(line.carets); i++ {
		if line.carets[i].Offset >= end {
			break
		}
		if line.carets[i+1].Offset <= start {
			continue
		}
		a, b := line.carets[i].Leading, line.carets[i+1].Trailing
		if a != b {
			dst = append(dst, TextSpan{X: min(a, b), Width: max(a, b) - min(a, b)})
		}
	}
	spans := dst[first:]
	slices.SortFunc(spans, func(a, b TextSpan) int { return cmp.Compare(a.X, b.X) })
	kept := dst[:first]
	for _, span := range spans {
		if n := len(kept); n > first && span.X <= kept[n-1].X+kept[n-1].Width+0.001 {
			last := &kept[n-1]
			last.Width = max(last.X+last.Width, span.X+span.Width) - last.X
		} else {
			kept = append(kept, span)
		}
	}
	return kept
}
