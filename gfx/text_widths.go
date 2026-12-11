package gfx

// textWidths keeps the widths the canvas' text engine measured, by line, size
// and weight, so a page that lays its texts out again in every paint does not
// have the engine shape them again: a width is a number, where the engine's
// own cache holds shaped lines, which cost memory and are kept for the few
// lines drawn and edited. It holds what recent layouts measured, however many
// lines that is, and forgets the lines no layout has measured for a while once
// they are most of it. A line's age is counted in layouts (BeginLayout), which
// measure the lines a page declares, not in paints, which may measure a label
// or two between them: a page whose layouts measure a thousand lines keeps the
// thousand however long the pointer moves over it, and one that shrank lets
// the rest go. A change of fonts or engine forgets them all.
type textWidths struct {
	widths map[textWidthKey]textWidth
	// stamp counts the layouts; used is how many lines the current one has
	// measured, and peak the most any measured over the last textWidthAge of
	// them (rising is the most in the current stretch of them).
	stamp, used, peak, rising uint32
	fonts                     uint32
}

type textWidthKey struct {
	value        string
	size, weight float32
}

type textWidth struct {
	width float32
	stamp uint32
}

// textWidthAge is how many layouts a line is kept without being measured, when
// the lines kept are mostly such.
const textWidthAge = 64

// cachedWidth is the engine's width of value, measured once for as long as
// layouts keep measuring it.
func (canvas *Canvas) cachedWidth(value string, size, weight float32) float32 {
	w := &canvas.widths
	if fonts := canvas.FontGeneration(); fonts != w.fonts {
		clear(w.widths)
		w.fonts = fonts
	}
	key := textWidthKey{value: value, size: size, weight: weight}
	if entry, ok := w.widths[key]; ok {
		if entry.stamp != w.stamp {
			entry.stamp = w.stamp
			w.widths[key] = entry
			w.used++
		}
		return entry.width
	}
	width := canvas.engine.Width(value, size, weight)
	if width <= 0 {
		return width // not the engine's to measure: the caller falls back
	}
	if w.widths == nil {
		w.widths = make(map[textWidthKey]textWidth)
	}
	w.widths[key] = textWidth{width: width, stamp: w.stamp}
	w.used++
	return width
}

// BeginLayout starts a layout of the page: the lines it measures are what the
// page shows, and a line no recent layout measured may be forgotten once such
// lines are most of what the canvas keeps. A paint that only draws, or copies
// the last one, measures what it draws without ageing any line.
func (canvas *Canvas) BeginLayout() {
	w := &canvas.widths
	w.rising = max(w.rising, w.used)
	w.peak = max(w.peak, w.used)
	w.stamp++
	w.used = 0
	if w.stamp%textWidthAge == 0 {
		w.peak, w.rising = w.rising, 0
	}
	if len(w.widths) <= 2*int(w.peak)+64 {
		return
	}
	for key, entry := range w.widths {
		if w.stamp-entry.stamp >= textWidthAge {
			delete(w.widths, key)
		}
	}
}

// forgetWidths drops every kept width: the engine changed.
func (canvas *Canvas) forgetWidths() {
	clear(canvas.widths.widths)
	canvas.widths.used, canvas.widths.peak, canvas.widths.rising = 0, 0, 0
}
