package gfx

import "strings"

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
}

type textWidthKey struct {
	value        string
	size, weight float32
	face         FontFace
	italic       bool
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
	case key.face != 0:
		width = canvas.engine.(FaceTextEngine).WidthFace(key.value, TextStyle{Face: key.face, Size: key.size, Weight: key.weight, Italic: key.italic})
	case key.italic:
		width = canvas.engine.(StyledTextEngine).WidthStyle(key.value, key.size, key.weight, true)
	default:
		width = canvas.engine.Width(key.value, key.size, key.weight)
	}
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
