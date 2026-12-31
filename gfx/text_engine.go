package gfx

import (
	"errors"
	"math"
	"unicode/utf8"

	"github.com/vivaui/viva/internal/textmetrics"
)

// TextEngine measures and hit-tests one line of text with the platform's own shaped
// line: the same line that is drawn, with the platform's font fallback, so
// a width, a caret and a click agree with the glyphs on screen.
//
// Sizes are logical font sizes and results are logical pixels from the left end of
// the line. Weight is TextStyle.Weight. Offsets are UTF-8 byte offsets into value; an
// offset inside a grapheme cluster means the start of that cluster, and one outside
// [0, len(value)] is clamped. An implementation is called on the paint goroutine only,
// must not allocate for a line it has measured before, and keeps its shaped lines
// itself (internal/textcache holds them for the backends).
type TextEngine interface {
	// Width is the advance of the whole line; 0 only for an empty line.
	Width(value string, size, weight float32) float32
	// Caret is the x of the caret at offset: the leading edge of the character at
	// offset, the trailing edge of the last one at the end, and where the display
	// puts that boundary in right-to-left text.
	Caret(value string, size, weight float32, offset int) float32
	// Selection appends the extents of [start, end) to dst, left to right: one span,
	// or several where the selection crosses a change of direction.
	Selection(dst []TextSpan, value string, size, weight float32, start, end int) []TextSpan
	// OffsetAt is the byte offset of the character boundary nearest x.
	OffsetAt(value string, size, weight, x float32) int
}

// TextHit identifies a byte boundary and its visual position in logical pixels
// from the left of the line. A mixed-direction boundary can have two positions.
type TextHit struct {
	Offset int
	X      float32
}

// TextHitEngine is an optional capability for engines that can report which
// visual position of a boundary was hit. Offset follows the TextEngine byte
// offset contract. X is the caret position nearest the click on the side hit.
type TextHitEngine interface {
	TextEngine
	HitAt(value string, size, weight, x float32) TextHit
}

// FittedMonoCaret gives the two edges at one grapheme boundary of a shaped
// monospace run. Leading belongs to the following grapheme; Trailing to the
// preceding one. Positions are logical pixels from the left edge of the run.
type FittedMonoCaret struct {
	Offset            int
	Leading, Trailing float32
}

// FittedMonoCaretEngine measures the same shaping and horizontal fit used to
// draw one complete LabelRuns run with Ligatures set. Carets are appended in
// increasing UTF-8 byte order, starting at zero and ending at len(value).
// A false result leaves dst unchanged.
type FittedMonoCaretEngine interface {
	TextEngine
	FittedMonoCarets(dst []FittedMonoCaret, value string, style TextStyle, span float32) ([]FittedMonoCaret, bool)
}

// FittedBidiMonoCarets measures a mixed or right-to-left monospace label. It
// returns false when the canvas cannot measure its fitted native shape.
func (canvas *Canvas) FittedBidiMonoCarets(dst []FittedMonoCaret, value string, style TextStyle, span float32) ([]FittedMonoCaret, bool) {
	engine, ok := canvas.engine.(FittedMonoCaretEngine)
	if !ok || canvas.measurer != nil || span <= 0 || !textmetrics.Bidirectional(value) {
		return dst, false
	}
	return engine.FittedMonoCarets(dst, value, style, span)
}

// TextRasterizer is an optional TextEngine capability that draws one shaped
// proportional line into a transparent premultiplied BGRA bitmap at scale.
// Width and height are bitmap pixels. The same platform font, fallback and
// shaping used by TextEngine measurements are used for the pixels.
type TextRasterizer interface {
	TextEngine
	RasterizeText(value string, style TextStyle, scale float32, width, height int) (Bitmap, error)
}

// ErrTextRasterizerUnavailable means the canvas' installed text engine cannot
// render proportional text into a bitmap.
var ErrTextRasterizerUnavailable = errors.New("gfx: text rasterizer unavailable")

// StyledTextEngine is a TextEngine that also shapes proportional italic text. Its methods
// are those of TextEngine with the face named: with italic false each answers exactly as
// the TextEngine method of the same name, and with it true, for the italic face of the
// same family, size and weight. A line drawn with TextStyle.Italic must be measured through
// them (Canvas.TextWidthStyle and the like), so that widths, carets, selections and hits
// agree with the glyphs. An engine that does not implement it measures italic text in the
// regular face.
type StyledTextEngine interface {
	TextEngine
	WidthStyle(value string, size, weight float32, italic bool) float32
	CaretStyle(value string, size, weight float32, italic bool, offset int) float32
	SelectionStyle(dst []TextSpan, value string, size, weight float32, italic bool, start, end int) []TextSpan
	OffsetAtStyle(value string, size, weight float32, italic bool, x float32) int
}

// FaceTextEngine shapes a proportional line in TextStyle.Face without changing
// the interface font. Every query and the renderer use that same retained line.
// Engines without this optional capability keep the interface-font behavior.
type FaceTextEngine interface {
	TextEngine
	WidthFace(value string, style TextStyle) float32
	CaretFace(value string, style TextStyle, offset int) float32
	SelectionFace(dst []TextSpan, value string, style TextStyle, start, end int) []TextSpan
	HitFace(value string, style TextStyle, x float32) TextHit
}

// MonoCellEngine is a TextEngine that measures the character cell of a fixed-pitch
// face: the platform engines implement it. Canvas.MonoCellSize asks it, so a terminal
// is laid out on the pitch and line height of the font it is drawn in, and
// Canvas.MonoBaseline so its glyphs stand on that font's own baseline; an engine
// without it, such as the reference engine, leaves the reference cell (0.6 of the size
// wide, 1.18 high) and the renderers' own baseline.
type MonoCellEngine interface {
	TextEngine
	// MonoCell is the cell of face's own font at a logical size, in logical pixels,
	// whatever the families that draw what that font lacks. A cell it cannot measure is
	// the zero value. It is called with the same arguments again only after
	// FontGeneration moved, or the canvas's memo dropped the answer.
	MonoCell(size float32, face MonoFace) MonoCellMetrics
}

// MonoCellMetrics is the character cell of a fixed-pitch face at one size: the advance
// of one character and the font's line box around its baseline, in logical pixels. The
// cell a terminal is laid out on is Line rounded to a whole pixel, and its glyphs stand
// on the font's own baseline centered in that cell, as in Ghostty (src/font/Metrics.zig).
// On Linux, Descent is extended when the underscore glyph's ink reaches below the font's
// line box, so the cell contains the terminal underscore.
type MonoCellMetrics struct {
	Advance float32 // the width of one character
	Ascent  float32 // baseline to the top of the line box
	Descent float32 // baseline to the bottom of the line box
	LineGap float32 // the space the font asks between two line boxes; zero where the engine derives Descent from the font's line height (Windows and Linux), which folds the gap into it
	// Rule and HeavyRule are the thicknesses, in logical pixels, of the strokes the
	// face draws with a light (U+2502) and a heavy (U+2503) box drawing line: the
	// weights a cell glyph drawn as geometry takes, so that it weighs what the font's
	// own glyph would weigh. They are the glyphs' ink widths, not a share of the font
	// size and not the underline thickness, which a face may draw at a different weight
	// than its box lines. Zero when the engine does not report it, or its face lacks
	// the glyph; the canvas then uses the reference thickness
	// (internal/textmetrics.MonoRule).
	Rule      float32
	HeavyRule float32
}

// Line is the height of the font's line box: its ascent, its descent and the gap it asks
// between lines.
func (metrics MonoCellMetrics) Line() float32 {
	return metrics.Ascent + metrics.Descent + metrics.LineGap
}

// CellHeight is Line rounded to the nearest whole pixel. Rounding keeps the cell as
// close to the font's design as a whole pixel gets, and keeps it the same size at any
// display scale, where rounding up would add most of a pixel to every row.
func (metrics MonoCellMetrics) CellHeight() float32 {
	return float32(math.Round(float64(metrics.Line())))
}

// CellBaseline is the row of the cell, counted from its top, on which the font's glyphs
// stand: half the line gap above the font's own baseline, with the cell's rounding
// difference split evenly above and below the line box.
func (metrics MonoCellMetrics) CellBaseline() float32 {
	line, cell := float64(metrics.Line()), float64(metrics.CellHeight())
	// Count the baseline from the bottom of the cell: half the line gap below the
	// descent, then half the space the rounded cell has beyond the line box (or half
	// what it lacks, when the cell rounded down).
	fromBottom := math.Round(float64(metrics.LineGap)/2 + float64(metrics.Descent) + (cell-line)/2)
	return float32(cell - fromBottom)
}

// FontFamilyAware is a TextEngine whose proportional family the application can
// name while it runs: the platform engines implement it, including the
// browser's document engine. The reference engine's widths know no family.
type FontFamilyAware interface {
	TextEngine
	// SetFontFamily names the family the interface's proportional text is shaped
	// in, or "" for the platform's own interface font (Segoe UI on Windows, the
	// desktop's choice through Pango's sans alias on Linux, the system font on
	// macOS). A name the system has no family for is left to the platform to
	// stand in for, as it does for any text. What was shaped with another family
	// is forgotten, so the next measure shapes again.
	SetFontFamily(family string)
	// FontGeneration counts the changes after which the same line shapes
	// differently: it moves on every SetFontFamily that changed the family,
	// when the system's own fonts changed under the engine, and, on an engine
	// that has the weight's choice (FontThickener, FontWeightAware,
	// MonoWeightAware), on every SetFontThickening, SetFontWeights or
	// SetMonoWeights that changed it, on the engine's SetFontFallbacks
	// (FontFallbackAware) when the fallback list changes, and on the engine's
	// SetTextLanguage (TextLanguageAware) when the language changes. What the canvas or a renderer remembers
	// of shaped text (a cut line, a rasterized label) is stale once it differs
	// from the generation it was made at. Wrapping around is harmless: only
	// equality is ever asked.
	FontGeneration() uint32
}

// FontFallbackAware is an optional FontFamilyAware capability: an engine whose
// proportional interface text can consult explicit fallback families (such as a
// bundled emoji font registered with FontRegistrar.RegisterFont) before the
// platform's own system fallbacks.
type FontFallbackAware interface {
	// SetFontFallbacks replaces the explicit fallback families searched after the
	// interface family (and after any per-face FontStack fallbacks) and before the
	// platform's own fallback chain. Passing no families restores the platform
	// default. What was shaped with different fallbacks is forgotten and
	// FontGeneration moves.
	SetFontFallbacks(families ...string)
}

// TextLanguageAware is an optional FontFamilyAware capability: an engine whose text
// language the application can name while it runs. The language steers the platform's
// font fallback — a Traditional Chinese label draws its Han characters in the system's
// Traditional Chinese faces rather than the system locale's Simplified ones — and the
// language-specific shaping rules. A platform that cannot choose apart from its own
// locale does not implement it.
type TextLanguageAware interface {
	// SetTextLanguage names the language the text is written in, as a BCP 47 tag
	// such as "zh-TW", "zh-CN" or "en", or "" for the platform's own language. What
	// was shaped in another language is forgotten and FontGeneration moves, as it
	// does for a family change.
	SetTextLanguage(language string)
}

// FontWeightAware is an optional FontFamilyAware capability: an engine that can also
// name which installed weights the interface's text is drawn at. A family ships as
// several weights (Thin … Black), and which of them the main text and the bold text
// use is the application's choice; a family without the engine's own weights (400 for
// regular, 700 for bold) is drawn at them through the platform's nearest match.
type FontWeightAware interface {
	// SetFontWeights names the weight the main text and the bold text are drawn at, as
	// DWRITE_FONT_WEIGHT values (300 Light, 400 Regular, 500 Medium, 600 Semibold,
	// 700 Bold …), or 0 for the platform's own. Main covers regular and medium text,
	// bold covers semibold and bold. What was shaped at another weight is forgotten,
	// and FontGeneration moves, as it does for a family change.
	SetFontWeights(main, bold int)
}

// MonoWeightAware is an optional TextEngine capability: the weights the fixed-pitch
// text — a terminal's face, drawn through a MonoFace — is drawn at, named apart from
// the interface's because a terminal's family and weights are its own choice. The
// weights also pick the face whose cell the fixed-pitch text is laid out on.
type MonoWeightAware interface {
	// SetMonoWeights names the weight the regular fixed-pitch text and the bold
	// fixed-pitch text are drawn at, as FontWeightAware does, or 0 for the platform's
	// own. What was shaped at another weight is forgotten, FontGeneration moves, and
	// the cells the canvas measured are measured again.
	SetMonoWeights(main, bold int)
}

// FontThickener is an optional TextEngine capability that draws the glyphs it
// rasterizes with a thicker stroke, as the system's own text looks, or with the
// font's own outlines. An engine without it has no such choice: the renderer
// behind it has no knob for the weight, so an application leaves the text as it
// is there.
type FontThickener interface {
	TextEngine
	// SetFontThickening draws the text with a thicker stroke when on, and with
	// the font's own outlines when off. The weight is the process's, not one
	// canvas's; asking for the weight already in use changes nothing. An engine
	// starts at the weight the platform's own text has, and this is the
	// application's choice from then on.
	SetFontThickening(on bool)
}

// SetTextEngine installs the engine every text measurement of the canvas goes
// through; nil restores the reference metrics (internal/textmetrics). A backend installs
// its platform's engine; tests and tools that want fixed widths leave it unset, or
// install ReferenceTextEngine.
func (canvas *Canvas) SetTextEngine(engine TextEngine) {
	canvas.engine = engine
	canvas.engineID = nil
	canvas.aware, _ = engine.(FontFamilyAware)
	canvas.monoCells, _ = engine.(MonoCellEngine)
	canvas.cellSizes = cellSizeMemos{}
	clear(canvas.fits)
	canvas.forgetWidths()
}

// FontGeneration is the generation of the installed engine's fonts
// (FontFamilyAware.FontGeneration), 0 for an engine that has none. A painter
// that sends text to a renderer stamps it on the text, so a renderer holding a
// picture of a label made in other fonts, or under another weight, draws it
// again.
func (canvas *Canvas) FontGeneration() uint32 {
	if canvas.aware == nil {
		return 0
	}
	return canvas.aware.FontGeneration()
}

// RasterizeText draws one proportional line with the canvas' installed platform
// text engine into a transparent premultiplied BGRA bitmap. Scale is device
// pixels per logical pixel; width and height are bitmap pixels.
func (canvas *Canvas) RasterizeText(value string, style TextStyle, scale float32, width, height int) (Bitmap, error) {
	rasterizer, ok := canvas.engine.(TextRasterizer)
	if !ok {
		return Bitmap{}, ErrTextRasterizerUnavailable
	}
	value, _ = resolvedTextDirection(value, style.Direction)
	return rasterizer.RasterizeText(value, style, scale, width, height)
}

// ReferenceTextEngine is the TextEngine over the reference metrics
// (internal/textmetrics): the same widths on every platform, whatever fonts are
// installed. It is what a canvas with no engine measures with, and the way for a
// test or a screenshot to ask for those widths explicitly.
func ReferenceTextEngine() TextEngine { return referenceEngine{} }

type referenceEngine struct{}

func (referenceEngine) Width(value string, size, weight float32) float32 {
	return textmetrics.Width(value, size, weight)
}

func (referenceEngine) Caret(value string, size, weight float32, offset int) float32 {
	return textmetrics.Caret(value, size, weight, offset)
}

func (referenceEngine) Selection(dst []TextSpan, value string, size, weight float32, start, end int) []TextSpan {
	var spans [8]textmetrics.Span
	for _, span := range textmetrics.Selection(spans[:0], value, size, weight, start, end) {
		dst = append(dst, TextSpan{X: span.X, Width: span.Width})
	}
	return dst
}

func (referenceEngine) OffsetAt(value string, size, weight, x float32) int {
	return textmetrics.OffsetAt(value, size, weight, x)
}

func (referenceEngine) HitAt(value string, size, weight, x float32) TextHit {
	return TextHit(textmetrics.HitAt(value, size, weight, x))
}

func (referenceEngine) WidthFace(value string, style TextStyle) float32 {
	if style.TabularNums {
		return textmetrics.WidthTabular(value, style.Size, style.Weight)
	}
	return textmetrics.Width(value, style.Size, style.Weight)
}

func (referenceEngine) CaretFace(value string, style TextStyle, offset int) float32 {
	if style.TabularNums {
		return textmetrics.CaretTabular(value, style.Size, style.Weight, offset)
	}
	return textmetrics.Caret(value, style.Size, style.Weight, offset)
}

func (referenceEngine) SelectionFace(dst []TextSpan, value string, style TextStyle, start, end int) []TextSpan {
	var spans [8]textmetrics.Span
	var found []textmetrics.Span
	if style.TabularNums {
		found = textmetrics.SelectionTabular(spans[:0], value, style.Size, style.Weight, start, end)
	} else {
		found = textmetrics.Selection(spans[:0], value, style.Size, style.Weight, start, end)
	}
	for _, span := range found {
		dst = append(dst, TextSpan{X: span.X, Width: span.Width})
	}
	return dst
}

func (referenceEngine) HitFace(value string, style TextStyle, x float32) TextHit {
	if style.TabularNums {
		return TextHit(textmetrics.HitAtTabular(value, style.Size, style.Weight, x))
	}
	return TextHit(textmetrics.HitAt(value, style.Size, style.Weight, x))
}

// offsetAtByPrefix is the character boundary of value whose prefix width is nearest to
// x: OffsetAt for a measurer that only knows widths. Boundaries are those of grapheme
// clusters, so a click never lands between a letter and its marks.
func offsetAtByPrefix(value string, x float32, width func(prefix string) float32) int {
	return textmetrics.NearestBoundary(value, x, func(offset int) float32 { return width(value[:offset]) })
}

// clampOffset is offset limited to [0, len(value)] and moved back to the start of the
// character it falls inside.
func clampOffset(value string, offset int) int {
	offset = max(0, min(offset, len(value)))
	for offset > 0 && offset < len(value) && !utf8.RuneStart(value[offset]) {
		offset--
	}
	return offset
}

// FontRegistrar is a TextEngine that can take a font the application carries: the platform
// engines implement it.
type FontRegistrar interface {
	TextEngine
	// RegisterFont makes the TrueType or OpenType font in data available to this process only,
	// without installing it, and returns the family it names (the first one, for a collection),
	// ready to give to MonoFamily or FontFamilyAware.SetFontFamily, and a function that takes the
	// registration away. Registering the same data again shares the registration. What was shaped
	// before is forgotten, so a family that stood in for the missing font is drawn again.
	RegisterFont(data []byte) (family string, unregister func(), err error)
}
