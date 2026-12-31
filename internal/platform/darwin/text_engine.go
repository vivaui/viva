//go:build darwin

package darwin

/*
#include <stdlib.h>
#include "native.h"
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/grapheme"
	"github.com/vivaui/viva/internal/textcache"
)

// lineCacheLimit is the line limit of each cache segment (twice as many are kept).
const lineCacheLimit = 1024

// selectionPieces is the most extents C writes for one selection.
const selectionPieces = 32

// TextEngine is gfx.TextEngine over CoreText: a line is shaped once, in the
// system font with the fallback CoreText picks per character, and the width layout
// uses, the glyphs a label draws, the caret, the selection and a click all come from
// that line. Use SharedTextEngine: the labels and the native editor draw from the same
// cache.
type TextEngine struct {
	mutex       sync.Mutex
	cache       *textcache.Cache[*C.viva_text_line]
	italicCache *textcache.Cache[*C.viva_text_line]
	// family is the family the interface's text is shaped in, "" for the system
	// font. The name is also told to C, which keeps it for viva_system_font.
	family string
	// generation moves whenever a line shapes differently from before (gfx.FontFamilyAware).
	generation atomic.Uint32
	// spans is where C writes a selection: an array passed to C would move to the heap
	// on every call.
	spans [2 * selectionPieces]C.double
}

var (
	sharedEngine     *TextEngine
	sharedEngineOnce sync.Once
)

func sharedTextEngine() *TextEngine {
	sharedEngineOnce.Do(func() { sharedEngine = newTextEngine() })
	return sharedEngine
}

// newTextEngine is an engine that starts at the weight the system's own text has:
// the user's font smoothing, read once at creation (viva_text_system_thickening).
// SetFontThickening is the application's choice from then on.
func newTextEngine() *TextEngine {
	engine := &TextEngine{cache: textcache.New(lineCacheLimit, func(line *C.viva_text_line) { C.viva_text_line_release(line) })}
	C.viva_text_set_thickening(C.viva_text_system_thickening())
	return engine
}

// SharedTextEngine is the engine the darwin backend draws with.
func SharedTextEngine() *TextEngine { return sharedTextEngine() }

var _ gfx.FontFamilyAware = (*TextEngine)(nil)
var _ gfx.FontFallbackAware = (*TextEngine)(nil)
var _ gfx.TextLanguageAware = (*TextEngine)(nil)
var _ gfx.FontWeightAware = (*TextEngine)(nil)
var _ gfx.MonoWeightAware = (*TextEngine)(nil)
var _ gfx.FontThickener = (*TextEngine)(nil)
var _ gfx.TextRasterizer = (*TextEngine)(nil)
var _ gfx.MonoCellEngine = (*TextEngine)(nil)
var _ gfx.FaceTextEngine = (*TextEngine)(nil)

// SetFontFamily implements gfx.FontFamilyAware: the family the interface's text is
// shaped in, "" for the system font. The name is told to C, which holds it for
// every font it creates, and everything shaped with another family is forgotten.
func (engine *TextEngine) SetFontFamily(family string) {
	family = strings.TrimSpace(family)
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	if family == engine.family {
		return
	}
	engine.family = family
	name := C.CString(family)
	defer C.free(unsafe.Pointer(name))
	C.viva_text_set_family(name)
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
// prepended before CoreText's language/system cascade list.
func (engine *TextEngine) SetFontFallbacks(families ...string) {
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	var cNames []*C.char
	for _, raw := range families {
		name := validFallbackFamily(raw)
		if name == "" {
			continue
		}
		cNames = append(cNames, C.CString(name))
	}
	defer func() {
		for _, p := range cNames {
			C.free(unsafe.Pointer(p))
		}
	}()
	var ptr **C.char
	if len(cNames) > 0 {
		ptr = &cNames[0]
	}
	if C.viva_text_set_interface_fallbacks(ptr, C.int(len(cNames))) == 0 {
		return
	}
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

// SetTextLanguage implements gfx.TextLanguageAware: the language the text is
// written in, as a BCP 47 tag, or "" for the system's own. The name is told to C,
// which builds the fallback cascade for that language, and everything shaped in
// another language is forgotten.
func (engine *TextEngine) SetTextLanguage(language string) {
	language = strings.TrimSpace(language)
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	name := C.CString(language)
	defer C.free(unsafe.Pointer(name))
	if C.viva_text_set_language(name) == 0 {
		return
	}
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
}

// SetFontWeights implements gfx.FontWeightAware: the OS/2 weights the interface's
// main and bold text are drawn at, or 0 for the engine's own. Everything shaped at
// another weight is forgotten and the generation moves on.
func (engine *TextEngine) SetFontWeights(main, bold int) {
	if C.viva_text_set_interface_weights(C.int(main), C.int(bold)) == 0 {
		return
	}
	engine.mutex.Lock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
	engine.mutex.Unlock()
}

// SetMonoWeights implements gfx.MonoWeightAware: the OS/2 weights the terminal's
// regular text and its bold runs are drawn at, or 0 for the engine's own. What was
// shaped or measured at another weight is forgotten and the generation moves on, so
// the cells the canvas measured are measured again.
func (engine *TextEngine) SetMonoWeights(main, bold int) {
	if C.viva_text_set_mono_weights(C.int(main), C.int(bold)) == 0 {
		return
	}
	engine.mutex.Lock()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
	engine.mutex.Unlock()
}

// SetFontThickening implements gfx.FontThickener: CoreText's font smoothing draws the
// text with a thicker stroke, and off leaves the font's own outlines. The engine starts
// at the weight the system's own text has, the user's font smoothing, and a change moves
// the generation on, so pictures made with the old weight are drawn again; the shaped
// lines themselves do not change.
func (engine *TextEngine) SetFontThickening(on bool) {
	if C.viva_text_set_thickening(C.int(boolInt(on))) != 0 {
		engine.generation.Add(1)
	}
}

// MonoCell implements gfx.MonoCellEngine: the cell of the face's own font, which is the
// cell a terminal is laid out on and stands on.
func (engine *TextEngine) MonoCell(size float32, face gfx.MonoFace) gfx.MonoCellMetrics {
	metrics, err := measureMonoMetrics(size, face)
	if err != nil {
		return gfx.MonoCellMetrics{}
	}
	return gfx.MonoCellMetrics{Advance: metrics.Width, Ascent: metrics.Ascent, Descent: metrics.Descent, LineGap: metrics.Leading, Rule: metrics.Rule, HeavyRule: metrics.HeavyRule}
}

// FontGeneration implements gfx.FontFamilyAware.
func (engine *TextEngine) FontGeneration() uint32 { return engine.generation.Load() }

// Reset forgets every shaped line, for a change of the system font or of the display
// that would shape them differently.
func (engine *TextEngine) Reset() {
	engine.mutex.Lock()
	C.viva_forget_font_faces()
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
	engine.mutex.Unlock()
}

// line is the shaped line for value; the cache owns it and the lock must be held.
func (engine *TextEngine) line(value string, size, weight float32) *C.viva_text_line {
	return engine.lineFace(value, size, weight, false, false, 0)
}

func (engine *TextEngine) lineStyle(value string, size, weight float32, italic bool) *C.viva_text_line {
	return engine.lineFace(value, size, weight, italic, false, 0)
}

func (engine *TextEngine) lineFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) *C.viva_text_line {
	cache := engine.cache
	if italic {
		if engine.italicCache == nil {
			engine.italicCache = textcache.New(lineCacheLimit, func(line *C.viva_text_line) { C.viva_text_line_release(line) })
		}
		cache = engine.italicCache
	}
	key := textcache.Key{Value: value, Size: size, Weight: weight, Face: textcache.PackFace(uint16(face), tabular)}
	if line, ok := cache.Get(key); ok {
		return line
	}
	if face != 0 {
		syncMonoFamilies()
	}
	var data *C.uchar
	if len(value) > 0 {
		data = (*C.uchar)(unsafe.Pointer(unsafe.StringData(value)))
	}
	var styleFlags C.int
	if italic {
		styleFlags |= C.VIVA_TEXT_STYLE_ITALIC
	}
	if tabular {
		styleFlags |= C.VIVA_TEXT_STYLE_TABULAR
	}
	line := C.viva_text_line_create_face(data, C.size_t(len(value)), C.double(size), C.double(weight), styleFlags, C.int(face))
	if line == nil {
		return nil
	}
	cache.Put(key, line)
	return line
}

// retainedLine is line for a caller outside the lock, with a reference of its own.
func (engine *TextEngine) retainedLine(value string, size, weight float32) *C.viva_text_line {
	engine.mutex.Lock()
	line := engine.line(value, size, weight)
	C.viva_text_line_retain(line)
	engine.mutex.Unlock()
	return line
}

func (engine *TextEngine) retainedLineStyle(value string, size, weight float32, italic bool) *C.viva_text_line {
	return engine.retainedLineFace(value, size, weight, italic, false, 0)
}

func (engine *TextEngine) retainedLineFace(value string, size, weight float32, italic, tabular bool, face gfx.FontFace) *C.viva_text_line {
	engine.mutex.Lock()
	line := engine.lineFace(value, size, weight, italic, tabular, face)
	C.viva_text_line_retain(line)
	engine.mutex.Unlock()
	return line
}

// Width implements gfx.TextEngine.
func (engine *TextEngine) Width(value string, size, weight float32) float32 {
	if value == "" || size <= 0 {
		return 0
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.line(value, size, weight)
	if line == nil {
		return 0
	}
	return float32(line.width)
}

func (engine *TextEngine) WidthStyle(value string, size, weight float32, italic bool) float32 {
	return engine.WidthFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic})
}

func (engine *TextEngine) WidthFace(value string, style gfx.TextStyle) float32 {
	if value == "" || style.Size <= 0 {
		return 0
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return 0
	}
	return float32(line.width)
}

// RasterizeText implements gfx.TextRasterizer with the same CoreText shaped line
// the engine measures and the native label renderer draws.
func (engine *TextEngine) RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error) {
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width > int(^uint(0)>>1)/4 || height > int(^uint(0)>>1)/(width*4) {
		return gfx.Bitmap{}, fmt.Errorf("darwin: invalid text bitmap size")
	}
	if scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return gfx.Bitmap{}, fmt.Errorf("darwin: invalid text rasterization scale")
	}
	if !validTextSize(style.Size) {
		return gfx.Bitmap{}, fmt.Errorf("darwin: invalid text rasterization size")
	}
	if value == "" {
		// An empty line is a transparent bitmap of the size asked for, which is
		// what the other backends return: a caller can then treat "no glyphs" the
		// same way everywhere instead of distinguishing an empty bitmap.
		return transparentBitmap(width, height), nil
	}

	engine.mutex.Lock()
	line := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line != nil {
		C.viva_text_line_retain(line)
	}
	engine.mutex.Unlock()
	if line == nil {
		return gfx.Bitmap{}, fmt.Errorf("darwin: shape text for rasterization")
	}
	defer C.viva_text_line_release(line)

	pixels := make([]byte, width*height*4)
	status := C.viva_text_line_rasterize(
		line,
		C.double(style.Size),
		C.double(scale),
		C.size_t(width),
		C.size_t(height),
		C.double(style.Color.Red),
		C.double(style.Color.Green),
		C.double(style.Color.Blue),
		C.double(style.Color.Alpha),
		(*C.uchar)(unsafe.Pointer(&pixels[0])),
	)
	if status != 0 {
		return gfx.Bitmap{}, fmt.Errorf("darwin: rasterize text")
	}
	return gfx.Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4}, nil
}

// validTextSize reports whether size is a font size the text system can shape
// with, matching the check the label paths make before asking for a line.
func validTextSize(size float32) bool {
	return size > 0 && !math.IsNaN(float64(size)) && !math.IsInf(float64(size), 0)
}

// transparentBitmap is an all-zero premultiplied BGRA bitmap of the given size:
// what a line with nothing to draw leaves behind.
func transparentBitmap(width, height int) gfx.Bitmap {
	return gfx.Bitmap{Pix: make([]byte, width*height*4), Width: width, Height: height, Stride: width * 4}
}

// Caret implements gfx.TextEngine.
func (engine *TextEngine) Caret(value string, size, weight float32, offset int) float32 {
	return engine.CaretStyle(value, size, weight, false, offset)
}

func (engine *TextEngine) CaretStyle(value string, size, weight float32, italic bool, offset int) float32 {
	return engine.CaretFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, offset)
}

func (engine *TextEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	if value == "" || style.Size <= 0 {
		return 0
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return 0
	}
	return float32(C.viva_text_line_caret(line, C.size_t(utf16Offset(value, offset))))
}

// Selection implements gfx.TextEngine.
func (engine *TextEngine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	return engine.SelectionStyle(dst, value, size, weight, false, start, end)
}

func (engine *TextEngine) SelectionStyle(dst []gfx.TextSpan, value string, size, weight float32, italic bool, start, end int) []gfx.TextSpan {
	return engine.SelectionFace(dst, value, gfx.TextStyle{Size: size, Weight: weight, Italic: italic}, start, end)
}

func (engine *TextEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	if value == "" || style.Size <= 0 {
		return append(dst, gfx.TextSpan{})
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return append(dst, gfx.TextSpan{})
	}
	count := int(C.viva_text_line_selection(line, C.size_t(utf16Offset(value, start)), C.size_t(utf16Offset(value, end)), &engine.spans[0], selectionPieces))
	for piece := 0; piece < count; piece++ {
		dst = append(dst, gfx.TextSpan{X: float32(engine.spans[2*piece]), Width: float32(engine.spans[2*piece+1])})
	}
	return dst
}

// OffsetAt implements gfx.TextEngine.
func (engine *TextEngine) OffsetAt(value string, size, weight, x float32) int {
	return engine.OffsetAtStyle(value, size, weight, false, x)
}

// HitAt reports the selected CoreText boundary and the caret edge nearest x.
func (engine *TextEngine) HitAt(value string, size, weight, x float32) gfx.TextHit {
	return engine.HitFace(value, gfx.TextStyle{Size: size, Weight: weight}, x)
}

func (engine *TextEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	if value == "" || style.Size <= 0 {
		return gfx.TextHit{}
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.lineFace(value, style.Size, style.Weight, style.Italic, style.TabularNums, style.Face)
	if line == nil {
		return gfx.TextHit{}
	}
	hit := C.viva_text_line_hit_at(line, C.double(x))
	return gfx.TextHit{Offset: byteOffset(value, int(hit.index)), X: float32(hit.x)}
}

// FittedMonoCarets measures boundaries in the same fitted font used by a
// shaped grid label. The cache for proportional text is not used for this.
func (engine *TextEngine) FittedMonoCarets(dst []gfx.FittedMonoCaret, value string, style gfx.TextStyle, span float32) ([]gfx.FittedMonoCaret, bool) {
	if value == "" || !validTextSize(style.Size) || style.Italic || !validTextSize(span) {
		return dst, false
	}
	var scratch [64]C.viva_fitted_mono_caret
	native := scratch[:0]
	units := 0
	start := len(dst)
	for at := 0; ; {
		dst = append(dst, gfx.FittedMonoCaret{Offset: at})
		native = append(native, C.viva_fitted_mono_caret{index: C.size_t(units)})
		if at == len(value) {
			break
		}
		next := grapheme.Next(value, at)
		for _, r := range value[at:next] {
			units += utf16Units(r)
		}
		at = next
	}
	bytes := (*C.uchar)(unsafe.Pointer(unsafe.StringData(value)))
	if C.viva_fitted_mono_carets(bytes, C.size_t(len(value)), C.double(style.Size), C.double(style.Weight), C.int(style.MonoFace), C.double(span), &native[0], C.size_t(len(native))) == 0 {
		return dst[:start], false
	}
	for i, caret := range native {
		dst[start+i].Leading, dst[start+i].Trailing = float32(caret.leading), float32(caret.trailing)
	}
	return dst, true
}

func (engine *TextEngine) OffsetAtStyle(value string, size, weight float32, italic bool, x float32) int {
	if value == "" || size <= 0 {
		return 0
	}
	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	line := engine.lineStyle(value, size, weight, italic)
	if line == nil {
		return 0
	}
	return byteOffset(value, int(C.viva_text_line_index_at(line, C.double(x))))
}

// utf16Offset is the number of UTF-16 units CoreText counts before byte offset of value;
// the offset is clamped to the string and moved back to the start of the character it
// falls inside.
func utf16Offset(value string, offset int) int {
	offset = max(0, min(offset, len(value)))
	for offset > 0 && offset < len(value) && !utf8.RuneStart(value[offset]) {
		offset--
	}
	units := 0
	for _, r := range value[:offset] {
		units += utf16Units(r)
	}
	return units
}

// byteOffset is the byte offset of value at UTF-16 unit index, or len(value) past its end.
func byteOffset(value string, index int) int {
	units := 0
	for offset, r := range value {
		if units >= index {
			return offset
		}
		units += utf16Units(r)
	}
	return len(value)
}

func utf16Units(r rune) int {
	if r >= 0x10000 && r != utf8.RuneError {
		return 2
	}
	return 1
}
