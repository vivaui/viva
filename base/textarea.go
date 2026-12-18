package base

import (
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// TextareaCommand is a request for the caller-owned editor. The component
// never applies commands or retains editor state itself.
type TextareaCommand uint8

const (
	TextareaCommandNone TextareaCommand = iota
	TextareaCommandInsertNewline
)

// TextareaSemantics is the typed semantic projection of a textarea snapshot.
// Selection and composition remain UTF-8 byte ranges matching the paint API.
type TextareaSemantics struct {
	ID               gfx.ID
	Label            string
	Value            string
	Hint             string
	Focused          bool
	Disabled         bool
	ReadOnly         bool
	Invalid          bool
	SelectionStart   int
	SelectionEnd     int
	CompositionStart int
	CompositionEnd   int
}

// TextareaSnapshot is a caller-owned multiline editor presentation. Long lines
// wrap at the width of the box, as in shadcn's textarea, and a newline in
// DisplayValue starts a row; scrolling follows the caret when Layout is set.
// Editing and IME state remain owned by the application/runtime.
type TextareaSnapshot struct {
	PaintLine    func(*gfx.Canvas, string, gfx.Rect, gfx.TextStyle)
	ID           gfx.ID
	Label        string
	Value        string
	DisplayValue string
	Placeholder  string
	// PlaceholderColor colors Placeholder; zero keeps the theme's muted foreground.
	PlaceholderColor Color
	Hint             string
	Disabled         bool
	ReadOnly         bool
	Invalid          bool
	// Secure makes it a password field, as InputSnapshot.Secure does for a
	// single-line one: the value is never exposed, DisplayValue is ignored, and
	// the box paints one bullet in place of each rune of Value, a line break
	// kept. With a Layout the bullets are the rows it keeps between paints and,
	// by their rows, the caret, the selection and a press land where they do for
	// text; the offsets Layout reports stay offsets into Value. Without one the
	// box paints a run of bullets for each row from its first, and no caret or
	// selection.
	Secure bool
	// Warning paints the field with the warning border; Invalid wins over it.
	Warning       bool
	Focused       bool
	NativeEditing bool
	ShowCaret     bool
	// HideEditorText makes the platform editor behind a focused textarea
	// invisible: the component paints the text, selection, composition and caret
	// itself and the editor is only where input arrives (set NativeEditing
	// false, ShowCaret true). A platform editor draws one line, centered in its
	// box, which is right for an input and wrong for a box of several rows, where
	// the caret would sit in the middle instead of on the first line.
	HideEditorText bool
	// NoWrap keeps every line on one row, clipped at the edge of the box, as
	// `white-space: pre` does. The default wraps.
	NoWrap bool
	// SingleLine tells the platform editor behind the textarea to send Enter as a
	// key event rather than inserting a newline. The multi-line layout and painting
	// are unchanged. An application toggles it while a completion popup is open so
	// Enter can choose a candidate; when the popup closes, newline editing resumes.
	SingleLine bool
	// TextSize and TextWeight style the rows' text; zero keeps the theme's body
	// size and the regular weight. A page's element passes its own FontSize and
	// Weight here, so the rows, the caret and the native editor agree.
	TextSize, TextWeight float32
	// LineHeight is each row's vertical advance; zero keeps the body size plus
	// seven. A page's element passes its own LineHeight here, so the rows, the
	// caret and AutoGrow's measure agree.
	LineHeight float32
	// InsetTop reserves room above the editor for caller-owned controls. The
	// native text bounds and caret placement use the same inset as the paint.
	InsetTop float32
	// InsetBottom keeps that much more of the bottom of the box free of text, for
	// controls the caller lays over it, such as an input group's block-end addon:
	// the rows scroll above them rather than behind.
	InsetBottom float32
	// InsetRight reserves room for caller-owned controls such as a scrollbar.
	InsetRight float32
	// Mono lays the text out on the fixed-pitch grid of MonoFace.
	Mono     bool
	MonoFace gfx.MonoFace
	// Count is text shown at the end of a row of its own under the rows, above
	// InsetBottom, such as the "12/80" a page's TextArea shows for ShowCount. The
	// rows scroll above it as they do above InsetBottom.
	Count string
	// Layout makes the rows the application's to move through: it keeps them from
	// one frame to the next (so a steady paint allocates nothing), scrolls to the
	// caret and, held by the application's key and pointer handlers, moves the
	// caret by visual row (see TextareaLayout). Without it the box wraps and
	// paints from its first row, which suits a box that shows what is in it.
	// With it, DisplayValue must be empty or the text of Value, whose byte
	// offsets Layout reports.
	Layout         *TextareaLayout
	Caret          int
	SelectionStart int
	SelectionEnd   int
	// SelectionRanges, when nonempty, replaces the single selection for
	// painting: the selections of a multi-selection editor (see
	// text.Editor.SelectionSpansInto), as byte offsets into Value in order and
	// non-overlapping. Collapsed ones paint nothing; only the primary has Caret.
	// A Secure box paints its one selection only.
	SelectionRanges  []text.Span
	CompositionStart int
	CompositionEnd   int
	// Blink is the phase of the caret the component paints itself (see
	// HideEditorText): the caret is drawn only while it is lit. Nil keeps it lit.
	Blink *CaretBlink
}

// BottomInset is the room the rows keep free at the bottom of the box: InsetBottom,
// and the row Count is shown on.
func (snapshot TextareaSnapshot) BottomInset(theme Theme) float32 {
	inset := max(snapshot.InsetBottom, 0)
	if snapshot.Count != "" {
		inset += TextareaCountRow(theme)
	}
	return inset
}

// TextareaCountRow is the height of the row a textarea shows its Count on.
func TextareaCountRow(theme Theme) float32 { return theme.Metrics.FontSizeM + 7 }

// TextareaMovement is a way of moving the caret of a wrapping Textarea that
// depends on how its text is laid out in rows.
type TextareaMovement uint8

const (
	TextareaMoveNone TextareaMovement = iota
	// TextareaMoveUp and TextareaMoveDown go one row, to the place nearest the
	// column the caret had when the run of vertical moves began.
	TextareaMoveUp
	TextareaMoveDown
	// TextareaMoveLineStart and TextareaMoveLineEnd go to the ends of the
	// visual row, not of the line up to a newline.
	TextareaMoveLineStart
	TextareaMoveLineEnd
	// TextareaMovePageUp and TextareaMovePageDown go a box of rows.
	TextareaMovePageUp
	TextareaMovePageDown
	TextareaMoveTextStart
	TextareaMoveTextEnd
)

// TextareaLayout is the visual-row layout of one Textarea, held by the
// application next to its editor and given to every paint through
// TextareaSnapshot.Layout. The text and its byte offsets stay the application's;
// the layout knows only where they fall on the screen:
//
//   - it keeps the wrapped rows and the scroll position between frames, so a
//     steady paint builds nothing, and scrolls to keep the caret in view when
//     the caret moves;
//   - Move turns an arrow, Home, End or Page key into the byte offset it leads
//     to, keeping the column of a run of Up and Down;
//   - OffsetAt and CaretBounds, which the runtime reads through the hit region
//     (gfx.TextPlacement), put the caret where a press lands and the
//     input-method window where the caret is;
//   - ContentHeight sizes a box that grows with its text.
//
// The text and its byte offsets stay the application's throughout, for a Secure
// box too (see Conceal); the layout knows only where they fall on the screen.
//
// The zero value is ready. It is not safe for concurrent use, and one layout
// serves one textarea.
type TextareaLayout struct {
	canvas   *gfx.Canvas
	text     string
	Rows     []gfx.TextRow
	wrap     bool
	mono     bool
	face     gfx.MonoFace
	weight   float32
	monoLine gfx.FittedMonoLine
	// A clicked bidi boundary can have two visual edges.
	monoHit      gfx.TextHit
	monoHitRow   int
	monoHitValid bool
	fittedMono   bool
	size         float32
	width        float32 // the width rows were wrapped to
	fonts        uint32  // the canvas's FontGeneration the rows were measured in
	// concealed is the secret whose rows these are while the box is a Secure
	// one; off, the rows are the text's own.
	concealed concealedText
	// exact tells for each row whether the canvas wrapped it (Show) or it is still
	// the estimate Fit made; estimated counts the estimated ones.
	exact     []bool
	estimated int
	cell      float32 // the advance of a fixed-pitch cell, including display scale
	// boxWidth is the outer width the box was last laid out in, which AutoGrow
	// measures the next time the page lays the box out. It is zero before the
	// first paint.
	boxWidth float32
	fitted   bool

	// What the last paint showed.
	Painted    bool
	Content    gfx.Rect
	LineHeight float32
	Scroll     float32
	Caret      gfx.Rect
	CaretShown bool

	// The caret the view last followed.
	followed      int
	followedRow   int
	FollowedValid bool

	// A run of Up and Down keeps the column the caret began at.
	goal       float32
	goalCaret  int
	goalActive bool
	// A caret at the end of a wrapped row is also the start of the next; it is
	// drawn at the end of the first when it got there by going to that end.
	Upstream      bool
	UpstreamCaret int
}

// concealedText is a layout's memory of a Secure box: the bullets its rows are
// made of, kept while the text they stand for is the same, so a steady paint
// builds nothing. Off are both strings dropped, so a layout keeps no secret it
// does not show.
type concealedText struct {
	on      bool
	value   string // the text the application holds
	bullets string // what its rows are made of
}

// Conceal makes the layout one whose rows are bullets, for a Secure box: Fit is
// given the text the application holds as it always is and lays one bullet out
// in place of each of its runes, a line break kept; RowsText and RowsOffset tell
// what was painted. The offsets Show, Move and OffsetAt take and answer stay
// offsets into that text. Conceal(false) lays the text out as it is again.
func (layout *TextareaLayout) Conceal(secure bool) {
	if layout.concealed.on == secure {
		return
	}
	layout.concealed = concealedText{on: secure}
	layout.fitted = false
}

// RowsText is the text the layout's rows index, once it is fitted: the text it
// was fitted to, or the bullets it lays out for it while it conceals.
func (layout *TextareaLayout) RowsText() string { return layout.text }

// RowsOffset is offset into RowsText of offset, an offset into the text the
// layout was last fitted to.
func (layout *TextareaLayout) RowsOffset(offset int) int {
	return layout.rowOffset(offset)
}

// rows is the text Fit lays out for value: value, or the bullets it stands for
// while the layout conceals.
func (layout *TextareaLayout) rows(value string) string {
	c := &layout.concealed
	if !c.on {
		return value
	}
	if value != c.value {
		c.value, c.bullets = value, text.Bullets(value)
	}
	return c.bullets
}

// rowOffset is an offset into the value in the rows' terms: where its bullet
// starts. A layout that shows the text itself maps nothing.
func (layout *TextareaLayout) rowOffset(offset int) int {
	c := &layout.concealed
	if !c.on {
		return offset
	}
	if offset == len(c.value) {
		return len(c.bullets)
	}
	return text.BulletOffset(c.value, offset)
}

// textOffset is an offset into the rows in the value's terms.
func (layout *TextareaLayout) textOffset(offset int) int {
	if !layout.concealed.on {
		return offset
	}
	return text.ValueOffset(layout.concealed.value, offset)
}

// Semantics returns a normalized, allocation-free semantic snapshot. It does
// not claim that a platform bridge exposes selection or invalid state yet. A
// Secure box has no value to report.
func (snapshot TextareaSnapshot) Semantics() TextareaSemantics {
	display := snapshot.DisplayValue
	if display == "" || snapshot.Secure {
		display = snapshot.Value
	}
	selectionStart, selectionEnd := textareaRange(display, snapshot.SelectionStart, snapshot.SelectionEnd)
	compositionStart, compositionEnd := textareaRange(display, snapshot.CompositionStart, snapshot.CompositionEnd)
	value := snapshot.Value
	if snapshot.Secure {
		value = ""
	}
	return TextareaSemantics{
		ID: snapshot.ID, Label: snapshot.Label, Value: value, Hint: snapshot.Hint,
		Focused: snapshot.Focused && !snapshot.Disabled, Disabled: snapshot.Disabled,
		ReadOnly: snapshot.ReadOnly, Invalid: snapshot.Invalid,
		SelectionStart: selectionStart, SelectionEnd: selectionEnd,
		CompositionStart: compositionStart, CompositionEnd: compositionEnd,
	}
}

// LayoutText is the text a Layout lays out: the one the box paints. A Secure box
// paints the bullets of its Value, so DisplayValue, ignored there, is not it.
func (snapshot TextareaSnapshot) LayoutText() string {
	if snapshot.DisplayValue != "" && !snapshot.Secure {
		return snapshot.DisplayValue
	}
	return snapshot.Value
}

// ScrollBy scrolls the box by dy pixels, down when positive, as a wheel does.
// The next paint keeps the offset until the caret moves.
func (layout *TextareaLayout) ScrollBy(dy float32) {
	if !layout.Painted {
		return
	}
	layout.Scroll = layout.clampScroll(layout.Scroll + dy)
}

// Wheel scrolls the box by a wheel event over the text it last painted, as ScrollBy does, and
// reports whether the box moved. A wheel the box cannot move with (it is at the end the wheel
// points to, or it shows all its rows) reports false, so the page scrolls instead.
func (layout *TextareaLayout) Wheel(event gfx.ScrollEvent) bool {
	content := layout.Content
	if !layout.Painted || event.X < content.X || event.X >= content.X+content.Width ||
		event.Y < content.Y || event.Y >= content.Y+content.Height {
		return false
	}
	dy := event.DeltaY
	if event.Pages != 0 {
		dy = event.StepYIn(1, content.Height)
	}
	if !event.Precise && dy > 0 && dy < 24 {
		dy = 24
	} else if !event.Precise && dy < 0 && dy > -24 {
		dy = -24
	}
	before := layout.Scroll
	layout.ScrollBy(dy)
	return layout.Scroll != before
}

// RowCount is how many rows text takes in a box of outer width width: one for
// each line that fits and as many as a longer one wraps to, and an empty one
// after a final newline. The rows it wraps are the ones the next paint at that
// width uses.
func (layout *TextareaLayout) RowCount(canvas *gfx.Canvas, theme gfx.Theme, text string, width float32, noWrap bool) int {
	layout.Fit(canvas, text, theme.Metrics.FontSizeM, textareaMax(0, width-2*theme.Metrics.TextInsetX()), !noWrap)
	return layout.realizeUpTo(-1)
}

// ContentHeight is the height a box of outer width width needs to show text
// without scrolling, never below the 64 pixels of the minimum: the
// `field-sizing: content` of shadcn's textarea. The application caps it where it
// wants the box to start scrolling.
func (layout *TextareaLayout) ContentHeight(canvas *gfx.Canvas, theme gfx.Theme, text string, width float32, noWrap bool) float32 {
	return layout.ContentHeightUpTo(canvas, theme, text, width, noWrap, -1)
}

// ContentHeightUpTo is ContentHeight for a box that grows to at most maxRows rows: the
// rows past that are not wrapped with the canvas, so a long text in an AutoGrow box costs
// the rows it can show. The height is exact while the text takes no more than maxRows
// rows, and taller than maxRows rows when it takes more. A negative maxRows is
// ContentHeight.
func (layout *TextareaLayout) ContentHeightUpTo(canvas *gfx.Canvas, theme gfx.Theme, text string, width float32, noWrap bool, maxRows int) float32 {
	width = textareaMax(0, width-2*theme.Metrics.TextInsetX())
	return layout.ContentHeightUpToStyle(canvas, text, gfx.TextStyle{Size: theme.Metrics.FontSizeM}, width, noWrap, maxRows)
}

// ContentHeightUpToStyle is ContentHeightUpTo for a styled textarea. Width is the
// space available to the rows inside the control's horizontal padding.
func (layout *TextareaLayout) ContentHeightUpToStyle(canvas *gfx.Canvas, text string, style gfx.TextStyle, width float32, noWrap bool, maxRows int) float32 {
	rows := layout.RowCountUpToStyle(canvas, text, style, width, noWrap, maxRows)
	return textareaMax(64, float32(rows)*(style.Size+7)+2*textareaPadY)
}

// RowCountUpToStyle fits text at width (the content width inside the control's
// horizontal padding) with style and returns how many rows it takes: exactly while
// that is no more than maxRows, and more than maxRows when it takes more. A
// negative maxRows counts every row. The rows it wraps are the ones the next paint
// at that width and style uses. The returned count is what AutoGrow multiplies by
// the box's own line height; it carries no minimum height.
func (layout *TextareaLayout) RowCountUpToStyle(canvas *gfx.Canvas, text string, style gfx.TextStyle, width float32, noWrap bool, maxRows int) int {
	layout.FitStyle(canvas, text, style, width, !noWrap)
	return layout.realizeUpTo(maxRows)
}

// BoxWidth is the outer width the box was last laid out in, which AutoGrow
// measures the next time the page lays it out. It is zero before the first
// paint.
func (layout *TextareaLayout) BoxWidth() float32 { return layout.boxWidth }

// SetBoxWidth records the outer width of a layout, which the page's AutoGrow
// measurement reads.
func (layout *TextareaLayout) SetBoxWidth(width float32) { layout.boxWidth = width }

// RequestRelayout has the page lay itself out and paint again within the same
// Draw: for a measurement that could only be made after the first layout, such
// as a TextArea whose content height follows the width it was given. A frame
// that belongs to no page (a bare preview) has nothing to relayout.
func (f *Frame) RequestRelayout() {
	if f.page != nil {
		f.page.retry = true
	}
}

// OffsetAt is the byte offset of the caret position nearest to a window point,
// for the runtime to place the caret on a press or drag. It implements
// gfx.TextPlacement.
func (layout *TextareaLayout) OffsetAt(point gfx.Point) (int, bool) {
	if !layout.Painted || !layout.fitted || len(layout.Rows) == 0 {
		return 0, false
	}
	row := int((point.Y - layout.Content.Y + layout.Scroll) / layout.LineHeight)
	if point.Y < layout.Content.Y-layout.Scroll {
		row = 0
	}
	row = max(0, min(row, len(layout.Rows)-1))
	offset, upstream := layout.offsetInRow(row, point.X-layout.Content.X)
	layout.setUpstream(offset, upstream)
	return layout.textOffset(offset), true
}

// CaretBounds is the row the caret was painted on, one pixel wide, in window
// coordinates; false while the caret is scrolled out of view. It implements
// gfx.TextPlacement.
func (layout *TextareaLayout) CaretBounds() (gfx.Rect, bool) {
	return layout.Caret, layout.Painted && layout.CaretShown
}

// Move returns the byte offset of value that movement leads to from caret, laid
// out as the last paint laid it out. Up on the first row goes to the start of
// the text and Down on the last to its end. It records the column of a run of
// vertical moves and where a caret at the end of a wrapped row is drawn, so call
// it for every movement and then put the caret at the offset it returns. For a
// layout that conceals, the rows are the bullets' and the offset it returns is
// into the value.
func (layout *TextareaLayout) Move(value string, caret int, movement TextareaMovement) int {
	at := textareaBoundary(value, caret)
	if layout.monoHitValid && layout.monoHit.Offset != layout.rowOffset(at) {
		layout.monoHitValid = false
	}
	rows := layout.rows(value)
	switch movement {
	case TextareaMoveTextStart:
		return layout.textOffset(layout.arrive(0, false))
	case TextareaMoveTextEnd:
		return layout.textOffset(layout.arrive(len(rows), false))
	}
	if !layout.Painted || layout.canvas == nil {
		return at
	}
	layout.FitStyle(layout.canvas, value, layout.textStyle(), layout.width, layout.wrap)
	caret = layout.rowOffset(at)
	row := layout.RowOf(caret)
	switch movement {
	case TextareaMoveLineStart:
		return layout.textOffset(layout.arrive(layout.Rows[row].Start, false))
	case TextareaMoveLineEnd:
		end, upstream := layout.rowEnd(row)
		return layout.textOffset(layout.arrive(end, upstream))
	case TextareaMoveUp, TextareaMoveDown, TextareaMovePageUp, TextareaMovePageDown:
	default:
		return at
	}
	step := 1
	if movement == TextareaMovePageUp || movement == TextareaMovePageDown {
		step = max(1, int(layout.Content.Height/layout.LineHeight)-1)
	}
	if movement == TextareaMoveUp || movement == TextareaMovePageUp {
		step = -step
	}
	if !layout.goalActive || layout.goalCaret != caret {
		layout.goal = layout.columnOf(row, caret)
	}
	target := row + step
	var offset int
	var upstream bool
	switch {
	case target < 0:
		offset = 0
	case target >= len(layout.Rows):
		offset = len(rows)
	default:
		offset, upstream = layout.offsetInRow(target, layout.goal)
	}
	goal := layout.goal
	layout.arrive(offset, upstream)
	layout.goal, layout.goalCaret, layout.goalActive = goal, offset, true
	return layout.textOffset(offset)
}

// arrive notes where the caret ended up and returns it.
func (layout *TextareaLayout) arrive(offset int, upstream bool) int {
	layout.setUpstream(offset, upstream)
	layout.goalActive = false
	return offset
}

func (layout *TextareaLayout) setUpstream(offset int, upstream bool) {
	layout.Upstream, layout.UpstreamCaret = upstream, offset
}

// Fit lays value out in rows at width unless they already are, and keeps what it
// laid them out with for the events that follow. For a layout that conceals, the
// rows are those of the bullets it shows for value (Conceal).
//
// The rows are estimated with the reference metrics (gfx.WrapRowEstimate), which shape
// nothing, and Show wraps the ones the box shows with the canvas: opening a long text
// costs the rows in view, not one shaped line for every row of the text. A paragraph
// wraps on its own, so when only the text changed since the last fit, only the
// paragraphs an edit touched are laid out again: the rows before them are kept and the
// rows after them move by the length the edit added or removed. Other fonts, a size or
// a width lay the whole text out again.
func (layout *TextareaLayout) Fit(canvas *gfx.Canvas, value string, size, width float32, wrap bool) {
	layout.FitStyle(canvas, value, gfx.TextStyle{Size: size}, width, wrap)
}

// FitStyle is Fit with the size and fixed-pitch face from style. A proportional
// textarea measures in regular weight; a fixed-pitch textarea measures by cells.
func (layout *TextareaLayout) FitStyle(canvas *gfx.Canvas, value string, style gfx.TextStyle, width float32, wrap bool) {
	var face gfx.MonoFace
	var cell float32
	if style.Mono {
		face = style.MonoFace
		if wrap {
			cell, _ = canvas.MonoCellSize(style.Size, face)
		}
	}
	fonts := canvas.FontGeneration()
	weight := float32(0)
	if style.Mono {
		weight = style.Weight
	}
	same := layout.fitted && layout.canvas == canvas && layout.fonts == fonts &&
		layout.wrap == wrap && layout.size == style.Size && layout.width == width &&
		layout.mono == style.Mono && layout.face == face && layout.cell == cell && layout.weight == weight
	layout.canvas = canvas
	// The rows are the value's, or the bullets a concealed layout shows for it.
	text := layout.rows(value)
	if same && layout.text == text {
		return
	}
	layout.monoHitValid = false
	layout.size, layout.width, layout.wrap = style.Size, width, wrap
	layout.mono, layout.face, layout.cell, layout.weight = style.Mono, face, cell, weight
	if same {
		layout.rewrap(text)
	} else {
		layout.Rows, layout.exact, layout.estimated = layout.Rows[:0], layout.exact[:0], 0
		layout.estimate(text, 0, len(text)+1)
	}
	layout.fitted, layout.fonts, layout.text = true, fonts, text
}

func (layout *TextareaLayout) textStyle() gfx.TextStyle {
	weight := float32(gfx.WeightRegular)
	if layout.mono {
		weight = layout.weight
	}
	return gfx.TextStyle{Size: layout.size, Weight: weight, Mono: layout.mono, MonoFace: layout.face}
}

// MonoLine is the reusable fitted geometry for the row currently being painted.
func (layout *TextareaLayout) MonoLine() *gfx.FittedMonoLine { return &layout.monoLine }

// PrepareMono selects the presentation used by this paint and discards stale
// click affinity when the editor moves its caret independently.
func (layout *TextareaLayout) PrepareMono(caret int, fitted bool) {
	if layout.fittedMono != fitted || layout.monoHitValid && layout.monoHit.Offset != caret {
		layout.monoHitValid = false
	}
	layout.fittedMono = fitted
}

// MonoCaret returns the fitted caret edge, retaining the edge chosen by a hit.
func (layout *TextareaLayout) MonoCaret(rowStart, offset int, line *gfx.FittedMonoLine) float32 {
	if layout.monoHitValid && layout.monoHitRow == rowStart && layout.monoHit.Offset == offset {
		return layout.monoHit.X
	}
	return line.Caret(offset - rowStart)
}

// wrapWidth is the width rows wrap at, 0 for rows that never wrap.
func (layout *TextareaLayout) wrapWidth() float32 {
	if !layout.wrap {
		return 0
	}
	return layout.width
}

// estimate appends the estimated rows of the paragraphs of text from the one starting
// at from to the one before resume (len(text)+1 for the last).
func (layout *TextareaLayout) estimate(text string, from, resume int) {
	width := layout.wrapWidth()
	style := layout.textStyle()
	for at := from; at >= 0 && at < resume; {
		var row gfx.TextRow
		row, at = gfx.WrapRowEstimateStyle(text, at, style, width)
		layout.Rows = append(layout.Rows, row)
		// A row that does not wrap is measured by nothing, so it is what the canvas gives.
		layout.exact = append(layout.exact, width <= 0)
		if width > 0 {
			layout.estimated++
		}
	}
}

// rewrap lays out again the paragraphs of the last fitted text that differ in text,
// keeping the rows of the others.
func (layout *TextareaLayout) rewrap(text string) {
	old := layout.text
	prefix := commonPrefix(old, text)
	suffix := commonSuffix(old[prefix:], text[prefix:])
	// The edit spans the paragraphs from the one the first changed byte is in to the
	// one the last is in; the newline that ends that one is the first in the suffix.
	from := strings.LastIndexByte(text[:prefix], '\n') + 1
	oldResume, newResume := len(old)+1, len(text)+1 // where the next untouched paragraph starts
	if newline := strings.IndexByte(old[len(old)-suffix:], '\n'); newline >= 0 {
		oldResume = len(old) - suffix + newline + 1
		newResume = len(text) - suffix + newline + 1
	}
	rows := layout.Rows
	kept := sort.Search(len(rows), func(index int) bool { return rows[index].Start >= from })
	tail := len(rows)
	if oldResume <= len(old) {
		tail = sort.Search(len(rows), func(index int) bool { return rows[index].Start >= oldResume })
	}
	end := len(rows)
	layout.estimate(text, from, newResume)
	edited := len(layout.Rows) - end
	layout.splice(kept, tail, end)
	if delta := len(text) - len(old); delta != 0 {
		for index := kept + edited; index < len(layout.Rows); index++ {
			layout.Rows[index].Start += delta
			layout.Rows[index].End += delta
		}
	}
}

// splice replaces rows [from, to) with the rows appended after end, the length the rows
// had before: the new rows are turned to sit before the rows after to, and the old ones
// are dropped. The rows' exactness moves with them.
func (layout *TextareaLayout) splice(from, to, end int) {
	for index := from; index < to; index++ {
		if !layout.exact[index] {
			layout.estimated--
		}
	}
	rows, exact := layout.Rows, layout.exact
	slices.Reverse(rows[to:end])
	slices.Reverse(rows[end:])
	slices.Reverse(rows[to:])
	slices.Reverse(exact[to:end])
	slices.Reverse(exact[end:])
	slices.Reverse(exact[to:])
	layout.Rows = append(rows[:from], rows[to:]...)
	layout.exact = append(exact[:from], exact[to:]...)
}

// paragraphRows widens rows [first, last] to the whole paragraphs they are in, among
// the first count rows.
func (layout *TextareaLayout) paragraphRows(first, last, count int) (int, int) {
	rows, text := layout.Rows[:count], layout.text
	for first > 0 && text[rows[first].Start-1] != '\n' {
		first--
	}
	for last+1 < len(rows) && text[rows[last+1].Start-1] != '\n' {
		last++
	}
	return first, last
}

// realize wraps with the canvas the paragraphs of rows [first, last] whose rows are
// estimated, and reports whether it changed any. The text at the top of the box stays
// there, and the row of the caret the box last followed is the row it is on now.
func (layout *TextareaLayout) realize(first, last int) bool {
	if layout.estimated == 0 || len(layout.Rows) == 0 {
		return false
	}
	first, last = max(first, 0), min(last, len(layout.Rows)-1)
	if first > last {
		return false
	}
	first, last = layout.paragraphRows(first, last, len(layout.Rows))
	if !slices.Contains(layout.exact[first:last+1], false) {
		return false
	}
	var top int
	var within float32
	if layout.LineHeight > 0 {
		row := min(int(layout.Scroll/layout.LineHeight), len(layout.Rows)-1)
		top, within = layout.Rows[row].Start, layout.Scroll-float32(row)*layout.LineHeight
	}
	// The block is laid out again on the end of the rows, a paragraph at a time: one
	// that is exact is copied, an estimated one is wrapped with the canvas.
	text, width, end := layout.text, layout.wrapWidth(), len(layout.Rows)
	for row := first; row <= last; {
		_, after := layout.paragraphRows(row, row, end)
		if !slices.Contains(layout.exact[row:after+1], false) {
			layout.Rows = append(layout.Rows, layout.Rows[row:after+1]...)
			layout.exact = append(layout.exact, layout.exact[row:after+1]...)
		} else {
			resume := len(text) + 1
			if newline := strings.IndexByte(text[layout.Rows[row].Start:], '\n'); newline >= 0 {
				resume = layout.Rows[row].Start + newline + 1
			}
			for at := layout.Rows[row].Start; at >= 0 && at < resume; {
				var wrapped gfx.TextRow
				wrapped, at = layout.canvas.WrapRowStyle(text, at, layout.textStyle(), width)
				layout.Rows = append(layout.Rows, wrapped)
				layout.exact = append(layout.exact, true)
			}
		}
		row = after + 1
	}
	layout.splice(first, last+1, end)
	if layout.LineHeight > 0 {
		layout.Scroll = float32(layout.rowAt(top))*layout.LineHeight + within
	}
	if layout.FollowedValid {
		layout.followedRow = layout.RowOf(layout.followed)
	}
	return true
}

// rowAt is the row that holds offset.
func (layout *TextareaLayout) rowAt(offset int) int {
	return max(sort.Search(len(layout.Rows), func(index int) bool { return layout.Rows[index].Start > offset })-1, 0)
}

// Show settles what the box paints after Fit: the rows in view are wrapped with the
// canvas, the text at the top of the box stays where it is as they change, and a caret
// that moved since the last paint is kept in view as Follow keeps it. Content and
// LineHeight are the box's for this paint.
func (layout *TextareaLayout) Show(caret int) {
	caret = layout.rowOffset(caret) // the rows are the bullets' while it conceals
	moved := !layout.FollowedValid || layout.followed != caret || layout.followedRow != layout.RowOf(caret)
	for {
		layout.Follow(caret, layout.RowOf(caret))
		if layout.LineHeight <= 0 {
			return
		}
		first := int(layout.Scroll / layout.LineHeight)
		last := int((layout.Scroll + layout.Content.Height) / layout.LineHeight)
		if !layout.realize(first, last) {
			return
		}
		if moved {
			layout.FollowedValid = false // the rows the caret was followed to have changed
		}
	}
}

// realizeUpTo wraps with the canvas the rows from the first until more than most are
// exact, or all of them for most < 0, and returns how many rows the text takes: exactly
// while that is no more than most.
func (layout *TextareaLayout) realizeUpTo(most int) int {
	if most < 0 {
		most = len(layout.Rows)
	}
	for layout.realize(0, most) {
	}
	return len(layout.Rows)
}

// commonPrefix is the length of the longest prefix a and b share, compared a block
// at a time so a long text costs a memory comparison, not a loop over its bytes.
func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	at := 0
	for block := 4096; at+block <= n && a[at:at+block] == b[at:at+block]; at += block {
	}
	for at < n && a[at] == b[at] {
		at++
	}
	return at
}

// commonSuffix is the length of the longest suffix a and b share.
func commonSuffix(a, b string) int {
	n := min(len(a), len(b))
	at := 0
	for block := 4096; at+block <= n && a[len(a)-at-block:len(a)-at] == b[len(b)-at-block:len(b)-at]; at += block {
	}
	for at < n && a[len(a)-at-1] == b[len(b)-at-1] {
		at++
	}
	return at
}

// rowOf is the row the caret at offset is drawn on.
func (layout *TextareaLayout) RowOf(offset int) int {
	row := sort.Search(len(layout.Rows), func(index int) bool { return layout.Rows[index].Start > offset }) - 1
	row = max(row, 0)
	if layout.Upstream && layout.UpstreamCaret == offset && row > 0 && layout.Rows[row-1].End == offset && layout.Rows[row].Start == offset {
		row--
	}
	return row
}

// next is the offset the row after row starts at, and false for the last row.
func (layout *TextareaLayout) next(row int) (int, bool) {
	if row+1 < len(layout.Rows) {
		return layout.Rows[row+1].Start, true
	}
	return 0, false
}

// shown is the text a row paints and measures: a row that wrapped does not show
// the spaces it left hanging.
func (layout *TextareaLayout) shown(row int) string {
	r := layout.Rows[row]
	line := layout.text[r.Start:r.End]
	if next, ok := layout.next(row); ok && next == r.End {
		line = trimTrailingSpaces(line)
	}
	return line
}

// rowEnd is the offset of the End key on a row, and whether it must be drawn at
// the end of this row though it is also the start of the next.
func (layout *TextareaLayout) rowEnd(row int) (int, bool) {
	r := layout.Rows[row]
	next, wrapped := layout.next(row)
	if !wrapped || next != r.End {
		return r.End, false
	}
	shown := len(layout.shown(row))
	return r.Start + shown, shown == r.End-r.Start
}

// columnOf is the distance from the left edge of the content to the caret.
func (layout *TextareaLayout) columnOf(row, offset int) float32 {
	r := layout.Rows[row]
	line := layout.shown(row)
	origin := layout.origin(line)
	local := textareaBoundary(line, min(max(offset-r.Start, 0), len(line)))
	if layout.fittedMono && layout.monoLine.Fit(layout.canvas, line, layout.textStyle()) {
		return origin + layout.MonoCaret(r.Start, r.Start+local, &layout.monoLine) - layout.Content.X
	}
	return origin + layout.canvas.TextCaretStyle(line, layout.textStyle(), local) - layout.Content.X
}

// origin is the left end of a line as drawn in the content.
func (layout *TextareaLayout) origin(line string) float32 {
	return layout.canvas.LabelOrigin(line, gfx.Rect{X: layout.Content.X, Width: layout.Content.Width}, layout.textStyle(), gfx.AlignStart)
}

// offsetInRow is the offset on row nearest to column x from the left edge of the
// content, and whether it is drawn at the end of the row.
func (layout *TextareaLayout) offsetInRow(row int, x float32) (int, bool) {
	r := layout.Rows[row]
	line := layout.shown(row)
	x += layout.Content.X - layout.origin(line)
	var local int
	if layout.fittedMono && layout.monoLine.Fit(layout.canvas, line, layout.textStyle()) {
		hit := layout.monoLine.Hit(x)
		local = hit.Offset
		hit.Offset += r.Start
		layout.monoHit, layout.monoHitRow, layout.monoHitValid = hit, r.Start, true
	} else {
		layout.monoHitValid = false
		local = layout.canvas.TextOffsetAtStyle(line, layout.textStyle(), x)
	}
	local = textareaBoundary(line, min(max(local, 0), len(line)))
	offset := r.Start + local
	next, wrapped := layout.next(row)
	return offset, wrapped && next == r.End && offset == r.End
}

func (layout *TextareaLayout) clampScroll(scroll float32) float32 {
	most := float32(len(layout.Rows))*layout.LineHeight - layout.Content.Height
	return textareaMax(0, min(scroll, most))
}

// follow scrolls the box to keep the row of caret in view when the caret, or the
// row it is on, is not where the last paint left it. A wheel or a drag of a
// scroll bar moves the box and the next paint leaves it there until then.
func (layout *TextareaLayout) Follow(caret, row int) {
	if !layout.FollowedValid || layout.followed != caret || layout.followedRow != row {
		top := float32(row) * layout.LineHeight
		if top < layout.Scroll {
			layout.Scroll = top
		} else if bottom := top + layout.LineHeight; bottom > layout.Scroll+layout.Content.Height {
			layout.Scroll = bottom - layout.Content.Height
		}
	}
	layout.followed, layout.followedRow, layout.FollowedValid = caret, row, true
	layout.Scroll = layout.clampScroll(layout.Scroll)
}

// The small text helpers the moved textarea types use, with the meaning they
// have in components.

func textareaRange(value string, start, end int) (int, int) {
	start = textareaBoundary(value, start)
	end = textareaBoundary(value, end)
	if start > end {
		start, end = end, start
	}
	return start, end
}

func textareaBoundary(value string, offset int) int {
	if offset <= 0 {
		return 0
	}
	if offset >= len(value) {
		return len(value)
	}
	for offset > 0 && value[offset]&0xc0 == 0x80 {
		offset--
	}
	return offset
}

func textareaMax(left, right float32) float32 {
	if left > right {
		return left
	}
	return right
}

const textareaPadY = 8

func trimTrailingSpaces(value string) string {
	for len(value) > 0 && value[len(value)-1] == ' ' {
		value = value[:len(value)-1]
	}
	return value
}

// TextareaPadY is the space above the first row and below the last (py-2).
const TextareaPadY = 8

// AutoGrow makes a TextArea as tall as the rows its text needs, from the
// control's 64 pixel minimum up to maxRows rows; past that the box stops
// growing and the rows scroll inside it. The page measures the rows at the width
// the box is laid out in and sizes the box before placement, so the text is not
// measured twice: the same TextareaLayout the paint uses keeps the rows.
//
//	ui.TextArea(&m.notes, "Notes", "").AutoGrow(5)
//
// An explicit Height still fixes the box, as a declared size wins over a
// measured one, and MaxHeight or MinHeight bound the measured height. It is for
// a TextArea of a page (one declared with a TextareaLayout); a box without the
// layout keeps its declared size.
func (b Box) AutoGrow(maxRows int) Box {
	n := b.N()
	if n.Kind != kindTextarea {
		panic("ui: AutoGrow is for a TextArea")
	}
	if maxRows <= 0 {
		panic("ui: AutoGrow needs at least one row")
	}
	// The rows a TextArea may take; a wrapped Text's line limit uses the same
	// field, and a TextArea never wraps as a declarative Text does.
	n.MaxLines = int32(maxRows)
	return b
}

// TextareaMovementForKey says which movement a key asks for in a multiline
// editor, and whether it extends the selection (Shift). Home and End, Cmd+Left
// and Cmd+Right are the ends of a row; Cmd+Up and Cmd+Down, Ctrl+Home and
// Ctrl+End the ends of the text. Left, Right and the editing keys stay with the
// text system. Pass the key event of the focused textarea to it, then the result
// to TextareaLayout.Move, then the new offset to the editor.
func TextareaMovementForKey(key gfx.Key, modifiers gfx.Modifiers) (movement TextareaMovement, extend bool) {
	extend = modifiers&gfx.ModifierShift != 0
	command := modifiers&gfx.ModifierMeta != 0
	control := modifiers&gfx.ModifierControl != 0
	switch {
	case key == gfx.KeyUp && command:
		return TextareaMoveTextStart, extend
	case key == gfx.KeyDown && command:
		return TextareaMoveTextEnd, extend
	case key == gfx.KeyUp:
		return TextareaMoveUp, extend
	case key == gfx.KeyDown:
		return TextareaMoveDown, extend
	case key == gfx.KeyLeft && command:
		return TextareaMoveLineStart, extend
	case key == gfx.KeyRight && command:
		return TextareaMoveLineEnd, extend
	case key == gfx.KeyHome && control:
		return TextareaMoveTextStart, extend
	case key == gfx.KeyEnd && control:
		return TextareaMoveTextEnd, extend
	case key == gfx.KeyHome:
		return TextareaMoveLineStart, extend
	case key == gfx.KeyEnd:
		return TextareaMoveLineEnd, extend
	case key == gfx.KeyPageUp:
		return TextareaMovePageUp, extend
	case key == gfx.KeyPageDown:
		return TextareaMovePageDown, extend
	}
	return TextareaMoveNone, false
}
