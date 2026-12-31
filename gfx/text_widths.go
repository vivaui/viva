package gfx

import (
	"slices"
	"strings"
)

// The canvas needs the width of every laid-out line, while the native engine
// only needs to retain the much larger shaped lines it draws and edits.
// Keys own their bytes: a label may be a tiny slice of an entire document.
// Refreshing a hit must not assign the caller's equal but borrowed key back
// into the map. Keep the mutable measurements in pointer-free slots instead.
type textWidths struct {
	widths       map[textWidthKey]uint32
	slots        []textWidth
	free         uint32 // index + 1, zero for none
	bytes        int
	stamp, fonts uint32
	// misses counts the widths asked of the engine since BeginLayout or the
	// last PrefetchTextWidths.
	misses int
}

type textWidthKey struct {
	value        string
	size, weight float32
	face         FontFace
	italic       bool
	tabular      bool
}

type textWidth struct {
	width float32
	stamp uint32 // next free index + 1 while width is zero
}

const (
	textWidthAge = 64
	// Bound both the index and the copied text, including for a canvas
	// that draws without ever entering layout. A full table still serves
	// hits; overflow measurements go to the engine without flushing it.
	maxTextWidths = 32 << 10
	maxWidthBytes = 2 << 20
)

func (canvas *Canvas) cachedWidth(key textWidthKey) float32 {
	if canvas.widths == nil {
		canvas.widths = new(textWidths)
	}
	w := canvas.widths
	if fonts := canvas.FontGeneration(); fonts != w.fonts {
		*w = textWidths{fonts: fonts}
	}
	if i, ok := w.widths[key]; ok {
		w.slots[i].stamp = w.stamp
		return w.slots[i].width
	}
	var width float32
	switch {
	case key.face != 0 || key.tabular:
		width = canvas.engine.(FaceTextEngine).WidthFace(key.value, TextStyle{Face: key.face, Size: key.size, Weight: key.weight, Italic: key.italic, TabularNums: key.tabular})
	case key.italic:
		width = canvas.engine.(StyledTextEngine).WidthStyle(key.value, key.size, key.weight, true)
	default:
		width = canvas.engine.Width(key.value, key.size, key.weight)
	}
	w.misses++
	if !(width > 0) || key != key || len(w.widths) >= maxTextWidths || len(key.value) > maxWidthBytes-w.bytes {
		return width
	}
	if w.widths == nil {
		w.widths = make(map[textWidthKey]uint32)
	}
	key.value = strings.Clone(key.value)
	w.bytes += len(key.value)
	w.insert(key, textWidth{width: width, stamp: w.stamp})
	return width
}

// store keeps the width of key as cachedWidth does, within the table's bounds.
// A width of zero, an engine's answer for what it cannot measure, is not kept.
func (w *textWidths) store(key textWidthKey, width float32) {
	if !(width > 0) || key != key || len(w.widths) >= maxTextWidths || len(key.value) > maxWidthBytes-w.bytes {
		return
	}
	if w.widths == nil {
		w.widths = make(map[textWidthKey]uint32)
	}
	key.value = strings.Clone(key.value)
	w.bytes += len(key.value)
	w.insert(key, textWidth{width: width, stamp: w.stamp})
}

// BatchWidthEngine is a TextEngine that measures many lines in one call faster
// than in a call each: Windows shapes them on several threads.
type BatchWidthEngine interface {
	// Widths sets widths[i] to the width Width gives values[i], or WidthStyle
	// for an italic style: zero for a line it cannot measure.
	Widths(widths []float32, values []string, size, weight float32, italic bool)
}

// TextWidthLine is a line PrefetchTextWidths measures, in the style
// TextWidthWeight, or TextWidthStyle for an italic line, measures it in.
type TextWidthLine struct {
	Value        string
	Size, Weight float32
	Italic       bool
}

// prefetchFloor is the fewest new lines of one style worth measuring together:
// fewer are left to the calls that need them, which measure them as fast.
const prefetchFloor = 64

// TextWidthMisses is how many widths the canvas has asked its text engine for
// since BeginLayout or the last PrefetchTextWidths: the lines a layout met that
// the canvas had not measured.
func (canvas *Canvas) TextWidthMisses() int {
	if canvas.widths == nil {
		return 0
	}
	return canvas.widths.misses
}

// PrefetchTextWidths measures together the lines the canvas has not measured,
// so that the calls a layout then makes for them find their widths. It measures
// only on an engine that measures many lines at once (BatchWidthEngine) and only
// as many lines of one style as are worth it, leaving the rest to those calls:
// the widths it keeps are the ones they would have measured.
func (canvas *Canvas) PrefetchTextWidths(lines []TextWidthLine) {
	if canvas.widths != nil {
		canvas.widths.misses = 0
	}
	batch, ok := canvas.engine.(BatchWidthEngine)
	if !ok || canvas.measurer != nil || len(lines) < prefetchFloor {
		return
	}
	if canvas.widths == nil {
		canvas.widths = new(textWidths)
	}
	w := canvas.widths
	if fonts := canvas.FontGeneration(); fonts != w.fonts {
		*w = textWidths{fonts: fonts}
	}
	_, styled := canvas.engine.(StyledTextEngine)
	type group struct {
		style  textWidthKey // without a value
		values []string
	}
	var groups []group
	seen := make(map[textWidthKey]struct{}, len(lines))
	for _, line := range lines {
		// An italic line is measured upright where the engine has no italic face,
		// as TextWidthStyle measures it.
		key := textWidthKey{value: line.Value, size: line.Size, weight: line.Weight, italic: line.Italic && styled}
		if key.value == "" || key != key {
			continue
		}
		if _, ok := w.widths[key]; ok {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		style := key
		style.value = ""
		at := slices.IndexFunc(groups, func(g group) bool { return g.style == style })
		if at < 0 {
			groups = append(groups, group{style: style})
			at = len(groups) - 1
		}
		groups[at].values = append(groups[at].values, key.value)
	}
	var widths []float32
	for _, g := range groups {
		if len(g.values) < prefetchFloor {
			continue
		}
		widths = slices.Grow(widths[:0], len(g.values))[:len(g.values)]
		batch.Widths(widths, g.values, g.style.size, g.style.weight, g.style.italic)
		for i, value := range g.values {
			key := g.style
			key.value = value
			w.store(key, widths[i])
		}
	}
}

func (w *textWidths) insert(key textWidthKey, measurement textWidth) {
	i := uint32(len(w.slots))
	if w.free != 0 {
		i = w.free - 1
		w.free = w.slots[i].stamp
		w.slots[i] = measurement
	} else {
		w.slots = append(w.slots, measurement)
	}
	w.widths[key] = i
}

// BeginLayout ages widths only on layouts. Hover paints and replays do not
// evict a page's measurements. Sweep once per age window, never on each
// frame of a stream of distinct lines.
func (canvas *Canvas) BeginLayout() {
	w := canvas.widths
	if w == nil {
		return
	}
	w.misses = 0
	w.stamp++
	if w.stamp%textWidthAge != 0 {
		return
	}
	for key, i := range w.widths {
		if w.stamp-w.slots[i].stamp > textWidthAge {
			delete(w.widths, key)
			w.bytes -= len(key.value)
			w.slots[i] = textWidth{stamp: w.free}
			w.free = i + 1
		}
	}
	// Deletion alone keeps a large page's buckets for the window's life.
	if len(w.slots) > 256 && len(w.widths)*8 < len(w.slots) {
		small := textWidths{stamp: w.stamp, fonts: w.fonts, bytes: w.bytes}
		if n := len(w.widths); n > 0 {
			small.widths = make(map[textWidthKey]uint32, n)
			small.slots = make([]textWidth, 0, n)
			for key, i := range w.widths {
				small.insert(key, w.slots[i])
			}
		}
		*w = small
	}
}

func (canvas *Canvas) forgetWidths() { canvas.widths = nil }
