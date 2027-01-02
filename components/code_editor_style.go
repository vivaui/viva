package components

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// CodeEditorStyle is the look of an editor whose design is not the theme's, such
// as one that follows a syntax color scheme. A zero color or size keeps what the
// theme gives.
// Its caret also shows at the end of a selection, and the current line is not marked
// while there is one.
type CodeEditorStyle struct {
	// Flush lets the editor fill its box as a pane does, however low that is: no
	// border, and no space above the first row and below the last.
	Flush bool
	// LineHeight is the height of a row; zero is one and a half times FontSize.
	LineHeight float32
	// NaturalPitch sets the characters at the font's own advance instead of one that
	// is a whole number of pixels, so lines are as long as in a browser.
	NaturalPitch bool
	// Foreground is the color of text without a syntax color.
	Foreground gfx.Color
	// Background is what the editor is painted on.
	Background gfx.Color
	// CurrentLine tints the row of the caret, the gutter included.
	CurrentLine gfx.Color
	// LineNumber and CurrentLineNumber color the digits in the gutter.
	LineNumber, CurrentLineNumber gfx.Color
	// GutterBorder paints a hairline between the gutter and the text.
	GutterBorder gfx.Color
	// Selection is painted behind selected text, which then keeps its syntax
	// colors.
	Selection gfx.Color
	// Bracket fills a matched pair of brackets, outlined in the text's color.
	Bracket gfx.Color
	// Match and CurrentMatch are painted behind Marks and CurrentMark.
	Match, CurrentMatch gfx.Color
	// TextInset is the space between the gutter and the text.
	TextInset float32
	// Bars is the scrollbars' geometry, whose Size is the strip one takes beside the
	// text, and Thumb their color.
	Bars  ScrollBarStyle
	Thumb gfx.Color
	// ScrollPastEnd lets the last line be scrolled up to the top.
	ScrollPastEnd bool
}

// CodeEditorFrame outlines the lines a byte range of Value covers with one
// rectangle, as wide as the widest of them: the statement a command would run.
type CodeEditorFrame struct {
	Span  text.Span
	Color gfx.Color
}

// codeFrameMaxRows is the tallest range that is framed. Finding the widest row
// visits all of them at every paint.
const codeFrameMaxRows = 2000

// colorOr is color, or fallback when color was left out.
func colorOr(color, fallback gfx.Color) gfx.Color {
	if color.Alpha == 0 {
		return fallback
	}
	return color
}

// frames paints the outlines over the text, two pixels outside of it.
func (paint *codePaint) frames(frames []CodeEditorFrame) {
	editor := paint.editor
	for _, frame := range frames {
		start, end := textareaRange(paint.value, frame.Span.Start, frame.Span.End)
		if start >= end {
			continue
		}
		first, last := editor.rowOf(start), editor.rowOf(end)
		if last-first >= codeFrameMaxRows {
			continue
		}
		left, right := editor.columnOf(editor.rows[first], start), 0
		if last > first {
			left = 0
		}
		for index := first; index <= last; index++ {
			cells := int(editor.rows[index].cells)
			if index == last {
				cells = editor.columnOf(editor.rows[index], end)
			}
			right = max(right, cells)
		}
		gap := paint.boxTop - 2
		x := editor.content.X - editor.scrollX - 2
		y := editor.content.Y - editor.scrollY
		paint.canvas.RoundedOutline(gfx.Rect{
			X:      x + float32(left)*paint.cellWidth,
			Y:      y + float32(first)*paint.lineHeight + gap,
			Width:  float32(right-left)*paint.cellWidth + 4,
			Height: float32(last-first)*paint.lineHeight + paint.cellHeight + 4,
		}, 2, 1, frame.Color)
	}
}

// gutterMarker paints what a line has in the marker lane.
func (paint *codePaint) gutterMarker(marker CodeEditorGutterMarker, lane gfx.Rect) {
	color := marker.Color
	hovered := !marker.ID.IsZero() && paint.canvas.Hovered() == marker.ID
	if hovered {
		color = colorOr(marker.HoverColor, color)
	}
	if paint.editor.disabled {
		color.Alpha *= 0.5
	}
	centered := func(size float32) gfx.Rect {
		return gfx.Rect{X: lane.X + (lane.Width-size)/2, Y: lane.Y + (lane.Height-size)/2, Width: size, Height: size}
	}
	if marker.Icon == nil {
		dot := centered(lane.Height * 0.4)
		paint.canvas.Rounded(dot, dot.Width/2, color)
		return
	}
	disc := centered(min(24, lane.Height, lane.Width))
	background := marker.Background
	if hovered {
		background = colorOr(marker.HoverBackground, background)
	}
	paint.canvas.Rounded(disc, disc.Width/2, background)
	paint.canvas.DrawIcon(*marker.Icon, centered(min(14, disc.Width*0.7)), color)
	if marker.Badge.Alpha > 0 {
		badge := gfx.Rect{X: disc.X + disc.Width - 8, Y: disc.Y + disc.Height - 8, Width: 9, Height: 9}
		ring := badge.Inset(gfx.All(-1))
		paint.canvas.Rounded(ring, ring.Width/2, gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 0.9})
		paint.canvas.Rounded(badge, badge.Width/2, marker.Badge)
		if marker.BadgeIcon != nil {
			paint.canvas.DrawIcon(*marker.BadgeIcon, badge.Inset(gfx.All(1)), gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
		}
	}
}

// caretBar is where the caret at x is painted in the row at y. A row that is
// taller than its design's text is filled by the caret.
func (paint *codePaint) caretBar(x, y float32) gfx.Rect {
	if paint.fullCaret {
		return gfx.Rect{X: x, Y: y, Width: paint.caretWidth, Height: paint.lineHeight}
	}
	return gfx.Rect{X: x, Y: y + paint.boxTop, Width: paint.caretWidth, Height: paint.cellHeight}
}

// outline draws a line around the bytes of a row from start to end.
func (paint *codePaint) outline(walker *columnWalker, start, end int, left, y float32, color gfx.Color) {
	x := left + float32(walker.column(start))*paint.cellWidth
	paint.canvas.RoundedOutline(gfx.Rect{
		X: x, Y: y + paint.boxTop,
		Width: left + float32(walker.column(end))*paint.cellWidth - x, Height: paint.cellHeight,
	}, 2, 1, color)
}
