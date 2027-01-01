package linux

import (
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/bidi"
	"github.com/vivaui/viva/internal/grapheme"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textcache"
)

// The Linux text engine: every proportional line is shaped once by Pango into a
// retained layout, and the answers layout needs (the width, the caret at each character
// boundary, the extent of each character) are read from that layout once and kept in Go. A
// width, a caret, a click or a selection of a line seen before is then a table lookup, which
// calls into no library and allocates nothing; the same layout is the one the label is drawn
// from, so what is measured is what is on screen.

// engineCacheLimit is the line limit of each cache segment (twice as many are kept).
const engineCacheLimit = 512

// shapedLine is one line as Pango shaped it, at one font size. The size is a logical one
// when layout asked and a device one when a label is drawn; the metrics are not hinted, so
// both are the same line scaled (font_settings_linux.go).
type shapedLine struct {
	layout uintptr
	// width and ascent are in pixels of the size the line was shaped at, as are the tables.
	width, ascent float32

	// The tables are read from the layout when a query first needs them: a line only
	// drawn has none.
	hasTables bool
	// offsets are the byte offsets of the grapheme cluster boundaries, from 0 to len(value);
	// carets the x of the caret at each (the strong cursor: where a character of the
	// paragraph's direction is typed). edges holds the logical start and end on
	// screen for the cluster beginning at offsets[i].
	offsets []int32
	carets  []float32
	edges   []clusterEdges
	hasRTL  bool
}

type clusterEdges struct{ leading, trailing float32 }

func (edge clusterEdges) bounds() (left, right float32) {
	return min(edge.leading, edge.trailing), max(edge.leading, edge.trailing)
}

// textEngine is the gfx.TextEngine over Pango. It is safe for concurrent use: the Pango
// context it shapes with is not, so every use of it, including drawing a line, is
// under mu.
type textEngine struct {
	mu          sync.Mutex
	services    *textServices
	cache       *textcache.Cache[*shapedLine]
	italicCache *textcache.Cache[*shapedLine]
	reference   gfx.TextEngine
	// family is the family the interface's text is shaped in, "" for the sans
	// alias, which is the desktop's own interface font. Guarded by mu; a change
	// forgets the cache.
	family string
	// fallbacks are explicit proportional fallback families appended after the
	// interface family and before Pango/Fontconfig system fallbacks.
	fallbacks []string
	// generation moves whenever a line shapes differently from before (gfx.FontFamilyAware).
	generation atomic.Uint32
	thicken    atomic.Bool

	strong, weak, cell pangoRectangle
	clusters           []pangoCluster // scratch for clusterTablesLocked
}

func newTextEngine() (*textEngine, error) {
	services, err := newTextServicesWithFontMap(engineFontMap)
	if err != nil {
		return nil, err
	}
	engine := &textEngine{services: services, reference: gfx.ReferenceTextEngine()}
	engine.cache = textcache.New(engineCacheLimit, engine.release)
	return engine, nil
}

func (engine *textEngine) release(line *shapedLine) {
	if line.layout != 0 {
		engine.services.objectUnref(line.layout)
		line.layout = 0
	}
}

func (engine *textEngine) close() {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.services.close()
}

var systemEngine struct {
	once   sync.Once
	engine *textEngine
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

// FittedMonoCarets measures the upright layout used for fitted bidi runs.
func (engine *textEngine) FittedMonoCarets(dst []gfx.FittedMonoCaret, value string, style gfx.TextStyle, span float32) ([]gfx.FittedMonoCaret, bool) {
	if value == "" || style.Italic || !platform.ValidFontSize(span) || !utf8.ValidString(value) {
		return dst, false
	}
	_ = systemMonoFamily()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	services := engine.services
	services.useFonts(systemFonts())
	metrics, err := services.configureMonoText(value, monoFamily(style.MonoFace), style.Size, style.Weight, false)
	if err != nil || metrics.Width <= 0 {
		return dst, false
	}
	fit := float64(span) / float64(metrics.Width) / pangoScale
	var trailing float32
	base := len(dst)
	multi := false
	for at := 0; at < len(value); {
		next := grapheme.Next(value, at)
		multi = multi || multipleRunes(value[at:next])
		services.layoutIndexToPos(services.layout, int32(at), &engine.cell)
		leading := float32(float64(engine.cell.X) * fit)
		if at == 0 {
			trailing = leading
		}
		dst = append(dst, gfx.FittedMonoCaret{Offset: at, Leading: leading, Trailing: trailing})
		// A Pango cell's width is signed: a RTL cluster ends to the left.
		trailing = float32(float64(engine.cell.X+engine.cell.Width) * fit)
		at = next
	}
	dst = append(dst, gfx.FittedMonoCaret{Offset: len(value), Leading: trailing, Trailing: trailing})
	if multi {
		cells := dst[base:]
		engine.extraGlyphs(services.layout, value, func(at int, r pangoRectangle) {
			i := sort.Search(len(cells), func(i int) bool { return cells[i].Offset >= at })
			if i == 0 || i >= len(cells) || cells[i].Offset == at {
				return
			}
			edge := clusterEdges{cells[i-1].Leading, cells[i].Trailing}
			edge.include(r, fit)
			cells[i-1].Leading, cells[i].Trailing = edge.leading, edge.trailing
		})
		dst[base].Trailing = dst[base].Leading
		dst[len(dst)-1].Leading = dst[len(dst)-1].Trailing
	}
	return dst, true
}

// RasterizeText implements gfx.TextRasterizer using the same Pango shaped line
// and Cairo text path as the native label renderer.
func (engine *textEngine) RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error) {
	pixels, err := engine.services.draw(platform.TextLabel{
		Value: value, FontSize: style.Size, Weight: style.Weight, Italic: style.Italic, TabularNums: style.TabularNums, Face: style.Face,
		Mono: style.Mono, MonoFace: style.MonoFace,
		Color: platform.Color{
			Red: float64(style.Color.Red), Green: float64(style.Color.Green),
			Blue: float64(style.Color.Blue), Alpha: float64(style.Color.Alpha),
		},
	}, scale, 0, width, height, false, nil)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return gfx.Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4}, nil
}

// SetFontFamily implements gfx.FontFamilyAware: the family the interface's text is
// shaped in, "" for the desktop's own interface font (Pango's sans alias).
// Everything shaped with another family is forgotten.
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
// appended to the Pango family list after the interface family.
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
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	if engine.services.inkCache != nil {
		clear(engine.services.inkCache)
	}
	engine.generation.Add(1)
}

// SetTextLanguage implements gfx.TextLanguageAware: the language the text is
// written in, as a BCP 47 tag, or "" for the desktop's own. Pango lays a line out
// with that language, which chooses the fonts that draw what the face lacks (a
// Traditional Chinese label gets Noto Sans CJK TC or the like, not the system
// locale's Simplified fallback) and the language-specific shaping. What was shaped
// in another language is forgotten.
func (engine *textEngine) SetTextLanguage(language string) {
	language = strings.TrimSpace(language)
	if currentTextLanguage() == language {
		return
	}
	activeTextLanguage.Store(&language)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	engine.services.useLanguage(language)
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	if engine.services.inkCache != nil {
		clear(engine.services.inkCache)
	}
	engine.generation.Add(1)
}

// SetFontWeights implements gfx.FontWeightAware: the OpenType weights the
// interface's main and bold text are drawn at, or 0 for Pango's own. Everything
// shaped at another weight is forgotten and the generation moves on.
func (engine *textEngine) SetFontWeights(main, bold int) {
	if !setInterfaceWeights(main, bold) {
		return
	}
	engine.mu.Lock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	if engine.services.inkCache != nil {
		clear(engine.services.inkCache)
	}
	engine.generation.Add(1)
	engine.mu.Unlock()
}

// SetMonoWeights implements gfx.MonoWeightAware: the OpenType weights the
// terminal's regular text and its bold runs are drawn at, or 0 for Pango's own.
// What was shaped or measured at another weight is forgotten and the generation
// moves on, so the cells the canvas measured are measured again.
func (engine *textEngine) SetMonoWeights(main, bold int) {
	if !setMonoWeights(main, bold) {
		return
	}
	engine.mu.Lock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	if engine.services.inkCache != nil {
		clear(engine.services.inkCache)
	}
	engine.generation.Add(1)
	engine.mu.Unlock()
}

// MonoCell implements gfx.MonoCellEngine: the cell of the face's own font, which is the
// cell a terminal is laid out on and stands on.
func (engine *textEngine) MonoCell(size float32, face gfx.MonoFace) gfx.MonoCellMetrics {
	_ = systemMonoFamily()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	metrics, err := engine.services.configureMonoLayout(monoFamily(face), size)
	if err != nil {
		return gfx.MonoCellMetrics{}
	}
	return gfx.MonoCellMetrics{
		Advance:   metrics.Width,
		Ascent:    metrics.Ascent,
		Descent:   metrics.Descent,
		LineGap:   max(metrics.Height-metrics.Ascent-metrics.Descent, 0),
		Rule:      metrics.Rule,
		HeavyRule: metrics.HeavyRule,
	}
}

// FontGeneration implements gfx.FontFamilyAware.
func (engine *textEngine) FontGeneration() uint32 { return engine.generation.Load() }

// sharedTextEngine is the process's engine, created when text is first measured or drawn;
// nil when Pango cannot be loaded.
func sharedTextEngine() *textEngine {
	systemEngine.once.Do(func() {
		if engine, err := newTextEngine(); err == nil {
			systemEngine.engine = engine
		}
	})
	return systemEngine.engine
}

// TextEngine is the Linux gfx.TextEngine, or nil when the system's Pango is not available.
func TextEngine() gfx.TextEngine {
	if engine := sharedTextEngine(); engine != nil {
		return engine
	}
	return nil
}

// lineLocked is the shaped line of value at a font size, shaped now when it has not been. mu
// is held.
func (engine *textEngine) lineLocked(value string, size, weight float32) (*shapedLine, error) {
	return engine.lineStyleLocked(value, size, weight, false)
}

func (engine *textEngine) lineStyleLocked(value string, size, weight float32, italic bool) (*shapedLine, error) {
	return engine.lineFaceLocked(value, size, weight, italic, false, 0)
}

func (engine *textEngine) lineFaceLocked(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) (*shapedLine, error) {
	cache := engine.cache
	if italic {
		if engine.italicCache == nil {
			engine.italicCache = textcache.New(engineCacheLimit, engine.release)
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

func (engine *textEngine) shapeFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) (*shapedLine, error) {
	services := engine.services
	if !platform.ValidFontSize(size) {
		return nil, fmt.Errorf("linux: invalid font size")
	}
	value, _ = platform.ValidLabelText(value, nil)
	family := gfx.FontFamilyName(face)
	if family == "" {
		family = engine.family
	}
	if family == "" {
		family = proportionalFamily
	}
	faceFallbacks := gfx.FontFallbacks(face)
	for _, fallback := range faceFallbacks {
		family += "," + fallback
	}
	for _, fallback := range engine.fallbacks {
		if !slices.Contains(faceFallbacks, fallback) {
			family += "," + fallback
		}
	}
	description, err := services.description(family, size, weight, italic)
	if err != nil {
		return nil, err
	}
	defer services.fontFree(description)
	layout := services.layoutNew(services.context)
	if layout == 0 {
		return nil, fmt.Errorf("linux: create Pango text layout")
	}
	valueBytes := cString(value)
	services.layoutSetSingleParagraph(layout, 1)
	services.layoutSetWidth(layout, -1)
	services.layoutSetFont(layout, description)
	if tabular && services.tabularAttrs != 0 {
		services.layoutSetAttributes(layout, services.tabularAttrs)
	}
	services.layoutSetText(layout, &valueBytes[0], int32(len(value)))
	runtime.KeepAlive(valueBytes)
	engine.cell = pangoRectangle{}
	services.layoutGetExtents(layout, nil, &engine.cell)
	return &shapedLine{
		layout: layout,
		width:  float32(engine.cell.Width) / pangoScale,
		ascent: float32(services.layoutGetBaseline(layout)) / pangoScale,
	}, nil
}

func multipleRunes(value string) bool {
	if len(value) <= 1 {
		return false
	}
	_, n := utf8.DecodeRuneInString(value)
	return n < len(value)
}

// Font fallback can split one grapheme across several shaping clusters.
// index_to_pos then covers only part of its advance. Read the additional
// logical rectangles from the actual layout, in either visual direction.
func (engine *textEngine) extraGlyphs(layout uintptr, value string, visit func(int, pangoRectangle)) {
	s := engine.services
	iter := s.layoutGetIter(layout)
	if iter == 0 {
		return
	}
	defer s.iterFree(iter)
	for {
		at := int(s.iterIndex(iter))
		if at > 0 && at < len(value) && !grapheme.Boundary(value, at) {
			s.iterClusterExtents(iter, nil, &engine.cell)
			visit(at, engine.cell)
		}
		if s.iterNextCluster(iter) == 0 {
			return
		}
	}
}

func (edge *clusterEdges) include(r pangoRectangle, scale float64) {
	left, right := edge.bounds()
	left = min(left, float32(float64(r.X)*scale))
	right = max(right, float32(float64(r.X+r.Width)*scale))
	if edge.leading > edge.trailing {
		edge.leading, edge.trailing = right, left
	} else {
		edge.leading, edge.trailing = left, right
	}
}

// tablesLocked reads the carets and the extents of the characters of value from its layout.
func (engine *textEngine) tablesLocked(line *shapedLine, value string) {
	if line.hasTables {
		return
	}
	line.offsets = append(line.offsets[:0], 0)
	for at := 0; at < len(value); {
		at = grapheme.Next(value, at)
		line.offsets = append(line.offsets, int32(at))
	}
	if !engine.clusterTablesLocked(line, value) {
		engine.searchTablesLocked(line, value)
	}
	line.hasTables = true
}

// pangoCluster is a cluster of a layout as its iterator walks it: where its text
// starts, and the x and width of its logical extents, in Pango units.
type pangoCluster struct{ start, x, width int32 }

// clusterTablesLocked fills the tables of a left-to-right line from one walk over
// its clusters. Asking Pango for the caret and the extents of each character
// instead walks the line from its start every time: typing in a line of a hundred
// thousand characters took all of the time. A character that shares a cluster
// with another, as the letters of a ligature do, is asked for on its own, as
// Pango divides the cluster between them. It reports false for a line it leaves
// to searchTablesLocked: one with right-to-left text, or invalid UTF-8, which the
// layout holds replaced.
func (engine *textEngine) clusterTablesLocked(line *shapedLine, value string) bool {
	if value == "" || !utf8.ValidString(value) || bidi.NeedsBidi(value) {
		return false
	}
	services := engine.services
	iter := services.layoutGetIter(line.layout)
	if iter == 0 {
		return false
	}
	clusters := engine.clusters[:0]
	for {
		services.iterClusterExtents(iter, nil, &engine.cell)
		start := services.iterIndex(iter)
		if len(clusters) > 0 && start <= clusters[len(clusters)-1].start {
			services.iterFree(iter)
			return false // not in logical order
		}
		clusters = append(clusters, pangoCluster{start: start, x: engine.cell.X, width: engine.cell.Width})
		if services.iterNextCluster(iter) == 0 {
			break
		}
	}
	services.iterFree(iter)
	if cap(clusters) <= 1<<12 {
		engine.clusters = clusters // a huge line's scratch is not kept
	}
	if clusters[0].start != 0 {
		return false
	}
	line.carets, line.edges, line.hasRTL = line.carets[:0], line.edges[:0], false
	next := 0 // the first cluster at or after the character's start
	characters := len(line.offsets) - 1
	for index := range characters {
		start, end := line.offsets[index], line.offsets[index+1]
		for next < len(clusters) && clusters[next].start < start {
			next++
		}
		last := next // past the clusters that start inside the character
		for last < len(clusters) && clusters[last].start < end {
			last++
		}
		after := int32(len(value)) // where the clusters inside the character end
		if last < len(clusters) {
			after = clusters[last].start
		}
		if next < len(clusters) && clusters[next].start == start && after == end {
			// The character is whole clusters: its caret is where the first starts.
			first, final := clusters[next], clusters[last-1]
			line.carets = append(line.carets, float32(first.x)/pangoScale)
			line.edges = append(line.edges, clusterEdges{
				leading:  float32(first.x) / pangoScale,
				trailing: float32(final.x+final.width) / pangoScale,
			})
			continue
		}
		engine.strong, engine.weak = pangoRectangle{}, pangoRectangle{}
		services.layoutGetCursorPos(line.layout, start, &engine.strong, &engine.weak)
		line.carets = append(line.carets, float32(engine.strong.X)/pangoScale)
		engine.cell = pangoRectangle{}
		services.layoutIndexToPos(line.layout, start, &engine.cell)
		edge := clusterEdges{
			leading:  float32(engine.cell.X) / pangoScale,
			trailing: float32(engine.cell.X+engine.cell.Width) / pangoScale,
		}
		if multipleRunes(value[start:end]) {
			for _, inside := range clusters[next:last] {
				if inside.start > start {
					edge.include(pangoRectangle{X: inside.x, Width: inside.width}, 1.0/pangoScale)
				}
			}
		}
		line.edges = append(line.edges, edge)
	}
	final := clusters[len(clusters)-1]
	line.carets = append(line.carets, float32(final.x+final.width)/pangoScale)
	return true
}

// searchTablesLocked fills the tables by asking Pango for the caret and the
// extents of each character, which handles every direction.
func (engine *textEngine) searchTablesLocked(line *shapedLine, value string) {
	services := engine.services
	clusters := len(line.offsets) - 1
	line.carets = line.carets[:0]
	line.edges = line.edges[:0]
	line.hasRTL = false
	multi := false
	for index, offset := range line.offsets {
		engine.strong = pangoRectangle{}
		engine.weak = pangoRectangle{}
		services.layoutGetCursorPos(line.layout, offset, &engine.strong, &engine.weak)
		line.carets = append(line.carets, float32(engine.strong.X)/pangoScale)
		if index == clusters {
			break
		}
		multi = multi || multipleRunes(value[offset:line.offsets[index+1]])
		engine.cell = pangoRectangle{}
		services.layoutIndexToPos(line.layout, offset, &engine.cell)
		line.hasRTL = line.hasRTL || engine.cell.Width < 0
		line.edges = append(line.edges, clusterEdges{
			leading:  float32(engine.cell.X) / pangoScale,
			trailing: float32(engine.cell.X+engine.cell.Width) / pangoScale,
		})
	}
	if multi {
		engine.extraGlyphs(line.layout, value, func(at int, r pangoRectangle) {
			i := line.boundary(at)
			line.edges[i].include(r, 1.0/pangoScale)
		})
	}
}

// shaped is the line of value at the logical size, with its tables, or nil when Pango
// cannot shape it (the caller then answers with the reference metrics). mu is held.
func (engine *textEngine) shaped(value string, size, weight float32) *shapedLine {
	return engine.shapedStyle(value, size, weight, false)
}

func (engine *textEngine) shapedStyle(value string, size, weight float32, italic bool) *shapedLine {
	return engine.shapedFace(value, size, weight, italic, false, 0)
}

func (engine *textEngine) shapedFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) *shapedLine {
	line, err := engine.lineFaceLocked(value, size, weight, italic, tabular, face)
	if err != nil {
		return nil
	}
	engine.tablesLocked(line, value)
	return line
}

// boundary is the index in line.offsets of the cluster boundary at or before offset.
func (line *shapedLine) boundary(offset int) int {
	low, high := 0, len(line.offsets)-1
	for low < high {
		middle := (low + high + 1) / 2
		if int(line.offsets[middle]) <= offset {
			low = middle
		} else {
			high = middle - 1
		}
	}
	return low
}

// Width implements gfx.TextEngine.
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
	line, err := engine.lineFaceLocked(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if err != nil {
		return engine.reference.Width(value, style.Size, style.Weight)
	}
	return line.width
}

// Caret implements gfx.TextEngine.
func (engine *textEngine) Caret(value string, size, weight float32, offset int) float32 {
	return engine.CaretStyle(value, size, weight, false, offset)
}

func (engine *textEngine) CaretStyle(value string, size, weight float32, italic bool, offset int) float32 {
	return engine.CaretFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, offset)
}

func (engine *textEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	if value == "" {
		return 0
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line := engine.shapedFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return engine.reference.Caret(value, style.Size, style.Weight, offset)
	}
	return line.carets[line.boundary(max(0, min(offset, len(value))))]
}

// Selection implements gfx.TextEngine: the extents of the characters of [start, end), joined
// where they touch, left to right.
func (engine *textEngine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	return engine.SelectionStyle(dst, value, size, weight, false, start, end)
}

func (engine *textEngine) SelectionStyle(dst []gfx.TextSpan, value string, size, weight float32, italic bool, start, end int) []gfx.TextSpan {
	return engine.SelectionFace(dst, value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, start, end)
}

func (engine *textEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	if value == "" {
		return append(dst, gfx.TextSpan{})
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line := engine.shapedFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return engine.reference.Selection(dst, value, style.Size, style.Weight, start, end)
	}
	first := line.boundary(max(0, min(start, len(value))))
	last := line.boundary(max(0, min(end, len(value))))
	if first > last {
		first, last = last, first
	}
	if first == last {
		return append(dst, gfx.TextSpan{X: line.carets[first]})
	}
	base := len(dst)
	for cluster := first; cluster < last; cluster++ {
		left, right := line.edges[cluster].bounds()
		joined := false
		for index := base; index < len(dst); index++ {
			span := &dst[index]
			if left <= span.X+span.Width+0.01 && right >= span.X-0.01 {
				edge := max(span.X+span.Width, right)
				span.X = min(span.X, left)
				span.Width = edge - span.X
				joined = true
				break
			}
		}
		if !joined {
			dst = append(dst, gfx.TextSpan{X: left, Width: right - left})
		}
	}
	// A cluster can bridge two spans that did not touch before it: join them, then order them.
	for changed := true; changed; {
		changed = false
		for index := base; index < len(dst) && !changed; index++ {
			for other := index + 1; other < len(dst); other++ {
				a, b := dst[index], dst[other]
				if b.X <= a.X+a.Width+0.01 && b.X+b.Width >= a.X-0.01 {
					dst[index].X = min(a.X, b.X)
					dst[index].Width = max(a.X+a.Width, b.X+b.Width) - dst[index].X
					dst = append(dst[:other], dst[other+1:]...)
					changed = true
					break
				}
			}
		}
	}
	for index := base + 1; index < len(dst); index++ {
		for other := index; other > base && dst[other].X < dst[other-1].X; other-- {
			dst[other], dst[other-1] = dst[other-1], dst[other]
		}
	}
	return dst
}

// OffsetAt implements gfx.TextEngine: the cluster boundary whose caret is nearest x.
func (engine *textEngine) OffsetAt(value string, size, weight, x float32) int {
	return engine.OffsetAtStyle(value, size, weight, false, x)
}

func (engine *textEngine) OffsetAtStyle(value string, size, weight float32, italic bool, x float32) int {
	return engine.HitFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, x).Offset
}

func (engine *textEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	if value == "" {
		return gfx.TextHit{}
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line := engine.shapedFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		offset := engine.reference.OffsetAt(value, style.Size, style.Weight, x)
		return gfx.TextHit{Offset: offset, X: engine.reference.Caret(value, style.Size, style.Weight, offset)}
	}
	if line.hasRTL {
		offset := line.hitDirectionalCluster(x)
		return gfx.TextHit{Offset: offset, X: line.carets[line.boundary(offset)]}
	}
	best, bestDistance := 0, float32(-1)
	for index, caret := range line.carets {
		distance := caret - x
		if distance < 0 {
			distance = -distance
		}
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = index, distance
		}
	}
	return gfx.TextHit{Offset: int(line.offsets[best]), X: line.carets[best]}
}

func (line *shapedLine) hitDirectionalCluster(x float32) int {
	best, distance := 0, float32(-1)
	for i, edge := range line.edges {
		left, right := edge.bounds()
		if left == right {
			continue
		}
		// Two logical boundaries can share one position. The cluster under the
		// pointer determines which one owns this side of that position.
		gap := max(left-x, x-right, 0)
		if distance >= 0 && gap >= distance {
			continue
		}
		at := i
		if x-left < right-x && edge.leading > edge.trailing ||
			x-left > right-x && edge.leading < edge.trailing {
			at++
		}
		best, distance = at, gap
		if gap == 0 {
			break
		}
	}
	return int(line.offsets[best])
}
