//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestCanvasTintCacheKeepsRecentPicturesWithinBudget(t *testing.T) {
	document := js.Global().Get("document")
	if !document.Truthy() {
		t.Skip("requires Canvas2D")
	}
	const width, height = 1024, 1024
	source := document.Call("createElement", "canvas")
	source.Set("width", width)
	source.Set("height", height)
	key := bitmapKey{id: 1, width: width, height: height}
	var cache bitmapTints
	tint := func(red uint8) js.Value {
		t.Helper()
		canvas, temporary := cache.canvas(document, key, source, float32(red)/255, 0, 0)
		if !canvas.Truthy() || temporary {
			t.Fatal("a picture within the budget was not cached")
		}
		return canvas
	}

	hot, cold := tint(1), tint(2)
	tint(3)
	tint(4)
	if hit := tint(1); !hit.Equal(hot) {
		t.Fatal("repeated tint missed its cached canvas")
	}
	tint(5)
	if cache.bytes != tintedBitmapCacheBytes || len(cache.entries) != 4 {
		t.Fatalf("cache has %d pixel bytes across %d entries", cache.bytes, len(cache.entries))
	}
	if cold.Get("width").Int() != 0 {
		t.Fatal("least recently used canvas kept its backing store")
	}
	if hit := tint(1); !hit.Equal(hot) || hit.Get("width").Int() != width {
		t.Fatal("eviction discarded a recently used canvas")
	}
}

func TestCanvasTintLargePictureReusesBoundedScratch(t *testing.T) {
	document := js.Global().Get("document")
	if !document.Truthy() {
		t.Skip("requires Canvas2D")
	}
	const width, height = 2049, 2048
	source := document.Call("createElement", "canvas")
	source.Set("width", width)
	source.Set("height", height)
	input := source.Call("getContext", "2d")
	input.Set("fillStyle", "rgba(255, 255, 255, 0.5)")
	input.Call("fillRect", width-1, height-1, 1, 1)

	surface := document.Call("createElement", "canvas")
	surface.Set("width", 1)
	surface.Set("height", 1)
	target := surface.Call("getContext", "2d")
	key := bitmapKey{id: 1, width: width, height: height, stride: width * 4}
	r := runtime{document: document, context: target, bitmaps: map[bitmapKey]js.Value{key: source}}
	label := platform.TextLabel{
		BitmapID: 1, BitmapWidth: width, BitmapHeight: height, BitmapStride: width * 4,
		X: 1 - width, Y: 1 - height, Width: width, Height: height, HasImageTint: true,
	}
	draw := func(tint gfx.Color, want [4]byte) {
		t.Helper()
		target.Call("clearRect", 0, 0, 1, 1)
		label.ImageTint = tint
		r.drawBitmapLabel(label)
		var got [4]byte
		js.CopyBytesToGo(got[:], target.Call("getImageData", 0, 0, 1, 1).Get("data"))
		if got != want {
			t.Fatalf("last tile pixel = %v, want %v", got, want)
		}
		cache := &r.tintedBitmaps
		if cache.bytes != 0 || len(cache.entries) != 0 || cache.scratch.Get("width").Int() != 0 {
			t.Fatal("oversized picture kept a backing store")
		}
		if len(cache.rgba) == 0 || cap(cache.rgba) > tintedBitmapCopyBytes {
			t.Fatalf("copy buffer holds %d bytes, want at most %d", cap(cache.rgba), tintedBitmapCopyBytes)
		}
	}

	draw(gfx.Color{Red: 1, Alpha: 1}, [4]byte{255, 0, 0, 128})
	canvas, buffer := r.tintedBitmaps.scratch, &r.tintedBitmaps.rgba[0]
	draw(gfx.Color{Green: 1, Alpha: 1}, [4]byte{0, 255, 0, 128})
	if !r.tintedBitmaps.scratch.Equal(canvas) || &r.tintedBitmaps.rgba[0] != buffer {
		t.Fatal("changing tint replaced the scratch canvas or pixels buffer")
	}
}
