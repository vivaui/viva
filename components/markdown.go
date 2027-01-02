package components

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
)

// MarkdownStyle sizes the text of a MarkdownView. The zero value is a 13-point
// body on a 20-point line.
type MarkdownStyle struct {
	// Size is the body text size. Headings are scaled from it, inline code and
	// code blocks are a point smaller.
	Size float32
	// Face is the proportional family of body text, headings, and list markers.
	// Zero follows the interface font.
	Face gfx.FontFace
	// CodeSize sizes inline and fenced code. Zero keeps the relative default.
	CodeSize float32
	// TabWidth is the code tab stop in cells; zero is four, as in CodeEditor.
	TabWidth int
	// LineHeight is the distance between the lines of body text.
	LineHeight float32
	// HeadingAlign aligns every visual line of a heading, wrapped ones included.
	// The zero value is markdown.AlignLeft.
	HeadingAlign markdown.Align
	// TextAlign aligns every visual line of a paragraph, as HeadingAlign does
	// for a heading. List items, table cells and labeled blocks keep their own.
	TextAlign markdown.Align
	// ImageAlign, when set, aligns the lines that hold nothing but images in
	// place of TextAlign.
	ImageAlign markdown.Align
	// FillTables expands pipe tables to the available column width when their
	// cells' natural widths leave room to spare.
	FillTables bool
	// MonoFace is the fixed-pitch family of code.
	MonoFace gfx.MonoFace
	// InlineCodePadX and InlineCodePadY are the padding inside an inline code
	// box. Zero keeps the defaults: 2 across and a quarter of the code size
	// down, which makes the box 1.5 times the code size tall. PadX changes the
	// wrapping width and needs a relayout; PadY changes the painted box height.
	InlineCodePadX, InlineCodePadY float32
	// CodePadX and CodePadY are the padding inside a fenced code block. Zero
	// keeps the defaults: 10 across and 8 down.
	CodePadX, CodePadY float32
	// CodeLineHeight is the distance between the lines of a fenced code block.
	// Zero, or less than the fixed-pitch font needs, keeps the font's own.
	CodeLineHeight float32
	// CellPadX and CellPadY are the padding inside a table cell. Zero keeps the
	// defaults: 8 across and 5 down.
	CellPadX, CellPadY float32
	// CodeInset keeps this much of the right side of every code block free of
	// text: room for a button the application paints over the block.
	CodeInset float32
	// HeadingBlock customizes a heading block by its document block index.
	// Layout again after changing an option. Disables incremental LayoutAppend.
	HeadingBlock func(int) MarkdownHeadingStyle
	// BlockHidden reports whether a document block should be skipped during layout
	// (for example, blocks inside a folded section). Skipped blocks keep their
	// original Document.Blocks indices for HeadingBlock and BlockAnchorTop.
	// Return consistent visibility throughout the layout, including its
	// measurement passes. Layout again after changing visibility.
	// Disables incremental LayoutAppend.
	BlockHidden func(int) bool
	// DecorateSpan, when set, is asked for each inline span while laying out.
	// A decoration with ok true draws the span as an inline badge: its box
	// takes PadX on both sides (changing wrapping) and PadY above and below
	// the line, painted with Fill, Border and Radius behind the text. The
	// span stays selectable and a link stays hit-testable. A callback that
	// changed must be followed by Relayout, as Highlight and Image must.
	DecorateSpan func(span markdown.Span) (MarkdownSpanDecoration, bool)
	// Highlight, when set, is asked for the colored stretches of every line of a
	// fenced block: language is the block's info string ("bash", "go", ""), line
	// one line of its code as written, tabs included. It appends to dst the runs it wants colored, in
	// order, not overlapping, on character boundaries, and returns dst; whatever
	// it leaves out is plain code. It sees one line at a time, so a comment or
	// string that runs over several lines is only colored where the lexer can
	// tell from the line itself. The colors come from MarkdownLook.Code.
	Highlight func(language, line string, dst []MarkdownCodeRun) []MarkdownCodeRun
	// Image, when set, is asked for the bitmap of every image (![alt](destination)),
	// with the destination as written, while the view lays out: the bitmap decides
	// the room the image takes. It is asked on every Layout, and more than once for
	// one image (a table measures its cells before laying them out), so answer from
	// a cache. The view never reads files or the network; an application resolves
	// relative paths and fetches what it allows. A bitmap's pixels are its size in
	// the layout, scaled down to the column and never up. The renderer's texture
	// cache knows a bitmap by gfx.Bitmap.ID and Version, as AvatarData's doc says,
	// so give each bitmap a stable ID and bump Version when its pixels change.
	// Without an ID every paint sends the pixels to the painter again, so a document
	// with images re-uploads them on every frame. An ok of false lays the image out
	// as its alt text, so an application can answer once the image has loaded, lay
	// the document out again and invalidate. The alt text stays part of the
	// document's text, for search and copy, while an image itself has no caret or
	// selection highlight.
	Image func(destination string) (gfx.Bitmap, bool)
	// ImageDescent, when set, is asked for every image Image has a bitmap for:
	// how far the picture reaches below the baseline of the text around it, as a
	// formula or an inline symbol does. An ok true stands the image on that
	// baseline instead of at the top of its line, and a line grows by what an
	// image needs above or below its text. Call Relayout after an answer changed.
	ImageDescent func(destination string) (descent float32, ok bool)
	// CodeImage, when set, is asked for a picture of every fenced block, with the
	// block's info string as language ("mermaid", "go", "") and its code. An ok
	// true lays the block out as the bitmap instead of its code: scale is the
	// bitmap's pixels per logical pixel (2 for a picture drawn for a display at
	// 200%, zero or less meaning 1), and a picture wider than the column is
	// scaled down to it. The block stays in Codes, with its code as Text and
	// Image set, so an application's per-block controls still line up with the
	// document's fenced blocks; it adds nothing to the document's text. It is
	// asked on every Layout, so answer from a cache, and an ok of false lays the
	// code out as usual, so an application can answer once the picture is ready
	// and call Relayout. Give the bitmap a stable ID, as for Image.
	CodeImage func(language, code string) (bitmap gfx.Bitmap, scale float32, ok bool)
}

func (style MarkdownStyle) codeSize(body float32) float32 {
	if style.CodeSize > 0 {
		return max(style.CodeSize, 9)
	}
	return max(body-1, 9)
}

// inlineCodePadX is the horizontal padding inside an inline-code box, with the
// default when the style leaves it zero.
func (style MarkdownStyle) inlineCodePadX() float32 {
	if style.InlineCodePadX > 0 {
		return style.InlineCodePadX
	}
	return markdownInlinePad
}

// inlineCodePadY is the vertical padding around an inline-code line, with the
// default that makes the box 1.5 times the code size tall when zero.
func (style MarkdownStyle) inlineCodePadY(codeSize float32) float32 {
	if style.InlineCodePadY > 0 {
		return style.InlineCodePadY
	}
	return codeSize * 0.25
}

func (style MarkdownStyle) codePadX() float32 {
	if style.CodePadX > 0 {
		return style.CodePadX
	}
	return markdownCodePadX
}

func (style MarkdownStyle) codePadY() float32 {
	if style.CodePadY > 0 {
		return style.CodePadY
	}
	return markdownCodePadY
}

func (style MarkdownStyle) cellPadX() float32 {
	if style.CellPadX > 0 {
		return style.CellPadX
	}
	return markdownCellPadX
}

func (style MarkdownStyle) cellPadY() float32 {
	if style.CellPadY > 0 {
		return style.CellPadY
	}
	return markdownCellPadY
}

// MarkdownCodeClass says what a stretch of code is, which MarkdownLook.Code turns
// into a color. The zero class is plain code.
type MarkdownCodeClass uint8

const (
	CodeComment MarkdownCodeClass = iota + 1
	CodeString
	CodeNumber
	CodeKeyword
	CodeFunction
	CodeVariable
	CodeFlag
	CodeKey
	CodeAdded
	CodeRemoved
	// MarkdownCodeClasses is the size of MarkdownLook.Code.
	MarkdownCodeClasses
)

// MarkdownCodeRun is a stretch of one line of code, in bytes, and what it is.
type MarkdownCodeRun struct {
	Start, End int
	Class      MarkdownCodeClass
}

// MarkdownSpanDecoration is the inline badge [MarkdownStyle].DecorateSpan
// returns for a span. Fill is the badge background, Border its outline color
// when BorderWidth is positive, Color overrides the span's text color when its
// Alpha is positive, NoUnderline suppresses a link's hover underline, and
// Radius is its corner radius. PadX and PadY are the padding around the span's
// text. Lead is room left free in front of the whole span, for an icon the
// application draws there.
//
// Size, when positive, is the size of the span's text instead of the size of the
// text around it; the box is then 1.5 times Size tall, plus PadY on both sides,
// instead of as tall as the line. Raise moves the text and its box up by that
// much, and down when negative: a superscript is a smaller Size with a Raise.
// Neither changes the height of the line.
type MarkdownSpanDecoration struct {
	Fill, Border, Color gfx.Color
	BorderWidth         float32
	Radius              float32
	PadX, PadY          float32
	Lead                float32
	Size, Raise         float32
	NoUnderline         bool
}

// MarkdownLook colors a MarkdownView.
type MarkdownLook struct {
	Text           gfx.Color // body text and default foreground
	Muted          gfx.Color // quotes, list markers
	Link           gfx.Color
	CodeFill       gfx.Color // behind a fenced block
	InlineCodeFill gfx.Color // behind code inside a line
	Line           gfx.Color // borders, rules and quote bars
	// Heading, Strong and InlineCodeText override the surrounding text color
	// when nontransparent. Inline code takes precedence over strong emphasis,
	// then headings. Links always use Link.
	Heading, Strong, InlineCodeText gfx.Color
	// Code colors the classes of highlighted code, by class; a class left
	// transparent is drawn in Text.
	Code      [MarkdownCodeClasses]gfx.Color
	Selection gfx.Color // behind selected text; transparent paints none
	Radius    float32   // corners of code blocks and tables
	// InlineCodeRadius rounds the inline-code background; zero keeps 4.
	InlineCodeRadius float32
	// InlineCodeBorder, when positive, draws a border of that width around the
	// inline-code box in Line. Zero draws no border.
	InlineCodeBorder float32
}

// MarkdownLookFor derives a look from a theme.
func MarkdownLookFor(theme gfx.Theme) MarkdownLook {
	selection := theme.Primary
	selection.Alpha *= 0.50
	return MarkdownLook{
		Text: theme.Foreground, Muted: theme.MutedForeground, Link: theme.Chart[1],
		CodeFill: theme.Muted, InlineCodeFill: theme.Muted, Line: theme.Border,
		Selection: selection, Radius: theme.Metrics.RadiusControl,
	}
}

// MarkdownHeadingStyle customizes one heading block drawn by MarkdownView.
type MarkdownHeadingStyle struct {
	// Prefix is drawn before the heading text as non-copyable decoration (e.g. "1.2").
	Prefix string
	// LeftInset reserves horizontal space on the left of the heading for a host
	// fold toggle button.
	LeftInset float32
	// FoldedBadge is an optional non-copyable suffix drawn after a folded heading
	// (e.g. "…").
	FoldedBadge string
}

// MarkdownHeading records the laid-out position of a visible heading block.
type MarkdownHeading struct {
	Block      int      // index in Document.Blocks
	Level      int      // heading level (1 to 6)
	Bounds     gfx.Rect // relative to the origin the document is painted at
	LineHeight float32  // first line height for vertical alignment of host buttons
}

// MarkdownCode is a fenced code block of a laid-out document: where it is, so
// the application can put a copy button on it, and what it holds.
type MarkdownCode struct {
	Bounds gfx.Rect // relative to the origin the document is painted at
	Text   string
	// Image is set when Style.CodeImage drew the block as a picture.
	Image bool
}

// MarkdownPaint says where and how to paint a MarkdownView.
type MarkdownPaint struct {
	Look MarkdownLook
	// X and Y are where the top-left corner of the document goes.
	X, Y float32
	// Clip is the visible part of the canvas. Nothing outside it is painted
	// and no link outside it gets a hit region. The zero Rect means everything.
	Clip gfx.Rect
	// Links names the hit regions of links: fragment i of the view is
	// Links.At(Base+i), and MarkdownView.Link(i) says where it points. Zero
	// paints links without hits.
	Links gfx.Scope
	// Base is added to the number of every fragment, so that several views
	// painted in one frame can share a scope: give each the total of the
	// LinkCount of the views before it.
	Base int
	// Selection is highlighted behind its text. The zero range paints nothing.
	Selection base.TextRange
}

var _ gfx.TextPlacement = (*MarkdownView)(nil)

// MarkdownView lays out and paints a markdown.Document. It keeps the arrays it
// builds, so laying out the next version of a message that is still being typed
// allocates nothing once the view is warm. The zero value is ready; a view is
// used by one goroutine, and one view serves one document.
//
//	doc.Parse(message)
//	height := view.Layout(canvas, components.MarkdownStyle{Size: 13}, &doc, width)
//	...
//	view.Paint(canvas, components.MarkdownPaint{Look: components.MarkdownLookFor(theme), X: x, Y: y, Links: links})
//
// Layout measures text and is the expensive half: do it when the text or the
// width changed, and call Paint every frame. A message that is still arriving
// is laid out with LayoutAppend, which keeps what did not change.
type MarkdownView struct {
	pieces      []mdPiece
	runs        []mdCodeRun
	hl          []MarkdownCodeRun
	scratch     []gfx.TextRun
	selScratch  []gfx.TextSpan
	boxes       []mdBox
	decos       []mdDecoration
	spanDecos   []int32
	links       []mdLink
	codes       []MarkdownCode
	headings    []MarkdownHeading
	images      []mdImage
	anchors     []MarkdownAnchor
	atoms       []mdAtom
	atomImages  bool // atoms has held an image since the last layout cleared it
	numbers     []byte
	tabs        []byte  // code lines with their tabs spread into blanks
	tabBound    []int32 // where each byte of a spread code line came from
	plain       []byte  // the rendered text, for selection and copying
	spanBase    []int32 // where each span of the current inline block starts in plain
	blockSpans  []mdBlockSpan
	rowSpans    []mdRowSpan
	cellSpans   []mdCellSpan
	tableRows   []mdTableRowSpan
	tableEdges  []float32 // the column edges of each table, one more than its columns
	rowOverhang mdRowOverhang
	quoteBarIdx [markdownMaxQuote][]int32
	plainPieces []int32
	measure     *gfx.Canvas
	paintX      float32 // where the last Paint put the document
	paintY      float32
	painted     bool
	bars        [markdownMaxQuote + 1]int32
	face        gfx.MonoFace
	bodyFace    gfx.FontFace
	tabWidth    int
	height      float32
	resume      mdResume
}

// mdResume is where a layout stopped, so that a document which only grew at the
// end can be laid out from there instead of from its first block.
type mdResume struct {
	// The inputs of the layout that left it. A layout with other inputs starts
	// over.
	width          float32
	size           float32
	lineHeight     float32
	headingAlign   markdown.Align
	textAlign      markdown.Align
	imageAlign     markdown.Align
	fillTables     bool
	monoFace       gfx.MonoFace
	bodyFace       gfx.FontFace
	codeSize       float32
	inlinePadX     float32
	inlinePadY     float32
	codePadX       float32
	codePadY       float32
	codeLine       float32
	cellPadX       float32
	cellPadY       float32
	imageDescent   bool
	decorate       bool
	codeImage      bool
	tabWidth       int
	fontGeneration uint32
	codeInset      float32
	src            string // the text of the document it laid out
	// Four places to resume from, the one that keeps the most first: after the
	// last block, inside its code, inside its text, and before it.
	after, code, inline, before mdMark
}

// mdMark is the state of a layout at one point: the block it resumes at and
// what the view's arrays held there. A mark is only used when the document
// still has the block it names where it was, so that what was laid out up to
// it is what the document still says.
type mdMark struct {
	set   bool
	block int // the block the layout resumes at
	prev  int // the block before it, -1 when it is the first
	// start and kind are the block the layout resumes at, end the end of the
	// block before it; -1 when there is none.
	start, end int
	kind       markdown.Kind
	y          float32
	lines      int
	// code marks a point inside a Code block: at bytes of its text, codeLines
	// lines of it, are laid out. inline marks one inside a block of text: its
	// first span span of the block is laid out. top is where the block starts,
	// rowLo the row its first line is on and markerPiece its list marker.
	code        bool
	at          int
	codeLines   int
	inline      bool
	span        int
	top         float32
	rowLo       int32
	markerPiece int32

	pieces, boxes, links, codes, headings, images, anchors int
	decos                                                  int
	numbers, runs, tabs, tabBound, plain                   int
	blockSpans, rowSpans, cellSpans, tableRows, tableEdges int
	bars                                                   [markdownMaxQuote + 1]int32
	quoteBars                                              [markdownMaxQuote]int
	rowOverhang                                            mdRowOverhang
}

// mark records the state of a layout at the block it resumes at.
func (v *MarkdownView) mark(doc *markdown.Document, block, prev int, y float32, lines int) mdMark {
	m := mdMark{
		set: true, block: block, prev: prev, y: y, lines: lines, start: -1, end: -1,
		pieces: len(v.pieces), boxes: len(v.boxes), links: len(v.links), codes: len(v.codes),
		headings: len(v.headings),
		decos:    len(v.decos),
		images:   len(v.images), anchors: len(v.anchors), numbers: len(v.numbers), runs: len(v.runs),
		tabs: len(v.tabs), tabBound: len(v.tabBound), plain: len(v.plain),
		blockSpans: len(v.blockSpans), rowSpans: len(v.rowSpans), cellSpans: len(v.cellSpans),
		tableRows: len(v.tableRows), tableEdges: len(v.tableEdges), bars: v.bars, rowOverhang: v.rowOverhang,
	}
	for level := range v.quoteBarIdx {
		m.quoteBars[level] = len(v.quoteBarIdx[level])
	}
	if block < len(doc.Blocks) {
		m.start, m.kind = doc.Blocks[block].Start, doc.Blocks[block].Kind
	}
	if prev >= 0 && prev < len(doc.Blocks) {
		m.end = doc.Blocks[prev].End
	}
	return m
}

// restore cuts the view's arrays back to what a mark recorded.
func (v *MarkdownView) restore(m *mdMark) {
	v.pieces, v.boxes, v.links, v.codes, v.headings, v.decos = v.pieces[:m.pieces], v.boxes[:m.boxes], v.links[:m.links], v.codes[:m.codes], v.headings[:m.headings], v.decos[:m.decos]
	v.images, v.anchors, v.numbers, v.runs = v.images[:m.images], v.anchors[:m.anchors], v.numbers[:m.numbers], v.runs[:m.runs]
	v.tabs, v.tabBound, v.plain = v.tabs[:m.tabs], v.tabBound[:m.tabBound], v.plain[:m.plain]
	v.blockSpans, v.rowSpans, v.cellSpans = v.blockSpans[:m.blockSpans], v.rowSpans[:m.rowSpans], v.cellSpans[:m.cellSpans]
	v.tableRows, v.tableEdges = v.tableRows[:m.tableRows], v.tableEdges[:m.tableEdges]
	v.bars, v.rowOverhang = m.bars, m.rowOverhang
	for level := range v.quoteBarIdx {
		v.quoteBarIdx[level] = v.quoteBarIdx[level][:m.quoteBars[level]]
	}
}

// holds reports whether the document still has the blocks a mark was taken
// between, at the places in the text they were at. A mark taken after the last
// block names no block of its own; what it stands on is the block before it.
func (m *mdMark) holds(doc *markdown.Document) bool {
	if !m.set || m.block < 0 || m.block > len(doc.Blocks) {
		return false
	}
	if m.start >= 0 {
		if m.block >= len(doc.Blocks) {
			return false
		}
		b := &doc.Blocks[m.block]
		if b.Start != m.start || b.Kind != m.kind {
			return false
		}
		if m.code && (b.Kind != markdown.Code || len(b.Text) < m.at) {
			return false
		}
		if m.inline && len(doc.Spans(b)) < m.span {
			return false
		}
	}
	if m.prev >= 0 {
		if m.prev >= len(doc.Blocks) || doc.Blocks[m.prev].End != m.end {
			return false
		}
	}
	return true
}

// resumeFor returns the mark a layout of doc may resume from: nothing, when
// the text did not merely grow at the end of what this view laid out, or when
// the style, the width or the blocks up to a mark are not what they were.
func (v *MarkdownView) resumeFor(canvas *gfx.Canvas, style MarkdownStyle, doc *markdown.Document, width float32) *mdMark {
	r := &v.resume
	if r.src == "" || style.HeadingBlock != nil || style.BlockHidden != nil || r.width != width || r.size != style.Size || r.lineHeight != style.LineHeight ||
		r.headingAlign != style.HeadingAlign || r.fillTables != style.FillTables || r.monoFace != style.MonoFace || r.codeInset != style.CodeInset ||
		r.bodyFace != style.Face || r.codeSize != style.CodeSize || r.inlinePadX != style.InlineCodePadX || r.inlinePadY != style.InlineCodePadY ||
		r.codePadX != style.CodePadX || r.codePadY != style.CodePadY || r.codeLine != style.CodeLineHeight ||
		r.textAlign != style.TextAlign || r.imageAlign != style.ImageAlign || r.cellPadX != style.CellPadX || r.cellPadY != style.CellPadY || r.imageDescent != (style.ImageDescent != nil) || r.decorate != (style.DecorateSpan != nil) ||
		r.codeImage != (style.CodeImage != nil) ||
		r.tabWidth != style.TabWidth || r.fontGeneration != canvas.FontGeneration() {
		return nil
	}
	// Both documents must be reusable from source text alone. A custom link
	// policy can alter links within an unchanged prefix, and builder calls
	// supply blocks directly.
	if !strings.HasPrefix(doc.IncrementalSource(), r.src) {
		return nil
	}
	for _, m := range []*mdMark{&r.after, &r.code, &r.inline, &r.before} {
		// A fenced block laid out part way may be a picture once more of it
		// has come: with CodeImage it is laid out again from its start, so the
		// hook is asked about all of it.
		if m == &r.code && r.codeImage {
			continue
		}
		if m.holds(doc) {
			return m
		}
	}
	return nil
}

// Height is the height of the laid-out document.
func (v *MarkdownView) Height() float32 { return v.height }

// TextLen is the length in bytes of the rendered text that can be selected.
func (v *MarkdownView) TextLen() int { return len(v.plain) }

// PlainText returns a read-only view of the rendered text, matching TextLen
// and SelectedText, without copying it. The returned string aliases the view's
// backing slice until the next Layout call, so callers must read it rather than
// retain it across layouts.
func (v *MarkdownView) PlainText() string {
	return unsafe.String(unsafe.SliceData(v.plain), len(v.plain))
}

// SelectedText returns the rendered text of sel: what a copy of the selection
// puts on the clipboard. Offsets are clamped to the laid-out text, so an empty
// view or a selection outside it returns "".
func (v *MarkdownView) SelectedText(sel base.TextRange) string {
	start, end := sel.Range(v.plain)
	return string(v.plain[start:end])
}

// OffsetAt is the text offset nearest a window point, for a pointer that selects
// answer text. It uses the origin and measurements of the last Paint, so it is
// valid from that paint until the next Layout or Paint. Decoration such as list
// markers is skipped; a point in the margin snaps to the nearest character.
func (v *MarkdownView) OffsetAt(point gfx.Point) (offset int, ok bool) {
	if !v.painted || v.measure == nil || len(v.pieces) == 0 {
		return 0, false
	}
	return v.offsetAtIndexed(point.X-v.paintX, point.Y-v.paintY)
}

// CaretAt returns the window rectangle for a rendered byte offset after Paint.
// It reports geometry only; MarkdownView does not own the selection or editor.
func (v *MarkdownView) CaretAt(offset int) (gfx.Rect, bool) {
	if !v.painted || v.measure == nil || len(v.pieces) == 0 {
		return gfx.Rect{}, false
	}
	return v.caretAtIndexed(offset)
}

func (v *MarkdownView) caretAdvance(piece *mdPiece, local int) float32 {
	var advance float32
	if piece.mono {
		_, display := v.codeDisplayRange(piece, local, local)
		advance = piece.padX + float32(monoCells(piece.text[:display]))*piece.cell
	} else {
		advance = v.measure.TextCaretStyle(piece.text, gfx.TextStyle{Size: piece.size, Weight: piece.weight, Italic: piece.italic, Face: v.bodyFace}, local)
	}
	return advance
}

// CaretBounds reports no caret: a MarkdownView paints text, not an input field.
func (v *MarkdownView) CaretBounds() (gfx.Rect, bool) { return gfx.Rect{}, false }

// codeOffsetAt is the source byte offset nearest x inside a fixed-pitch piece.
// The piece's own cell width is used, because inline code is drawn smaller than
// a fenced block. In a fenced piece a tab is one byte in the source but several
// cells on screen; a point inside one snaps to the nearer edge of the tab, never
// to a synthetic byte.
func (v *MarkdownView) codeOffsetAt(piece *mdPiece, x float32) int {
	source := v.plain[piece.plainLo:piece.plainHi]
	if len(source) == 0 || x <= piece.padX {
		return 0
	}
	x -= piece.padX
	if x >= piece.w-2*piece.padX {
		return len(source)
	}
	cell := piece.cell
	if cell <= 0 {
		cell = 1
	}
	column := int(piece.codeCol)
	at, display := 0, float32(0)
	for at < len(source) {
		r, n := utf8.DecodeRune(source[at:])
		cells := monoRuneCells(r)
		if r == '\t' && piece.spread {
			width := markdownTabWidth(v.tabWidth)
			cells = width - column%width
		}
		end := display + float32(cells)*cell
		if x < end {
			if x-display < end-x {
				return at
			}
			return at + n
		}
		display, column, at = end, column+cells, at+n
	}
	return len(source)
}

// codeDisplayRange maps byte offsets of a fixed-pitch piece's source range to
// the bytes of its painted text, where tabs are already spaces. A tab is whole
// in one piece, so a source range that touches it covers all of its cells.
func (v *MarkdownView) codeDisplayRange(piece *mdPiece, start, end int) (int, int) {
	source := v.plain[piece.plainLo:piece.plainHi]
	from, to := -1, -1
	if start == 0 {
		from = 0
	}
	if end == 0 {
		to = 0
	}
	column, display, at := int(piece.codeCol), 0, 0
	for at < len(source) {
		if from < 0 && at >= start {
			from = display
		}
		if to < 0 && at >= end {
			to = display
			break
		}
		r, n := utf8.DecodeRune(source[at:])
		if r == '\t' {
			width := markdownTabWidth(v.tabWidth)
			fill := width - column%width
			display += fill
			column += fill
		} else {
			display += n
			column += monoRuneCells(r)
		}
		at += n
	}
	if from < 0 {
		from = display
	}
	if to < 0 {
		to = display
	}
	return from, to
}

// Codes lists the fenced code blocks, in reading order.
func (v *MarkdownView) Codes() []MarkdownCode { return v.codes }

// Headings lists the laid-out visible heading blocks, in reading order.
func (v *MarkdownView) Headings() []MarkdownHeading { return v.headings }

// MarkdownTable is where a laid-out table's cells are, so an application can draw
// its own grid and shading or put controls on a row or a column.
type MarkdownTable struct {
	Bounds gfx.Rect // relative to the origin the document is painted at
	// Columns holds the left edge of every column, then the right edge of the
	// last one. Rows holds the top of every row, the header first, then the
	// bottom of the last one.
	Columns, Rows []float32
}

// Table reports the geometry of the table that is block block of the document.
// It reuses the slices of into. ok is false when the block is not a table this
// view laid out.
func (v *MarkdownView) Table(block int, into MarkdownTable) (table MarkdownTable, ok bool) {
	i := sort.Search(len(v.blockSpans), func(i int) bool { return int(v.blockSpans[i].block) >= block })
	if i >= len(v.blockSpans) || int(v.blockSpans[i].block) != block {
		return into, false
	}
	span := &v.blockSpans[i]
	rows := v.tableRows[span.tableRowLo:span.tableRowHi]
	edges := v.tableEdges[span.edgeLo:span.edgeHi]
	if span.kind != markdown.Table || len(rows) == 0 || len(edges) == 0 {
		return into, false
	}
	into.Columns, into.Rows = append(into.Columns[:0], edges...), into.Rows[:0]
	for i := range rows {
		into.Rows = append(into.Rows, rows[i].y)
	}
	bottom := rows[len(rows)-1].bottom
	into.Rows = append(into.Rows, bottom)
	into.Bounds = gfx.Rect{X: edges[0], Y: rows[0].y, Width: edges[len(edges)-1] - edges[0], Height: bottom - rows[0].y}
	return into, true
}

// LinkCount is how many link fragments the document has: a link that wraps onto
// two lines is two fragments.
func (v *MarkdownView) LinkCount() int { return len(v.links) }

// Link returns the destination of link fragment i, as numbered by
// MarkdownPaint.Links (less Base), and "" for a number that is not one.
func (v *MarkdownView) Link(i int) string {
	if i < 0 || i >= len(v.links) {
		return ""
	}
	return v.links[i].dest
}

const (
	markdownMaxQuote  = 8
	markdownQuoteStep = 14
	markdownListStep  = 20
	markdownMarkerW   = 24
	markdownInlinePad = 2
	markdownCodePadX  = 10
	markdownCodePadY  = 8
	markdownCellPadX  = 8
	markdownCellPadY  = 5
	markdownLabelGap  = 12
	markdownMaxLines  = 20000 // the most lines one layout produces
)

// Keep overlapping roles on the piece so a transparent override can inherit
// its enclosing color even when the look changes after layout.
type mdColor uint8

const mdColText mdColor = 0

const (
	mdColMuted mdColor = 1 << iota
	mdColLink
	mdColHeading
	mdColStrong
	mdColInlineCode
)

// mdCodeRun is a stretch of a highlighted piece: how many bytes and cells.
type mdCodeRun struct {
	bytes, cells int32
	class        MarkdownCodeClass
}

type mdDecoration struct {
	fill, border, color gfx.Color
	borderWidth         float32
	radius              float32
	padX, padY          float32
	lead                float32
	size, raise         float32
	noUnderline         bool
}

type mdPiece struct {
	runLo, runHi int32 // the fixed-grid runs of the piece, in View.runs
	// plainLo and plainHi are the bytes of View.plain this piece draws, or -1
	// when it is decoration (a list marker) that is not part of the copied text.
	plainLo, plainHi int32
	// codeCol is where a fixed-pitch piece starts in the cells of its source
	// line, needed to expand the tabs in its plain range for painting. spread
	// marks a fenced-code piece, whose text has its tabs already expanded. cell
	// is the piece's cell width and padX is its visual inset: each differs
	// between a fenced block and smaller inline code, and between body text and
	// a heading.
	codeCol    int32
	cell       float32
	padX       float32
	spread     bool
	text       string
	x, y, w, h float32
	size       float32
	weight     float32
	color      mdColor
	mono       bool
	italic     bool
	strike     bool
	link       int32
	deco       int32 // 1 + the index of View.decos of the badge around the piece, or 0
}

type mdBoxKind uint8

const (
	mdBoxCode mdBoxKind = iota
	mdBoxInlineCode
	mdBoxSpanDeco
	mdBoxBar
	mdBoxLine
	mdBoxHead
)

type mdBox struct {
	kind       mdBoxKind
	x, y, w, h float32
	deco       int32
}

type mdLink struct {
	x, y, w, h float32
	// underline is where the hover underline sits below the link's top: at
	// the baseline of a text link, at the bottom edge of an image link.
	underline   float32
	noUnderline bool
	text, dest  string
}

// mdImage is an image laid out at x, y, w by h.
type mdImage struct {
	bitmap     gfx.Bitmap
	x, y, w, h float32
	link       int32 // 1 + the index of the image link, or 0
	onBaseline bool
}

type mdAtom struct {
	span, lo, hi int32
	deco         int32 // 1 + the index of View.decos of the badge around the span, or 0
	// image marks an image's atom: w by h of bitmap.
	image  bool
	h      float32
	bitmap gfx.Bitmap
	// onBaseline stands the image on the text's baseline, reaching descent
	// below it.
	onBaseline bool
	descent    float32
	w, space   float32 // width, and the width of the blank that follows it
	lead       float32 // the part of w left free in front
	brk        bool    // a line break
	glue       bool    // punctuation that may not start a line
	trim       float32 // how much wider the atom may be with text on both sides
}

type mdFont struct {
	size, line, weight float32
	color              mdColor
}

// mdLayout is the state of one Layout call.
type mdLayout struct {
	// column is the widest an image may be laid out, set by inline.
	column float32
	v      *MarkdownView
	canvas *gfx.Canvas
	style  MarkdownStyle
	doc    *markdown.Document
	width  float32
	lines  int
	// lastBlock is set while the last block of the document is laid out: only
	// then does the layout leave a mark inside it.
	lastBlock bool
	// What a mark needs to name the block being laid out: where it starts, the
	// row its first line is on, its list marker and how many spans of it the
	// text handed to inline leaves out.
	top         float32
	rowLo       int32
	markerPiece int32
	spanOffset  int
}

// Layout positions the blocks of doc in a column width wide and returns its
// height. Positions are relative to the point the document is painted at.
func (v *MarkdownView) Layout(canvas *gfx.Canvas, style MarkdownStyle, doc *markdown.Document, width float32) float32 {
	return v.layout(canvas, style, doc, width, nil)
}

// LayoutAppend is Layout for a document whose text only grew at the end since
// this view last laid it out, with the same style, width and canvas metrics:
// what did not change keeps its layout, and only the blocks from there on are
// laid out again. A streamed answer grows a few bytes at a time, and laying out
// all of it again for every delta costs the whole answer per frame.
//
// It returns what Layout returns for the same arguments. Call it only when the
// text may have grown; anything else (a new width or style, a text that was
// edited or replaced, a Highlight or Image callback that changed) belongs to
// Layout, which starts over. Built documents and documents parsed with a
// custom link policy also lay out from the beginning.
func (v *MarkdownView) LayoutAppend(canvas *gfx.Canvas, style MarkdownStyle, doc *markdown.Document, width float32) float32 {
	if style.Size <= 0 {
		style.Size = 13
	}
	if style.LineHeight <= 0 {
		style.LineHeight = float32(int(style.Size*1.55 + 0.5))
	}
	return v.layout(canvas, style, doc, max(width, 40), v.resumeFor(canvas, style, doc, max(width, 40)))
}

func (v *MarkdownView) layout(canvas *gfx.Canvas, style MarkdownStyle, doc *markdown.Document, width float32, from *mdMark) float32 {
	if style.Size <= 0 {
		style.Size = 13
	}
	if style.LineHeight <= 0 {
		style.LineHeight = float32(int(style.Size*1.55 + 0.5))
	}
	width = max(width, 40)
	if from == nil {
		v.images = v.images[:0]
		v.headings = v.headings[:0]
		v.pieces, v.boxes, v.links, v.codes, v.decos, v.anchors, v.numbers, v.runs, v.tabs, v.tabBound, v.plain, v.spanBase = v.pieces[:0], v.boxes[:0], v.links[:0], v.codes[:0], v.decos[:0], v.anchors[:0], v.numbers[:0], v.runs[:0], v.tabs[:0], v.tabBound[:0], v.plain[:0], v.spanBase[:0]
		v.blockSpans, v.rowSpans, v.cellSpans, v.tableRows, v.tableEdges, v.plainPieces = v.blockSpans[:0], v.rowSpans[:0], v.cellSpans[:0], v.tableRows[:0], v.tableEdges[:0], v.plainPieces[:0]
		for qi := range v.quoteBarIdx {
			v.quoteBarIdx[qi] = v.quoteBarIdx[qi][:0]
		}
		v.bars = [markdownMaxQuote + 1]int32{}
		v.rowOverhang = mdRowOverhang{}
		v.resume.before, v.resume.code, v.resume.inline = mdMark{}, mdMark{}, mdMark{}
	} else {
		v.restore(from)
		v.plainPieces = v.plainPieces[:0]
	}
	v.face = style.MonoFace
	v.bodyFace = style.Face
	v.tabWidth = markdownTabWidth(style.TabWidth)
	v.measure = canvas
	v.painted = false
	l := mdLayout{v: v, canvas: canvas, style: style, doc: doc, width: width}

	body := mdFont{size: style.Size, line: style.LineHeight, weight: gfx.WeightRegular, color: mdColText}
	y := float32(0)
	var prev *markdown.Block
	start := 0
	last := len(doc.Blocks) - 1
	if from != nil {
		y, l.lines, start = from.y, from.lines, from.block
		if from.prev >= 0 {
			prev = &doc.Blocks[from.prev]
		}
		switch {
		case from.code:
			l.lastBlock = from.block == last
			y = l.resumeCode(from, body)
			prev = &doc.Blocks[from.block]
			start = from.block + 1
		case from.inline:
			l.lastBlock = from.block == last
			y = l.resumeInline(from, body)
			prev = &doc.Blocks[from.block]
			start = from.block + 1
		}
	}
	// The marks of the last block are only kept while it is laid out again:
	// a layout that starts after it has nothing to replace them with.
	if start <= last {
		v.resume.before, v.resume.code, v.resume.inline = mdMark{}, mdMark{}, mdMark{}
	}
	// A run of Labeled blocks shares one label column, measured over the whole
	// run when its first block is laid out. labeledEnd is where that run ends.
	labeledEnd := -1
	labeledColW := float32(0)
	laid := true
	for index := start; index < len(doc.Blocks); index++ {
		if l.lines >= markdownMaxLines {
			laid = false
			break
		}
		if style.BlockHidden != nil && style.BlockHidden(index) {
			continue
		}
		b := &doc.Blocks[index]
		l.lastBlock = index == last
		if l.lastBlock {
			v.resume.before = v.mark(doc, index, index-1, y, l.lines)
		}
		y += l.gap(prev, b)
		x0 := float32(b.Quote) * markdownQuoteStep
		w := width - x0
		top := y
		t := body
		if b.Quote > 0 {
			t.color = mdColMuted
		}
		l.blockBreak()
		blkSpan := mdBlockSpan{block: int32(index), kind: b.Kind, y: top, blockBox: -1, markerPiece: -1, suffixPiece: -1}
		l.top, l.rowLo, l.markerPiece, l.spanOffset = top, int32(len(v.rowSpans)), -1, 0
		switch b.Kind {
		case markdown.Paragraph:
			indent := float32(0)
			if b.Level > 0 {
				indent = float32(b.Level-1)*markdownListStep + markdownMarkerW
			}
			blkSpan.rowLo = int32(len(v.rowSpans))
			l.appendSpans(doc.Spans(b))
			y = l.inline(doc.Spans(b), x0+indent, w-indent, y, t, style.TextAlign)
			blkSpan.rowHi = int32(len(v.rowSpans))
		case markdown.Heading:
			ht := l.heading(b.Level, t)
			var hopt MarkdownHeadingStyle
			if style.HeadingBlock != nil {
				hopt = style.HeadingBlock(index)
			}
			leftInset := max(hopt.LeftInset, 0)
			hx := x0 + leftInset
			hw := max(w-leftInset, 20)
			if hopt.Prefix != "" {
				pStyle := gfx.TextStyle{Size: ht.size, Weight: ht.weight, Face: l.style.Face}
				pw := l.canvas.TextWidthStyle(hopt.Prefix, pStyle)
				gap := l.canvas.TextWidthStyle(" ", pStyle)
				if pw+gap < hw-20 {
					blkSpan.markerPiece = int32(len(v.pieces))
					l.markerPiece = blkSpan.markerPiece
					v.pieces = append(v.pieces, mdPiece{
						plainLo: -1, plainHi: -1,
						text: hopt.Prefix, x: hx, y: top, w: pw + 2, h: ht.line,
						size: ht.size, weight: ht.weight, color: mdColMuted, link: -1,
					})
					hx += pw + gap
					hw = max(hw-(pw+gap), 20)
				}
			}
			blkSpan.rowLo = int32(len(v.rowSpans))
			l.appendSpans(doc.Spans(b))
			y = l.inline(doc.Spans(b), hx, hw, y, ht, style.HeadingAlign)
			blkSpan.rowHi = int32(len(v.rowSpans))
			if hopt.FoldedBadge != "" && blkSpan.rowHi > blkSpan.rowLo {
				lastRow := &v.rowSpans[blkSpan.rowHi-1]
				endX := hx
				for _, piece := range v.pieces[lastRow.pieceLo:lastRow.pieceHi] {
					endX = max(endX, piece.x+piece.w)
				}
				for _, image := range v.images[lastRow.imageLo:lastRow.imageHi] {
					endX = max(endX, image.x+image.w)
				}
				bSize := max(ht.size*0.85, 10)
				bStyle := gfx.TextStyle{Size: bSize, Weight: gfx.WeightMedium, Face: l.style.Face}
				bw := l.canvas.TextWidthStyle(hopt.FoldedBadge, bStyle)
				bx := min(endX+6, x0+w-bw)
				if bx >= endX+2 {
					blkSpan.suffixPiece = int32(len(v.pieces))
					v.pieces = append(v.pieces, mdPiece{
						plainLo: -1, plainHi: -1,
						text: hopt.FoldedBadge, x: bx, y: lastRow.y, w: bw + 2, h: lastRow.bottom - lastRow.y,
						size: bSize, weight: gfx.WeightMedium, color: mdColMuted, link: -1,
					})
				}
			}
			v.recordHeading(&blkSpan, b.Level, x0, w, y, ht.line)
		case markdown.Item:
			indent := float32(b.Level)*markdownListStep + markdownMarkerW
			blkSpan.markerPiece = int32(len(v.pieces))
			l.markerPiece = blkSpan.markerPiece
			l.marker(b, x0+float32(b.Level)*markdownListStep, y, t)
			blkSpan.rowLo = int32(len(v.rowSpans))
			l.appendSpans(doc.Spans(b))
			y = l.inline(doc.Spans(b), x0+indent, w-indent, y, t, markdown.AlignLeft)
			blkSpan.rowHi = int32(len(v.rowSpans))
			y = max(y, top+t.line)
		case markdown.Code:
			blkSpan.rowLo = int32(len(v.rowSpans))
			l.rowLo = blkSpan.rowLo
			if bottom, ok := l.codeImage(b, x0, w, y); ok {
				y = bottom
				blkSpan.rowHi = int32(len(v.rowSpans))
				break
			}
			y = l.code(b, x0, w, y+l.style.codePadY(), 0, y, 0)
			blkSpan.rowHi = int32(len(v.rowSpans))
			if len(v.boxes) > 0 && v.boxes[len(v.boxes)-1].kind == mdBoxCode {
				blkSpan.blockBox = int32(len(v.boxes) - 1)
			}
		case markdown.Rule:
			blkSpan.blockBox = int32(len(v.boxes))
			v.boxes = append(v.boxes, mdBox{kind: mdBoxLine, x: x0, y: y + 6, w: w, h: 1})
			y += 13
		case markdown.Table:
			blkSpan.tableRowLo, blkSpan.edgeLo = int32(len(v.tableRows)), int32(len(v.tableEdges))
			y = l.table(b, x0, w, y, t)
			blkSpan.tableRowHi, blkSpan.edgeHi = int32(len(v.tableRows)), int32(len(v.tableEdges))
		case markdown.Labeled:
			if index >= labeledEnd {
				labelFont := t
				labelFont.color = mdColMuted
				maxLabel := float32(0)
				end := index
				for end < len(doc.Blocks) && doc.Blocks[end].Kind == markdown.Labeled && doc.Blocks[end].Quote == b.Quote {
					if style.BlockHidden == nil || end == index || !style.BlockHidden(end) {
						if spans := doc.LabelSpans(&doc.Blocks[end]); len(spans) > 0 {
							maxLabel = max(maxLabel, l.natural(spans, labelFont))
						}
					}
					end++
				}
				labeledEnd = end
				labeledColW = min(maxLabel, max(w*0.28, 48))
			}
			blkSpan.cellLo = int32(len(v.cellSpans))
			y = l.labeled(b, x0, w, y, t, labeledColW)
			blkSpan.cellHi = int32(len(v.cellSpans))
		}
		blkSpan.bottom = y
		v.blockSpans = append(v.blockSpans, blkSpan)
		l.quoteBars(b.Quote, top, y)
		v.anchors = append(v.anchors, MarkdownAnchor{Start: b.Start, End: b.End, Top: top, Bottom: y})
		prev = b
	}
	// What a later layout can resume from: after the last block, once the whole
	// document is laid out.
	v.resume.width, v.resume.size, v.resume.lineHeight = width, style.Size, style.LineHeight
	v.resume.headingAlign, v.resume.fillTables, v.resume.monoFace, v.resume.codeInset = style.HeadingAlign, style.FillTables, style.MonoFace, style.CodeInset
	v.resume.bodyFace, v.resume.codeSize, v.resume.fontGeneration = style.Face, style.CodeSize, canvas.FontGeneration()
	v.resume.inlinePadX, v.resume.inlinePadY = style.InlineCodePadX, style.InlineCodePadY
	v.resume.codePadX, v.resume.codePadY = style.CodePadX, style.CodePadY
	v.resume.codeLine, v.resume.textAlign, v.resume.imageAlign = style.CodeLineHeight, style.TextAlign, style.ImageAlign
	v.resume.cellPadX, v.resume.cellPadY = style.CellPadX, style.CellPadY
	v.resume.imageDescent = style.ImageDescent != nil
	v.resume.decorate = style.DecorateSpan != nil
	v.resume.codeImage = style.CodeImage != nil
	v.resume.tabWidth = style.TabWidth
	if style.HeadingBlock == nil && style.BlockHidden == nil {
		v.resume.src = doc.IncrementalSource()
	} else {
		v.resume.src = ""
	}
	v.resume.after = mdMark{}
	if laid {
		prevIndex := len(doc.Blocks) - 1
		v.resume.after = v.mark(doc, len(doc.Blocks), prevIndex, y, l.lines)
	}
	for i := range v.pieces {
		if v.pieces[i].plainLo >= 0 {
			v.plainPieces = append(v.plainPieces, int32(i))
		}
	}
	// The arrays are reused from layout to layout, so the bitmaps of images
	// this layout no longer shows would stay reachable past their ends until
	// a later layout wrote over them. atoms is scratch for one paragraph at a
	// time and holds the inline images of the paragraphs it was used for;
	// nothing reads it between layouts, and a paragraph of text is thousands
	// of atoms, so it is cleared only when it held an image.
	clear(v.images[len(v.images):cap(v.images)])
	if v.atomImages {
		clear(v.atoms[:cap(v.atoms)])
		v.atomImages = false
	}
	v.height = y
	return y
}

func (l *mdLayout) heading(level int, t mdFont) mdFont {
	t.color |= mdColHeading
	scale := float32(1)
	switch level {
	case 1:
		scale = 1.4
	case 2:
		scale = 1.25
	case 3:
		scale = 1.1
	}
	t.size *= scale
	t.line = float32(int(t.line*scale + 0.5))
	t.weight = gfx.WeightSemibold
	if level == 1 {
		t.weight = gfx.WeightBold
	}
	return t
}

// blockBreak separates the text of two blocks with one newline, however much
// space the layout puts between them. A soft wrap adds nothing: it is not in the
// source the user is copying.
func (l *mdLayout) blockBreak() {
	v := l.v
	if len(v.plain) == 0 || v.plain[len(v.plain)-1] == '\n' {
		return
	}
	v.plain = append(v.plain, '\n')
}

// appendSpans adds the visible text of an inline block to the rendered plain
// text and records where each span starts, so every piece laid out from it can
// say which bytes it draws.
func (l *mdLayout) appendSpans(spans []markdown.Span) {
	v := l.v
	v.spanBase = v.spanBase[:0]
	for _, sp := range spans {
		v.spanBase = append(v.spanBase, int32(len(v.plain)))
		v.plain = append(v.plain, sp.Text...)
	}
}

// gap is the space between two blocks.
func (l *mdLayout) gap(prev, cur *markdown.Block) float32 {
	if prev == nil {
		return 0
	}
	lh := l.style.LineHeight
	switch {
	case prev.Kind == markdown.Item && (cur.Kind == markdown.Item || cur.Kind == markdown.Paragraph && cur.Level > 0):
		return float32(int(lh * 0.25))
	case prev.Kind == markdown.Labeled && cur.Kind == markdown.Labeled:
		return float32(int(lh * 0.25))
	case cur.Kind == markdown.Heading:
		return float32(int(lh * 0.75))
	case prev.Kind == markdown.Heading:
		return float32(int(lh * 0.3))
	}
	return float32(int(lh * 0.45))
}

// labeled lays out one borderless two-column label–content block.
func (l *mdLayout) labeled(b *markdown.Block, x, width, y float32, t mdFont, labelW float32) float32 {
	v, doc := l.v, l.doc
	labelSpans := doc.LabelSpans(b)
	valueSpans := doc.Spans(b)
	labelFont := t
	labelFont.color = mdColMuted
	top := y

	lRowLo := int32(len(v.rowSpans))
	labelEnd := top
	if len(labelSpans) > 0 && labelW > 0 {
		l.appendSpans(labelSpans)
		labelEnd = l.inline(labelSpans, x, labelW, top, labelFont, markdown.AlignLeft)
	}
	v.cellSpans = append(v.cellSpans, mdCellSpan{rowLo: lRowLo, rowHi: int32(len(v.rowSpans))})

	if len(labelSpans) > 0 && len(valueSpans) > 0 {
		v.plain = append(v.plain, ' ')
	}

	valX := x
	valW := width
	if labelW > 0 {
		valX = x + labelW + markdownLabelGap
		valW = max(width-labelW-markdownLabelGap, 40)
	}
	vRowLo := int32(len(v.rowSpans))
	valEnd := top
	if len(valueSpans) > 0 {
		l.appendSpans(valueSpans)
		valEnd = l.inline(valueSpans, valX, valW, top, t, markdown.AlignLeft)
	}
	v.cellSpans = append(v.cellSpans, mdCellSpan{rowLo: vRowLo, rowHi: int32(len(v.rowSpans))})

	return max(max(labelEnd, valEnd), top+t.line)
}

// quoteBars keeps one bar per quote level running through the blocks inside it.
func (l *mdLayout) quoteBars(quote int, top, bottom float32) {
	v := l.v
	for level := 1; level <= markdownMaxQuote; level++ {
		if level > quote {
			v.bars[level] = 0
			continue
		}
		if open := v.bars[level]; open > 0 {
			box := &v.boxes[open-1]
			box.h = bottom - box.y
			continue
		}
		boxIdx := int32(len(v.boxes))
		v.boxes = append(v.boxes, mdBox{kind: mdBoxBar, x: float32(level-1)*markdownQuoteStep + 2, y: top, w: 3, h: bottom - top})
		v.quoteBarIdx[level-1] = append(v.quoteBarIdx[level-1], boxIdx)
		v.bars[level] = boxIdx + 1
	}
}

// marker draws the bullet or number in front of a list item.
func (l *mdLayout) marker(b *markdown.Block, x, y float32, t mdFont) {
	v := l.v
	text := "•"
	if b.Number > 0 {
		start := len(v.numbers)
		v.numbers = strconv.AppendInt(v.numbers, int64(b.Number), 10)
		v.numbers = append(v.numbers, '.')
		text = unsafe.String(&v.numbers[start], len(v.numbers)-start)
	}
	w := l.canvas.TextWidthStyle(text, gfx.TextStyle{Size: t.size, Weight: gfx.WeightRegular, Face: l.style.Face})
	v.pieces = append(v.pieces, mdPiece{
		plainLo: -1, plainHi: -1,
		text: text, x: x + markdownMarkerW - 6 - w, y: y, w: w + 2, h: t.line, size: t.size,
		weight: gfx.WeightRegular, color: mdColMuted, link: -1,
	})
}

// code lays out the lines of a fenced block from y, which is where its first
// line goes: the block's own top padding is already behind it. from is how much
// of the block's text is laid out, top where the block starts and lines how many
// lines of it there were; a block laid out whole passes zero for all three.
func (l *mdLayout) code(b *markdown.Block, x, width, y float32, from int, top float32, lines int) float32 {
	v, style := l.v, l.style
	size := style.codeSize(style.Size)
	cell, height := l.canvas.MonoCellSize(size, style.MonoFace)
	if cell <= 0 {
		cell = size * 0.6
	}
	height = max(height, style.CodeLineHeight)
	cols := max(int((width-2*style.codePadX()-style.CodeInset)/cell), 4)
	at := from
	text := b.Text[from:]
	for lineIndex := lines; ; lineIndex++ {
		source, rest, more := cutLine(text)
		if lineIndex > 0 {
			v.plain = append(v.plain, '\n')
		}
		line, bound := v.spreadTabs(source)
		var marked []MarkdownCodeRun
		if style.Highlight != nil && len(line) <= 4000 {
			v.hl = style.Highlight(b.Info, source, v.hl[:0])
			marked = spreadCodeRuns(v.hl, bound)
		}
		column := 0
		for start := 0; ; {
			if l.lines >= markdownMaxLines {
				more = false
				break
			}
			end, done := monoBreak(line[start:], cols)
			end += start
			end = codeBreak(line, bound, start, end)
			pieceLo := int32(len(v.pieces))
			if end > start {
				chunk := line[start:end]
				plainLo := int32(len(v.plain))
				if bound == nil {
					v.plain = append(v.plain, source[start:end]...)
				} else {
					v.plain = append(v.plain, source[bound[start]:bound[end]]...)
				}
				piece := mdPiece{
					plainLo: plainLo, plainHi: int32(len(v.plain)), codeCol: int32(column), cell: cell, spread: true,
					text: chunk, x: x + style.codePadX(), y: y, w: float32(monoCells(chunk)) * cell, h: height,
					size: size, weight: gfx.WeightRegular, color: mdColText, mono: true, link: -1,
				}
				piece.runLo = int32(len(v.runs))
				v.appendCodeRuns(line, start, end, marked)
				piece.runHi = int32(len(v.runs))
				v.pieces = append(v.pieces, piece)
				column += monoCells(chunk)
			}
			v.rowSpans = append(v.rowSpans, mdRowSpan{
				y: y, bottom: y + height,
				pieceLo: pieceLo, pieceHi: int32(len(v.pieces)),
			})
			l.lines++
			y += height
			start = end
			if done || start >= len(line) {
				break
			}
		}
		if !more {
			break
		}
		at += len(text) - len(rest)
		text = rest
		if l.lastBlock {
			// Every line but the last one is whole: what a later layout of a
			// longer text resumes from.
			l.markCode(at, y, top, lineIndex+1)
		}
	}
	y += style.codePadY()
	rect := gfx.Rect{X: x, Y: top, Width: width, Height: y - top}
	v.boxes = append(v.boxes, mdBox{kind: mdBoxCode, x: rect.X, y: rect.Y, w: rect.Width, h: rect.Height})
	v.codes = append(v.codes, MarkdownCode{Bounds: rect, Text: b.Text})
	return y
}

// codeImage lays a fenced block out as the picture Style.CodeImage gives for
// it, from y, and returns the bottom of it. ok is false when there is no picture
// and the block is laid out as code.
func (l *mdLayout) codeImage(b *markdown.Block, x, width, y float32) (bottom float32, ok bool) {
	if l.style.CodeImage == nil {
		return y, false
	}
	bitmap, scale, ok := l.style.CodeImage(b.Info, b.Text)
	if !ok || bitmap.Width <= 0 || bitmap.Height <= 0 {
		return y, false
	}
	if scale <= 0 {
		scale = 1
	}
	v := l.v
	w, h := float32(bitmap.Width)/scale, float32(bitmap.Height)/scale
	if w > width {
		w, h = width, h*width/w
	}
	imageLo := int32(len(v.images))
	v.images = append(v.images, mdImage{bitmap: bitmap, x: x, y: y, w: w, h: h})
	pieces, boxes, links := int32(len(v.pieces)), int32(len(v.boxes)), int32(len(v.links))
	v.rowSpans = append(v.rowSpans, mdRowSpan{
		y: y, bottom: y + h,
		pieceLo: pieces, pieceHi: pieces, boxLo: boxes, boxHi: boxes, linkLo: links, linkHi: links,
		imageLo: imageLo, imageHi: imageLo + 1,
	})
	l.lines++
	v.codes = append(v.codes, MarkdownCode{Bounds: gfx.Rect{X: x, Y: y, Width: w, Height: h}, Text: b.Text, Image: true})
	return y + h, true
}

// markCode leaves the mark a later layout of a longer text resumes from: at
// bytes of the block's text, and so many lines of it, are laid out.
func (l *mdLayout) markCode(at int, y, top float32, lines int) {
	index := len(l.doc.Blocks) - 1
	mark := l.v.mark(l.doc, index, index-1, y, l.lines)
	mark.code, mark.at, mark.codeLines, mark.top, mark.rowLo = true, at, lines, top, l.rowLo
	l.v.resume.code = mark
}

// markInline leaves the mark a later layout of a longer text resumes from: the
// first span spans of the block are laid out, and so much of the rendered text
// is all of it up to there.
func (l *mdLayout) markInline(span int, y float32) {
	v := l.v
	index := len(l.doc.Blocks) - 1
	mark := v.mark(l.doc, index, index-1, y, l.lines)
	mark.inline, mark.span, mark.top, mark.rowLo, mark.markerPiece = true, span, l.top, l.rowLo, l.markerPiece
	// spanBase holds the spans handed to inline, which a resumed layout starts
	// part way into.
	if at := span - l.spanOffset; at >= 0 && at < len(v.spanBase) {
		mark.plain = int(v.spanBase[at])
	}
	v.resume.inline = mark
}

// resumeInline lays out the spans of a block of text a mark stopped before, and
// records the block itself as the loop does for a block it lays out whole.
func (l *mdLayout) resumeInline(m *mdMark, body mdFont) float32 {
	v, doc := l.v, l.doc
	b := &doc.Blocks[m.block]
	x0 := float32(b.Quote) * markdownQuoteStep
	w := l.width - x0
	t := body
	if b.Quote > 0 {
		t.color = mdColMuted
	}
	spans := doc.Spans(b)[m.span:]
	l.top, l.rowLo, l.markerPiece, l.spanOffset = m.top, m.rowLo, m.markerPiece, m.span
	blkSpan := mdBlockSpan{block: int32(m.block), kind: b.Kind, y: m.top, blockBox: -1, markerPiece: m.markerPiece, suffixPiece: -1, rowLo: m.rowLo}
	y := m.y
	switch b.Kind {
	case markdown.Paragraph:
		indent := float32(0)
		if b.Level > 0 {
			indent = float32(b.Level-1)*markdownListStep + markdownMarkerW
		}
		l.appendSpans(spans)
		y = l.inline(spans, x0+indent, w-indent, y, t, l.style.TextAlign)
	case markdown.Heading:
		ht := l.heading(b.Level, t)
		l.appendSpans(spans)
		y = l.inline(spans, x0, w, y, ht, l.style.HeadingAlign)
		blkSpan.rowHi = int32(len(v.rowSpans))
		v.recordHeading(&blkSpan, b.Level, x0, w, y, ht.line)
	case markdown.Item:
		indent := float32(b.Level)*markdownListStep + markdownMarkerW
		l.appendSpans(spans)
		y = l.inline(spans, x0+indent, w-indent, y, t, markdown.AlignLeft)
		y = max(y, m.top+t.line)
	}
	blkSpan.rowHi = int32(len(v.rowSpans))
	blkSpan.bottom = y
	v.blockSpans = append(v.blockSpans, blkSpan)
	l.quoteBars(b.Quote, m.top, y)
	v.anchors = append(v.anchors, MarkdownAnchor{Start: b.Start, End: b.End, Top: m.top, Bottom: y})
	return y
}

// recordHeading exports the laid-out first row's height. A heading without
// a row still has the height of its font.
func (v *MarkdownView) recordHeading(block *mdBlockSpan, level int, x, width, bottom, lineHeight float32) {
	if block.rowLo < block.rowHi {
		row := v.rowSpans[block.rowLo]
		lineHeight = row.bottom - row.y
	}
	v.headings = append(v.headings, MarkdownHeading{
		Block:      int(block.block),
		Level:      level,
		Bounds:     gfx.Rect{X: x, Y: block.y, Width: width, Height: max(bottom-block.y, lineHeight)},
		LineHeight: lineHeight,
	})
}

// resumeCode lays out what is left of the Code block a mark stopped inside and
// records the block itself, as the loop does for a block it lays out whole.
func (l *mdLayout) resumeCode(m *mdMark, body mdFont) float32 {
	v, doc := l.v, l.doc
	b := &doc.Blocks[m.block]
	x0 := float32(b.Quote) * markdownQuoteStep
	w := l.width - x0
	t := body
	if b.Quote > 0 {
		t.color = mdColMuted
	}
	blkSpan := mdBlockSpan{block: int32(m.block), kind: b.Kind, y: m.top, blockBox: -1, markerPiece: -1, suffixPiece: -1, rowLo: m.rowLo}
	l.top, l.rowLo = m.top, m.rowLo
	y := l.code(b, x0, w, m.y, m.at, m.top, m.codeLines)
	blkSpan.rowHi = int32(len(v.rowSpans))
	if len(v.boxes) > 0 && v.boxes[len(v.boxes)-1].kind == mdBoxCode {
		blkSpan.blockBox = int32(len(v.boxes) - 1)
	}
	blkSpan.bottom = y
	v.blockSpans = append(v.blockSpans, blkSpan)
	l.quoteBars(b.Quote, m.top, y)
	v.anchors = append(v.anchors, MarkdownAnchor{Start: b.Start, End: b.End, Top: m.top, Bottom: y})
	return y
}

// spreadTabs returns line with each tab replaced by the blanks that reach the
// next stop four cells on, since a fixed-pitch grid has no tab character. bound
// maps every byte boundary of the result to a byte offset of line: a boundary
// inside a spread tab belongs to the tab, and the boundary after it belongs to
// the byte after the tab. A line without tabs returns itself and a linear bound.
func markdownTabWidth(width int) int {
	if width <= 0 {
		return 4
	}
	return min(width, 16)
}

// spreadCodeRuns moves runs over a source line onto the line spreadTabs made of
// it. Runs are in order, so one pass over bound places them all.
func spreadCodeRuns(runs []MarkdownCodeRun, bound []int32) []MarkdownCodeRun {
	if bound == nil {
		return runs
	}
	at := 0
	place := func(source int) int {
		for at < len(bound)-1 && int(bound[at]) < source {
			at++
		}
		return at
	}
	for i := range runs {
		runs[i].Start = place(runs[i].Start)
		runs[i].End = place(runs[i].End)
	}
	return runs
}

func (v *MarkdownView) spreadTabs(line string) (string, []int32) {
	if strings.IndexByte(line, '\t') < 0 {
		// Nothing to spread and the display bytes are the source bytes: no
		// boundary map is needed, so ordinary code lines pay nothing.
		return line, nil
	}
	start, boundStart := len(v.tabs), len(v.tabBound)
	v.tabBound = append(v.tabBound, 0)
	cells := 0
	for index := 0; index < len(line); {
		r, n := utf8.DecodeRuneInString(line[index:])
		if r == '\t' {
			width := markdownTabWidth(v.tabWidth)
			fill := width - cells%width
			for i := 0; i < fill; i++ {
				v.tabs = append(v.tabs, ' ')
				cells++
				at := int32(index)
				if i == fill-1 {
					at = int32(index + n)
				}
				v.tabBound = append(v.tabBound, at)
			}
			index += n
			continue
		}
		if r == utf8.RuneError && n == 1 {
			// Invalid UTF-8: keep the source byte. AppendRune would write three
			// bytes for it and the boundary map would no longer match the
			// display text.
			v.tabs = append(v.tabs, line[index])
			cells++
			v.tabBound = append(v.tabBound, int32(index+1))
			index++
			continue
		}
		v.tabs = utf8.AppendRune(v.tabs, r)
		cells += monoRuneCells(r)
		for i := 1; i <= n; i++ {
			v.tabBound = append(v.tabBound, int32(index+i))
		}
		index += n
	}
	bound := v.tabBound[boundStart:]
	if len(v.tabs) == start {
		// An empty source line (a blank line inside a fence) produced no bytes;
		// &v.tabs[start] would be one past the buffer.
		return "", bound
	}
	return unsafe.String(&v.tabs[start], len(v.tabs)-start), bound
}

// codeBreak moves a chunk boundary that fell inside a spread tab out of it, so
// every piece owns whole tabs. A tab that starts the chunk is kept whole; one
// that starts later moves to the next chunk.
func codeBreak(line string, bound []int32, start, end int) int {
	if bound == nil || end <= start || end >= len(line) {
		return end
	}
	tabStart, tabEnd, inside := tabRun(bound, end)
	if !inside {
		return end
	}
	if tabStart > start {
		return tabStart
	}
	if tabEnd > start {
		return tabEnd
	}
	return end
}

// tabRun is the run of boundaries in bound that name the same tab, and whether
// at is strictly inside it. The boundary at a tab's start is not inside.
func tabRun(bound []int32, at int) (start, end int, inside bool) {
	if at <= 0 || at >= len(bound) {
		return at, at, false
	}
	source := bound[at]
	start, end = at, at
	for start > 0 && bound[start-1] == source {
		start--
	}
	for end < len(bound) && bound[end] == source {
		end++
	}
	return start, end, start < at && at < end
}

// appendCodeRuns records fixed-grid runs covering line[from:to], with the
// stretches that marked colors and the plain code between them. Each character
// that is not ASCII is a stretch of its own, as LabelRuns wants.
func (v *MarkdownView) appendCodeRuns(line string, from, to int, marked []MarkdownCodeRun) {
	at := from
	emit := func(start, end int, class MarkdownCodeClass) {
		for start < end {
			stop := start
			for stop < end && line[stop] < utf8.RuneSelf {
				stop++
			}
			if stop > start {
				v.runs = append(v.runs, mdCodeRun{bytes: int32(stop - start), cells: int32(stop - start), class: class})
				start = stop
				continue
			}
			r, n := utf8.DecodeRuneInString(line[start:end])
			v.runs = append(v.runs, mdCodeRun{bytes: int32(n), cells: int32(monoRuneCells(r)), class: class})
			start += n
		}
	}
	for _, run := range marked {
		start, end := max(run.Start, at), min(run.End, to)
		if end <= start {
			continue
		}
		emit(at, start, 0)
		emit(start, end, run.Class)
		at = end
	}
	emit(at, to, 0)
}

func cutLine(text string) (line, rest string, more bool) {
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			return trimCR(text[:i]), text[i+1:], true
		}
	}
	return trimCR(text), "", false
}

func trimCR(s string) string {
	if len(s) > 0 && s[len(s)-1] == '\r' {
		return s[:len(s)-1]
	}
	return s
}

// monoCells is how many cells of a fixed-pitch grid s takes: two for the wide scripts.
func monoCells(s string) int {
	cells := 0
	for _, r := range s {
		cells += monoRuneCells(r)
	}
	return cells
}

func monoRuneCells(r rune) int {
	switch {
	case r < 0x1100:
		return 1
	case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE6F, r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1FAFF, r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

// monoBreak is where to cut s so that at most cols cells remain in the first part.
func monoBreak(s string, cols int) (end int, done bool) {
	used := 0
	for index, r := range s {
		width := monoRuneCells(r)
		if used+width > cols && used > 0 {
			return index, false
		}
		used += width
	}
	return len(s), true
}

// table lays out a pipe table: columns as wide as their text, or as wide as
// the space allows, cells that wrap.
func (l *mdLayout) table(b *markdown.Block, x, width, y float32, t mdFont) float32 {
	v, doc := l.v, l.doc
	cells := doc.Cells(b)
	columns := b.Columns
	if columns < 1 || len(cells) < columns {
		return y
	}
	padX, padY := l.style.cellPadX(), l.style.cellPadY()
	rows := len(cells) / columns
	var natural, widths [24]float32
	for c := 0; c < columns; c++ {
		natural[c] = 2 * padX
	}
	head := t
	head.weight = gfx.WeightSemibold
	for i, cell := range cells[:rows*columns] {
		style := t
		if i < columns {
			style = head
		}
		c := i % columns
		natural[c] = max(natural[c], l.natural(doc.CellSpans(cell), style)+2*padX)
	}
	var total float32
	for c := 0; c < columns; c++ {
		total += natural[c]
	}
	if total <= width {
		widths = natural
		if l.style.FillTables && total < width {
			spare := width - total
			for c := 0; c < columns; c++ {
				widths[c] += spare * natural[c] / total
			}
		}
	} else {
		remaining, free := width, columns
		var fixed [24]bool
		for free > 0 {
			share := remaining / float32(free)
			changed := false
			for c := 0; c < columns; c++ {
				if !fixed[c] && natural[c] <= share {
					widths[c], fixed[c] = natural[c], true
					remaining -= natural[c]
					free--
					changed = true
				}
			}
			if !changed {
				break
			}
		}
		for c := 0; c < columns; c++ {
			if !fixed[c] {
				widths[c] = max(remaining/float32(free), 4*padX)
			}
		}
	}
	var tableW float32
	for c := 0; c < columns; c++ {
		tableW += widths[c]
	}
	v.tableEdges = append(v.tableEdges, x)
	for c, edge := 0, x; c < columns; c++ {
		edge += widths[c]
		v.tableEdges = append(v.tableEdges, edge)
	}
	for r := 0; r < rows; r++ {
		if l.lines >= markdownMaxLines {
			rows = r
			break
		}
		if r > 0 && len(v.plain) > 0 && v.plain[len(v.plain)-1] != '\n' {
			v.plain = append(v.plain, '\n')
		}
		rowTop := y
		rowBottom := y + 2*padY + t.line
		cellLo := int32(len(v.cellSpans))
		cx := x
		for c := 0; c < columns; c++ {
			cell := cells[r*columns+c]
			style := t
			if r == 0 {
				style = head
			}
			if c > 0 {
				v.plain = append(v.plain, ' ')
			}
			cRowLo := int32(len(v.rowSpans))
			l.appendSpans(doc.CellSpans(cell))
			end := l.inline(doc.CellSpans(cell), cx+padX, widths[c]-2*padX, rowTop+padY, style, cell.Align)
			v.cellSpans = append(v.cellSpans, mdCellSpan{rowLo: cRowLo, rowHi: int32(len(v.rowSpans))})
			rowBottom = max(rowBottom, end+padY)
			cx += widths[c]
		}
		y = rowBottom
		boxLo := int32(len(v.boxes))
		if r == 0 {
			v.boxes = append(v.boxes, mdBox{kind: mdBoxHead, x: x, y: rowTop, w: tableW, h: rowBottom - rowTop})
		}
		v.boxes = append(v.boxes, mdBox{kind: mdBoxLine, x: x, y: y - 1, w: tableW, h: 1})
		v.tableRows = append(v.tableRows, mdTableRowSpan{
			y: rowTop, bottom: rowBottom,
			cellLo: cellLo, cellHi: int32(len(v.cellSpans)),
			boxLo: boxLo, boxHi: int32(len(v.boxes)),
		})
	}
	return y
}

// natural is the width the spans take on one line per Newline.
func (l *mdLayout) natural(spans []markdown.Span, t mdFont) float32 {
	decos := len(l.v.decos)
	l.atomize(spans, t)
	l.v.decos = l.v.decos[:decos]
	var best, line float32
	for _, a := range l.v.atoms {
		if a.brk {
			best, line = max(best, line), 0
			continue
		}
		line += a.w + a.space
	}
	return max(best, line)
}

// spanWeight is the weight of text with a style, in a context of weight base.
func spanWeight(base float32, style markdown.Style) float32 {
	switch {
	case style&markdown.Bold != 0:
		if base >= gfx.WeightSemibold {
			return gfx.WeightBold
		}
		return gfx.WeightSemibold
	}
	return base
}

func isBreakRune(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x9FFF, r >= 0xAC00 && r <= 0xD7AF, r >= 0xF900 && r <= 0xFAFF, r >= 0xFF00 && r <= 0xFFEF:
		return true
	}
	return false
}

// closesLine reports whether r is punctuation that may not start a line.
func closesLine(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '！', '？', '）', '」', '』', '》', '】', '…', '”', '’', ',', '.', ';', ':', '!', '?', ')', ']', '}':
		return true
	}
	return false
}

// trimsAtEdge reports whether r is full-width punctuation that shaping may set
// half as wide at the start or the end of a run as inside one.
func trimsAtEdge(r rune) bool {
	switch {
	case r >= 0x3001 && r <= 0x301F, r >= 0xFF01 && r <= 0xFF0F, r >= 0xFF1A && r <= 0xFF20,
		r >= 0xFF3B && r <= 0xFF40, r >= 0xFF5B && r <= 0xFF65, r >= 0x2018 && r <= 0x201F, r == 0xB7:
		return true
	}
	return false
}

// edgeTrim is the most by which text measured alone falls short of the same
// text inside a longer run: half an em for each end that is punctuation.
func edgeTrim(text string, size float32) float32 {
	var trim float32
	if r, _ := utf8.DecodeRuneInString(text); trimsAtEdge(r) {
		trim += size / 2
	}
	// The tokenizer also keeps closing marks outside the full-width ranges
	// (such as an ellipsis) on the preceding atom. They can lose width too.
	if r, _ := utf8.DecodeLastRuneInString(text); trimsAtEdge(r) || closesLine(r) {
		trim += size / 2
	}
	return trim
}

// atomize cuts the spans into the pieces a line may break between: words, single
// ideographs, and the code that sits between blanks.
func (l *mdLayout) atomize(spans []markdown.Span, t mdFont) {
	l.v.spanDecos = l.v.spanDecos[:0]
	if l.style.DecorateSpan != nil {
		for range spans {
			l.v.spanDecos = append(l.v.spanDecos, 0)
		}
		for si := range spans {
			sp := &spans[si]
			if sp.Text == markdown.Newline {
				continue
			}
			// An image without a bitmap is shown as its alternate text.
			if sp.Image != "" && l.style.Image != nil {
				if bitmap, ok := l.style.Image(sp.Image); ok && bitmap.Width > 0 && bitmap.Height > 0 {
					continue
				}
			}
			if d, ok := l.style.DecorateSpan(*sp); ok {
				l.v.decos = append(l.v.decos, mdDecoration{
					fill: d.Fill, border: d.Border, color: d.Color,
					borderWidth: d.BorderWidth, radius: d.Radius,
					padX: d.PadX, padY: d.PadY, lead: max(d.Lead, 0), size: d.Size, raise: d.Raise, noUnderline: d.NoUnderline,
				})
				l.v.spanDecos[si] = int32(len(l.v.decos))
			}
		}
	}
	atoms := l.v.atoms[:0]
	monoSize := l.style.codeSize(t.size)
	cell, _ := l.canvas.MonoCellSize(monoSize, l.style.MonoFace)
	// A blank is as wide as one of the regular face whatever its span's weight, so that
	// emphasis does not move the words around it. An italic span's blank is the italic face's.
	space := l.canvas.TextWidthStyle(" ", gfx.TextStyle{Size: t.size, Weight: gfx.WeightRegular, Face: l.style.Face})
	italicSpace := l.canvas.TextWidthStyle(" ", gfx.TextStyle{Size: t.size, Weight: gfx.WeightRegular, Italic: true, Face: l.style.Face})
	var pending float32
	for si, sp := range spans {
		var deco int32
		if l.style.DecorateSpan != nil {
			deco = l.v.spanDecos[si]
		}
		var decoPad, lead float32
		if deco != 0 {
			decoPad, lead = l.v.decos[deco-1].padX, l.v.decos[deco-1].lead
		}
		if sp.Text == markdown.Newline {
			atoms = append(atoms, mdAtom{span: int32(si), brk: true})
			pending = 0
			continue
		}
		if sp.Image != "" && l.style.Image != nil {
			if bitmap, ok := l.style.Image(sp.Image); ok && bitmap.Width > 0 && bitmap.Height > 0 {
				w, h := float32(bitmap.Width), float32(bitmap.Height)
				if column := l.column; column > 0 && w > column {
					w, h = column, h*column/w
				}
				if pending > 0 && len(atoms) > 0 && !atoms[len(atoms)-1].brk {
					atoms[len(atoms)-1].space = pending
				}
				pending = 0
				atom := mdAtom{span: int32(si), image: true, w: w, h: h, bitmap: bitmap}
				if l.style.ImageDescent != nil {
					atom.descent, atom.onBaseline = l.style.ImageDescent(sp.Image)
					atom.descent *= w / float32(bitmap.Width)
				}
				atoms = append(atoms, atom)
				l.v.atomImages = true
				continue
			}
		}
		mono := sp.Style&markdown.Mono != 0
		italic := sp.Style&markdown.Italic != 0
		size, weight := t.size, spanWeight(t.weight, sp.Style)
		if mono {
			size = monoSize
		}
		monoCell := cell
		if deco != 0 && l.v.decos[deco-1].size > 0 {
			size = l.v.decos[deco-1].size
			if mono {
				monoCell, _ = l.canvas.MonoCellSize(size, l.style.MonoFace)
			}
		}
		text := sp.Text
		for i := 0; i < len(text); {
			r, n := utf8.DecodeRuneInString(text[i:])
			if r == ' ' || r == '\t' {
				if mono {
					pending += monoCell
				} else if italic {
					pending = italicSpace
				} else {
					pending = space
				}
				i += n
				continue
			}
			j := i + n
			switch {
			case mono:
				for j < len(text) && text[j] != ' ' && text[j] != '\t' {
					j++
				}
			case isBreakRune(r):
				for j < len(text) {
					next, w := utf8.DecodeRuneInString(text[j:])
					if !closesLine(next) {
						break
					}
					j += w
				}
			default:
				for j < len(text) {
					next, w := utf8.DecodeRuneInString(text[j:])
					if next == ' ' || next == '\t' || isBreakRune(next) {
						break
					}
					j += w
				}
			}
			glue := pending == 0 && len(atoms) > 0 && !atoms[len(atoms)-1].brk && closesLine(r)
			if pending > 0 && len(atoms) > 0 && !atoms[len(atoms)-1].brk {
				atoms[len(atoms)-1].space = pending
			}
			pending = 0
			var w, trim float32
			if mono {
				pad := l.style.inlineCodePadX()
				if deco != 0 {
					pad = decoPad
				}
				w = float32(monoCells(text[i:j]))*monoCell + 2*pad
			} else {
				w = l.canvas.TextWidthStyle(text[i:j], gfx.TextStyle{Size: size, Weight: weight, Italic: italic, Face: l.style.Face})
				if deco != 0 {
					w += 2 * decoPad
				}
				trim = edgeTrim(text[i:j], size)
			}
			atoms = append(atoms, mdAtom{span: int32(si), lo: int32(i), hi: int32(j), w: w + lead, lead: lead, glue: glue, deco: deco, trim: trim})
			lead = 0
			i = j
		}
	}
	l.v.atoms = atoms
}

// mdLine is the line being filled by inline.
type mdLine struct {
	l      *mdLayout
	spans  []markdown.Span
	t      mdFont
	align  markdown.Align
	x0     float32 // where lines start
	width  float32
	y      float32 // top of the current line
	x      float32 // cursor, relative to x0
	w      float32 // end of the last atom, relative to x0
	has    bool
	piece  int // the open piece, or -1
	lo     int32
	span   int32
	lead   float32 // the room in front of the open piece
	pieceP int     // first piece, box, link and image of the line, for alignment
	pieceB int
	pieceL int
	pieceI int
	// tall is the height of the tallest image on the line.
	tall float32
	// above and below are how far the images that stand on the baseline reach
	// over the top of the line's text and under its bottom, and baseline is
	// where the text's is, from the top of the line.
	above, below, baseline float32
	// grew reports that the open piece took a second atom, so its width is a
	// running sum that closePiece must settle.
	grew bool
	// trim is how much wider the open piece may be than its running width,
	// from the punctuation it took since it was last measured. Without it the
	// shortfall of a line full of punctuation outgrows the band around the edge
	// in which the piece is measured, and the line runs past the column.
	trim float32
	// measured* remembers candidateWidth's complete-piece measurement so that
	// place can commit the same fragment without measuring it again.
	measuredSpan int32
	measuredLo   int32
	measuredHi   int32
	measuredEnd  float32
}

// inline lays spans out as wrapped lines from y and returns where the text ends.
func (l *mdLayout) inline(spans []markdown.Span, x, width, y float32, t mdFont, align markdown.Align) float32 {
	if len(spans) == 0 {
		return y
	}
	l.column = width
	l.atomize(spans, t)
	l.column = 0
	m := mdLine{l: l, spans: spans, t: t, align: align, x0: x, width: width, y: y, piece: -1}
	if l.style.ImageDescent != nil {
		m.baseline = l.canvas.LabelBaseline(gfx.Rect{Height: t.line}, gfx.TextStyle{Size: t.size, Face: l.style.Face})
	}
	m.reset()
	for _, a := range l.v.atoms {
		if l.lines >= markdownMaxLines {
			break
		}
		if a.brk {
			m.endLine()
			if l.lastBlock {
				// The line this newline ended is whole: what a later layout of
				// a longer text resumes from.
				l.markInline(int(a.span)+l.spanOffset+1, m.y)
			}
			continue
		}
		// Most atoms sit well inside the line. They fit without consulting the
		// shaped width, which is what keeps filling a line from costing one
		// shaping per atom.
		if !a.glue && a.w <= m.width && m.x+a.w+m.trim+a.trim <= m.width-2*m.t.size {
			m.place(a)
			continue
		}
		a, place := m.fit(a)
		if place {
			m.place(a)
		}
	}
	m.endLine()
	return m.y
}

// fit decides which atoms stay on the current line. An ordinary token that
// does not fit moves whole to the next line. A token wider than an empty line
// is split first; if even one decorated character does not fit, it is placed
// as the unavoidable minimum so the loop always makes progress.
func (m *mdLine) fit(a mdAtom) (mdAtom, bool) {
	if a.brk {
		return a, false
	}
	if a.glue && m.has && m.candidateWidth(a) > m.width {
		// Closing punctuation may not start a line. Move the preceding piece
		// with it when the pair fits; otherwise move the shortest suffix that
		// can carry it. When neither works, nothing on this line can hold the
		// punctuation, so it starts the next one: painting it past the column,
		// where the clip cuts it in silence, is worse.
		if !m.rewindForGlue(a) && !m.splitForGlue(a) {
			m.endLine()
		}
	}
	if m.has && m.candidateWidth(a) > m.width {
		m.endLine()
	}
	if a.w <= m.width {
		return a, true
	}
	if !a.glue && m.exactWidth(a) > m.width {
		return m.split(a), true
	}
	if m.exactWidth(a) > m.width {
		// Punctuation wider than a line cannot use the ordinary split path,
		// but it still has to consume one character or fit would loop.
		return m.split(a), true
	}
	return a, true
}

func (m *mdLine) reset() {
	v := m.l.v
	m.x, m.w, m.has, m.piece = 0, 0, false, -1
	m.pieceP, m.pieceB, m.pieceL, m.pieceI = len(v.pieces), len(v.boxes), len(v.links), len(v.images)
	m.tall, m.above, m.below = 0, 0, 0
	m.measuredSpan, m.measuredLo, m.measuredHi, m.measuredEnd = -1, 0, 0, 0
	m.grew, m.trim = false, 0
}

// decoSize is the text size decoration deco gives its span, or 0.
func (m *mdLine) decoSize(deco int32) float32 {
	if deco == 0 {
		return 0
	}
	return max(m.l.v.decos[deco-1].size, 0)
}

func (m *mdLine) spanWidth(sp markdown.Span, deco int32, text string) float32 {
	size, weight := m.t.size, spanWeight(m.t.weight, sp.Style)
	sized := m.decoSize(deco)
	if sized > 0 {
		size = sized
	}
	if sp.Style&markdown.Mono == 0 {
		return m.l.canvas.TextWidthStyle(text, gfx.TextStyle{Size: size, Weight: weight, Italic: sp.Style&markdown.Italic != 0, Face: m.l.style.Face})
	}
	if sized <= 0 {
		size = m.l.style.codeSize(size)
	}
	cell, _ := m.l.canvas.MonoCellSize(size, m.l.style.MonoFace)
	if cell <= 0 {
		cell = size * 0.6
	}
	return float32(monoCells(text)) * cell
}

func (m *mdLine) raise(deco int32) float32 {
	if deco == 0 {
		return 0
	}
	return m.l.v.decos[deco-1].raise
}

func (m *mdLine) spanPad(sp markdown.Span, deco int32) float32 {
	if deco != 0 {
		return m.l.v.decos[deco-1].padX
	}
	if sp.Style&markdown.Mono != 0 {
		return m.l.style.inlineCodePadX()
	}
	return 0
}

func (m *mdLine) spanDeco(si int) int32 {
	if si >= 0 && si < len(m.l.v.spanDecos) {
		return m.l.v.spanDecos[si]
	}
	return 0
}

func (m *mdLine) exactWidth(a mdAtom) float32 {
	if a.image {
		return a.w
	}
	if a.hi <= a.lo {
		return 0
	}
	sp := m.spans[a.span]
	return m.spanWidth(sp, a.deco, sp.Text[a.lo:a.hi]) + 2*m.spanPad(sp, a.deco) + a.lead
}

// candidateWidth is where atom a would end if it continued the current line.
// A piece is remeasured as the complete string it will paint, so shaped text
// cannot change the right edge after the line has been committed. Shaping the
// growing piece once per atom would make a line quadratic in its length, so
// only an atom that may cross the edge is measured that way: further inside the
// line the running width cannot decide the break.
func (m *mdLine) candidateWidth(a mdAtom) float32 {
	sp := m.spans[a.span]
	if m.piece >= 0 && m.span == a.span {
		p := &m.l.v.pieces[m.piece]
		// Either side of the edge is decided as well by the running width; only
		// the band around it needs the shaped one.
		if approx := m.x + a.w; approx+m.trim+a.trim <= m.width-2*m.t.size || approx >= m.width+2*m.t.size {
			m.measuredSpan = -1
			return approx
		}
		end := p.x - m.x0 + m.spanWidth(sp, a.deco, sp.Text[m.lo:a.hi]) + 2*p.padX
		m.measuredSpan, m.measuredLo, m.measuredHi, m.measuredEnd = a.span, m.lo, a.hi, end
		return end
	}
	// The open piece ends here, so its width can be settled now: the atom starts
	// where the piece is painted to end.
	m.settlePiece()
	m.measuredSpan = -1
	return m.x + a.w
}

// joinedWidth measures prefix and atom a as they will be painted. Text from one
// span shares a piece, so its complete string must be shaped together.
func (m *mdLine) joinedWidth(a mdAtom, prefix string) float32 {
	if m.piece >= 0 && m.span == a.span {
		sp := m.spans[a.span]
		p := &m.l.v.pieces[m.piece]
		// prefix is a suffix ending at a.lo, so measure the original text in place.
		start := a.lo - int32(len(prefix))
		return m.spanWidth(sp, a.deco, sp.Text[start:a.hi]) + 2*p.padX
	}
	prefixSpan := m.spans[m.span]
	prefixDeco := m.spanDeco(int(m.span))
	return m.spanWidth(prefixSpan, prefixDeco, prefix) + 2*m.spanPad(prefixSpan, prefixDeco) + m.exactWidth(a)
}

// rewindForGlue moves the open piece and the punctuation after it to a new
// line when their combined width fits. The piece has not been closed, so it
// has no background or link yet to remove.
func (m *mdLine) rewindForGlue(a mdAtom) bool {
	if m.piece < 0 {
		return false
	}
	m.settlePiece()
	v := m.l.v
	prev := v.pieces[m.piece]
	start, lead := prev.x-m.x0-m.lead, m.lead
	if start <= 0 || m.joinedWidth(a, prev.text)+lead > m.width {
		return false
	}
	span, lo := m.span, m.lo
	v.pieces = v.pieces[:m.piece]
	m.piece = -1
	m.x, m.w = start, start
	m.measuredSpan = -1
	m.endLine()
	prev.x, prev.y = m.x0+lead, m.y-m.raise(prev.deco)
	v.pieces = append(v.pieces, prev)
	m.piece, m.span, m.lo, m.lead = len(v.pieces)-1, span, lo, lead
	m.x = lead + prev.w
	m.w = m.x
	m.has, m.trim = true, edgeTrim(prev.text, prev.size)
	return true
}

// splitForGlue is the fallback when the open piece is too long to move whole.
// It leaves the longest fitting prefix on the current line and moves the
// shortest suffix that can carry the punctuation to the next one. The piece
// is still open, so there is no background or link to duplicate.
func (m *mdLine) splitForGlue(a mdAtom) bool {
	if m.piece < 0 {
		return false
	}
	m.settlePiece()
	v := m.l.v
	prev := v.pieces[m.piece]
	sp := m.spans[m.span]
	if len(prev.text) == 0 {
		return false
	}
	cut := len(prev.text)
	for cut > 0 {
		_, size := utf8.DecodeLastRuneInString(prev.text[:cut])
		cut -= size
		if cut == 0 {
			break
		}
		suffix := prev.text[cut:]
		if m.joinedWidth(a, suffix) <= m.width {
			prefix := prev.text[:cut]
			p := &v.pieces[m.piece]
			p.text = prefix
			p.plainHi = p.plainLo + int32(len(prefix))
			p.w = m.spanWidth(sp, p.deco, prefix) + 2*p.padX
			m.x = p.x - m.x0 + p.w
			m.w = m.x
			m.closePiece()
			m.endLine()

			next := prev
			next.text = suffix
			next.plainLo = prev.plainLo + int32(len(prefix))
			next.plainHi = prev.plainHi
			next.x, next.y = m.x0, m.y-m.raise(next.deco)
			next.w = m.spanWidth(sp, next.deco, suffix) + 2*next.padX
			v.pieces = append(v.pieces, next)
			m.piece, m.lo, m.lead = len(v.pieces)-1, m.lo+int32(cut), 0
			m.x, m.w, m.has = next.w, next.w, true
			m.trim = edgeTrim(suffix, next.size)
			return true
		}
	}
	return false
}

// split places the leading chunks of an atom wider than a whole line, each on a
// line of its own, and returns the rest.
func (m *mdLine) split(a mdAtom) mdAtom {
	sp := m.spans[a.span]
	pad := m.spanPad(sp, a.deco)
	m.endLine()
	for m.exactWidth(a) > m.width {
		text := sp.Text[a.lo:a.hi]
		// The longest prefix that fits, by bisection on rune boundaries.
		lo, hi := 0, len(text)
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			for mid > lo && !utf8.RuneStart(text[mid]) {
				mid--
			}
			if mid <= lo {
				break
			}
			if m.spanWidth(sp, a.deco, text[:mid])+2*pad+a.lead <= m.width {
				lo = mid
			} else {
				hi = mid
			}
		}
		if lo == 0 {
			// No whole character fits. Consume one anyway so an extremely
			// narrow column makes progress; clipping is preferable to a loop.
			_, lo = utf8.DecodeRuneInString(text)
		}
		chunk := a
		chunk.hi = a.lo + int32(lo)
		chunk.w, chunk.space = m.spanWidth(sp, a.deco, text[:lo])+2*pad+a.lead, 0
		m.place(chunk)
		m.endLine()
		a.lo += int32(lo)
		a.lead = 0
		a.w = m.spanWidth(sp, a.deco, sp.Text[a.lo:a.hi]) + 2*pad
	}
	return a
}

// place puts an atom at the cursor, continuing the open piece when it is more
// of the same span.
func (m *mdLine) place(a mdAtom) {
	l := m.l
	v := l.v
	sp := m.spans[a.span]
	mono := sp.Style&markdown.Mono != 0
	if a.image {
		m.closePiece()
		x, y := m.x0+m.x, m.y
		if a.onBaseline {
			y += m.baseline + a.descent - a.h
			m.above = max(m.above, m.y-y)
			m.below = max(m.below, y+a.h-m.y-m.t.line)
		}
		image := mdImage{bitmap: a.bitmap, x: x, y: y, w: a.w, h: a.h, onBaseline: a.onBaseline}
		if sp.Link != "" {
			v.links = append(v.links, mdLink{x: x, y: y, w: a.w, h: a.h, underline: a.h - 1, text: sp.Text, dest: sp.Link})
			image.link = int32(len(v.links))
		}
		v.images = append(v.images, image)
		m.x += a.w
		m.w = m.x
		m.x += a.space
		m.has = true
		if !a.onBaseline {
			m.tall = max(m.tall, a.h)
		}
		return
	}
	if a.hi <= a.lo {
		return
	}
	base := v.spanBase[a.span]
	if m.piece >= 0 && m.span == a.span {
		p := &v.pieces[m.piece]
		p.text = sp.Text[m.lo:a.hi]
		p.plainHi = base + int32(a.hi)
		if m.measuredSpan == a.span && m.measuredLo == m.lo && m.measuredHi == a.hi {
			p.w = m.measuredEnd - (p.x - m.x0)
			m.grew, m.trim = false, a.trim
		} else {
			// Growing the open piece costs no shaping: the cursor already holds
			// what the piece covers, so its width is that plus the atom. Only
			// shaping that is not a sum of its atoms can move the result, and
			// settlePiece corrects that once, when the piece stops growing.
			p.w = m.x - (p.x - m.x0) + a.w
			m.grew = true
			m.trim += a.trim
		}
		m.x = p.x - m.x0 + p.w
		m.w = m.x
		m.x += a.space
		m.has = true
		return
	}
	m.closePiece()
	size, weight, color := m.t.size, spanWeight(m.t.weight, sp.Style), m.t.color
	height := m.t.line
	var cell, padX float32
	if a.deco != 0 {
		padX = l.v.decos[a.deco-1].padX
	}
	sized := m.decoSize(a.deco)
	if sized > 0 {
		size = sized
	}
	if mono {
		color |= mdColInlineCode
		if sized <= 0 {
			size = l.style.codeSize(size)
		}
		if a.deco == 0 {
			padX = l.style.inlineCodePadX()
		}
		if l.style.CodeSize > 0 {
			height = max(height, size*1.5)
			m.tall = max(m.tall, height-4)
		}
		cell, _ = l.canvas.MonoCellSize(size, l.style.MonoFace)
		if cell <= 0 {
			cell = size * 0.6
		}
	}
	if sp.Style&markdown.Bold != 0 {
		color |= mdColStrong
	}
	if sp.Link != "" {
		color = mdColLink
	}
	v.pieces = append(v.pieces, mdPiece{
		plainLo: base + int32(a.lo), plainHi: base + int32(a.hi), cell: cell, padX: padX,
		text: sp.Text[a.lo:a.hi], x: m.x0 + m.x + a.lead, y: m.y - m.raise(a.deco), w: a.w - a.lead, h: height,
		size: size, weight: weight, color: color, mono: mono, italic: sp.Style&markdown.Italic != 0, strike: sp.Style&markdown.Strike != 0, link: -1, deco: a.deco,
	})
	m.piece, m.span, m.lo, m.lead = len(v.pieces)-1, a.span, a.lo, a.lead
	m.measuredSpan, m.grew, m.trim = -1, false, a.trim
	p := &v.pieces[m.piece]
	m.x = p.x - m.x0 + p.w
	m.w = m.x
	m.x += a.space
	m.has = true
}

// settlePiece makes the open piece's width exact, which place leaves running
// while the piece grows. Only the open piece is last on its line, so the
// correction moves nothing that is already placed.
func (m *mdLine) settlePiece() {
	if m.piece < 0 || !m.grew {
		return
	}
	v := m.l.v
	p := &v.pieces[m.piece]
	sp := m.spans[m.span]
	exact := m.spanWidth(sp, p.deco, p.text) + 2*p.padX
	m.grew = false
	if delta := exact - p.w; delta != 0 {
		p.w = exact
		m.x += delta
		m.w += delta
	}
}

// closePiece finishes the open piece: the box behind inline code, the region of a link.
func (m *mdLine) closePiece() {
	if m.piece < 0 {
		return
	}
	m.settlePiece()
	v := m.l.v
	p := &v.pieces[m.piece]
	sp := m.spans[m.span]
	if p.mono {
		if p.runLo == p.runHi && p.text != "" {
			p.runLo = int32(len(v.runs))
			v.appendCodeRuns(p.text, 0, len(p.text), nil)
			p.runHi = int32(len(v.runs))
		}
	}
	if p.deco != 0 {
		deco := v.decos[p.deco-1]
		h := p.h + 2*deco.padY
		if deco.size > 0 {
			h = deco.size*1.5 + 2*deco.padY
		}
		v.boxes = append(v.boxes, mdBox{kind: mdBoxSpanDeco, x: p.x, y: p.y + (p.h-h)/2, w: p.w, h: h, deco: p.deco})
	} else if p.mono {
		h := p.size + 2*m.l.style.inlineCodePadY(p.size)
		v.boxes = append(v.boxes, mdBox{kind: mdBoxInlineCode, x: p.x, y: p.y + (p.h-h)/2, w: p.w, h: h})
	}
	if sp.Link != "" {
		noUnderline := p.deco != 0 && v.decos[p.deco-1].noUnderline
		v.links = append(v.links, mdLink{
			x: p.x + p.padX, y: p.y, w: p.w - 2*p.padX, h: p.h,
			underline: p.h/2 + p.size*0.6, noUnderline: noUnderline, text: p.text, dest: sp.Link,
		})
		p.link = int32(len(v.links) - 1)
	}
	m.piece = -1
}

// endLine finishes the current line and starts the next one below it.
func (m *mdLine) endLine() {
	if !m.has {
		return
	}
	m.closePiece()
	v := m.l.v
	align := m.align
	if m.l.style.ImageAlign != markdown.AlignLeft && m.pieceP == len(v.pieces) && m.pieceI < len(v.images) {
		align = m.l.style.ImageAlign
	}
	if align != markdown.AlignLeft {
		shift := m.width - m.w
		if align == markdown.AlignCenter {
			shift /= 2
		}
		if shift > 0 {
			for i := m.pieceP; i < len(v.pieces); i++ {
				v.pieces[i].x += shift
			}
			for i := m.pieceB; i < len(v.boxes); i++ {
				v.boxes[i].x += shift
			}
			for i := m.pieceL; i < len(v.links); i++ {
				v.links[i].x += shift
			}
			for i := m.pieceI; i < len(v.images); i++ {
				v.images[i].x += shift
			}
		}
	}
	// A line with an image is as tall as the tallest image, with the text along its
	// top and a little air below the pixels so that stacked images do not touch.
	lineTop := m.y
	if m.above > 0 {
		// An image reaches over the text, which moves down to make room.
		if marker := m.l.markerPiece; marker >= 0 && len(v.rowSpans) == int(m.l.rowLo) {
			v.pieces[marker].y += m.above // the list marker of this first line
		}
		for i := m.pieceP; i < len(v.pieces); i++ {
			v.pieces[i].y += m.above
		}
		for i := m.pieceB; i < len(v.boxes); i++ {
			v.boxes[i].y += m.above
		}
		for i := m.pieceL; i < len(v.links); i++ {
			v.links[i].y += m.above
		}
		for i := m.pieceI; i < len(v.images); i++ {
			image := &v.images[i]
			if image.onBaseline {
				image.y += m.above
			}
			if image.link != 0 {
				v.links[image.link-1].y = image.y
			}
		}
	}
	m.y += max(m.above+m.t.line+m.below, m.tall+4)
	for _, box := range v.boxes[m.pieceB:] {
		v.rowOverhang.include(lineTop, m.y, box.y, box.h)
	}
	if m.l.style.DecorateSpan != nil || m.l.style.CodeSize > 0 {
		for _, piece := range v.pieces[m.pieceP:] {
			v.rowOverhang.include(lineTop, m.y, piece.y, piece.h)
		}
	}
	v.rowSpans = append(v.rowSpans, mdRowSpan{
		y: lineTop, bottom: m.y,
		pieceLo: int32(m.pieceP), pieceHi: int32(len(v.pieces)),
		boxLo: int32(m.pieceB), boxHi: int32(len(v.boxes)),
		linkLo: int32(m.pieceL), linkHi: int32(len(v.links)),
		imageLo: int32(m.pieceI), imageHi: int32(len(v.images)),
	})
	m.l.lines++
	m.reset()
}

// Paint draws the laid-out document, querying the spatial index so only
// visible blocks, quote bars, table rows, and cell visual rows are visited.
func (v *MarkdownView) Paint(canvas *gfx.Canvas, p MarkdownPaint) {
	v.paintX, v.paintY, v.painted = p.X, p.Y, true
	look := p.Look
	clipped := p.Clip.Height > 0
	clipTop := p.Clip.Y - p.Y
	clipBottom := p.Clip.Y + p.Clip.Height - p.Y
	visible := func(y, h float32) bool {
		return !clipped || (y+h >= p.Clip.Y && y <= p.Clip.Y+p.Clip.Height)
	}
	if clipped {
		canvas.Clip(gfx.Rect{
			X: p.Clip.X, Y: p.Clip.Y, Width: p.Clip.Width, Height: p.Clip.Height,
		})
		defer canvas.Unclip()
	}
	// A decoration can paint outside its row without changing the layout. Widen
	// the indexed search, then test each primitive against the original clip.
	rowClipTop := clipTop - v.rowOverhang.below
	rowClipBottom := clipBottom + v.rowOverhang.above
	firstBlk, lastBlk := v.visibleBlockRange(clipped, rowClipTop, rowClipBottom)

	paintBox := func(box mdBox) {
		rect := gfx.Rect{X: p.X + box.x, Y: p.Y + box.y, Width: box.w, Height: box.h}
		if !visible(rect.Y, rect.Height) {
			return
		}
		switch box.kind {
		case mdBoxCode:
			canvas.RoundedBorder(rect, look.Radius, 1, look.Line, look.CodeFill)
		case mdBoxInlineCode:
			radius := look.InlineCodeRadius
			if radius <= 0 {
				radius = 4
			}
			if look.InlineCodeBorder > 0 {
				canvas.RoundedBorder(rect, radius, look.InlineCodeBorder, look.Line, look.InlineCodeFill)
			} else {
				canvas.Rounded(rect, radius, look.InlineCodeFill)
			}
		case mdBoxSpanDeco:
			if box.deco <= 0 || int(box.deco) > len(v.decos) {
				return
			}
			deco := v.decos[box.deco-1]
			if deco.borderWidth > 0 {
				canvas.RoundedBorder(rect, deco.radius, deco.borderWidth, deco.border, deco.fill)
			} else if deco.fill.Alpha > 0 {
				canvas.Rounded(rect, deco.radius, deco.fill)
			}
		case mdBoxBar:
			canvas.Rounded(rect, 1.5, look.Line)
		case mdBoxLine:
			canvas.Fill(rect, look.Line)
		case mdBoxHead:
			canvas.Rounded(rect, 4, look.InlineCodeFill)
		}
	}

	// Pass 1: quote bars, block/table backgrounds, and inline-code pills.
	for level := 0; level < markdownMaxQuote; level++ {
		for _, bi := range v.visibleQuoteBars(level, clipped, clipTop, clipBottom) {
			paintBox(v.boxes[bi])
		}
	}
	for bi := firstBlk; bi < lastBlk; bi++ {
		blk := &v.blockSpans[bi]
		if blk.blockBox >= 0 {
			paintBox(v.boxes[blk.blockBox])
		}
		if blk.kind == markdown.Table {
			tRows := v.tableRows[blk.tableRowLo:blk.tableRowHi]
			rLo, rHi := visibleTableRowRange(tRows, clipped, clipTop, clipBottom)
			for ri := rLo; ri < rHi; ri++ {
				tr := &tRows[ri]
				for k := tr.boxLo; k < tr.boxHi; k++ {
					paintBox(v.boxes[k])
				}
			}
		}
	}
	v.visitVisibleRows(firstBlk, lastBlk, clipped, rowClipTop, rowClipBottom, func(row *mdRowSpan) {
		for k := row.boxLo; k < row.boxHi; k++ {
			paintBox(v.boxes[k])
		}
	})

	// Pass 2: images.
	v.visitVisibleRows(firstBlk, lastBlk, clipped, rowClipTop, rowClipBottom, func(row *mdRowSpan) {
		for k := row.imageLo; k < row.imageHi; k++ {
			image := &v.images[k]
			rect := gfx.Rect{X: p.X + image.x, Y: p.Y + image.y, Width: image.w, Height: image.h}
			if visible(rect.Y, rect.Height) {
				canvas.DrawBitmap(image.bitmap, rect)
			}
		}
	})

	// Pass 3: selection highlights.
	start, end := p.Selection.Range(v.plain)
	if start < end && look.Selection.Alpha > 0 {
		v.visitVisibleRows(firstBlk, lastBlk, clipped, rowClipTop, rowClipBottom, func(row *mdRowSpan) {
			for index := row.pieceLo; index < row.pieceHi; index++ {
				piece := &v.pieces[index]
				if piece.plainLo < 0 {
					continue
				}
				lo, hi := max(int(piece.plainLo), start), min(int(piece.plainHi), end)
				if lo >= hi || !visible(p.Y+piece.y, piece.h) {
					continue
				}
				if piece.mono {
					from, to := lo-int(piece.plainLo), hi-int(piece.plainLo)
					if piece.spread {
						from, to = v.codeDisplayRange(piece, from, to)
					}
					if to > from {
						cell := piece.cell
						if cell <= 0 {
							cell = 1
						}
						x := p.X + piece.x + piece.padX + float32(monoCells(piece.text[:from]))*cell
						width := float32(monoCells(piece.text[from:to])) * cell
						canvas.Fill(gfx.Rect{X: x, Y: p.Y + piece.y, Width: width, Height: piece.h}, look.Selection)
					}
					continue
				}
				v.selScratch = canvas.TextSelectionStyle(v.selScratch[:0], piece.text, gfx.TextStyle{Size: piece.size, Weight: piece.weight, Italic: piece.italic, Face: v.bodyFace},
					lo-int(piece.plainLo), hi-int(piece.plainLo))
				for _, span := range v.selScratch {
					canvas.Fill(gfx.Rect{X: p.X + piece.x + span.X, Y: p.Y + piece.y, Width: span.Width, Height: piece.h}, look.Selection)
				}
			}
		})
	}

	// Pass 4: text pieces (and list markers).
	paintPiece := func(piece *mdPiece) {
		rect := gfx.Rect{
			X: p.X + piece.x + piece.padX, Y: p.Y + piece.y,
			Width: piece.w - 2*piece.padX, Height: piece.h,
		}
		if !visible(rect.Y, rect.Height) {
			return
		}
		color := look.Text
		switch {
		case piece.color == mdColLink:
			color = look.Link
		case piece.color&mdColInlineCode != 0 && look.InlineCodeText.Alpha > 0:
			color = look.InlineCodeText
		case piece.color&mdColStrong != 0 && look.Strong.Alpha > 0:
			color = look.Strong
		case piece.color&mdColHeading != 0 && look.Heading.Alpha > 0:
			color = look.Heading
		case piece.color&mdColMuted != 0:
			color = look.Muted
		}
		if piece.deco > 0 && int(piece.deco) <= len(v.decos) {
			if c := v.decos[piece.deco-1].color; c.Alpha > 0 {
				color = c
			}
		}
		if piece.runHi > piece.runLo {
			v.scratch = v.scratch[:0]
			column := int32(0)
			for _, run := range v.runs[piece.runLo:piece.runHi] {
				stretch := color
				if run.class > 0 && int(run.class) < len(look.Code) && look.Code[run.class].Alpha > 0 {
					stretch = look.Code[run.class]
				}
				v.scratch = append(v.scratch, gfx.TextRun{
					Column: column, Bytes: run.bytes, Cells: run.cells, Color: stretch, Weight: piece.weight,
				})
				column += run.cells
			}
			canvas.LabelRuns(piece.text, rect, gfx.TextStyle{
				Size: piece.size, Weight: piece.weight, Color: color, Mono: true, MonoFace: v.face,
			}, piece.cell, v.scratch)
		} else {
			canvas.Label(piece.text, rect, gfx.TextStyle{Size: piece.size, Weight: piece.weight, Italic: piece.italic, Color: color, Mono: piece.mono, MonoFace: v.face, Face: v.bodyFace})
		}
		if piece.strike {
			canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + rect.Height/2, Width: rect.Width, Height: 1}, color)
		}
	}
	for bi := firstBlk; bi < lastBlk; bi++ {
		if mp := v.blockSpans[bi].markerPiece; mp >= 0 {
			paintPiece(&v.pieces[mp])
		}
		if sp := v.blockSpans[bi].suffixPiece; sp >= 0 {
			paintPiece(&v.pieces[sp])
		}
	}
	v.visitVisibleRows(firstBlk, lastBlk, clipped, rowClipTop, rowClipBottom, func(row *mdRowSpan) {
		for index := row.pieceLo; index < row.pieceHi; index++ {
			paintPiece(&v.pieces[index])
		}
	})

	// Pass 5: clickable link hits & hover underlines.
	if !p.Links.IsZero() {
		v.visitVisibleRows(firstBlk, lastBlk, clipped, rowClipTop, rowClipBottom, func(row *mdRowSpan) {
			for index := int(row.linkLo); index < int(row.linkHi); index++ {
				link := &v.links[index]
				rect := gfx.Rect{X: p.X + link.x, Y: p.Y + link.y, Width: link.w, Height: link.h}
				if !visible(rect.Y, rect.Height) {
					continue
				}
				id := p.Links.At(p.Base + index)
				canvas.HitWithOptions(id, rect, link.text, gfx.HitOptions{Role: gfx.RoleLink})
				if !link.noUnderline && canvas.Hovered() == id {
					canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + link.underline, Width: rect.Width, Height: 1}, look.Link)
				}
			}
		})
	}
}
