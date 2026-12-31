//go:build js && wasm

package web

import "syscall/js"

const (
	tintedBitmapCacheBytes   = 16 << 20
	tintedBitmapCacheEntries = 64
	tintedBitmapCopyBytes    = 256 << 10
)

// tintedBitmapKey identifies a cached RGB-tinted copy of a retained bitmap.
type tintedBitmapKey struct {
	bitmap  bitmapKey
	r, g, b uint8
}

type tintedBitmapEntry struct {
	canvas js.Value
	used   uint64
	bytes  int
}

type bitmapTints struct {
	entries map[tintedBitmapKey]tintedBitmapEntry
	bytes   int
	clock   uint64
	scratch js.Value
	rgba    []byte
}

// canvas returns a cached tint or an oversized scratch surface whose pixels the
// caller releases after drawing. Alpha and fade are applied by the caller.
func (cache *bitmapTints) canvas(document js.Value, base bitmapKey, source js.Value, tr, tg, tb float32) (canvas js.Value, temporary bool) {
	key := tintedBitmapKey{
		bitmap: base,
		r:      uint8(tr*255 + 0.5),
		g:      uint8(tg*255 + 0.5),
		b:      uint8(tb*255 + 0.5),
	}
	cache.clock++
	if entry, ok := cache.entries[key]; ok {
		entry.used = cache.clock
		cache.entries[key] = entry
		return entry.canvas, false
	}
	width, height := base.width, base.height
	if width <= 0 || height <= 0 {
		return js.Undefined(), false
	}
	temporary = width > tintedBitmapCacheBytes/4/height
	var size int
	if temporary {
		if !cache.scratch.Truthy() {
			cache.scratch = document.Call("createElement", "canvas")
		}
		canvas = cache.scratch
		// The preceding draw reset width to zero. Set height first so a
		// wide image never allocates an intermediate canvas of the old height.
		canvas.Set("height", height)
		canvas.Set("width", width)
	} else {
		size = width * height * 4
		cache.makeRoom(size)
		canvas = document.Call("createElement", "canvas")
		canvas.Set("width", width)
		canvas.Set("height", height)
	}
	context := canvas.Call("getContext", "2d")
	if !context.Truthy() {
		canvas.Set("width", 0)
		return js.Undefined(), false
	}
	cache.copyTint(source.Call("getContext", "2d"), context, key)
	if !temporary {
		if cache.entries == nil {
			cache.entries = make(map[tintedBitmapKey]tintedBitmapEntry)
		}
		cache.entries[key] = tintedBitmapEntry{canvas: canvas, used: cache.clock, bytes: size}
		cache.bytes += size
	}
	return canvas, temporary
}

func (cache *bitmapTints) makeRoom(bytes int) {
	for len(cache.entries) >= tintedBitmapCacheEntries || cache.bytes+bytes > tintedBitmapCacheBytes {
		var oldest tintedBitmapKey
		age := cache.clock
		for key, entry := range cache.entries {
			if entry.used <= age {
				oldest, age = key, entry.used
			}
		}
		entry := cache.entries[oldest]
		// Invalidate the pixel store without waiting for Go's js.Value
		// finalizer and the browser's garbage collector.
		entry.canvas.Set("width", 0)
		cache.bytes -= entry.bytes
		delete(cache.entries, oldest)
	}
}

// copyTint multiplies straight RGB without altering coverage. Small tiles bound
// both ImageData readbacks and the reusable Go buffer even for large pictures.
func (cache *bitmapTints) copyTint(source, target js.Value, key tintedBitmapKey) {
	width, height := key.bitmap.width, key.bitmap.height
	const pixels = tintedBitmapCopyBytes / 4
	columns := min(width, pixels)
	rows := min(height, pixels/columns)
	if size := columns * rows * 4; len(cache.rgba) < size {
		cache.rgba = make([]byte, size)
	}
	red, green, blue := int(key.r), int(key.g), int(key.b)
	for y := 0; y < height; y += rows {
		h := min(rows, height-y)
		for x := 0; x < width; x += columns {
			w := min(columns, width-x)
			image := source.Call("getImageData", x, y, w, h)
			data := image.Get("data")
			rgba := cache.rgba[:w*h*4]
			js.CopyBytesToGo(rgba, data)
			for i := 0; i < len(rgba); i += 4 {
				rgba[i] = byte((int(rgba[i])*red + 127) / 255)
				rgba[i+1] = byte((int(rgba[i+1])*green + 127) / 255)
				rgba[i+2] = byte((int(rgba[i+2])*blue + 127) / 255)
			}
			js.CopyBytesToJS(data, rgba)
			target.Call("putImageData", image, x, y)
		}
	}
}
