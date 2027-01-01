package components

import (
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// CodeEditorRun colors and slants one byte range of a line without changing its
// text geometry: Italic draws the range in the italic face of the line's
// fixed-pitch font, as a comment is drawn in an editor. Runs are ordered and
// non-overlapping; invalid and overlapping spans are ignored.
type CodeEditorRun struct {
	Start, End int
	Color      gfx.Color
	Italic     bool
}

// CodeEditorMarkLayer paints colored byte ranges behind the text. Spans are
// sorted, disjoint ranges of Value, as Marks is; layers may overlap each other.
// A zero color is invisible. The caller owns the spans and updates them on edits.
type CodeEditorMarkLayer struct {
	Spans []text.Span
	Color gfx.Color
	// Outline, when set, is drawn around each range inside its fill.
	Outline gfx.Color
}

// CodeEditorCaret paints a secondary caret at a byte offset, optionally beyond a line end.
type CodeEditorCaret struct {
	Offset       int
	VirtualCells int
}

type codeExtraCaret struct {
	row, column int
	x           float32
	shaped      bool
}

// CodeEditorGutterMarker decorates one zero-based logical line with a dot in the
// gutter. A nonzero ID exposes that line's marker lane as a button; the caller
// owns the ID and handles clicks through the canvas. Markers are sorted by Line
// and unique; a wrapped line paints and exposes its marker only once. They follow
// logical line numbers, not edits, so the caller updates the slice when lines are
// inserted or removed. Unsorted or repeated lines are not painted or hit-tested.
type CodeEditorGutterMarker struct {
	Line  int
	ID    gfx.ID
	Color gfx.Color
	Label string
	// Icon replaces the dot, on a disc of Background. HoverColor and
	// HoverBackground, when set, show that a marker with an ID can be pressed.
	Icon                                    *gfx.Icon
	Background, HoverColor, HoverBackground gfx.Color
	// Badge, when set, is a small disc at the corner of an Icon with BadgeIcon in
	// white: how the last run of the line ended.
	Badge     gfx.Color
	BadgeIcon *gfx.Icon
}

// CodeEditorFoldRange hides logical lines after Header through LastLine,
// inclusive. Ranges are sorted by Header and do not overlap; the header stays visible.
type CodeEditorFoldRange struct {
	Header, LastLine int
	// EndLine is the line that the block ends on, which can stay visible below the folded
	// ones. It gets a second marker when a CodeEditorFoldState has EndIDs.
	EndLine int
}

// CodeEditorFoldMarker adds a disclosure button to a visible logical line.
// The caller owns its ID and handles clicks. PlaceholderID, when nonzero,
// exposes the inline "..." badge on a folded header line as a button too.
// Markers must be sorted by Line.
type CodeEditorFoldMarker struct {
	Line          int
	ID            gfx.ID
	PlaceholderID gfx.ID
	Collapsed     bool
	// End marks the line that an expanded block ends on, with a chevron that points up.
	End   bool
	Label string
}

// CodeEditorMaxHighlightedLine is the longest line, in bytes, that is handed to
// the highlighter. A longer one, such as a minified file's only line, is painted
// plain: highlighting it would cost a megabyte of work for every frame.
const CodeEditorMaxHighlightedLine = 10_000

// CodeEditorGutter fixes a caller's gutter layout, in logical pixels. It exists
// for editors whose design owns the lanes -- DBX, for example, uses a 28 px
// statement-run lane, a 14 px bookmark lane, a line-number lane and a 16 px fold
// lane -- which the component's automatic formulas cannot express.
//
// Lane order is Marker, Bookmark, LineNumbers, Fold when FoldLast is true, and
// Fold, Marker, Bookmark, LineNumbers otherwise. A zero width omits that lane;
// LineNumberPadding is the padding on each side of the line number's digits.
type CodeEditorGutter struct {
	Inset             float32
	Marker            float32
	Bookmark          float32
	LineNumberPadding float32
	Fold              float32
	FoldLast          bool
}

// CodeRepresentation substitutes one source rune for a display-only label.
// Entries in a snapshot must be sorted by Character and have unique keys.
// An empty Label hides the rune without deleting its source bytes. Blob draws
// an inset inverted background behind a visible label.
type CodeRepresentation struct {
	Character rune
	Label     string
	Blob      bool
}

// CodeEditorSnapshot is one caller-owned presentation of a code editor. The
// text, selection and composition belong to the application's text.Editor; the
// offsets are bytes of Value, which text.Editor.ByteOffset gives.
type CodeEditorSnapshot struct {
	ID    gfx.ID
	Label string
	Hint  string
	Value string
	// Representations change display widths and labels, never source byte offsets.
	// The caller keeps the sorted slice immutable until Paint returns.
	Representations []CodeRepresentation
	// Inlays are hints shown inside the text. The caller keeps the sorted slice
	// immutable until Paint returns.
	Inlays []CodeEditorInlay
	// Placeholder is shown, dim, while Value is empty.
	Placeholder string
	Disabled    bool
	ReadOnly    bool
	Focused     bool
	// ShowCaret paints the caret of a focused editor. The editor blinks it
	// automatically while an animation clock is available.
	ShowCaret bool
	Caret     int
	// ExtraCarets are sorted by Offset and are visual only. Native editing and
	// CaretBounds continue to use Caret as the primary insertion point.
	ExtraCarets    []CodeEditorCaret
	SelectionStart int
	SelectionEnd   int
	// SelectionRanges, when nonempty, replaces the single selection for painting.
	// Spans are sorted, disjoint byte ranges of Value.
	SelectionRanges  []text.Span
	CompositionStart int
	CompositionEnd   int
	// CaretWidth is the caret's thickness in logical pixels; zero uses the
	// two-pixel editor default. Set it to one for a hairline.
	CaretWidth float32
	// CaretColor paints the caret; zero takes the text color, which is what a
	// monochrome caret looks like. An application with a cursor color of its own
	// passes that instead.
	CaretColor gfx.Color
	// FontSize is the size of the code, in logical pixels; zero takes the theme's.
	FontSize float32
	// MonoFace is the fixed-pitch font the code is set in.
	MonoFace gfx.MonoFace
	// ShapedBidi opts grid rows into native bidi shaping where available.
	// Rows with represented characters or oversized source use the logical
	// grid. Whitespace and line-ending markers share the shaped geometry.
	// Horizontal movement remains caller-owned.
	ShapedBidi bool
	// Direction sets the paragraph direction for shaped rows. Auto takes it
	// from each logical line. RTL aligns shaped, grid and empty rows to the right.
	// It does not change the gutter or keyboard policy.
	Direction gfx.TextDirection
	// TabWidth is the width of a tab stop in cells; zero is four.
	TabWidth int
	// Wrap folds a line longer than the box onto several rows. Without it each
	// line is one row and the view scrolls sideways, following the caret.
	Wrap bool
	// LineNumbers shows the number of each line in a gutter on the left.
	LineNumbers bool
	// MarkerGutter reserves the marker lane even when no markers are present.
	MarkerGutter bool
	// Bookmarks are the zero-based logical lines that BookmarkIcon marks in the
	// bookmark lane of Gutter, sorted and unique. BookmarkLineAt tells which line
	// of the lane a press is on, which is how an application toggles them.
	Bookmarks    []int
	BookmarkIcon *gfx.Icon
	// GutterMarkers paint in a lane before the line numbers, or on their own.
	GutterMarkers []CodeEditorGutterMarker
	// FoldGutter reserves a separate lane before the marker and line-number lanes.
	FoldGutter bool
	// FoldedLines change visible rows without changing the caller's text.
	FoldedLines []CodeEditorFoldRange
	// FoldMarkers place disclosure buttons; they must be sorted by Line, as
	// GutterMarkers is, because a paint locates them by binary search.
	FoldMarkers []CodeEditorFoldMarker
	// CurrentLine tints the line the caret is on, while nothing is selected.
	CurrentLine bool
	// MatchBrackets outlines the bracket next to the caret and its partner.
	MatchBrackets bool
	// ShowWhitespace paints markers over visible spaces and tab cells without changing text geometry.
	ShowWhitespace bool
	// ShowIndentGuides paints dotted guides at leading tab stops without changing text geometry.
	ShowIndentGuides bool
	// ShowEOL paints EOLLabel at hard line breaks, never at soft wraps or an unterminated final line.
	ShowEOL bool
	// ShowWrapSymbol paints an end marker on soft-wrapped rows when Wrap is enabled.
	// It reserves the last cell of each row, so rows wrap one column earlier than
	// without it; SoftWrapOffsets, which does not wrap, reports the full-width layout.
	ShowWrapSymbol bool
	// EOLLabel is the line-ending marker, such as LF or CRLF. An empty label uses LF.
	EOLLabel string
	// EOLLabels overrides EOLLabel per zero-based logical line for mixed line endings.
	EOLLabels []string
	// InvisibleColor tints whitespace and EOL markers; zero uses the theme's muted foreground.
	InvisibleColor gfx.Color
	// Language is handed to Highlight, which owns the grammar.
	Language  string
	Highlight func(language, line string, dst []CodeEditorRun) []CodeEditorRun
	// HighlightLine receives the zero-based logical source line even when only
	// scrolled or wrapped rows are painted. When set, it takes precedence over Highlight.
	HighlightLine func(language string, lineIndex int, line string, dst []CodeEditorRun) []CodeEditorRun
	// Marks are byte ranges of Value painted behind the text, such as the matches
	// of a search (find.Session.Matches is exactly this). They must be in order
	// and not overlap; empty ones are not drawn. The mark equal to CurrentMark is
	// painted brighter: the match the find bar is on.
	Marks       []text.Span
	CurrentMark text.Span
	// MarkLayers paint in caller order, below Marks and the selection. They share
	// the editor's clipping, wrapping, tabs and Unicode cell geometry.
	MarkLayers []CodeEditorMarkLayer
	// ScrollbarID enables a vertical scrollbar, and HorizontalScrollbarID a
	// horizontal one for text that does not wrap. Route pointer events to Pointer.
	ScrollbarID           gfx.ID
	HorizontalScrollbarID gfx.ID
	// Gutter replaces the automatic lane layout when non-nil. Nil keeps the
	// component's formulas; a non-nil value uses its widths as given, and its
	// Inset also replaces the theme's text inset.
	Gutter *CodeEditorGutter
	// Style replaces the theme's look of the editor when non-nil.
	Style *CodeEditorStyle
	// Frames outline ranges of lines over the text.
	Frames []CodeEditorFrame
	// Decorations supplies optional gutter bars and byte indicators. Set it to
	// *CodeEditorDecorations, or nil to keep default drawing.
	Decorations CodeEditorDecoration
}

// CodeEditor is the view of a code editor, held by the application next to its
// text.Editor and given the snapshot at every paint. It lays the text out on a
// grid of character cells in a fixed-pitch font and paints only the rows in
// view, in one label for each, whatever colors the highlighter gives them. It
// keeps what a steady paint would otherwise rebuild: the rows, the scroll
// position and the column of a run of Up and Down keys. The text and its undo
// history stay in the application's editor.
//
// The zero value is ready. It is not safe for concurrent use, and one CodeEditor
// serves one editor.
type CodeEditor struct {
	// The rows of text, for the geometry they were laid out at.
	text     string
	cols     int
	wrap     bool
	tabWidth int
	fitted   bool
	rows     []codeRow
	indents  []int
	reps     []CodeRepresentation
	// inlays are the hints the rows were laid out with, and wanted those of the
	// next layout.
	inlays, wanted []CodeEditorInlay
	// where the last paint put the bookmark lane
	bookmarkX, bookmarkWidth float32
	foldInput                []CodeEditorFoldRange
	folds                    []CodeEditorFoldRange
	shown                    []string
	widest                   int
	lineCount                int
	// deadShown counts the entries of shown no row points at any more, left by
	// refits; a full layout clears them once they are half of it.
	deadShown   int
	scratchRows []codeRow
	// rawIndents is each line's own indentation, -1 when blank, which indents
	// resolves blank lines from.
	rawIndents     []int
	scratchIndents []int

	// What the last paint showed.
	painted    bool
	content    gfx.Rect
	cellWidth  float32
	lineHeight float32
	scrollX    float32
	scrollY    float32
	caretRect  gfx.Rect
	caretShown bool
	caretBlink CaretBlink
	disabled   bool
	pastEnd    bool

	// The caret the view last followed.
	followed      int
	followedRow   int
	followedValid bool

	// A run of Up and Down keeps the column the caret began at.
	goal       float32
	goalCaret  int
	goalActive bool
	// A caret at a soft wrap is drawn at the end of the row it got to by going
	// there, and otherwise at the start of the next.
	upstream      bool
	upstreamCaret int
	shaping       *codeShaping

	// Scratch kept between paints.
	runs        []gfx.TextRun
	lineRuns    []CodeEditorRun
	extraCarets []codeExtraCaret
	spans       []text.Span
	runLine     int
	numbers     lineNumbers

	// wrapScratch holds the wrapped layout SoftWrapOffsets needs while the editor
	// itself is not wrapping, so repeated queries reuse one layout instead of
	// laying the text out again.
	wrapScratch *CodeEditor

	// Scrollbars.
	barID, barXID gfx.ID
	barV, barH    ScrollAreaGeometry
	drag          codeDrag
	grab          float32
}

type codeDrag uint8

const (
	codeDragNone codeDrag = iota
	codeDragVertical
	codeDragHorizontal
)

const (
	codeEditorPadY    = 8
	codeEditorBarSize = 12
	codeEditorMinRows = 64
)

// Paint paints the editor in bounds, whose height is at least 64, and returns
// the bounds it used.
func (editor *CodeEditor) Paint(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, snapshot CodeEditorSnapshot) gfx.Rect {
	if bounds.Height < codeEditorMinRows && (snapshot.Style == nil || !snapshot.Style.Flush) {
		bounds.Height = codeEditorMinRows
	}
	editor.painted, editor.caretShown = false, false
	editor.disabled = snapshot.Disabled
	editor.barID, editor.barXID = snapshot.ScrollbarID, snapshot.HorizontalScrollbarID
	editor.barV, editor.barH = ScrollAreaGeometry{}, ScrollAreaGeometry{}
	if canvas == nil || bounds.Width <= 0 {
		editor.caretBlink.Rest()
		return bounds
	}
	focused := !snapshot.Disabled && (snapshot.Focused || !snapshot.ID.IsZero() && canvas.Focused() == snapshot.ID)
	if editor.text != snapshot.Value {
		editor.caretBlink.Rest()
	}
	showCaret := focused && snapshot.ShowCaret && (snapshot.SelectionStart == snapshot.SelectionEnd || snapshot.Style != nil)
	if showCaret && !snapshot.ReadOnly {
		showCaret = editor.caretBlink.Lit(canvas, snapshot.Caret)
	} else {
		editor.caretBlink.Rest()
	}
	var style CodeEditorStyle
	if snapshot.Style != nil {
		style = *snapshot.Style
	}
	padY := float32(codeEditorPadY)
	if style.Flush {
		padY = 0
		canvas.Fill(bounds, colorOr(style.Background, theme.Background))
	} else {
		paintTextEntrySurface(canvas, &theme, bounds, gfx.State{Focused: focused, Disabled: snapshot.Disabled})
	}
	editor.pastEnd = style.ScrollPastEnd

	size := snapshot.FontSize
	if size <= 0 {
		size = theme.Metrics.FontSizeM
	}
	cellWidth, cellHeight := canvas.MonoCellSize(size, snapshot.MonoFace)
	if cellWidth <= 0 || cellHeight <= 0 {
		return bounds
	}
	if style.NaturalPitch {
		cellWidth = canvas.MonoAdvance(size, snapshot.MonoFace)
	}
	lineHeight := max(cellHeight, float32(int(size*1.5+0.5)))
	if style.LineHeight > 0 {
		lineHeight = max(cellHeight, style.LineHeight)
	}
	tabWidth := snapshot.TabWidth
	switch {
	case tabWidth <= 0:
		tabWidth = 4
	case tabWidth > 16:
		tabWidth = 16
	}
	value := snapshot.Value

	// The automatic gutter sizes its lanes from the text metrics; a caller's
	// CodeEditorGutter replaces those formulas lane by lane.
	inset := theme.Metrics.TextInsetX()
	markerLane := float32(0)
	if snapshot.MarkerGutter || len(snapshot.GutterMarkers) > 0 {
		markerLane = lineHeight*0.4 + cellWidth
	}
	foldLane := float32(0)
	if snapshot.FoldGutter || len(snapshot.FoldMarkers) > 0 {
		foldLane = 16
	}
	bookmarkLane := float32(0)
	lineNumberPadding := cellWidth
	foldLast := false
	if custom := snapshot.Gutter; custom != nil {
		inset = max(custom.Inset, 0)
		markerLane = max(custom.Marker, 0)
		if markerLane == 0 && len(snapshot.GutterMarkers) > 0 {
			// Markers must stay somewhere: a zero width omits an empty lane, not
			// one that has content to place.
			markerLane = lineHeight*0.4 + cellWidth
		}
		foldLane = 0
		if snapshot.FoldGutter || len(snapshot.FoldMarkers) > 0 {
			foldLane = max(custom.Fold, 0)
			if foldLane == 0 && len(snapshot.FoldMarkers) > 0 {
				foldLane = 16
			}
		}
		bookmarkLane = max(custom.Bookmark, 0)
		lineNumberPadding = max(custom.LineNumberPadding, 0)
		foldLast = custom.FoldLast
	}
	numberLane := float32(0)
	if snapshot.LineNumbers {
		lines := editor.lineCount
		if !editor.fitted || editor.text != value {
			lines = strings.Count(value, "\n") + 1
		}
		if snapshot.Gutter != nil {
			numberLane = float32(decimalDigits(lines))*cellWidth + 2*lineNumberPadding
		} else {
			numberLane = float32(max(decimalDigits(lines), 2)+2) * cellWidth
		}
	}
	decorationWidth := float32(0)
	hasIndicators := false
	if decorations := snapshot.Decorations; decorations != nil {
		decorationWidth = decorations.codeEditorGutterWidth()
		hasIndicators = decorations.codeEditorHasIndicators()
	}
	gutter := decorationWidth + foldLane + markerLane + bookmarkLane + numberLane
	laneStart := bounds.X + inset
	lanes := laneStart + decorationWidth
	foldX, markerX, bookmarkX, numberX := lanes, float32(0), float32(0), float32(0)
	if foldLast {
		markerX = lanes
		bookmarkX = markerX + markerLane
		numberX = bookmarkX + bookmarkLane
		foldX = numberX + numberLane
	} else {
		markerX = lanes + foldLane
		bookmarkX = markerX + markerLane
		numberX = bookmarkX + bookmarkLane
	}
	editor.bookmarkX, editor.bookmarkWidth = bookmarkX, bookmarkLane
	barWidth, barHeight, barSize := float32(0), float32(0), float32(codeEditorBarSize)
	if style.Bars.Size > 0 {
		barSize = style.Bars.Size
	}
	if !snapshot.ScrollbarID.IsZero() {
		barWidth = barSize
	}
	if !snapshot.Wrap && !snapshot.HorizontalScrollbarID.IsZero() {
		barHeight = barSize
	}
	content := gfx.Rect{
		X: bounds.X + inset + gutter + style.TextInset, Y: bounds.Y + padY,
		Width:  max(0, bounds.Width-2*inset-gutter-style.TextInset-barWidth),
		Height: max(0, bounds.Height-2*padY-barHeight),
	}
	cols := max(1, int(content.Width/cellWidth))
	showWrapSymbol := snapshot.Wrap && snapshot.ShowWrapSymbol && cols > 1
	if showWrapSymbol {
		cols--
	}
	editor.wanted = snapshot.Inlays
	editor.fitWithRepresentations(value, cols, snapshot.Wrap, tabWidth, snapshot.FoldedLines, snapshot.Representations)
	if snapshot.ShowIndentGuides {
		editor.measureIndents()
	}
	editor.content, editor.cellWidth, editor.lineHeight = content, cellWidth, lineHeight
	if style.Flush && !snapshot.Wrap {
		// A bar takes room only while there is something to scroll.
		if editor.maxScrollX() == 0 {
			content.Height, barHeight = content.Height+barHeight, 0
			editor.content = content
		}
		if editor.maxScrollY() == 0 {
			content.Width, barWidth = content.Width+barWidth, 0
			editor.content = content
		}
	}
	editor.configureShaping(canvas, snapshot, size, cellWidth)

	placeholder := value == ""
	caret := gridCaretStart(value, snapshot.Caret)
	selectionStart, selectionEnd := textareaRange(value, snapshot.SelectionStart, snapshot.SelectionEnd)
	selectionRanges := normalizedSpans(editor.spans, value, snapshot.SelectionRanges)
	editor.spans = selectionRanges
	compositionStart, compositionEnd := textareaRange(value, snapshot.CompositionStart, snapshot.CompositionEnd)
	caretRow := editor.rowOf(caret)
	caretColumn := editor.columnOf(editor.rows[caretRow], caret)
	caretX, shapedCaret := editor.shapedCaretX(editor.rows[caretRow], caret)
	if !shapedCaret && editor.shapedRowInset(editor.rows[caretRow]) > 0 {
		caretX = editor.shapedRowInset(editor.rows[caretRow]) + float32(caretColumn)*cellWidth
		shapedCaret = true
	}
	editor.extraCarets = editor.extraCarets[:0]
	for _, extra := range snapshot.ExtraCarets {
		offset := gridCaretStart(value, extra.Offset)
		row := editor.rowOf(offset)
		virtual := max(0, extra.VirtualCells)
		x, shaped := editor.shapedCaretX(editor.rows[row], offset)
		column := editor.columnOf(editor.rows[row], offset) + virtual
		if shaped {
			x += float32(virtual) * cellWidth
		} else {
			inset := editor.shapedRowInset(editor.rows[row])
			x = inset + float32(column)*cellWidth
			shaped = inset > 0
		}
		editor.extraCarets = append(editor.extraCarets, codeExtraCaret{row: row, column: column, x: x, shaped: shaped})
	}
	// ExtraCarets is documented as sorted, but the paint walks them with one
	// cursor that only moves forward: an out-of-order caller would silently paint
	// none of the carets after the first row that went backwards. An insertion
	// sort is stable, allocates nothing and costs one comparison per caret when
	// the caller did sort them, which keeps the paint linear.
	for i := 1; i < len(editor.extraCarets); i++ {
		for j := i; j > 0; j-- {
			left, right := editor.extraCarets[j-1], editor.extraCarets[j]
			if left.row < right.row || left.row == right.row && left.x <= right.x {
				break
			}
			editor.extraCarets[j-1], editor.extraCarets[j] = right, left
		}
	}
	if placeholder {
		editor.scrollX, editor.scrollY, editor.followedValid = 0, 0, false
	} else {
		editor.follow(caret, caretRow, caretColumn, caretX, shapedCaret)
	}
	editor.painted = true

	foreground := colorOr(style.Foreground, theme.Foreground)
	if snapshot.Disabled {
		foreground.Alpha *= 0.5
	}
	selectionBackground, selectionForeground := selectionColors(theme)
	if style.Selection.Alpha > 0 {
		selectionBackground, selectionForeground = style.Selection, gfx.Color{}
	}
	if snapshot.Disabled {
		selectionBackground.Alpha *= 0.5
		selectionForeground.Alpha *= 0.5
	}
	paint := codePaint{
		canvas: canvas, editor: editor, value: value, size: size,
		background: theme.Background, muted: theme.MutedForeground, emphasis: theme.Foreground,
		cellWidth: cellWidth, cellHeight: cellHeight, lineHeight: lineHeight,
		foreground: foreground, selectionBackground: selectionBackground, selectionForeground: selectionForeground,
		selectionStart: selectionStart, selectionEnd: selectionEnd,
		selectionRanges:  selectionRanges,
		compositionStart: compositionStart, compositionEnd: compositionEnd,
		caretRow: caretRow, caretColumn: caretColumn, caretX: caretX, shapedCaret: shapedCaret,
		showCaret:  showCaret,
		caretWidth: editorCaretWidth(snapshot.CaretWidth), caretColor: caretColor(snapshot.CaretColor, foreground),
		lineNumberPadding: lineNumberPadding,
		language:          snapshot.Language, highlight: snapshot.Highlight, highlightLine: snapshot.HighlightLine, face: snapshot.MonoFace,
		firstColumn: int(editor.scrollX / cellWidth), marks: snapshot.Marks, current: snapshot.CurrentMark,
		markLayers:     snapshot.MarkLayers,
		showWhitespace: snapshot.ShowWhitespace, showIndentGuides: snapshot.ShowIndentGuides, showEOL: snapshot.ShowEOL, showWrapSymbol: showWrapSymbol, eolLabel: snapshot.EOLLabel, eolLabels: snapshot.EOLLabels,
		invisibleColor:  snapshot.InvisibleColor,
		deferOverlays:   hasIndicators,
		lineNumberColor: colorOr(style.LineNumber, theme.MutedForeground), currentNumberColor: colorOr(style.CurrentLineNumber, theme.Foreground),
		matchColor: colorOr(style.Match, codeMatchColor), currentMatchColor: colorOr(style.CurrentMatch, codeCurrentColor),
		bracketColor: style.Bracket, fullCaret: style.LineHeight > 0,
		textTop: (lineHeight - cellHeight) / 2, boxTop: (lineHeight - cellHeight) / 2,
	}
	if style.LineHeight > 0 {
		// A browser keeps the text box of a row on whole pixels and rounds the ascent to
		// the nearest one, where the cell rounds it up.
		paint.boxTop = float32(math.Floor(float64(paint.boxTop)))
		paint.textTop = paint.boxTop - 1
	}
	if paint.invisibleColor.Alpha == 0 {
		paint.invisibleColor = theme.MutedForeground
	}
	paint.lastColumn = paint.firstColumn + cols + 8
	if snapshot.MatchBrackets && selectionStart == selectionEnd && len(selectionRanges) == 0 && !placeholder {
		if open, closer, ok := text.MatchBracket(value, caret); ok {
			paint.brackets, paint.bracketsOK = [2]int{open, closer}, true
		}
	}
	editor.runLine = -1

	firstRow := int(editor.scrollY / lineHeight)
	border := float32(1)
	if style.Flush {
		border = 0
	}
	inner := gfx.Rect{X: bounds.X + border, Y: content.Y, Width: content.X + content.Width - bounds.X - border, Height: content.Height}
	if decorationWidth > 0 {
		// An oversized reserved lane may move content beyond this editor; its
		// visible clip must still stop before a neighboring pane.
		inner.Width = min(inner.Width, max(0, bounds.X+bounds.Width-inner.X))
	}
	canvas.Clip(inner)
	if placeholder {
		style := gfx.TextStyle{Size: size, Color: theme.MutedForeground, Mono: true, MonoFace: snapshot.MonoFace}
		if snapshot.Disabled {
			style.Color.Alpha *= 0.5
		}
		canvas.Label(snapshot.Placeholder, gfx.Rect{X: content.X, Y: content.Y + (lineHeight-cellHeight)/2, Width: content.Width, Height: cellHeight}, style)
	}
	currentLine := -1
	// The caret's line is tinted even while the document is empty: editing
	// surfaces (CodeMirror's highlightActiveLine, VS Code) paint a row highlight
	// wherever the caret sits, including the single empty row of a fresh
	// document. Suppressing it on the placeholder row would make an empty
	// editor's first line the only line in the widget without a background.
	if snapshot.CurrentLine && selectionStart == selectionEnd && len(selectionRanges) == 0 {
		currentLine = int(editor.rows[caretRow].line)
	}
	markerIndex := 0
	if markerLane > 0 && firstRow < len(editor.rows) {
		firstLine := int(editor.rows[firstRow].line)
		markerIndex = sort.Search(len(snapshot.GutterMarkers), func(i int) bool { return snapshot.GutterMarkers[i].Line >= firstLine })
	}
	for index := firstRow; index < len(editor.rows); index++ {
		y := content.Y + float32(index)*lineHeight - editor.scrollY
		if y >= content.Y+content.Height {
			break
		}
		row := editor.rows[index]
		if int(row.line) == currentLine {
			tint := style.CurrentLine
			if tint.Alpha == 0 {
				tint = theme.Foreground
				tint.Alpha *= 0.05
			}
			if decorationWidth > 0 {
				canvas.Fill(gfx.Rect{X: inner.X, Y: y, Width: max(0, laneStart-inner.X), Height: lineHeight}, tint)
				x := laneStart + decorationWidth
				canvas.Fill(gfx.Rect{X: x, Y: y, Width: max(0, inner.X+inner.Width-x), Height: lineHeight}, tint)
			} else {
				canvas.Fill(gfx.Rect{X: inner.X, Y: y, Width: inner.Width, Height: lineHeight}, tint)
			}
		}
		if markerLane > 0 && editor.firstOfLine(index) {
			for markerIndex < len(snapshot.GutterMarkers) && snapshot.GutterMarkers[markerIndex].Line < int(row.line) {
				markerIndex++
			}
			if markerIndex < len(snapshot.GutterMarkers) && snapshot.GutterMarkers[markerIndex].Line == int(row.line) {
				paint.gutterMarker(snapshot.GutterMarkers[markerIndex], gfx.Rect{X: markerX, Y: y, Width: markerLane, Height: lineHeight})
				markerIndex++
			}
		}
		if bookmarkLane > 0 && snapshot.BookmarkIcon != nil && editor.firstOfLine(index) {
			if _, marked := slices.BinarySearch(snapshot.Bookmarks, int(row.line)); marked {
				side := min(bookmarkLane, lineHeight)
				canvas.DrawIcon(*snapshot.BookmarkIcon, gfx.Rect{X: bookmarkX + (bookmarkLane-side)/2, Y: y + (lineHeight-side)/2, Width: side, Height: side}, paint.foreground)
			}
		}
		if snapshot.LineNumbers && editor.firstOfLine(index) {
			paint.lineNumber(row, y, numberX, numberLane, int(row.line) == int(editor.rows[caretRow].line) && (snapshot.Style == nil || currentLine >= 0))
		}
	}
	if decorationWidth > 0 {
		decorationPaint := codeDecorationPaint{canvas: canvas, editor: editor, size: size, cellWidth: cellWidth, lineHeight: lineHeight, face: snapshot.MonoFace}
		snapshot.Decorations.codeEditorGutter(decorationPaint, gfx.Rect{X: laneStart, Y: content.Y, Width: decorationWidth, Height: content.Height}, firstRow)
	}
	if style.GutterBorder.Alpha > 0 {
		canvas.Fill(gfx.Rect{X: content.X - style.TextInset, Y: content.Y, Width: 1, Height: content.Height}, style.GutterBorder)
	}
	if len(snapshot.Frames) > 0 {
		canvas.Clip(gfx.Rect{X: content.X - 2, Y: content.Y, Width: content.Width + 2, Height: content.Height})
		paint.frames(snapshot.Frames)
		canvas.Unclip()
	}
	canvas.Clip(gfx.Rect{X: content.X, Y: content.Y, Width: content.Width, Height: content.Height})
	paint.markCursor = paint.firstMark(firstRow)
	for index := firstRow; index < len(editor.rows); index++ {
		y := content.Y + float32(index)*lineHeight - editor.scrollY
		if y >= content.Y+content.Height {
			break
		}
		paint.row(index, y)
	}
	if paint.deferOverlays {
		decorationPaint := codeDecorationPaint{canvas: canvas, editor: editor, size: size, cellWidth: cellWidth, lineHeight: lineHeight, face: snapshot.MonoFace}
		snapshot.Decorations.codeEditorIndicators(decorationPaint, firstRow)
		for index := firstRow; index < len(editor.rows); index++ {
			y := content.Y + float32(index)*lineHeight - editor.scrollY
			if y >= content.Y+content.Height {
				break
			}
			paint.overlays(index, y)
		}
	}
	canvas.Unclip()
	canvas.Unclip()

	if !snapshot.ID.IsZero() {
		options := gfx.HitOptions{
			Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: value, Hint: snapshot.Hint,
			Disabled: snapshot.Disabled, ReadOnly: snapshot.ReadOnly, Multiline: true,
			// A transparent text color makes the platform editor an input surface
			// only: this view draws every glyph on the character grid itself, so a
			// second rendering by the platform would put its own font on top of the
			// grid. HideNativeOverlays then covers the caret and selection. A
			// read-only view gets no platform editor at all, so the color is unused
			// there.
			TextBounds: content, TextSize: size, TextColor: gfx.Color{}, HideNativeOverlays: true, Placement: editor,
		}
		canvas.HitWithOptions(snapshot.ID, bounds, snapshot.Label, options)
	}
	if markerLane > 0 && len(snapshot.GutterMarkers) != 0 {
		canvas.Clip(bounds)
		canvas.Clip(gfx.Rect{X: markerX, Y: content.Y, Width: markerLane, Height: content.Height})
		markerIndex := 0
		if firstRow < len(editor.rows) {
			firstLine := int(editor.rows[firstRow].line)
			markerIndex = sort.Search(len(snapshot.GutterMarkers), func(i int) bool { return snapshot.GutterMarkers[i].Line >= firstLine })
		}
		for index := firstRow; index < len(editor.rows); index++ {
			y := content.Y + float32(index)*lineHeight - editor.scrollY
			if y >= content.Y+content.Height {
				break
			}
			if !editor.firstOfLine(index) {
				continue
			}
			row := editor.rows[index]
			for markerIndex < len(snapshot.GutterMarkers) && snapshot.GutterMarkers[markerIndex].Line < int(row.line) {
				markerIndex++
			}
			if markerIndex >= len(snapshot.GutterMarkers) || snapshot.GutterMarkers[markerIndex].Line != int(row.line) {
				continue
			}
			marker := snapshot.GutterMarkers[markerIndex]
			markerIndex++
			if !marker.ID.IsZero() {
				label := marker.Label
				if label == "" {
					label = "Gutter marker"
				}
				canvas.HitWithOptions(marker.ID, gfx.Rect{X: markerX, Y: y, Width: markerLane, Height: lineHeight}, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: snapshot.Disabled})
			}
		}
		canvas.Unclip()
		canvas.Unclip()
	}
	if foldLane > 0 && len(snapshot.FoldMarkers) != 0 {
		foldClip := gfx.Rect{X: foldX, Y: content.Y, Width: foldLane, Height: content.Height}
		if decorationWidth > 0 {
			foldClip.Width = min(foldClip.Width, max(0, bounds.X+bounds.Width-foldX))
		}
		canvas.Clip(foldClip)
		markerIndex := 0
		if firstRow < len(editor.rows) {
			firstLine := int(editor.rows[firstRow].line)
			markerIndex = sort.Search(len(snapshot.FoldMarkers), func(i int) bool { return snapshot.FoldMarkers[i].Line >= firstLine })
		}
		for index := firstRow; index < len(editor.rows); index++ {
			y := content.Y + float32(index)*lineHeight - editor.scrollY
			if y >= content.Y+content.Height {
				break
			}
			row := editor.rows[index]
			if !editor.firstOfLine(index) {
				continue
			}
			for markerIndex < len(snapshot.FoldMarkers) && snapshot.FoldMarkers[markerIndex].Line < int(row.line) {
				markerIndex++
			}
			if markerIndex >= len(snapshot.FoldMarkers) || snapshot.FoldMarkers[markerIndex].Line != int(row.line) {
				continue
			}
			marker := snapshot.FoldMarkers[markerIndex]
			markerIndex++
			icon := chevronDownIcon
			label := "Collapse fold"
			if marker.Collapsed {
				icon = chevronRightIcon
				label = "Expand fold"
			} else if marker.End {
				icon = chevronUpIcon
			}
			if marker.Label != "" {
				label = marker.Label
			}
			size := min(float32(16), foldLane)
			button := gfx.Rect{X: foldX + (foldLane-size)/2, Y: y + (lineHeight-size)/2, Width: size, Height: size}
			canvas.DrawIcon(icon, button.Inset(gfx.All(1)), theme.MutedForeground)
			if !marker.ID.IsZero() {
				canvas.HitWithOptions(marker.ID, button, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: snapshot.Disabled})
			}
		}
		canvas.Unclip()
	}
	if len(editor.folds) > 0 && len(snapshot.FoldMarkers) != 0 {
		canvas.Clip(content)
		markerIndex := 0
		if firstRow < len(editor.rows) {
			firstLine := int(editor.rows[firstRow].line)
			markerIndex = sort.Search(len(snapshot.FoldMarkers), func(i int) bool { return snapshot.FoldMarkers[i].Line >= firstLine })
		}
		left := content.X - editor.scrollX
		for index := firstRow; index < len(editor.rows); index++ {
			y := content.Y + float32(index)*lineHeight - editor.scrollY
			if y >= content.Y+content.Height {
				break
			}
			row := editor.rows[index]
			if editor.softWrapped(index) || !editor.isFoldHeader(int(row.line)) {
				continue
			}
			for markerIndex < len(snapshot.FoldMarkers) && snapshot.FoldMarkers[markerIndex].Line < int(row.line) {
				markerIndex++
			}
			if markerIndex >= len(snapshot.FoldMarkers) || snapshot.FoldMarkers[markerIndex].Line != int(row.line) {
				continue
			}
			marker := snapshot.FoldMarkers[markerIndex]
			if marker.PlaceholderID.IsZero() {
				continue
			}
			badge := foldBadgeRect(row, y, left+editor.shapedRowInset(row), cellWidth, lineHeight, cellHeight)
			if badge.X+badge.Width <= content.X || badge.X >= content.X+content.Width {
				continue
			}
			label := marker.Label
			if label == "" {
				label = "Expand fold"
			}
			canvas.HitWithOptions(marker.PlaceholderID, badge, label, gfx.HitOptions{
				Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Disabled: snapshot.Disabled,
			})
		}
		canvas.Unclip()
	}
	bars := codeBars{canvas: canvas, theme: theme, style: style, label: snapshot.Label, disabled: snapshot.Disabled}
	if barWidth > 0 {
		lane := gfx.Rect{X: bounds.X + bounds.Width - barSize - border, Y: content.Y, Width: barSize - 2*border, Height: content.Height}
		editor.barV = bars.vertical(snapshot.ScrollbarID, lane, content.Height+editor.maxScrollY(), editor.scrollY)
	}
	if barHeight > 0 {
		lane := gfx.Rect{X: content.X, Y: bounds.Y + bounds.Height - barSize - border, Width: content.Width, Height: barSize - 2*border}
		editor.barH = bars.horizontal(snapshot.HorizontalScrollbarID, lane, content.Width+editor.maxScrollX(), editor.scrollX)
	}
	return bounds
}

// codeBars paints the scrollbars of an editor in the lanes beside its text.
type codeBars struct {
	canvas   *gfx.Canvas
	theme    gfx.Theme
	style    CodeEditorStyle
	label    string
	disabled bool
}

func (bars *codeBars) vertical(id gfx.ID, lane gfx.Rect, height, offset float32) ScrollAreaGeometry {
	area := bars.area(lane, gfx.Size{Width: lane.Width, Height: height}).Offset(0, offset)
	area = area.VerticalScrollbar(id, bars.label, "")
	return area.EndContent()
}

func (bars *codeBars) horizontal(id gfx.ID, lane gfx.Rect, width, offset float32) ScrollAreaGeometry {
	area := bars.area(lane, gfx.Size{Width: width, Height: lane.Height}).Offset(offset, 0)
	area = area.HorizontalScrollbar(id, bars.label, "")
	return area.EndContent()
}

func (bars *codeBars) area(lane gfx.Rect, content gfx.Size) ScrollArea {
	bars.theme.Border = colorOr(bars.style.Thumb, bars.theme.Border) // what a bar at rest is painted in
	area := BeginScrollArea(bars.canvas, bars.theme, lane, content)
	if bars.style.Bars.Size > 0 {
		area = area.Bars(bars.style.Bars)
	}
	if bars.disabled {
		area = area.Disabled()
	}
	return area
}

func editorCaretWidth(width float32) float32 {
	if width <= 0 {
		return 2
	}
	return max(width, 1)
}

// Pointer handles a drag of either scrollbar without changing the text or the
// selection. Route pointer events to it.
func (editor *CodeEditor) Pointer(event gfx.PointerEvent) gfx.EventResult {
	if editor.disabled {
		return gfx.EventResult{}
	}
	switch event.Kind {
	case gfx.PointerDown:
		switch {
		case !editor.barID.IsZero() && event.Target == editor.barID && editor.barV.MaxOffsetY > 0:
			editor.grab = editor.barV.VerticalThumb.Height / 2
			if thumb := editor.barV.VerticalThumb; event.Y >= thumb.Y && event.Y < thumb.Y+thumb.Height {
				editor.grab = event.Y - thumb.Y
			}
			editor.drag = codeDragVertical
		case !editor.barXID.IsZero() && event.Target == editor.barXID && editor.barH.MaxOffsetX > 0:
			editor.grab = editor.barH.HorizontalThumb.Width / 2
			if thumb := editor.barH.HorizontalThumb; event.X >= thumb.X && event.X < thumb.X+thumb.Width {
				editor.grab = event.X - thumb.X
			}
			editor.drag = codeDragHorizontal
		default:
			return gfx.EventResult{}
		}
	case gfx.PointerMove:
		if editor.drag == codeDragNone {
			return gfx.EventResult{}
		}
	default:
		if editor.drag == codeDragNone {
			return gfx.EventResult{}
		}
		editor.drag = codeDragNone
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if editor.drag == codeDragVertical {
		editor.scrollY = editor.clampScrollY(editor.barV.VerticalOffsetForThumb(event.Y - editor.grab))
	} else {
		editor.scrollX = editor.clampScrollX(editor.barH.HorizontalOffsetForThumb(event.X - editor.grab))
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

// codePaint is what painting the rows of one frame shares.
type codePaint struct {
	canvas *gfx.Canvas
	editor *CodeEditor
	value  string

	size, cellWidth, cellHeight, lineHeight  float32
	foreground                               gfx.Color
	background, muted, emphasis              gfx.Color
	selectionBackground, selectionForeground gfx.Color
	selectionStart, selectionEnd             int
	selectionRanges                          []text.Span
	compositionStart, compositionEnd         int
	caretRow, caretColumn                    int
	caretX                                   float32
	shapedCaret                              bool
	shapedSpans                              []gfx.TextSpan
	caretCursor                              int
	showCaret                                bool
	caretWidth                               float32
	caretColor                               gfx.Color
	// lineNumberPadding is the space on each side of the digits, one cell
	// unless a CodeEditorGutter sets it.
	lineNumberPadding                       float32
	language                                string
	highlight                               func(language, line string, dst []CodeEditorRun) []CodeEditorRun
	highlightLine                           func(language string, lineIndex int, line string, dst []CodeEditorRun) []CodeEditorRun
	face                                    gfx.MonoFace
	firstColumn, lastColumn                 int
	marks                                   []text.Span
	markLayers                              []CodeEditorMarkLayer
	current                                 text.Span
	markCursor                              int
	brackets                                [2]int
	bracketsOK                              bool
	showWhitespace, showEOL, showWrapSymbol bool
	showIndentGuides                        bool
	eolLabel                                string
	eolLabels                               []string
	invisibleColor                          gfx.Color
	deferOverlays                           bool
	lineNumberColor, currentNumberColor     gfx.Color
	bracketColor                            gfx.Color
	matchColor, currentMatchColor           gfx.Color
	fullCaret                               bool
	textTop, boxTop                         float32 // from the top of a row to its glyphs' cells and to what surrounds them
}

// firstMark is the index of the first mark that may reach the row at index.
func (paint *codePaint) firstMark(index int) int {
	if len(paint.marks) == 0 || index >= len(paint.editor.rows) {
		return 0
	}
	start := int(paint.editor.rows[index].start)
	low, high := 0, len(paint.marks)
	for low < high {
		middle := (low + high) / 2
		if paint.marks[middle].End <= start {
			low = middle + 1
		} else {
			high = middle
		}
	}
	return low
}

func (paint *codePaint) lineNumber(row codeRow, y, left, gutter float32, current bool) {
	number := paint.editor.numbers.text(int(row.line))
	color := paint.lineNumberColor
	if current {
		color = paint.currentNumberColor
	}
	if paint.editor.disabled {
		color.Alpha *= 0.5
	}
	width := float32(len(number)) * paint.cellWidth
	bounds := gfx.Rect{X: left + gutter - paint.lineNumberPadding - width, Y: y + paint.textTop, Width: width, Height: paint.cellHeight}
	runs := [1]gfx.TextRun{{Column: 0, Bytes: int32(len(number)), Cells: int32(len(number)), Color: color}}
	paint.canvas.LabelRuns(number, bounds, gfx.TextStyle{Size: paint.size, Color: color, Mono: true, MonoFace: paint.face}, paint.cellWidth, runs[:])
}

// decimalDigits is how many digits n has, without building a string.
func decimalDigits(n int) int {
	digits := 1
	for ; n >= 10; n /= 10 {
		digits++
	}
	return digits
}

// normalizedSpans puts caller-supplied selection spans into the shape the paint
// walks them in: byte boundaries of the text, ordered by start, no overlaps.
// SelectionRanges is documented as sorted and disjoint, but the paint advances
// through them with sort.Search and one forward cursor, so an out-of-order
// caller would otherwise paint some spans twice and skip others. Clamping also
// keeps a span that ends past the text from running off the last row. An empty
// result means nothing is selected, which is how a disabled SelectionRanges is
// signalled in the first place. into is the caller's scratch, reused so a
// paint with selections allocates nothing.
func normalizedSpans(into []text.Span, value string, spans []text.Span) []text.Span {
	if len(spans) == 0 {
		return nil
	}
	clamped := into[:0]
	for _, span := range spans {
		start, end := textareaRange(value, span.Start, span.End)
		if start >= end {
			continue
		}
		clamped = append(clamped, text.Span{Start: start, End: end})
	}
	if len(clamped) == 0 {
		return nil
	}
	// An insertion sort: stable, allocation-free, and one comparison per span
	// for the sorted input the API documents.
	for i := 1; i < len(clamped); i++ {
		for j := i; j > 0 && clamped[j-1].Start > clamped[j].Start; j-- {
			clamped[j-1], clamped[j] = clamped[j], clamped[j-1]
		}
	}
	merged := clamped[:1]
	for _, span := range clamped[1:] {
		last := &merged[len(merged)-1]
		if span.Start <= last.End {
			if span.End > last.End {
				last.End = span.End
			}
			continue
		}
		merged = append(merged, span)
	}
	return merged
}

// The amber of a find match, as literals: a package variable built by a call
// would cost every application that imports the package an init function.
var (
	codeMatchColor   = gfx.Color{Red: 250.0 / 255, Green: 204.0 / 255, Blue: 21.0 / 255, Alpha: 0.30}
	codeCurrentColor = gfx.Color{Red: 250.0 / 255, Green: 204.0 / 255, Blue: 21.0 / 255, Alpha: 0.62}
)

// caretColor is the color a caret is painted in. A zero color means the caller
// left the choice to the view, so the text color is used; callers that want a
// caret of their own pass one. CodeDiff shares this.
func caretColor(requested, text gfx.Color) gfx.Color {
	if requested.Alpha == 0 {
		return text
	}
	return requested
}

// row paints one row of the text: what goes behind it, the text, and the caret.
func (paint *codePaint) row(index int, y float32) {
	editor, canvas := paint.editor, paint.canvas
	row := editor.rows[index]
	if editor.shaping != nil {
		if carets := editor.shapedRow(row); len(carets) != 0 {
			paint.shapedRow(index, row, y, carets)
			return
		}
	}
	inset := editor.shapedRowInset(row)
	left := editor.content.X - editor.scrollX + inset
	firstColumn, lastColumn := paint.firstColumn, paint.lastColumn
	if inset > 0 {
		paint.firstColumn = max(0, int((editor.scrollX-inset)/paint.cellWidth))
		paint.lastColumn = int((editor.scrollX-inset+editor.content.Width)/paint.cellWidth) + 8
	}
	rowStart, rowEnd := int(row.start), int(row.end)
	if paint.showIndentGuides && editor.firstOfLine(index) {
		paint.indentGuides(row, y, left)
	}

	marks := columnWalker{editor: editor, row: row, at: rowStart}
	// A fill is cut to the text area, so that a long line with many marks paints
	// only the ones in view.
	fill := func(walker *columnWalker, start, end int, extra float32, color gfx.Color) {
		first, last := walker.column(start), walker.column(end)
		x0 := left + float32(first)*paint.cellWidth
		x1 := left + float32(last)*paint.cellWidth + extra
		x0, x1 = max(x0, editor.content.X), min(x1, editor.content.X+editor.content.Width)
		if x1 > x0 {
			canvas.Rounded(gfx.Rect{X: x0, Y: y, Width: x1 - x0, Height: paint.lineHeight}, 2, color)
		}
	}
	for _, layer := range paint.markLayers {
		if layer.Color.Alpha == 0 {
			continue
		}
		first := sort.Search(len(layer.Spans), func(index int) bool { return layer.Spans[index].End > rowStart })
		walker := columnWalker{editor: editor, row: row, at: rowStart}
		for _, mark := range layer.Spans[first:] {
			if mark.Start >= rowEnd {
				break
			}
			start, end := max(mark.Start, rowStart), min(mark.End, rowEnd)
			if end > start {
				fill(&walker, start, end, 0, layer.Color)
				if layer.Outline.Alpha > 0 {
					paint.outline(&walker, start, end, left, y, layer.Outline)
				}
			}
		}
	}
	for paint.markCursor < len(paint.marks) && paint.marks[paint.markCursor].End <= rowStart {
		paint.markCursor++
	}
	for at := paint.markCursor; at < len(paint.marks) && paint.marks[at].Start < rowEnd; at++ {
		mark := paint.marks[at]
		start, end := max(mark.Start, rowStart), min(mark.End, rowEnd)
		if end <= start {
			continue
		}
		color := paint.matchColor
		if mark == paint.current {
			color = paint.currentMatchColor
		}
		fill(&marks, start, end, 0, color)
	}
	if paint.bracketsOK {
		outline := paint.bracketColor
		if outline.Alpha == 0 {
			outline = paint.emphasis
			outline.Alpha *= 0.22
		}
		for _, at := range paint.brackets {
			if at >= rowStart && at < rowEnd {
				fill(&marks, at, at+1, 0, outline)
				if paint.bracketColor.Alpha > 0 {
					paint.outline(&marks, at, at+1, left, y, paint.foreground)
				}
			}
		}
	}

	if len(paint.selectionRanges) > 0 {
		walker := columnWalker{editor: editor, row: row, at: rowStart}
		first := sort.Search(len(paint.selectionRanges), func(i int) bool { return paint.selectionRanges[i].End > rowStart })
		for _, selection := range paint.selectionRanges[first:] {
			if selection.Start > rowEnd {
				break
			}
			start, end := max(selection.Start, rowStart), min(selection.End, rowEnd)
			if end <= start && !(selection.Start <= rowEnd && selection.End > rowEnd) {
				continue
			}
			extra := float32(0)
			if selection.End > rowEnd && !editor.softWrapped(index) {
				extra = paint.cellWidth / 2
			}
			fill(&walker, start, end, extra, paint.selectionBackground)
		}
	} else if paint.selectionEnd > paint.selectionStart && paint.selectionStart <= rowEnd && paint.selectionEnd >= rowStart {
		walker := columnWalker{editor: editor, row: row, at: rowStart}
		extra := float32(0)
		if paint.selectionEnd > rowEnd && !editor.softWrapped(index) {
			extra = paint.cellWidth / 2 // the line break is selected too
		}
		fill(&walker, max(paint.selectionStart, rowStart), min(paint.selectionEnd, rowEnd), extra, paint.selectionBackground)
	}

	shown := editor.rowText(row)
	highlight := paint.lineRuns(row)
	paint.representationBlobs(row, y, left, highlight)
	paint.inlayBacks(row, y, left)
	spec := gridRunSpec{
		tabWidth: editor.tabWidth, firstColumn: paint.firstColumn, lastColumn: paint.lastColumn,
		representations: editor.reps, representationColor: paint.invisibleColor,
		foreground: paint.foreground, background: paint.background, disabled: editor.disabled,
		highlight: highlight, highlightBase: rowStart - int(row.lineStart),
		selectionStart: paint.selectionStart - rowStart, selectionEnd: paint.selectionEnd - rowStart,
		selectionRanges: paint.selectionRanges, selectionBase: rowStart,
		selectionForeground: paint.selectionForeground, selectionBackground: paint.selectionBackground,
		inlays: editor.inlays, inlayColor: paint.invisibleColor,
	}
	runs, from, to, startColumn, endColumn := gridRuns(editor.runs[:0], paint.value[rowStart:rowEnd], &spec)
	editor.runs = runs
	if len(runs) > 0 {
		bounds := gfx.Rect{
			X: left + float32(startColumn)*paint.cellWidth, Y: y + paint.textTop,
			Width: float32(max(endColumn-startColumn, 1)) * paint.cellWidth, Height: paint.cellHeight,
		}
		canvas.LabelRuns(shown[from:to], bounds, gfx.TextStyle{Size: paint.size, Color: paint.foreground, Mono: true, MonoFace: paint.face}, paint.cellWidth, runs)
	}
	if paint.showWhitespace {
		paint.whitespace(row, y, left)
	}
	if paint.showEOL && paint.endsWithLineBreak(index, rowEnd) {
		if rowStart == rowEnd && editor.shaping != nil && editor.shaping.direction == gfx.DirectionRTL {
			paint.lineEnding(row, y, left, true)
		} else {
			paint.lineEnding(row, y, left+float32(row.cells)*paint.cellWidth, false)
		}
	}
	if !editor.softWrapped(index) && editor.isFoldHeader(int(row.line)) {
		paint.foldBadge(row, y, left)
	}
	if paint.showWrapSymbol && editor.softWrapped(index) {
		paint.wrapSymbol(y)
	}

	if !paint.deferOverlays {
		paint.overlays(index, y)
	}
	paint.firstColumn, paint.lastColumn = firstColumn, lastColumn
}

func (editor *CodeEditor) isFoldHeader(line int) bool {
	if len(editor.folds) == 0 {
		return false
	}
	index := sort.Search(len(editor.folds), func(i int) bool { return editor.folds[i].Header >= line })
	return index < len(editor.folds) && editor.folds[index].Header == line
}

func foldBadgeRect(row codeRow, y, left, cellWidth, lineHeight, cellHeight float32) gfx.Rect {
	width := max(float32(18), cellWidth*3.5)
	height := max(float32(12), cellHeight-2)
	return gfx.Rect{
		X:      left + float32(row.cells)*cellWidth + cellWidth*0.5,
		Y:      y + (lineHeight-height)/2,
		Width:  width,
		Height: height,
	}
}

func (paint *codePaint) foldBadge(row codeRow, y, left float32) {
	badge := foldBadgeRect(row, y, left, paint.cellWidth, paint.lineHeight, paint.cellHeight)
	bg := paint.muted
	bg.Alpha *= 0.16
	fg := paint.muted
	if paint.editor.disabled {
		bg.Alpha *= 0.5
		fg.Alpha *= 0.5
	}
	paint.canvas.Rounded(badge, 3, bg)
	textBounds := gfx.Rect{
		X:      badge.X + max(0, (badge.Width-paint.cellWidth*3)/2),
		Y:      y + paint.textTop,
		Width:  paint.cellWidth * 3,
		Height: paint.cellHeight,
	}
	runs := [1]gfx.TextRun{{Column: 0, Bytes: 3, Cells: 3, Color: fg}}
	paint.canvas.LabelRuns("...", textBounds, gfx.TextStyle{Size: paint.size, Color: fg, Mono: true, MonoFace: paint.face}, paint.cellWidth, runs[:])
}

func (paint *codePaint) wrapSymbol(y float32) {
	content := paint.editor.content
	paint.canvas.Label("↪", gfx.Rect{
		X:     content.X + content.Width - paint.cellWidth,
		Y:     y + paint.textTop,
		Width: paint.cellWidth, Height: paint.cellHeight,
	}, gfx.TextStyle{Size: paint.size * 0.75, Color: paint.invisibleColor, Mono: true, MonoFace: paint.face})
}

func (paint *codePaint) overlays(index int, y float32) {
	editor, canvas := paint.editor, paint.canvas
	row := editor.rows[index]
	rowStart, rowEnd := int(row.start), int(row.end)
	left := editor.content.X - editor.scrollX
	if paint.compositionEnd > paint.compositionStart && paint.compositionStart <= rowEnd && paint.compositionEnd >= rowStart {
		if carets := editor.shapedRow(row); len(carets) != 0 {
			shapedLeft := left + editor.shapedRowInset(row)
			paint.shapedSpans = codeShapedSpans(paint.shapedSpans, carets, paint.compositionStart-rowStart, paint.compositionEnd-rowStart)
			for _, span := range paint.shapedSpans {
				canvas.Fill(gfx.Rect{X: shapedLeft + span.X, Y: y + paint.lineHeight - 3, Width: span.Width, Height: 1}, paint.foreground)
			}
		} else {
			walker := columnWalker{editor: editor, row: row, at: rowStart}
			first, last := walker.column(max(paint.compositionStart, rowStart)), walker.column(min(paint.compositionEnd, rowEnd))
			if last > first {
				canvas.Fill(gfx.Rect{X: left + editor.shapedRowInset(row) + float32(first)*paint.cellWidth, Y: y + paint.lineHeight - 3, Width: float32(last-first) * paint.cellWidth, Height: 1}, paint.foreground)
			}
		}
	}

	if index == paint.caretRow && editor.content.Width > 0 {
		x := left + float32(paint.caretColumn)*paint.cellWidth
		if paint.shapedCaret {
			x = left + paint.caretX
		}
		if x >= editor.content.X-1 && x <= editor.content.X+editor.content.Width {
			editor.caretRect, editor.caretShown = gfx.Rect{X: x, Y: y, Width: paint.caretWidth, Height: paint.lineHeight}, true
			if paint.showCaret {
				canvas.Fill(paint.caretBar(x, y), paint.caretColor)
			}
		}
	}
	for paint.caretCursor < len(editor.extraCarets) && editor.extraCarets[paint.caretCursor].row < index {
		paint.caretCursor++
	}
	for paint.caretCursor < len(editor.extraCarets) && editor.extraCarets[paint.caretCursor].row == index {
		extra := editor.extraCarets[paint.caretCursor]
		x := left + float32(extra.column)*paint.cellWidth
		if extra.shaped {
			x = left + extra.x
		}
		if paint.showCaret && editor.content.Width > 0 && x >= editor.content.X-1 && x <= editor.content.X+editor.content.Width {
			canvas.Fill(paint.caretBar(x, y), paint.caretColor)
		}
		paint.caretCursor++
	}
}

// indentGuides draws a hairline at the start of every complete indentation
// level of the row's line, so a guide never lands on or past the first text
// column.
func (paint *codePaint) indentGuides(row codeRow, y, left float32) {
	editor := paint.editor
	if int(row.line) >= len(editor.indents) {
		return
	}
	indent := editor.indents[row.line]
	step := editor.tabWidth
	first := (paint.firstColumn / step) * step
	color := paint.invisibleColor
	color.Alpha *= 0.5
	for column := first; column+step <= indent && column <= paint.lastColumn; column += step {
		x := left + float32(column)*paint.cellWidth
		if x < editor.content.X || x+1 > editor.content.X+editor.content.Width {
			continue
		}
		paint.canvas.Fill(gfx.Rect{X: x, Y: y, Width: 1, Height: paint.lineHeight}, color)
	}
}

func (paint *codePaint) representationBlobs(row codeRow, y, left float32, highlight []CodeEditorRun) {
	editor := paint.editor
	if len(editor.reps) == 0 {
		return
	}
	column, highlightIndex := 0, 0
	inlays := inlaysFrom(editor.inlays, int(row.start))
	for at := int(row.start); at < int(row.end); {
		_, hint := inlays.at(at)
		column += hint
		if column > paint.lastColumn {
			break
		}
		character, size := decodeAt(paint.value, at)
		representation, represented := representationOf(editor.reps, character)
		width := displayCellsFor(character, column, editor.tabWidth, representation, represented)
		if represented && representation.Blob && representation.Label != "" && width > 0 && column+width > paint.firstColumn {
			sourceColumn := at - int(row.lineStart)
			for highlightIndex < len(highlight) && highlight[highlightIndex].End <= sourceColumn {
				highlightIndex++
			}
			color := paint.foreground
			if highlightIndex < len(highlight) && highlight[highlightIndex].Start <= sourceColumn {
				color = highlight[highlightIndex].Color
				if editor.disabled {
					color.Alpha *= 0.5
				}
			}
			selected := at >= paint.selectionStart && at < paint.selectionEnd
			if len(paint.selectionRanges) > 0 {
				index := sort.Search(len(paint.selectionRanges), func(index int) bool { return paint.selectionRanges[index].End > at })
				selected = index < len(paint.selectionRanges) && paint.selectionRanges[index].Start <= at
			}
			if selected && paint.selectionForeground.Alpha > 0 {
				color = paint.selectionForeground
			}
			paint.canvas.Rounded(gfx.Rect{
				X:     left + float32(column)*paint.cellWidth + 1,
				Y:     y + paint.textTop + 1,
				Width: max(1, float32(width)*paint.cellWidth-2), Height: max(1, paint.cellHeight-2),
			}, 2, color)
		}
		column += width
		at += size
	}
}

func (paint *codePaint) whitespace(row codeRow, y, left float32) {
	column := 0
	inlays := inlaysFrom(paint.editor.inlays, int(row.start))
	for at := int(row.start); at < int(row.end); {
		_, hint := inlays.at(at)
		column += hint
		if column > paint.lastColumn {
			// Columns only grow along the row, so what remains is off screen. A
			// minified line is one row of megabytes, and walking all of it would
			// cost that once per paint for markers nobody can see.
			break
		}
		character, size := decodeAt(paint.value, at)
		representation, represented := representationOf(paint.editor.reps, character)
		width := displayCellsFor(character, column, paint.editor.tabWidth, representation, represented)
		if !represented && column+width >= paint.firstColumn && column <= paint.lastColumn {
			x := left + float32(column)*paint.cellWidth
			paint.whitespaceMark(character, y, x, x+float32(width)*paint.cellWidth)
		}
		column += width
		at += size
	}
}

func (paint *codePaint) whitespaceMark(character rune, y, leading, trailing float32) {
	centerY := y + paint.lineHeight/2
	switch character {
	case ' ':
		paint.canvas.Rounded(gfx.Rect{X: (leading+trailing)/2 - 1, Y: centerY - 1, Width: 2, Height: 2}, 1, paint.invisibleColor)
	case '\t':
		left, right := leading+2, trailing-3
		head := right - 2
		if leading > trailing {
			left, right = trailing+3, leading-2
			head = left
		}
		paint.canvas.Fill(gfx.Rect{X: left, Y: centerY, Width: max(1, right-left), Height: 1}, paint.invisibleColor)
		paint.canvas.Fill(gfx.Rect{X: head, Y: centerY - 2, Width: 2, Height: 1}, paint.invisibleColor)
		paint.canvas.Fill(gfx.Rect{X: head, Y: centerY + 2, Width: 2, Height: 1}, paint.invisibleColor)
	}
}

func (paint *codePaint) endsWithLineBreak(index, end int) bool {
	return !paint.editor.softWrapped(index) && end < len(paint.value) &&
		(paint.value[end] == '\n' || paint.value[end] == '\r' && end+1 < len(paint.value) && paint.value[end+1] == '\n')
}

func (paint *codePaint) lineEnding(row codeRow, y, edge float32, rtl bool) {
	label := paint.eolLabel
	if int(row.line) < len(paint.eolLabels) && paint.eolLabels[row.line] != "" {
		label = paint.eolLabels[row.line]
	}
	if label == "" {
		label = "LF"
	}
	width := float32(len(label)) * paint.cellWidth
	x := edge + 2
	if rtl {
		x = edge - 2 - width
	}
	paint.canvas.Label(label, gfx.Rect{
		X:      x,
		Y:      y + paint.textTop,
		Width:  width,
		Height: paint.cellHeight,
	}, gfx.TextStyle{Size: paint.size * 0.75, Color: paint.invisibleColor, Mono: true, MonoFace: paint.face})
}

// lineRuns is the highlight of the row's logical line, kept while its rows are
// painted one after the other: the runs in order and within the line, with the
// ones the highlighter got wrong dropped.
func (paint *codePaint) lineRuns(row codeRow) []CodeEditorRun {
	editor := paint.editor
	if editor.runLine == int(row.line) {
		return editor.lineRuns
	}
	editor.runLine = int(row.line)
	editor.lineRuns = editor.lineRuns[:0]
	if paint.highlight == nil && paint.highlightLine == nil {
		return nil
	}
	start := int(row.lineStart)
	end := len(paint.value)
	if newline := strings.IndexByte(paint.value[start:], '\n'); newline >= 0 {
		end = start + newline
	}
	line := paint.value[start:end]
	if len(line) > CodeEditorMaxHighlightedLine {
		return nil
	}
	var highlighted []CodeEditorRun
	if paint.highlightLine != nil {
		highlighted = paint.highlightLine(paint.language, int(row.line), line, editor.lineRuns[:0])
	} else {
		highlighted = paint.highlight(paint.language, line, editor.lineRuns[:0])
	}
	kept := cleanHighlight(line, highlighted)
	editor.lineRuns = kept
	return kept
}

// CodeEditorCommand is an editing command a key asks a code editor for.
type CodeEditorCommand uint8

const (
	CodeEditorNoCommand CodeEditorCommand = iota
	// CodeEditorInsertTab is the Tab key: indent the selected lines, or insert a
	// tab or spaces to the next tab stop.
	CodeEditorInsertTab
	// CodeEditorOutdent is Shift+Tab and Command or Control+[.
	CodeEditorOutdent
	// CodeEditorIndent is Command or Control+].
	CodeEditorIndent
	// CodeEditorToggleComment is Command or Control+/.
	CodeEditorToggleComment
	// CodeEditorMoveLinesUp and CodeEditorMoveLinesDown are Alt+Up and Alt+Down.
	CodeEditorMoveLinesUp
	CodeEditorMoveLinesDown
	// CodeEditorDuplicateLinesUp and CodeEditorDuplicateLinesDown are
	// Shift+Alt+Up and Shift+Alt+Down.
	CodeEditorDuplicateLinesUp
	CodeEditorDuplicateLinesDown
	// CodeEditorDeleteLines is Shift+Command or Control+K.
	CodeEditorDeleteLines
)

// CodeEditorCommandForKey says which editing command a key press asks for in a
// code editor. Text insertion, deletion, movement and undo stay with the text
// system and TextareaMovementForKey. Pass the key event of the focused editor to
// it, then the command to CodeEditorCommand.Apply. Tab is a focus key to the
// runtime, so an application takes it here, in its key handler, to keep it in
// the editor.
func CodeEditorCommandForKey(event gfx.KeyEvent) (CodeEditorCommand, bool) {
	if event.Release {
		return CodeEditorNoCommand, false
	}
	shift := event.Modifiers&gfx.ModifierShift != 0
	alt := event.Modifiers&gfx.ModifierAlt != 0
	primary := event.Modifiers&(gfx.ModifierControl|gfx.ModifierMeta) != 0
	switch {
	case event.Key == gfx.KeyTab && !primary && !alt:
		if shift {
			return CodeEditorOutdent, true
		}
		return CodeEditorInsertTab, true
	case alt && !primary && event.Key == gfx.KeyUp:
		if shift {
			return CodeEditorDuplicateLinesUp, true
		}
		return CodeEditorMoveLinesUp, true
	case alt && !primary && event.Key == gfx.KeyDown:
		if shift {
			return CodeEditorDuplicateLinesDown, true
		}
		return CodeEditorMoveLinesDown, true
	case primary && !alt && !shift:
		switch event.Text {
		case "/":
			return CodeEditorToggleComment, true
		case "]":
			return CodeEditorIndent, true
		case "[":
			return CodeEditorOutdent, true
		}
	case primary && !alt && shift && strings.EqualFold(event.Text, "k"):
		return CodeEditorDeleteLines, true
	}
	return CodeEditorNoCommand, false
}

// Apply runs the command on editor, as one undo unit, with the options set by
// text.Editor.SetCode (the defaults when it has none), and reports whether it was
// a command at all.
func (command CodeEditorCommand) Apply(editor *text.Editor) bool {
	options, _ := editor.Code()
	switch command {
	case CodeEditorInsertTab:
		editor.InsertTabCode(options)
	case CodeEditorOutdent:
		editor.OutdentCode(options)
	case CodeEditorIndent:
		editor.IndentLinesCode(options)
	case CodeEditorToggleComment:
		editor.ToggleLineComment(options)
	case CodeEditorMoveLinesUp:
		editor.MoveLines(true)
	case CodeEditorMoveLinesDown:
		editor.MoveLines(false)
	case CodeEditorDuplicateLinesUp:
		editor.DuplicateLines(true)
	case CodeEditorDuplicateLinesDown:
		editor.DuplicateLines(false)
	case CodeEditorDeleteLines:
		editor.DeleteLines()
	default:
		return false
	}
	return true
}

// measureIndents finds every line's indent guide level once for the laid out
// text; a refit keeps them up to date from then on.
func (editor *CodeEditor) measureIndents() {
	if editor.indents != nil {
		return
	}
	editor.rawIndents = appendRawIndents(editor.rawIndents[:0], editor.text, editor.tabWidth, editor.reps)
	editor.indents = append(make([]int, 0, len(editor.rawIndents)), editor.rawIndents...)
	resolveIndents(editor.indents, editor.rawIndents, 0, len(editor.indents))
}

// CodeEditorFoldState manages folded ranges for a CodeEditor across edits.
// It tracks collapsed headers as lines are inserted or deleted above them and
// caches parsed fold ranges until the document text actually changes.
type CodeEditorFoldState struct {
	// EndID, when set, has Snapshot mark the last line of an expanded block too. It is
	// called with the block's header line.
	EndID func(header int) gfx.ID

	text      string
	synced    bool
	ranges    []CodeEditorFoldRange
	collapsed map[int]bool
	foldedBuf []CodeEditorFoldRange
	markerBuf []CodeEditorFoldMarker
}

// Reset clears cached ranges and collapsed state for a newly loaded document.
func (state *CodeEditorFoldState) Reset() {
	state.text = ""
	state.synced = false
	state.ranges = nil
	clear(state.collapsed)
	state.foldedBuf = state.foldedBuf[:0]
	state.markerBuf = state.markerBuf[:0]
}

// Sync updates cached ranges only when text has changed since the last Sync.
// Before filtering stale headers against the new ranges, it shifts existing
// collapsed header lines across any lines inserted or deleted above them.
func (state *CodeEditorFoldState) Sync(text string, parse func(string) []CodeEditorFoldRange) bool {
	if state.synced && state.text == text {
		return false
	}
	if state.synced && len(state.collapsed) > 0 {
		state.adjustCollapsedForEdit(state.text, text)
	}
	state.text = text
	state.synced = true
	if parse != nil {
		state.ranges = parse(text)
	} else {
		state.ranges = nil
	}
	state.pruneCollapsed()
	return true
}

func (state *CodeEditorFoldState) adjustCollapsedForEdit(before, after string) {
	prefixBytes := commonPrefixLen(before, after)
	suffixBytes := commonSuffixLen(before[prefixBytes:], after[prefixBytes:])

	oldLines := strings.Count(before, "\n") + 1
	newLines := strings.Count(after, "\n") + 1
	delta := newLines - oldLines
	if delta == 0 {
		return
	}

	prefixLines := strings.Count(before[:prefixBytes], "\n")
	suffixStartByte := len(before) - suffixBytes
	oldTailStart := strings.Count(before[:suffixStartByte], "\n")
	if suffixStartByte > 0 && before[suffixStartByte-1] != '\n' {
		oldTailStart++
	}
	if prefixLines > oldTailStart {
		oldTailStart = prefixLines
	}

	next := make(map[int]bool, len(state.collapsed))
	for header := range state.collapsed {
		switch {
		case header < prefixLines:
			next[header] = true
		case header >= oldTailStart:
			shifted := header + delta
			if shifted >= 0 {
				next[shifted] = true
			}
		default:
			next[header] = true
		}
	}
	state.collapsed = next
}

func commonPrefixLen(a, b string) int {
	limit := min(len(a), len(b))
	i := 0
	for i < limit && a[i] == b[i] {
		i++
	}
	return i
}

func commonSuffixLen(a, b string) int {
	limit := min(len(a), len(b))
	i := 0
	for i < limit && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	return i
}

func (state *CodeEditorFoldState) pruneCollapsed() {
	if len(state.collapsed) == 0 {
		return
	}
	if len(state.ranges) == 0 {
		clear(state.collapsed)
		return
	}
	valid := make(map[int]struct{}, len(state.ranges))
	for _, r := range state.ranges {
		valid[r.Header] = struct{}{}
	}
	for header := range state.collapsed {
		if _, ok := valid[header]; !ok {
			delete(state.collapsed, header)
		}
	}
}

// HasRanges reports whether any foldable block exists.
func (state *CodeEditorFoldState) HasRanges() bool {
	return len(state.ranges) > 0
}

// IsCollapsed reports whether header line is currently collapsed.
func (state *CodeEditorFoldState) IsCollapsed(line int) bool {
	return state.collapsed[line]
}

// RangeForHeader returns the fold range starting at line, if any.
func (state *CodeEditorFoldState) RangeForHeader(line int) (CodeEditorFoldRange, bool) {
	for _, r := range state.ranges {
		if r.Header == line {
			return r, true
		}
	}
	return CodeEditorFoldRange{}, false
}

// Toggle flips the collapsed state of a valid header line.
func (state *CodeEditorFoldState) Toggle(line int) bool {
	if _, ok := state.RangeForHeader(line); !ok {
		return false
	}
	if state.collapsed == nil {
		state.collapsed = make(map[int]bool)
	}
	if state.collapsed[line] {
		delete(state.collapsed, line)
	} else {
		state.collapsed[line] = true
	}
	return true
}

// SetCollapsed explicitly sets the collapsed state of a valid header line.
func (state *CodeEditorFoldState) SetCollapsed(line int, collapsed bool) bool {
	if _, ok := state.RangeForHeader(line); !ok {
		return false
	}
	if state.collapsed[line] == collapsed {
		return false
	}
	if collapsed {
		if state.collapsed == nil {
			state.collapsed = make(map[int]bool)
		}
		state.collapsed[line] = true
	} else {
		delete(state.collapsed, line)
	}
	return true
}

// Ranges are the foldable blocks of the text given to Sync, in the order of their headers.
func (state *CodeEditorFoldState) Ranges() []CodeEditorFoldRange { return state.ranges }

// FoldAll collapses every block.
func (state *CodeEditorFoldState) FoldAll() bool {
	if len(state.collapsed) == len(state.ranges) {
		return false
	}
	if state.collapsed == nil {
		state.collapsed = make(map[int]bool, len(state.ranges))
	}
	for _, r := range state.ranges {
		state.collapsed[r.Header] = true
	}
	return true
}

// UnfoldAll expands every collapsed block.
func (state *CodeEditorFoldState) UnfoldAll() bool {
	if len(state.collapsed) == 0 {
		return false
	}
	clear(state.collapsed)
	return true
}

// UnfoldContaining expands any collapsed block whose hidden lines include line.
func (state *CodeEditorFoldState) UnfoldContaining(line int) bool {
	if len(state.collapsed) == 0 {
		return false
	}
	changed := false
	for _, r := range state.ranges {
		if state.collapsed[r.Header] && line > r.Header && line <= r.LastLine {
			delete(state.collapsed, r.Header)
			changed = true
		}
	}
	return changed
}

// FoldContainingAt returns the header of the innermost foldable range covering line.
func (state *CodeEditorFoldState) FoldContainingAt(line int) (int, bool) {
	bestHeader := -1
	bestSpan := int(^uint(0) >> 1)
	for _, r := range state.ranges {
		if line >= r.Header && line <= r.LastLine {
			span := r.LastLine - r.Header
			if span < bestSpan {
				bestSpan = span
				bestHeader = r.Header
			}
		}
	}
	return bestHeader, bestHeader >= 0
}

// Snapshot builds non-overlapping FoldedLines and sorted FoldMarkers slices
// backed by reusable internal buffers.
func (state *CodeEditorFoldState) Snapshot(
	collapseLabel, expandLabel string,
	foldID, badgeID func(line int) gfx.ID,
) ([]CodeEditorFoldRange, []CodeEditorFoldMarker) {
	if len(state.ranges) == 0 {
		return nil, nil
	}
	state.foldedBuf = state.foldedBuf[:0]
	state.markerBuf = state.markerBuf[:0]
	coveredUntil := -1
	for _, r := range state.ranges {
		collapsed := state.collapsed[r.Header]
		label := collapseLabel
		if collapsed {
			label = expandLabel
		}
		var id, placeholderID gfx.ID
		if foldID != nil {
			id = foldID(r.Header)
		}
		if collapsed && badgeID != nil {
			placeholderID = badgeID(r.Header)
		}
		state.markerBuf = append(state.markerBuf, CodeEditorFoldMarker{
			Line:          r.Header,
			ID:            id,
			PlaceholderID: placeholderID,
			Collapsed:     collapsed,
			Label:         label,
		})
		if collapsed && r.Header > coveredUntil {
			state.foldedBuf = append(state.foldedBuf, r)
			coveredUntil = r.LastLine
		}
	}
	if state.EndID != nil {
		state.markEnds(collapseLabel)
	}
	return state.foldedBuf, state.markerBuf
}

// markEnds adds the markers of the lines that expanded blocks end on, where no block starts.
// Of several blocks that end on a line the outermost counts.
func (state *CodeEditorFoldState) markEnds(label string) {
	taken := make(map[int]bool, 2*len(state.ranges))
	for _, marker := range state.markerBuf {
		taken[marker.Line] = true
	}
	for _, r := range state.ranges {
		line := max(r.EndLine, r.LastLine)
		if state.collapsed[r.Header] || taken[line] {
			continue
		}
		taken[line] = true
		state.markerBuf = append(state.markerBuf, CodeEditorFoldMarker{Line: line, ID: state.EndID(r.Header), End: true, Label: label})
	}
	slices.SortStableFunc(state.markerBuf, func(a, b CodeEditorFoldMarker) int { return a.Line - b.Line })
}
