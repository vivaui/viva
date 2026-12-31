package gfx

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/internal/grapheme"
	"github.com/vivaui/viva/internal/linebreak"
	"github.com/vivaui/viva/internal/textmetrics"
	"github.com/vivaui/viva/internal/uniprops"
)

// WrapLines breaks value into lines no wider than width at font size size and
// weight (TextStyle.Weight) and appends them to dst, at most maxLines of them.
//
// Where a line may break follows UAX #14 (internal/linebreak): after spaces, hyphens and
// most punctuation as the standard's pair rules say, between ideographs, kana and
// emoji with the line-start and line-end rules of East Asian typesetting, between the
// syllables of the dictionary-less scripts (Thai, Lao, Khmer, Myanmar) at the places their
// writing allows, and at a newline in the text (a trailing CR is dropped). Two
// tailorings: Hangul syllables break at spaces as Korean text is set (a Korean word is
// kept whole when it fits a line), and a word wider than a whole line (a URL, a path, a
// hash) breaks after the last / \ - _ . & ? = that fits and failing that after the last
// grapheme cluster (UAX #29) that fits, so a base with its marks, an emoji sequence, a
// flag, a conjunct is never split.
//
// A line always holds at least one character, however narrow the width. When the
// text needs more than maxLines, the last line ends with an ellipsis. The
// lines are slices of value, so wrapping text that fits builds no strings; only
// the ellipsized last line is new (see WrapLinesCached). Draw the result one
// Label per line.
//
//	lines := canvas.WrapLines(scratch[:0], message, 12, gfx.WeightRegular, bounds.Width, 3)
//	for index, line := range lines {
//		canvas.Label(line, gfx.Rect{X: bounds.X, Y: bounds.Y + float32(index)*17, Width: bounds.Width, Height: 17}, style)
//	}
//
// Widths are measured at weight, the one the lines are drawn with: a heavier
// line is wider.
func (canvas *Canvas) WrapLines(dst []string, value string, size, weight, width float32, maxLines int) []string {
	return canvas.WrapLinesCached(dst, value, size, weight, width, maxLines, nil)
}

// WrapLinesMeasured is WrapLines with the width needed by the new lines. It
// returns the widest line for text that fits using its explicit line breaks,
// or the available width if the text had to wrap or be truncated.
func (canvas *Canvas) WrapLinesMeasured(dst []string, value string, size, weight, width float32, maxLines int) ([]string, float32) {
	return canvas.wrapLines(dst, value, lineFont{size: size, weight: weight}, width, maxLines, nil)
}

// EllipsisCache remembers the ellipsized last line of one wrapped text, so that
// wrapping the same text at the same width again, frame after frame, builds no
// string. The zero value is ready; keep one for each text that is wrapped every
// frame. Wrapping something else simply replaces what it holds.
type EllipsisCache struct {
	line       string
	font       lineFont
	width      float32
	result     string
	filled     bool
	truncated  bool   // the most recent wrapping stopped at its line limit
	generation uint32 // the canvas's FontGeneration when result was cut
}

// Truncated reports whether the last WrapLinesCached or WrapLinesStyle call
// using cache omitted text. A literal ellipsis in the input is not truncation.
func (cache *EllipsisCache) Truncated() bool { return cache != nil && cache.truncated }

// WrapLinesCached is WrapLines that takes the ellipsized last line from cache when
// it is the one wanted, and stores it there when it is not. A nil cache builds the
// string every time.
func (canvas *Canvas) WrapLinesCached(dst []string, value string, size, weight, width float32, maxLines int, cache *EllipsisCache) []string {
	lines, _ := canvas.wrapLines(dst, value, lineFont{size: size, weight: weight}, width, maxLines, cache)
	return lines
}

// WrapLinesStyle is WrapLinesCached for lines drawn in style, each measured as
// TextWidthStyle measures it: a style.Mono text breaks where the cells of its face fill
// width, a wide character taking two cells and a combining mark none, and its last line is
// cut to the cells left beside the ellipsis; a style.Italic one is measured in the italic
// face. Where a line may break is as WrapLines says. Only Size, Weight, Italic, Mono and
// Face and MonoFace of the style matter.
//
//	style := gfx.TextStyle{Size: 12, Mono: true, Color: muted}
//	lines := canvas.WrapLinesStyle(scratch[:0], commitSubject, style, bounds.Width, 3, &cache)
//	for index, line := range lines {
//		canvas.Label(line, gfx.Rect{X: bounds.X, Y: bounds.Y + float32(index)*17, Width: bounds.Width, Height: 17}, style)
//	}
func (canvas *Canvas) WrapLinesStyle(dst []string, value string, style TextStyle, width float32, maxLines int, cache *EllipsisCache) []string {
	lines, _ := canvas.wrapLines(dst, value, fontOf(style), width, maxLines, cache)
	return lines
}

// lineFont keeps the size, weight, slant, numeral style and applicable face of a TextStyle.
type lineFont struct {
	size, weight          float32
	italic, tabular, mono bool
	face                  uint16
}

func fontOf(style TextStyle) lineFont {
	font := lineFont{size: style.Size, weight: style.Weight, italic: style.Italic, tabular: style.TabularNums, mono: style.Mono}
	if style.Mono {
		font.face = uint16(style.MonoFace)
	} else {
		font.face = uint16(style.Face)
	}
	return font
}

// widthIn is how wide value is in font, as TextWidthStyle measures it; a plain font is
// measured as TextWidthWeight measures it.
func (canvas *Canvas) widthIn(value string, font lineFont) float32 {
	if !font.mono && !font.italic && !font.tabular && font.face == 0 {
		return canvas.TextWidthWeight(value, font.size, font.weight)
	}
	return canvas.TextWidthStyle(value, TextStyle{Size: font.size, Weight: font.weight, Italic: font.italic, TabularNums: font.tabular, Mono: font.mono, Face: FontFace(font.face), MonoFace: MonoFace(font.face)})
}

// wrapLines is WrapLinesStyle in font.
func (canvas *Canvas) wrapLines(dst []string, value string, font lineFont, width float32, maxLines int, cache *EllipsisCache) ([]string, float32) {
	if cache != nil {
		cache.truncated = false
	}
	if maxLines <= 0 || width <= 0 {
		return dst, 0
	}
	first := len(dst)
	var usedWidth float32
	for value != "" {
		line, rest := splitLine(value)
		more := rest != "" // another paragraph follows
		for {
			line = trimSpaceRight(line)
			last := len(dst)-first == maxLines-1
			fit, fits, lineWidth := fitPrefix(canvas, line, font, width)
			if fits && !(last && more) {
				usedWidth = max(usedWidth, lineWidth)
				dst = append(dst, line)
				break
			}
			if last {
				if cache != nil {
					cache.truncated = true
				}
				return append(dst, canvas.ellipsizeCached(line, font, width, cache)), width
			}
			usedWidth = width
			cut := breakPoint(line, fit)
			dst = append(dst, trimSpaceRight(line[:cut]))
			if line = trimSpaceLeft(line[cut:]); line == "" {
				break
			}
		}
		value = rest
	}
	return dst, usedWidth
}

// FitLine is line when it fits width at font size size and weight (TextStyle.Weight),
// else its start ending in an ellipsis, cut as WrapLines cuts the last line; nothing
// when width leaves no room. It is the one-line text of a table cell or a list row,
// and draws as one Label.
//
// A cut line is remembered by the canvas, so painting the same cell at the same width
// again, frame after frame, builds no string: only the first paint of a line, or one
// that another line of the same slot replaced, allocates. Lines longer than 512 bytes
// are cut afresh every time.
func (canvas *Canvas) FitLine(line string, size, weight, width float32) string {
	if width <= 0 {
		return ""
	}
	if canvas.TextWidthWeight(line, size, weight) <= width {
		return line
	}
	return canvas.cutLine(line, lineFont{size: size, weight: weight}, width, false)
}

// FitLineMiddle is line when it fits width at font size size and weight (TextStyle.Weight),
// else line with an ellipsis where its middle was: both ends stay visible, sharing
// the room as evenly as whole characters allow, and nothing when width leaves no
// room. It is FitLine for a row whose end is as telling as its start, such as the
// path of a file or a candidate that differs from its neighbours only at the end.
//
// A cut line is remembered by the canvas exactly as FitLine remembers one.
func (canvas *Canvas) FitLineMiddle(line string, size, weight, width float32) string {
	if width <= 0 {
		return ""
	}
	if canvas.TextWidthWeight(line, size, weight) <= width {
		return line
	}
	return canvas.cutLine(line, lineFont{size: size, weight: weight}, width, true)
}

// cutLine is ellipsize (or ellipsizeMiddle) remembered by the canvas: the same
// line in the same font at the same width is cut once, so a control that shows
// it again frame after frame builds no string. Lines longer than fitMemoMaxLine
// are cut afresh every time, since remembering them would hold a document open
// on the canvas.
func (canvas *Canvas) cutLine(line string, font lineFont, width float32, middle bool) string {
	if len(line) > fitMemoMaxLine {
		if middle {
			return canvas.ellipsizeMiddle(line, font, width)
		}
		return canvas.ellipsize(line, font, width)
	}
	hash := uint32(2166136261)
	for index := 0; index < len(line); index++ {
		hash = (hash ^ uint32(line[index])) * 16777619
	}
	// Mix every byte: integer widths usually have identical low float bits.
	// Hashing the whole word at once sends the same label at distinct widths
	// to the same slot, making an input and its popup evict each other.
	// The face and the Mono and Italic flags go in too, so a Mono and a proportional
	// line of the same text do not evict each other either, and the middle cut has a
	// flag of its own so an end cut and a middle cut of one line keep apart.
	style := uint32(font.face) << 4
	if font.mono {
		style |= 1
	}
	if font.italic {
		style |= 2
	}
	if middle {
		style |= 4
	}
	if font.tabular {
		style |= 8
	}
	for _, bits := range [4]uint32{math.Float32bits(width), math.Float32bits(font.size), math.Float32bits(font.weight), style} {
		for shift := uint(0); shift < 32; shift += 8 {
			hash = (hash ^ uint32(byte(bits>>shift))) * 16777619
		}
	}
	if canvas.fits == nil {
		canvas.fits = make([]fitEntry, fitMemoSize)
	}
	entry := &canvas.fits[hash&(fitMemoSize-1)]
	generation := canvas.FontGeneration()
	if entry.result == "" || entry.font != font || entry.width != width || entry.line != line || entry.middle != middle || entry.generation != generation {
		result := canvas.ellipsize(line, font, width)
		if middle {
			result = canvas.ellipsizeMiddle(line, font, width)
		}
		*entry = fitEntry{line: line, result: result, font: font, width: width, middle: middle, generation: generation}
	}
	return entry.result
}

// fitEntry is one remembered cut line of FitLine.
type fitEntry struct {
	line, result string
	font         lineFont
	width        float32
	middle       bool   // result is a middle cut, not an end cut
	generation   uint32 // the canvas's FontGeneration when result was cut
}

const (
	fitMemoSize    = 512 // a power of two: the slot is the hash masked
	fitMemoMaxLine = 512
)

func (canvas *Canvas) ellipsizeCached(line string, font lineFont, width float32, cache *EllipsisCache) string {
	if cache == nil {
		// No caller-owned cache: the canvas remembers the cut instead, so a
		// control that wraps the same text every frame builds no string. This is
		// the same memo FitLine uses, and it is what keeps a text field whose
		// placeholder is wider than the field from allocating on every paint.
		return canvas.cutLine(line, font, width, false)
	}
	generation := canvas.FontGeneration()
	if !cache.filled || cache.font != font || cache.width != width || cache.line != line || cache.generation != generation {
		cache.line, cache.font, cache.width, cache.generation = line, font, width, generation
		cache.result, cache.filled = canvas.ellipsize(line, font, width), true
	}
	return cache.result
}

// splitLine cuts value at its first newline.
func splitLine(value string) (line, rest string) {
	line, rest = value, ""
	for index := 0; index < len(value); index++ {
		if value[index] == '\n' {
			line, rest = value[:index], value[index+1:]
			break
		}
	}
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return line, rest
}

// wrapProbe is the first prefix, in bytes, fitPrefix measures: a few words, so a
// short line is measured once and a long one in a few doublings.
const wrapProbe = 64

// lineMeasure is what wrapping asks of whatever measures the lines: how wide a line is in a
// font. A canvas measures with its text engine; referenceMeasure with the reference metrics.
type lineMeasure interface {
	widthIn(value string, font lineFont) float32
}

// referenceMeasure measures a line with the reference metrics, as a canvas without a
// text engine does: no shaping, so it is cheap however many lines it measures.
type referenceMeasure struct{}

func (referenceMeasure) widthIn(value string, font lineFont) float32 {
	if font.mono {
		return float32(monoTextCells(value)) * (font.size * textmetrics.MonoAdvance)
	}
	if font.tabular {
		return textmetrics.WidthTabular(value, font.size, font.weight)
	}
	return textmetrics.Width(value, font.size, font.weight)
}

// fitPrefix finds the longest prefix that fits, dropping trailing spaces.
// If the whole line fits, it also returns that line's measured width. Prefix
// probes grow exponentially, then bisect the last interval once a probe fails.
func fitPrefix(measure lineMeasure, line string, font lineFont, width float32) (fit int, all bool, lineWidth float32) {
	lo, hi := 0, len(line) // line[:lo] fits (the empty prefix does); line[:hi] does not once a probe failed
	for step := wrapProbe; ; step *= 2 {
		probe := runeFloor(line, lo+step)
		measured := measure.widthIn(trimSpaceRight(line[:probe]), font)
		if measured > width {
			hi = probe
			break
		}
		if lo = probe; lo == len(line) {
			return lo, true, measured
		}
	}
	for hi-lo > 1 {
		mid := runeFloor(line, (lo+hi)/2)
		if mid <= lo {
			_, w := utf8.DecodeRuneInString(line[lo:])
			if mid = lo + w; mid >= hi {
				break
			}
		}
		if measure.widthIn(trimSpaceRight(line[:mid]), font) <= width {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo, false, 0
}

// breakPoint is where to cut line, whose longest prefix that fits ends at fit
// (see fitPrefix), so the first part fits: at the last UAX #14 break opportunity
// that fits; else, between Hangul syllables or, for a word wider than the line,
// after the last path or hyphen separator that fits, whichever fits more; else
// after the last whole grapheme cluster that fits, but never before the first one.
func breakPoint(line string, fit int) int {
	lo := fit
	limit := clusterFloor(line, lo)
	var strong, weak int
	var scanner linebreak.Scanner
	scanner.Fallback = true
	scanner.Init(line)
	for end, kind, ok := scanner.Next(); ok && end <= limit && end < len(line); end, kind, ok = scanner.Next() {
		if before := trimSpaceRight(line[:end]); before == "" || strings.Trim(before, "-") == "" {
			continue // nothing before it, or only the dashes of an option such as --verbose
		}
		switch {
		case kind == linebreak.Mandatory:
			return end
		case betweenHangul(line, end):
			weak = end
		default:
			strong = end
		}
	}
	if strong > 0 {
		return strong
	}
	var prev, prev2 rune
	seenText := false
	for index, r := range line {
		if index > limit {
			break
		}
		if index > 0 && seenText && breaksInToken(prev2, prev, r) && grapheme.Boundary(line, index) {
			weak = max(weak, index)
		}
		if r != ' ' {
			seenText = true
		}
		prev2, prev = prev, r
	}
	switch {
	case weak > 0:
		return weak
	case limit > 0:
		return limit
	}
	// Not even the first character fits: it gets the line to itself.
	return nextCluster(line, 0)
}

// betweenHangul reports whether the break at end separates two Hangul syllables or jamo.
func betweenHangul(line string, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(line[:end])
	after, _ := utf8.DecodeRuneInString(line[end:])
	return isHangul(before) && isHangul(after)
}

func isHangul(r rune) bool {
	switch uniprops.LineBreak(r) {
	case uniprops.LBH2, uniprops.LBH3, uniprops.LBJL, uniprops.LBJV, uniprops.LBJT:
		return true
	}
	return false
}

// breaksInToken reports whether a long word may be cut between prev and next:
// after a path or hyphen separator that has something before it and a letter or
// digit after it.
func breaksInToken(prev2, prev, next rune) bool {
	switch prev {
	case '/', '\\', '_', '.', '&', '?', '=', '-':
	default:
		return false
	}
	if prev2 == 0 || prev2 == ' ' || prev == '-' && prev2 == '-' {
		return false
	}
	if next == ' ' || next == prev || closesLine(next) && next != '.' || nonStarter(next) {
		return false
	}
	if prev == '.' && next >= '0' && next <= '9' {
		return false // 1.5, 10.0.0.1
	}
	return true
}

// ellipsize ends line with an ellipsis, shortening it as far as it takes to
// fit width, never inside a character (a base with its marks, an emoji sequence).
func (canvas *Canvas) ellipsize(line string, font lineFont, width float32) string {
	// Find, by bisection on the width of the prefix alone, the longest prefix that
	// leaves room for the ellipsis; only the winner is built as a string.
	room := width - canvas.widthIn("…", font)
	lo, hi := 0, len(line) // the answer is the largest character boundary in [lo, hi] whose prefix fits
	for lo < hi {
		mid := clusterFloor(line, (lo+hi+1)/2)
		if mid <= lo { // no boundary in the upper half: try the next one after lo
			if mid = nextCluster(line, lo); mid > hi {
				break
			}
		}
		if canvas.widthIn(trimSpaceRight(line[:mid]), font) <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	// Shaping can make prefix plus ellipsis wider than the sum of their widths: check
	// the real string, and give up a character at a time if it does not fit.
	for end := lo; end > 0; {
		if candidate := trimSpaceRight(line[:end]) + "…"; canvas.widthIn(candidate, font) <= width {
			return candidate
		}
		end = prevCluster(line, end)
	}
	return "…"
}

// ellipsizeMiddle keeps both ends of line and stands an ellipsis where the
// middle was, shortening it as far as it takes to fit width. The ends share the
// room as evenly as whole characters allow, the end taking the odd character,
// and neither is cut inside a character (a base with its marks, an emoji
// sequence).
func (canvas *Canvas) ellipsizeMiddle(line string, font lineFont, width float32) string {
	room := width - canvas.widthIn("…", font)
	if room <= 0 {
		return "…"
	}
	// The ends keep the largest total that fits, half the room each with the
	// odd byte going to the end, and bisection measures only the few strings
	// those cuts need. The whole line does not fit, so it is not offered.
	end, start := 0, len(line)
	for lo, hi := 0, len(line)-1; lo <= hi; {
		kept := (lo + hi) / 2
		prefixEnd := clusterFloor(line, kept/2)
		suffixStart := clusterCeil(line, len(line)-(kept-kept/2))
		if prefixEnd > suffixStart {
			prefixEnd, suffixStart = suffixStart, prefixEnd
		}
		if canvas.widthIn(line[:prefixEnd]+"…"+line[suffixStart:], font) <= width {
			end, start = prefixEnd, suffixStart
			lo = kept + 1
		} else {
			hi = kept - 1
		}
	}
	// Shaping can make the pieces wider together than apart: check the real
	// string, and give up a character at a time until it fits.
	for {
		if candidate := trimSpaceRight(line[:end]) + "…" + trimSpaceLeft(line[start:]); canvas.widthIn(candidate, font) <= width {
			return candidate
		}
		if end == 0 && start == len(line) {
			return "…"
		}
		if end > 0 {
			end = prevCluster(line, end)
		} else {
			start = nextCluster(line, start)
		}
	}
}

// runeFloor is the largest rune boundary of value at or before i.
func runeFloor(value string, i int) int {
	if i >= len(value) {
		return len(value)
	}
	for i > 0 && !utf8.RuneStart(value[i]) {
		i--
	}
	return i
}

// clusterFloor is the largest character boundary of value at or before i: a
// place where no combining mark, variation selector, joiner or second half of a
// flag follows.
func clusterFloor(value string, i int) int {
	i = runeFloor(value, i)
	for i > 0 && i < len(value) && !clusterBoundary(value, i) {
		_, w := utf8.DecodeLastRuneInString(value[:i])
		i -= w
	}
	return i
}

// clusterCeil is the smallest character boundary of value at or after i.
func clusterCeil(value string, i int) int {
	i = runeFloor(value, max(i, 0))
	for i < len(value) && !clusterBoundary(value, i) {
		_, w := utf8.DecodeRuneInString(value[i:])
		i += w
	}
	return i
}

// GraphemeStart returns the nearest whole-character byte boundary at or before
// offset, clamped to value. It handles combining marks and emoji sequences.
func GraphemeStart(value string, offset int) int {
	return clusterFloor(value, min(max(offset, 0), len(value)))
}

// nextCluster is the end of the character that starts at i.
func nextCluster(value string, i int) int {
	if i >= len(value) {
		return len(value)
	}
	_, w := utf8.DecodeRuneInString(value[i:])
	for i += w; i < len(value) && !clusterBoundary(value, i); i += w {
		_, w = utf8.DecodeRuneInString(value[i:])
	}
	return i
}

// prevCluster is the start of the character that ends at end.
func prevCluster(value string, end int) int {
	_, w := utf8.DecodeLastRuneInString(value[:end])
	end -= w
	for end > 0 && !clusterBoundary(value, end) {
		_, w = utf8.DecodeLastRuneInString(value[:end])
		end -= w
	}
	return end
}

// clusterBoundary reports whether value may be cut at i (0 < i < len(value))
// without splitting a character as a reader sees it: UAX #29 extended grapheme
// clusters, so a mark, a variation selector, an emoji sequence, a flag or an Indic
// conjunct stays whole.
func clusterBoundary(value string, i int) bool { return grapheme.Boundary(value, i) }

func trimSpaceRight(value string) string {
	for len(value) > 0 && value[len(value)-1] == ' ' {
		value = value[:len(value)-1]
	}
	return value
}

func trimSpaceLeft(value string) string {
	for len(value) > 0 && value[0] == ' ' {
		value = value[1:]
	}
	return value
}

// closesLine reports whether r is punctuation that may not start a line.
func closesLine(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '！', '？', '）', '」', '』', '》', '】', '〉', '〕', '〗', '〙', '〛', '］', '｝', '．', '‥', '…', '”', '’', '〟',
		',', '.', ';', ':', '!', '?', ')', ']', '}', '%', '％':
		return true
	}
	return false
}

// nonStarter reports whether r is one of the characters Japanese and Chinese
// typesetting keeps off the start of a line besides closing punctuation: small
// kana, the prolonged sound mark, iteration marks, wave dashes and middle dots.
func nonStarter(r rune) bool {
	switch r {
	case 'ぁ', 'ぃ', 'ぅ', 'ぇ', 'ぉ', 'っ', 'ゃ', 'ゅ', 'ょ', 'ゎ', 'ゕ', 'ゖ',
		'ァ', 'ィ', 'ゥ', 'ェ', 'ォ', 'ッ', 'ャ', 'ュ', 'ョ', 'ヮ', 'ヵ', 'ヶ',
		'ー', 'ｰ', 'ゝ', 'ゞ', 'ヽ', 'ヾ', '々', '〻', '〜', '～', '・', '･', '゠', '‐', '–':
		return true
	}
	return r >= 0x31F0 && r <= 0x31FF || r == 0x3005 || r == 0x303B
}
