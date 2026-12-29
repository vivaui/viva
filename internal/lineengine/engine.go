// Package lineengine is the text engine of a platform whose system lays a line out
// for it: it asks the platform for the width of a line and the extent of each of its
// grapheme clusters, and answers carets, selections and clicks from those, keeping
// every line it has measured. The platform is a Measurer; the geometry here has no
// system call in it, so it is tested on the host.
package lineengine

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/bidi"
	"github.com/vivaui/viva/internal/grapheme"
	"github.com/vivaui/viva/internal/textcache"
)

// The web text engine. The browser measures a line's width (Canvas 2D
// measureText, what fillText draws) and, the first time a caret, a selection or a click
// asks about it, the rectangle of each grapheme cluster (a DOM Range over the same text
// and font: the browser's own shaping, ligatures and bidirectional order). Everything
// else is arithmetic on those rectangles, so a line that has been measured costs no call
// into JavaScript and allocates nothing.
//
// This file has no JavaScript in it, so the geometry is tested on the host; domMeasurer
// (measure_js.go) is the browser.

// Measurer is the browser's text layout.
type Measurer interface {
	// Width is the advance of value drawn in the font of size and weight, with rtl its
	// paragraph direction.
	Width(value string, size, weight float32, rtl bool) float32
	// Rects fills lefts[i] and rights[i] with the horizontal extent, from the left end
	// of the line, of the UTF-16 range [bounds[i], bounds[i+1]) of value.
	Rects(value string, size, weight float32, rtl bool, bounds []int32, lefts, rights []float32)
	// SetInvalidate gives the measurer the function to call when measurements made so
	// far may no longer hold (a font finished loading).
	SetInvalidate(invalidate func())
}

type StyledMeasurer interface {
	WidthStyle(value string, size, weight float32, italic, rtl bool) float32
	RectsStyle(value string, size, weight float32, italic, rtl bool, bounds []int32, lefts, rights []float32)
}

type FaceMeasurer interface {
	WidthFace(value string, style gfx.TextStyle, rtl bool) float32
	RectsFace(value string, style gfx.TextStyle, rtl bool, bounds []int32, lefts, rights []float32)
}

type Rasterizer interface {
	RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error)
}

// Engine implements gfx.TextEngine over a lineMeasurer.
type Engine struct {
	measurer    Measurer
	lines       *textcache.Cache[*measuredLine]
	italicLines *textcache.Cache[*measuredLine]
	resolver    bidi.Resolver
	levels      []uint8
	generation  uint32
}

// interfaceFamily is the family named for proportional text, or "" for the
// platform's own interface font. fontGeneration moves whenever the family changes
// or a registered font arrives, so every engine still holding shaped lines knows
// to forget them. Both belong to the process, as the native engines' do.
var interfaceFamily string
var fontGeneration uint32

// InterfaceFamily is the family named for proportional text, "" for the platform's
// own interface font.
func InterfaceFamily() string { return interfaceFamily }

// FontsChanged says the platform's fonts changed (a registered font arrived): every
// engine forgets the lines it has shaped.
func FontsChanged() { fontGeneration++ }

// lineCacheLimit is the line limit of each cache segment (twice as many are kept).
const lineCacheLimit = 512

func New(measurer Measurer) *Engine {
	engine := &Engine{measurer: measurer, lines: textcache.New[*measuredLine](lineCacheLimit, nil), generation: fontGeneration}
	measurer.SetInvalidate(engine.Forget)
	return engine
}

// Forget drops every line the engine has measured, as the platform does when its
// measurements may no longer hold (a font finished loading).
func (engine *Engine) Forget() {
	engine.lines.Clear()
	if engine.italicLines != nil {
		engine.italicLines.Clear()
	}
}

// SetFontFamily implements gfx.FontFamilyAware. The family applies to every
// engine of the process, as the native engines apply theirs.
func (engine *Engine) SetFontFamily(family string) {
	if family == interfaceFamily {
		return
	}
	interfaceFamily = family
	fontGeneration++
}

// FontGeneration implements gfx.FontFamilyAware.
func (engine *Engine) FontGeneration() uint32 { return fontGeneration }

// syncGeneration drops shaped lines when the page's font state moved since
// this engine last measured.
func (engine *Engine) syncGeneration() {
	if engine.generation == fontGeneration {
		return
	}
	engine.generation = fontGeneration
	engine.lines.Clear()
	if engine.italicLines != nil {
		engine.italicLines.Clear()
	}
}

func (engine *Engine) RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error) {
	rasterizer, ok := engine.measurer.(Rasterizer)
	if !ok {
		return gfx.Bitmap{}, gfx.ErrTextRasterizerUnavailable
	}
	return rasterizer.RasterizeText(value, style, scale, width, height)
}

type measuredLine struct {
	width float32
	rtl   bool
	// clusters is built when a caret, selection or click first asks about the line.
	clusters *clusterRects
}

// clusterRects is the geometry of a line cluster by cluster. starts has one more entry
// than there are clusters: len(value).
type clusterRects struct {
	starts        []int32
	left, right   []float32
	rtl           []bool
	endsAtRTLEdge bool // the last cluster is right-to-left: the end of the line is its left edge
}

func (engine *Engine) line(value string, size, weight float32) *measuredLine {
	return engine.lineStyle(value, size, weight, false)
}

func (engine *Engine) lineStyle(value string, size, weight float32, italic bool) *measuredLine {
	return engine.lineFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic})
}

func (engine *Engine) lineFace(value string, style gfx.TextStyle) *measuredLine {
	engine.syncGeneration()
	lines := engine.lines
	if style.Italic {
		if engine.italicLines == nil {
			engine.italicLines = textcache.New[*measuredLine](lineCacheLimit, nil)
		}
		lines = engine.italicLines
	}
	key := textcache.Key{Value: value, Size: style.Size, Weight: style.Weight, Face: textcache.PackFace(uint16(style.Face), style.TabularNums)}
	if line, ok := lines.Get(key); ok {
		return line
	}
	rtl := bidi.BaseDirection(value) == bidi.RTL
	var width float32
	if faced, ok := engine.measurer.(FaceMeasurer); ok {
		width = faced.WidthFace(value, style, rtl)
	} else if styled, ok := engine.measurer.(StyledMeasurer); ok && style.Italic {
		width = styled.WidthStyle(value, style.Size, style.Weight, style.Italic, rtl)
	} else {
		width = engine.measurer.Width(value, style.Size, style.Weight, rtl)
	}
	line := &measuredLine{width: width, rtl: rtl}
	lines.Put(key, line)
	return line
}

func (engine *Engine) geometry(value string, size, weight float32, line *measuredLine) *clusterRects {
	return engine.geometryStyle(value, size, weight, false, line)
}

func (engine *Engine) geometryStyle(value string, size, weight float32, italic bool, line *measuredLine) *clusterRects {
	return engine.geometryFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, line)
}

func (engine *Engine) geometryFace(value string, style gfx.TextStyle, line *measuredLine) *clusterRects {
	engine.syncGeneration()
	if line.clusters != nil {
		return line.clusters
	}
	var starts []int32
	for at := 0; at < len(value); at = grapheme.Next(value, at) {
		starts = append(starts, int32(at))
	}
	count := len(starts)
	starts = append(starts, int32(len(value)))

	// One pass over the runes gives each cluster its UTF-16 start (the browser's
	// offsets) and the index of its first rune (the bidi levels').
	bounds := make([]int32, count+1)
	first := make([]int, count)
	units, runeIndex, cluster := int32(0), 0, 0
	for at, r := range value {
		if cluster < count && int(starts[cluster]) == at {
			bounds[cluster], first[cluster] = units, runeIndex
			cluster++
		}
		units += utf16Units(r)
		runeIndex++
	}
	bounds[count] = units
	rects := &clusterRects{starts: starts, left: make([]float32, count), right: make([]float32, count), rtl: make([]bool, count)}
	if faced, ok := engine.measurer.(FaceMeasurer); ok {
		faced.RectsFace(value, style, line.rtl, bounds, rects.left, rects.right)
	} else if styled, ok := engine.measurer.(StyledMeasurer); ok && style.Italic {
		styled.RectsStyle(value, style.Size, style.Weight, style.Italic, line.rtl, bounds, rects.left, rects.right)
	} else {
		engine.measurer.Rects(value, style.Size, style.Weight, line.rtl, bounds, rects.left, rects.right)
	}

	direction := bidi.LTR
	if line.rtl {
		direction = bidi.RTL
	}
	paragraph := engine.resolver.Resolve(value, direction)
	engine.levels = engine.resolver.LineLevels(paragraph, 0, len(value), engine.levels)
	for cluster := range count {
		if first[cluster] < len(engine.levels) {
			rects.rtl[cluster] = engine.levels[first[cluster]]&1 == 1
		}
	}
	if count > 0 {
		rects.endsAtRTLEdge = rects.rtl[count-1]
	}
	line.clusters = rects
	return rects
}

func utf16Units(r rune) int32 {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// cluster is the index of the cluster that contains byte offset.
func (rects *clusterRects) cluster(offset int) int {
	low, high := 0, len(rects.starts)-1
	for low < high {
		middle := int(uint(low+high) >> 1)
		if int(rects.starts[middle+1]) <= offset {
			low = middle + 1
		} else {
			high = middle
		}
	}
	return low
}

// caret is the x of the caret at a cluster boundary: the leading edge of the cluster that
// starts there, the trailing edge of the last one at the end of the line.
func (rects *clusterRects) caret(cluster int) float32 {
	if cluster >= len(rects.left) {
		if rects.endsAtRTLEdge {
			return rects.left[len(rects.left)-1]
		}
		return rects.right[len(rects.right)-1]
	}
	if rects.rtl[cluster] {
		return rects.right[cluster]
	}
	return rects.left[cluster]
}

// Width implements gfx.TextEngine.
func (engine *Engine) Width(value string, size, weight float32) float32 {
	return engine.WidthStyle(value, size, weight, false)
}

func (engine *Engine) WidthStyle(value string, size, weight float32, italic bool) float32 {
	return engine.WidthFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic})
}

func (engine *Engine) WidthFace(value string, style gfx.TextStyle) float32 {
	if value == "" {
		return 0
	}
	return engine.lineFace(value, style).width
}

// Caret implements gfx.TextEngine.
func (engine *Engine) Caret(value string, size, weight float32, offset int) float32 {
	return engine.CaretStyle(value, size, weight, false, offset)
}

func (engine *Engine) CaretStyle(value string, size, weight float32, italic bool, offset int) float32 {
	return engine.CaretFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, offset)
}

func (engine *Engine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	if value == "" {
		return 0
	}
	rects := engine.geometryFace(value, style, engine.lineFace(value, style))
	offset = max(0, min(offset, len(value)))
	if offset == len(value) {
		return rects.caret(len(rects.left))
	}
	return rects.caret(rects.cluster(offset))
}

// Selection implements gfx.TextEngine. The clusters of [start, end) are joined where the
// display puts them side by side, so a selection that crosses a change of direction is
// several spans, left to right.
func (engine *Engine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	return engine.SelectionStyle(dst, value, size, weight, false, start, end)
}

func (engine *Engine) SelectionStyle(dst []gfx.TextSpan, value string, size, weight float32, italic bool, start, end int) []gfx.TextSpan {
	return engine.SelectionFace(dst, value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, start, end)
}

func (engine *Engine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	if value == "" {
		return dst
	}
	rects := engine.geometryFace(value, style, engine.lineFace(value, style))
	first, last := rects.boundary(start, len(value)), rects.boundary(end, len(value))
	if first > last {
		first, last = last, first
	}
	base := len(dst)
	for cluster := first; cluster < last; cluster++ {
		left, right := rects.left[cluster], rects.right[cluster]
		if count := len(dst); count > base {
			previous := &dst[count-1]
			if abuts(previous.X+previous.Width, left) {
				previous.Width = right - previous.X
				continue
			}
			if abuts(right, previous.X) {
				previous.Width += previous.X - left
				previous.X = left
				continue
			}
		}
		dst = append(dst, gfx.TextSpan{X: left, Width: right - left})
	}
	// Visual order, then join spans that touch after it.
	added := dst[base:]
	for i := 1; i < len(added); i++ {
		for j := i; j > 0 && added[j].X < added[j-1].X; j-- {
			added[j], added[j-1] = added[j-1], added[j]
		}
	}
	for i := 1; i < len(added); {
		if previous := &added[i-1]; abuts(previous.X+previous.Width, added[i].X) {
			previous.Width = added[i].X + added[i].Width - previous.X
			copy(added[i:], added[i+1:])
			added = added[:len(added)-1]
			dst = dst[:base+len(added)]
			continue
		}
		i++
	}
	return dst
}

// boundary is the index of the cluster that starts at or contains offset, len(clusters)
// for the end of the line.
func (rects *clusterRects) boundary(offset, length int) int {
	if offset >= length {
		return len(rects.left)
	}
	return rects.cluster(max(offset, 0))
}

// abuts reports whether two edges are the same pixel, as the neighbouring clusters of a
// run are: the browser reports each from the same advance.
func abuts(a, b float32) bool {
	return a-b < 0.25 && b-a < 0.25
}

// OffsetAt implements gfx.TextEngine: the boundary whose caret is nearest x, the earlier
// one when two are equally near.
func (engine *Engine) OffsetAt(value string, size, weight, x float32) int {
	return engine.OffsetAtStyle(value, size, weight, false, x)
}

func (engine *Engine) OffsetAtStyle(value string, size, weight float32, italic bool, x float32) int {
	return engine.HitFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, x).Offset
}

func (engine *Engine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	if value == "" {
		return gfx.TextHit{}
	}
	rects := engine.geometryFace(value, style, engine.lineFace(value, style))
	best, bestDistance := 0, float32(-1)
	for cluster := 0; cluster <= len(rects.left); cluster++ {
		distance := rects.caret(cluster) - x
		if distance < 0 {
			distance = -distance
		}
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = cluster, distance
		}
	}
	return gfx.TextHit{Offset: int(rects.starts[best]), X: rects.caret(best)}
}

var _ gfx.TextEngine = (*Engine)(nil)
var _ gfx.StyledTextEngine = (*Engine)(nil)
var _ gfx.FaceTextEngine = (*Engine)(nil)
