package windows

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/bidi"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textcache"
	"github.com/vivaui/viva/internal/textmetrics"
	"github.com/vivaui/viva/text"
)

// The text engine: a line is shaped once by DirectWrite into a retained
// IDWriteTextLayout, and its width, the caret, the selection, the character under a
// click and the glyphs Direct2D draws all come from that layout, with the system's
// font fallback, so they agree.
//
// Layouts live in a cache keyed by the line, the font size and the weight. Viva lays
// text out at its logical size and draws it at the size times the display scale, so
// one line is two entries when the scale is not 1. The tables a caret or a click is
// answered from are computed once, the first time a layout is asked for them: a hit
// is a lookup and allocates nothing.

// Method slots of IDWriteFactory2 and IDWriteTextFormat1, and of IDWriteTextLayout
// (checked against dwrite.h and dwrite_2.h).
const (
	writeFactoryGetSystemFontFallback = 26
	writeFactoryCreateFallbackBuilder = 27
	writeBuilderAddMapping            = 3
	writeBuilderAddMappings           = 4
	writeBuilderCreateFontFallback    = 5
	writeFormatSetFontFallback        = 34
	writeHitTestTextPosition          = 65
	writeHitTestTextRange             = 66
)

var writeFactory2IID = guid{0x0439fc60, 0xca44, 0x4994, [8]byte{0x8d, 0xee, 0x3a, 0x9a, 0xf7, 0xb7, 0x32, 0xec}}
var writeTextFormat1IID = guid{0x5f174b49, 0x0d8b, 0x4cfb, [8]byte{0x8b, 0xca, 0xf1, 0xcc, 0xe9, 0xd0, 0x6c, 0x67}}

// textEngineCapacity is the line limit of each cache segment (twice as many are kept).
const textEngineCapacity = 512

// hitMetrics is DWRITE_HIT_TEST_METRICS.
type hitMetrics struct {
	Position, Length uint32
	Left, Top        float32
	Width, Height    float32
	BidiLevel        uint32
	IsText, Trimmed  int32
}

// clusterMetrics is DWRITE_CLUSTER_METRICS.
type clusterMetrics struct {
	Width  float32
	Length uint16 // in UTF-16 units
	Flags  uint16
}

// shapedLine is a line DirectWrite has laid out.
type shapedLine struct {
	layout uintptr
	// left is where the glyphs start in the layout; the tables and the drawing take it off.
	left float32
	// width is the advance of the whole line, with its trailing spaces.
	width float32
	// height and ascent are those of the first (only) line of the layout.
	height, ascent float32
	length         int
	tables         *lineTables
}

// lineTables answer the caret, the selection and the click of a line without asking
// DirectWrite again. A cluster is what DirectWrite shapes as one unit (a letter and its
// marks, a ligature, an emoji sequence); an offset inside one means its start.
type lineTables struct {
	// cluster is the byte offset of the cluster each byte offset belongs to.
	cluster []int32
	// next, caret, boxLeft and boxWidth are indexed by the byte offset of a cluster's
	// start: where the next cluster starts, the x of the caret before it, and the
	// extent of its glyphs.
	next              []int32
	caret             []float32
	boxLeft, boxWidth []float32
	// bidi says the line has right-to-left text: its carets are not in logical order.
	bidi bool
}

func (line *shapedLine) close() { release(&line.layout) }

// textEngine is the gfx.TextEngine of Windows. Its methods may be called from any
// goroutine, one at a time.
type textEngine struct {
	mu                sync.Mutex
	services          textServices
	fallback          uintptr
	tabularTypography uintptr
	cache             *textcache.Cache[*shapedLine]
	italicCache       *textcache.Cache[*shapedLine]
	hit               hitMetrics
	ranges            [4]hitMetrics
	// scratch is reused while building caret tables. The Linux backend already
	// follows this pattern. Keeping the Windows path allocation-free for the
	// visible lines matters on CJK EOF editing, where the same rows are shaped
	// after every caret move.
	clusterScratch []clusterMetrics
	byteScratch    []int32
	unitScratch    []int32
	// Most visible rows are short. Keep their caret tables in the engine's
	// cache-hot storage and reserve the retained slices for longer rows.
	byteInline    [256]int32
	unitInline    [256]int32
	clusterInline [256]clusterMetrics
	fittedGrid    directRasterizer // format and fallback cache; no rendering targets
	// family is the family the interface's text is shaped in, "" for Segoe UI,
	// the interface font Windows ships. Guarded by mu; a change forgets the cache.
	family string
	// fallbacks are explicit proportional fallback families searched before the
	// system fallback. Guarded by mu.
	fallbacks   []string
	fallbackRev uint32
	// generation moves whenever a line shapes differently from before (gfx.FontFamilyAware).
	generation atomic.Uint32

	rasterMu sync.Mutex
	raster   *directRasterizer
}

var (
	sharedEngine     textEngine
	sharedEngineOnce sync.Once
	sharedEngineErr  error
)

// theTextEngine is the process's text engine, created on first use.
func theTextEngine() (*textEngine, error) {
	sharedEngineOnce.Do(func() { sharedEngineErr = sharedEngine.initialize() })
	if sharedEngineErr != nil {
		return nil, sharedEngineErr
	}
	return &sharedEngine, nil
}

var _ gfx.FontFamilyAware = (*textEngine)(nil)
var _ gfx.FontFallbackAware = (*textEngine)(nil)
var _ gfx.TextLanguageAware = (*textEngine)(nil)
var _ gfx.FontWeightAware = (*textEngine)(nil)
var _ gfx.MonoWeightAware = (*textEngine)(nil)
var _ gfx.TextRasterizer = (*textEngine)(nil)
var _ gfx.MonoCellEngine = (*textEngine)(nil)
var _ gfx.FittedMonoCaretEngine = (*textEngine)(nil)
var _ gfx.FaceTextEngine = (*textEngine)(nil)
var _ gfx.BatchWidthEngine = (*textEngine)(nil)

func (engine *textEngine) FittedMonoCarets(dst []gfx.FittedMonoCaret, value string, style gfx.TextStyle, span float32) ([]gfx.FittedMonoCaret, bool) {
	if value == "" || style.Italic || !utf8.ValidString(value) || !platform.ValidFontSize(style.Size) || !platform.ValidFontSize(span) {
		return dst, false
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	grid := &engine.fittedGrid
	grid.engine, grid.services = engine, &engine.services
	_, format, err := grid.gridFormat(monoFamily(style.MonoFace), style.Size, style.Weight, false, grid.fontFallback(style.MonoFace))
	if err != nil {
		return dst, false
	}
	shaped, err := grid.layoutGridRun(format, value, gfx.TextRun{Ligatures: true}, 0)
	if err != nil {
		return dst, false
	}
	defer release(&shaped.layout)
	if !platform.ValidFontSize(shaped.metrics.WidthTrailing) {
		return dst, false
	}
	var scratch [64]fittedCluster
	clusters := scratch[:0]
	var lead, trail, y float32
	for at := uint32(0); at < shaped.chars; {
		hit := &engine.hit
		*hit = hitMetrics{}
		if err := hresult(comCall5(shaped.layout, writeHitTestTextPosition, uintptr(at), 0, uintptr(unsafe.Pointer(&lead)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(hit)))); err != nil ||
			hit.Position != at || hit.Length == 0 || hit.Length > shaped.chars-at {
			return dst, false
		}
		end := at + hit.Length
		if err := hresult(comCall5(shaped.layout, writeHitTestTextPosition, uintptr(at), 1, uintptr(unsafe.Pointer(&trail)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(hit)))); err != nil {
			return dst, false
		}
		clusters = append(clusters, fittedCluster{end: end, leading: lead, trailing: trail})
		at = end
	}
	return appendFittedClusterCarets(dst, value, clusters, shaped.fittedOrigin(), span/shaped.metrics.WidthTrailing)
}

// RasterizeText implements gfx.TextRasterizer with the same DirectWrite/Direct2D
// path the native label renderer uses.
func (engine *textEngine) RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error) {
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width*height > 16*1024*1024 ||
		scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return gfx.Bitmap{}, fmt.Errorf("windows: invalid text bitmap size or scale")
	}

	engine.rasterMu.Lock()
	defer engine.rasterMu.Unlock()

	if engine.raster == nil {
		rasterizer, err := newDirectRasterizer()
		if err != nil {
			return gfx.Bitmap{}, err
		}
		engine.raster = rasterizer
	}
	pixels, _, err := engine.raster.rasterize(platform.TextLabel{
		Value: value, FontSize: style.Size, Weight: style.Weight, Italic: style.Italic, TabularNums: style.TabularNums, Face: style.Face,
		Color: platform.Color{
			Red: float64(style.Color.Red), Green: float64(style.Color.Green),
			Blue: float64(style.Color.Blue), Alpha: float64(style.Color.Alpha),
		},
	}, scale, width, height, false, 0)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	copyPixels := append([]byte(nil), pixels...)
	return gfx.Bitmap{Pix: copyPixels, Width: width, Height: height, Stride: width * 4}, nil
}

// SetFontFamily implements gfx.FontFamilyAware: the family the interface's text is
// shaped in, "" for Segoe UI. Everything shaped with another family is forgotten.
func (engine *textEngine) SetFontFamily(family string) {
	family = strings.TrimSpace(family)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if family == engine.family {
		return
	}
	engine.family = family
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

func validFallbackFamily(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 96 {
		return ""
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == ',' {
			return ""
		}
	}
	return name
}

// SetFontFallbacks implements gfx.FontFallbackAware: explicit fallback families
// searched after the interface family and before the system fallback chain.
func (engine *textEngine) SetFontFallbacks(families ...string) {
	clean := make([]string, 0, len(families))
	for _, raw := range families {
		name := validFallbackFamily(raw)
		if name == "" || slices.Contains(clean, name) {
			continue
		}
		clean = append(clean, name)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if slices.Equal(clean, engine.fallbacks) {
		return
	}
	engine.fallbacks = clean
	engine.fallbackRev++
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	if len(clean) == 0 {
		engine.fittedGrid.releaseInterfaceFallbacks()
	}
	engine.generation.Add(1)
}

// SetTextLanguage implements gfx.TextLanguageAware: the language the text is
// written in, as a BCP 47 tag, or "" for the user's own. The DirectWrite text format
// carries it as its locale, which chooses the font fallback for characters the
// family lacks (a Traditional Chinese label gets the Traditional Chinese faces on a
// Simplified Chinese system) and the language-specific shaping. Everything shaped
// before is forgotten.
func (engine *textEngine) SetTextLanguage(language string) {
	language = strings.TrimSpace(language)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if language == engine.services.language {
		return
	}
	engine.services.language = language
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

// SetFontWeights implements gfx.FontWeightAware: the weights the interface's text is
// drawn at, main for regular and medium text and bold for semibold and bold, or 0 for
// the engine's own. Everything shaped at another weight is forgotten.
func (engine *textEngine) SetFontWeights(main, bold int) {
	mainWeight, boldWeight := interfaceWeight(main), interfaceWeight(bold)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if mainWeight == engine.services.mainWeight && boldWeight == engine.services.boldWeight {
		return
	}
	engine.services.mainWeight, engine.services.boldWeight = mainWeight, boldWeight
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

// interfaceWeight is a weight the application chose, clamped to DirectWrite's range, or
// 0 for the engine's own weight of that band.
func interfaceWeight(weight int) uint32 {
	if weight <= 0 {
		return 0
	}
	return uint32(min(weight, 999))
}

// SetMonoWeights implements gfx.MonoWeightAware: the weights the fixed-pitch text is
// drawn at, main for its regular text and bold for its bold runs, or 0 for the engine's
// own. The cell the text is laid out on follows them, so the generation moves and the
// canvas measures its cells again.
func (engine *textEngine) SetMonoWeights(main, bold int) {
	mainWeight, boldWeight := interfaceWeight(main), interfaceWeight(bold)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if mainWeight == engine.services.monoMainWeight && boldWeight == engine.services.monoBoldWeight {
		return
	}
	engine.services.monoMainWeight, engine.services.monoBoldWeight = mainWeight, boldWeight
	engine.generation.Add(1)
}

// MonoCell implements gfx.MonoCellEngine: the cell of the face's own font, which is the
// cell a terminal is laid out on and stands on.
func (engine *textEngine) MonoCell(size float32, face gfx.MonoFace) gfx.MonoCellMetrics {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	family := monoFamily(face)
	metrics, err := engine.services.measureMonoIn(family, "M", size, 0)
	if err != nil {
		return gfx.MonoCellMetrics{}
	}
	rule, heavy := engine.services.boxStrokes(family, size, 0)
	return gfx.MonoCellMetrics{
		Advance:   metrics.Width,
		Ascent:    metrics.Ascent,
		Descent:   metrics.Descent,
		LineGap:   max(metrics.Height-metrics.Ascent-metrics.Descent, 0),
		Rule:      rule,
		HeavyRule: heavy,
	}
}

// FontGeneration implements gfx.FontFamilyAware.
func (engine *textEngine) FontGeneration() uint32 { return engine.generation.Load() }

// TextEngine is the platform's text engine, or nil when DirectWrite is not available.
func TextEngine() gfx.TextEngine {
	engine, err := theTextEngine()
	if err != nil {
		return nil
	}
	return engine
}

func (engine *textEngine) initialize() error {
	if err := engine.services.initializeWrite(); err != nil {
		return err
	}
	engine.cache = textcache.New(textEngineCapacity, (*shapedLine).close)
	// The system's font fallback, named: a line is measured with the fonts that draw it.
	// IDWriteFactory2 is Windows 8.1; before it, the layouts' default fallback applies.
	var factory2 uintptr
	if comCall2(engine.services.write, 0, uintptr(unsafe.Pointer(&writeFactory2IID)), uintptr(unsafe.Pointer(&factory2))) == 0 && factory2 != 0 {
		if hresult(comCall1(factory2, writeFactoryGetSystemFontFallback, uintptr(unsafe.Pointer(&engine.fallback)))) != nil {
			engine.fallback = 0
		}
		release(&factory2)
	}
	return nil
}

// setFontFallback makes format take the characters its font lacks from fallback, an
// IDWriteFontFallback. It does nothing without one, or before Windows 8.1, which
// has no IDWriteTextFormat1.
func setFontFallback(format, fallback uintptr) {
	if fallback == 0 {
		return
	}
	var format1 uintptr
	if comCall2(format, 0, uintptr(unsafe.Pointer(&writeTextFormat1IID)), uintptr(unsafe.Pointer(&format1))) == 0 && format1 != 0 {
		comCall1(format1, writeFormatSetFontFallback, fallback)
		release(&format1)
	}
}

// forget drops every shaped line: the installed fonts or the text settings changed.
func (engine *textEngine) forget() {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

// line is the shaped line of value, creating and caching it. The caller holds mu.
func (engine *textEngine) line(value string, size, weight float32) (*shapedLine, error) {
	return engine.lineStyle(value, size, weight, false)
}

func (engine *textEngine) lineStyle(value string, size, weight float32, italic bool) (*shapedLine, error) {
	return engine.lineFace(value, size, weight, italic, false, 0)
}

func (engine *textEngine) lineFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) (*shapedLine, error) {
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return nil, fmt.Errorf("windows: invalid font size")
	}
	cache := engine.cache
	if italic {
		if engine.italicCache == nil {
			engine.italicCache = textcache.New(textEngineCapacity, (*shapedLine).close)
		}
		cache = engine.italicCache
	}
	key := textcache.Key{Value: value, Size: size, Weight: weight, Face: textcache.PackFace(uint16(face), tabular)}
	if line, ok := cache.Get(key); ok {
		return line, nil
	}
	line, err := engine.shapeFace(value, size, weight, italic, tabular, face)
	if err != nil {
		return nil, err
	}
	cache.Put(key, line)
	return line, nil
}

func (engine *textEngine) shape(value string, size, weight float32) (*shapedLine, error) {
	return engine.shapeStyle(value, size, weight, false)
}

func (engine *textEngine) shapeStyle(value string, size, weight float32, italic bool) (*shapedLine, error) {
	return engine.shapeFace(value, size, weight, italic, false, 0)
}

func (engine *textEngine) fallbackFor(face gfx.FontFace) uintptr {
	if len(gfx.FontFallbacks(face)) > 0 || len(engine.fallbacks) > 0 {
		stack := &engine.fittedGrid
		stack.engine, stack.services = engine, &engine.services
		if selected := stack.fontFallbackWith(gfx.MonoFace(face), engine.fallbacks, engine.fallbackRev); selected != 0 {
			return selected
		}
	}
	return engine.fallback
}

func (engine *textEngine) tabularNumsTypography() (uintptr, error) {
	if engine.tabularTypography != 0 {
		return engine.tabularTypography, nil
	}
	var typography uintptr
	if err := hresult(comCall1(engine.services.write, writeFactoryCreateTypography, uintptr(unsafe.Pointer(&typography)))); err != nil {
		return 0, fmt.Errorf("windows: create tabular typography: %w", err)
	}
	// DWRITE_FONT_FEATURE{nameTag: "tnum", parameter: 1} packs into one 64-bit register.
	feature := uint64(openTypeTag("tnum")) | (uint64(1) << 32)
	if err := hresult(comCall1(typography, writeTypographyAddFontFeature, uintptr(feature))); err != nil {
		release(&typography)
		return 0, fmt.Errorf("windows: enable tabular numerals: %w", err)
	}
	engine.tabularTypography = typography
	return typography, nil
}

func (engine *textEngine) shapeFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) (*shapedLine, error) {
	return engine.shapeFaceWithFallback(value, size, weight, italic, tabular, face, engine.fallbackFor(face))
}

func (engine *textEngine) shapeFaceWithFallback(value string, size, weight float32, italic, tabular bool, face gfx.FontFace, fallback uintptr) (*shapedLine, error) {
	units := utf16.Encode([]rune(value))
	if len(units) == 0 {
		return nil, fmt.Errorf("windows: empty line")
	}
	family := gfx.FontFamilyName(face)
	if family == "" {
		family = engine.family
	}
	if family == "" {
		family = "Segoe UI"
	}
	format, err := engine.services.formatInterface(family, size, weight, italic)
	if err != nil {
		return nil, err
	}
	defer release(&format)
	setFontFallback(format, fallback)
	var layout uintptr
	if err := hresult(engine.services.createLayout(engine.services.write, &units[0], uint32(len(units)), format, 1<<20, 1<<20, &layout)); err != nil {
		return nil, fmt.Errorf("windows: lay out text: %w", err)
	}
	if tabular {
		typography, err := engine.tabularNumsTypography()
		if err != nil {
			release(&layout)
			return nil, err
		}
		all := uint64(len(units)) << 32
		if err := hresult(comCall2(layout, writeSetTypography, typography, uintptr(all))); err != nil {
			release(&layout)
			return nil, fmt.Errorf("windows: set tabular typography: %w", err)
		}
	}
	if textmetrics.RightToLeft(value) {
		// The paragraph reads right to left, so that the punctuation around a right-to-left
		// line falls on the side it belongs; trailing alignment keeps its glyphs
		// at the left of the layout, where the label's box starts.
		comCall1(layout, writeSetTextAlignment, 1)
		comCall1(layout, writeSetReadingDirection, 1)
	}
	line := &shapedLine{layout: layout, length: len(value)}
	var metrics textMetrics
	if err := hresult(comCall1(layout, writeGetMetrics, uintptr(unsafe.Pointer(&metrics)))); err != nil {
		line.close()
		return nil, err
	}
	if metrics.Lines > 1024 {
		line.close()
		return nil, fmt.Errorf("windows: text measurement exceeds line limit")
	}
	rows := make([]lineMetrics, max(1, int(metrics.Lines)))
	var count uint32
	if err := hresult(comCall3(layout, writeGetLineMetrics, uintptr(unsafe.Pointer(&rows[0])), uintptr(len(rows)), uintptr(unsafe.Pointer(&count)))); err != nil {
		line.close()
		return nil, err
	}
	first := rows[0]
	line.left, line.width = metrics.Left, metrics.WidthTrailing
	line.height, line.ascent = first.Height, first.Baseline
	return line, nil
}

// ensureTables computes the tables of line, which was shaped from value. The caller
// holds mu.
func (engine *textEngine) ensureTables(line *shapedLine, value string) error {
	if line.tables != nil {
		return nil
	}
	n := len(value)
	tables := &lineTables{
		cluster:  make([]int32, n+1),
		next:     make([]int32, n+1),
		caret:    make([]float32, n+1),
		boxLeft:  make([]float32, n+1),
		boxWidth: make([]float32, n+1),
		bidi:     bidi.NeedsBidi(value),
	}
	byteAt, unitAt := engine.caretOffsets(value)
	units := len(byteAt) - 1

	if !tables.bidi && engine.clusterTables(line, tables, byteAt) {
		line.tables = tables
		return nil
	}

	for start := 0; start < n; {
		position := uint32(unitAt[start])
		var x, y float32
		engine.hit = hitMetrics{}
		if err := hresult(comCall5(line.layout, writeHitTestTextPosition, uintptr(position), 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&engine.hit)))); err != nil {
			return fmt.Errorf("windows: hit test: %w", err)
		}
		// The cluster DirectWrite reports, as bytes; a report that does not start here is
		// not believed, and the character is a cluster of its own.
		end := nextRuneStart(value, start)
		if engine.hit.Position == position && engine.hit.Length > 0 {
			if last := int(engine.hit.Position + engine.hit.Length); last <= units && byteAt[last] > int32(start) {
				end = int(byteAt[last])
			}
		}
		for at := start; at < end; at++ {
			tables.cluster[at] = int32(start)
		}
		tables.next[start] = int32(end)
		tables.caret[start] = x - line.left
		start = end
	}
	tables.cluster[n] = int32(n)
	if n > 0 {
		// The end of the line is the trailing edge of its last cluster.
		last := int(tables.cluster[n-1])
		var x, y float32
		if err := hresult(comCall5(line.layout, writeHitTestTextPosition, uintptr(unitAt[last]), 1, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&engine.hit)))); err != nil {
			return fmt.Errorf("windows: hit test: %w", err)
		}
		tables.caret[n] = x - line.left
	}
	for start := 0; start < n; start = int(tables.next[start]) {
		next := int(tables.next[start])
		if !tables.bidi {
			tables.boxLeft[start] = tables.caret[start]
			tables.boxWidth[start] = tables.caret[next] - tables.caret[start]
			continue
		}
		// A right-to-left cluster's box is not between its carets in logical order.
		var count uint32
		if err := hresult(comCall7(line.layout, writeHitTestTextRange, uintptr(unitAt[start]), uintptr(unitAt[next]-unitAt[start]), 0, 0,
			uintptr(unsafe.Pointer(&engine.ranges[0])), uintptr(len(engine.ranges)), uintptr(unsafe.Pointer(&count)))); err != nil && count == 0 {
			return fmt.Errorf("windows: hit test range: %w", err)
		}
		left, right := float32(math.MaxFloat32), float32(-math.MaxFloat32)
		for index := 0; index < int(min(count, uint32(len(engine.ranges)))); index++ {
			box := engine.ranges[index]
			left, right = min(left, box.Left), max(right, box.Left+box.Width)
		}
		if left > right {
			left, right = tables.caret[start]+line.left, tables.caret[start]+line.left
		}
		tables.boxLeft[start], tables.boxWidth[start] = left-line.left, right-left
	}
	line.tables = tables
	return nil
}

func (engine *textEngine) caretOffsets(value string) (byteAt, unitAt []int32) {
	// The byte offset of every UTF-16 unit, and back: DirectWrite counts in UTF-16.
	n, units := len(value), 0
	for _, r := range value {
		units += utf16.RuneLen(r)
	}
	byteAt = engine.scratchInt32(&engine.byteScratch, engine.byteInline[:], units+1)
	unitAt = engine.scratchInt32(&engine.unitScratch, engine.unitInline[:], n+1)
	unit := 0
	for at, r := range value {
		unitAt[at] = int32(unit)
		byteAt[unit] = int32(at)
		width := utf16.RuneLen(r)
		if width == 2 {
			// A native boundary inside a surrogate pair must still be
			// rejected when the buffer held a shorter-width rune last time.
			byteAt[unit+1] = 0
		}
		unit += width
	}
	unitAt[n], byteAt[unit] = int32(unit), int32(n)
	return byteAt, unitAt
}

// Bound the singleton's two int32 buffers and cluster buffer to 256 KiB
// in total. This still reuses scratch for the 10,200-character caret benchmark.
const retainedTextTableScratch = 16 * 1024

func (engine *textEngine) scratchInt32(slot *[]int32, inline []int32, length int) []int32 {
	if length <= len(inline) {
		return inline[:length]
	}
	if length > retainedTextTableScratch {
		return make([]int32, length)
	}
	if cap(*slot) < length {
		*slot = make([]int32, length)
	}
	return (*slot)[:length]
}

// clusterTables fills the tables of a left-to-right line from its clusters'
// advances, which DirectWrite hands over in one call. Asking for the caret of each
// cluster instead has it walk the line from the start every time, 30 ms for a line
// of ten thousand characters. It reports false when the clusters do not add up to
// the line, with the tables partly written.
func (engine *textEngine) clusterTables(line *shapedLine, tables *lineTables, byteAt []int32) bool {
	units := len(byteAt) - 1
	clusters := engine.scratchClusterMetrics(units)
	var count uint32
	if err := hresult(comCall3(line.layout, writeGetClusterMetrics, uintptr(unsafe.Pointer(&clusters[0])), uintptr(units), uintptr(unsafe.Pointer(&count)))); err != nil || int(count) > units {
		return false
	}
	unit, x := 0, float64(0)
	for _, cluster := range clusters[:count] {
		next := unit + int(cluster.Length)
		if next <= unit || next > units {
			return false
		}
		start, end := byteAt[unit], byteAt[next]
		if end <= start {
			return false // it splits a surrogate pair
		}
		for at := start; at < end; at++ {
			tables.cluster[at] = start
		}
		tables.next[start] = end
		tables.caret[start] = float32(x)
		x += float64(cluster.Width)
		tables.boxLeft[start] = tables.caret[start]
		tables.boxWidth[start] = float32(x) - tables.caret[start]
		unit = next
	}
	last := byteAt[units]
	tables.cluster[last], tables.caret[last] = last, float32(x)
	return unit == units
}

func (engine *textEngine) scratchClusterMetrics(length int) []clusterMetrics {
	if length <= len(engine.clusterInline) {
		return engine.clusterInline[:length]
	}
	if length > retainedTextTableScratch {
		return make([]clusterMetrics, length)
	}
	if cap(engine.clusterScratch) < length {
		engine.clusterScratch = make([]clusterMetrics, length)
	}
	return engine.clusterScratch[:length]
}

func nextRuneStart(value string, from int) int {
	_, size := utf8.DecodeRuneInString(value[from:])
	return from + max(size, 1)
}

// tablesOf is the tables of the line of value, shaping and filling them when they
// are missing. ok is false when DirectWrite failed; the caller then answers as for no
// text. The caller holds mu.
func (engine *textEngine) tablesOf(value string, size, weight float32) (*shapedLine, bool) {
	return engine.tablesOfStyle(value, size, weight, false)
}

func (engine *textEngine) tablesOfStyle(value string, size, weight float32, italic bool) (*shapedLine, bool) {
	return engine.tablesOfFace(value, size, weight, italic, false, 0)
}

func (engine *textEngine) tablesOfFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) (*shapedLine, bool) {
	if value == "" {
		return nil, false
	}
	line, err := engine.lineFace(value, size, weight, italic, tabular, face)
	if err != nil || engine.ensureTables(line, value) != nil {
		return nil, false
	}
	return line, true
}

// Width is the advance of the whole line.
func (engine *textEngine) Width(value string, size, weight float32) float32 {
	return engine.WidthStyle(value, size, weight, false)
}

func (engine *textEngine) WidthStyle(value string, size, weight float32, italic bool) float32 {
	return engine.WidthFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic})
}

func (engine *textEngine) WidthFace(value string, style gfx.TextStyle) float32 {
	if value == "" {
		return 0
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, err := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if err != nil {
		return 0
	}
	return line.width
}

// Caret is the x of the caret at byte offset.
func (engine *textEngine) Caret(value string, size, weight float32, offset int) float32 {
	return engine.CaretStyle(value, size, weight, false, offset)
}

func (engine *textEngine) CaretStyle(value string, size, weight float32, italic bool, offset int) float32 {
	return engine.CaretFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, offset)
}

func (engine *textEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, ok := engine.tablesOfFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if !ok {
		return 0
	}
	offset = max(0, min(offset, len(value)))
	return line.tables.caret[line.tables.cluster[offset]]
}

// Selection appends the extents of [start, end), left to right.
func (engine *textEngine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	return engine.SelectionStyle(dst, value, size, weight, false, start, end)
}

func (engine *textEngine) SelectionStyle(dst []gfx.TextSpan, value string, size, weight float32, italic bool, start, end int) []gfx.TextSpan {
	return engine.SelectionFace(dst, value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, start, end)
}

func (engine *textEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, ok := engine.tablesOfFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if !ok {
		return dst
	}
	tables := line.tables
	start, end = int(tables.cluster[max(0, min(start, len(value)))]), int(tables.cluster[max(0, min(end, len(value)))])
	if start > end {
		start, end = end, start
	}
	if start == end {
		return append(dst, gfx.TextSpan{X: tables.caret[start]})
	}
	const touching = 0.01
	base := len(dst)
	for at := start; at < end; at = int(tables.next[at]) {
		left, width := tables.boxLeft[at], tables.boxWidth[at]
		dst = append(dst, gfx.TextSpan{X: left, Width: width})
	}
	// Order the pieces left to right and join the ones that touch: the boxes of a
	// right-to-left stretch arrive from the right.
	spans := dst[base:]
	for index := 1; index < len(spans); index++ {
		for back := index; back > 0 && spans[back].X < spans[back-1].X; back-- {
			spans[back], spans[back-1] = spans[back-1], spans[back]
		}
	}
	joined := 0
	for index := 1; index < len(spans); index++ {
		last := &spans[joined]
		if spans[index].X <= last.X+last.Width+touching {
			last.Width = max(last.Width, spans[index].X+spans[index].Width-last.X)
			continue
		}
		joined++
		spans[joined] = spans[index]
	}
	return dst[:base+joined+1]
}

// OffsetAt is the byte offset of the cluster boundary nearest x.
func (engine *textEngine) OffsetAt(value string, size, weight, x float32) int {
	return engine.OffsetAtStyle(value, size, weight, false, x)
}

func (engine *textEngine) OffsetAtStyle(value string, size, weight float32, italic bool, x float32) int {
	return engine.HitFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, x).Offset
}

func (engine *textEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, ok := engine.tablesOfFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if !ok {
		return gfx.TextHit{}
	}
	tables := line.tables
	best, bestDistance := 0, float32(math.MaxFloat32)
	for at := 0; at < len(value); at = int(tables.next[at]) {
		if distance := float32(math.Abs(float64(x - tables.caret[at]))); distance < bestDistance {
			best, bestDistance = at, distance
		}
	}
	if distance := float32(math.Abs(float64(x - tables.caret[len(value)]))); distance < bestDistance {
		best = len(value)
	}
	return gfx.TextHit{Offset: best, X: tables.caret[best]}
}

// widthBlock is how many lines a measuring thread takes at a time, and the
// fewest worth a thread of their own.
const widthBlock = 32

// maxWidthThreads bounds the threads Widths shapes on. Past eight DirectWrite
// shaped no faster (13th-generation Core i5, 16 threads).
const maxWidthThreads = 8

// Widths implements gfx.BatchWidthEngine. DirectWrite's factory may be used
// from any thread, so the lines are shaped on up to maxWidthThreads goroutines,
// each as Width shapes it, and all of them have ended when Widths returns. The
// shaped lines are not cached: of the thousands of new lines a page measures at
// once, it draws a few. The engine stays locked throughout, so no setting a
// line is shaped with changes under it.
func (engine *textEngine) Widths(widths []float32, values []string, size, weight float32, italic bool) {
	clear(widths[:len(values)])
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return // what lineFace refuses
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	fallback := engine.fallbackFor(0)
	var next atomic.Int64
	measure := func() {
		for {
			from := int(next.Add(widthBlock)) - widthBlock
			if from >= len(values) {
				return
			}
			for i := from; i < min(from+widthBlock, len(values)); i++ {
				if values[i] == "" {
					continue
				}
				if line, err := engine.shapeFaceWithFallback(values[i], size, weight, italic, false, 0, fallback); err == nil {
					widths[i] = line.width
					line.close()
				}
			}
		}
	}
	threads := min(runtime.GOMAXPROCS(0), maxWidthThreads, (len(values)+widthBlock-1)/widthBlock)
	var group sync.WaitGroup
	for range threads - 1 {
		group.Go(measure)
	}
	measure()
	group.Wait()
}

// metrics are the text.Metrics of a line: the measure behind MeasureText.
func (engine *textEngine) metrics(value string, size, weight float32) (text.Metrics, error) {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if value == "" {
		if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
			return text.Metrics{}, fmt.Errorf("windows: invalid font size")
		}
		value = " "
		line, err := engine.line(value, size, weight)
		if err != nil {
			return text.Metrics{}, err
		}
		return text.Metrics{Height: line.height, Ascent: line.ascent, Descent: line.height - line.ascent}, nil
	}
	line, err := engine.line(value, size, weight)
	if err != nil {
		return text.Metrics{}, err
	}
	return text.Metrics{Width: line.width, Height: line.height, Ascent: line.ascent, Descent: line.height - line.ascent}, nil
}

// draw calls paint with the shaped line of value at size, a size in device pixels when
// Direct2D draws it. The line belongs to the cache and is valid until paint returns.
func (engine *textEngine) draw(value string, size, weight float32, paint func(*shapedLine) error) error {
	return engine.drawStyle(value, size, weight, false, paint)
}

func (engine *textEngine) drawStyle(value string, size, weight float32, italic bool, paint func(*shapedLine) error) error {
	return engine.drawFace(value, size, weight, italic, false, 0, paint)
}

func (engine *textEngine) drawFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace, paint func(*shapedLine) error) error {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, err := engine.lineFace(value, size, weight, italic, tabular, face)
	if err != nil {
		return err
	}
	return paint(line)
}
