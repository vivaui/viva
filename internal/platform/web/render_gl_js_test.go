//go:build js && wasm

package web

import (
	"fmt"
	"strings"
	"syscall/js"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// BenchmarkWebGLGrid measures the synchronous cost of submitting 20 rows at
// 2x in a browser. Vary identities to miss the texture cache without charging
// string formatting to Draw. The browser may finish GPU work asynchronously.
func BenchmarkWebGLGrid(b *testing.B) {
	document := js.Global().Get("document")
	if !document.Truthy() {
		b.Skip("requires a WebGL2 browser")
	}
	for _, changed := range []int{0, 1, 20} {
		b.Run(fmt.Sprintf("changed=%d", changed), func(b *testing.B) {
			canvas := document.Call("createElement", "canvas")
			canvas.Set("width", 2560)
			canvas.Set("height", 800)
			renderer, err := newGLRenderer(&runtime{document: document}, canvas)
			if err != nil {
				b.Fatal(err)
			}
			defer renderer.Destroy()
			renderer.Resize(2560, 800, 2)
			rows := make([]platform.TextLabel, 20)
			for i := range rows {
				rows[i] = platform.TextLabel{
					Identity: gfx.TextIdentity{Owner: 1, Item: uint64(i + 1)},
					Value:    strings.Repeat("abcdefghij", 16),
					Y:        float32(i * 20), Width: 1280, Height: 20, FontSize: 14, Mono: true, CellWidth: 8, Baseline: 15,
					Runs: []gfx.TextRun{{Cells: 160, Bytes: 160, Ligatures: true, Color: gfx.Color{Red: 1, Alpha: 1}}},
				}
			}
			if err := renderer.Draw(platform.Frame{}, rows, gfx.Color{}); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				for i := range changed {
					rows[i].Identity.Item += uint64(len(rows))
				}
				if err := renderer.Draw(platform.Frame{}, rows, gfx.Color{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestCanvasTintKeepsTranslucentBlack(t *testing.T) {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		t.Skip("requires Canvas2D")
	}
	target := doc.Call("createElement", "canvas").Call("getContext", "2d")
	r := runtime{document: doc, context: target}
	r.drawBitmapLabel(platform.TextLabel{Bitmap: []byte{0, 0, 0, 128, 128, 128, 128, 128}, BitmapWidth: 2, BitmapHeight: 1, BitmapStride: 8, Width: 2, Height: 1, HasImageTint: true, ImageTint: gfx.Color{Red: 1, Alpha: 1}})
	var pixels [8]byte
	js.CopyBytesToGo(pixels[:], target.Call("getImageData", 0, 0, 2, 1).Get("data"))
	if pixels != [8]byte{0, 0, 0, 128, 255, 0, 0, 128} {
		t.Fatalf("tinted black and white: %v", pixels)
	}
}
