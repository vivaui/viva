package web

import (
	"math"
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestTileRangesCoverTheWidthWithOverlap(t *testing.T) {
	got := tileRanges(100, 40)
	want := [][2]int{{0, 40}, {38, 78}, {76, 100}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tile ranges = %v, want %v", got, want)
	}
	if single := tileRanges(30, 40); !reflect.DeepEqual(single, [][2]int{{0, 30}}) {
		t.Fatalf("a label inside one texture = %v", single)
	}
	if empty := tileRanges(0, 40); len(empty) != 0 {
		t.Fatalf("empty label = %v", empty)
	}
}

func TestLabelDeviceGeometryLandsOnWholeDevicePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 3} {
		label := platform.TextLabel{X: 10, Y: -7, Width: 50.4, Height: 20.2, OriginX: 0.4, OriginY: -0.3}
		x, y, width, height := labelDeviceGeometry(label, scale)
		// The drawn origin is the layout origin rounded to the nearest device
		// pixel, so the text moves by at most half a device pixel and its texture
		// starts on a whole pixel.
		drawnX, drawnY := float32(x)/scale, float32(y)/scale
		if limit := float64(0.5)/float64(scale) + 1e-4; math.Abs(float64(drawnX-(label.X+label.OriginX))) > limit || math.Abs(float64(drawnY-(label.Y+label.OriginY))) > limit {
			t.Fatalf("scale %v: origin (%v, %v) is not the layout origin (%v, %v) rounded to a device pixel",
				scale, drawnX, drawnY, label.X+label.OriginX, label.Y+label.OriginY)
		}
		// The texture covers every device pixel the logical extent touches,
		// rounded up to a whole texel with the same float32 product as Canvas.LabelBaseline.
		for _, check := range [][2]float64{{float64(width), float64(label.Width * scale)}, {float64(height), float64(label.Height * scale)}} {
			if check[0] < check[1] || check[0]-check[1] >= 1 {
				t.Fatalf("scale %v: texture extent %v does not round up %v to whole pixels", scale, check[0], check[1])
			}
		}
	}

	// An image is placed by its whole logical bounds: the sub-pixel origin is
	// not the image's, and neighbouring images meet at a whole device pixel.
	for _, scale := range []float32{1.25, 1.5} {
		first := platform.TextLabel{X: 10, Y: 4, Width: 20, Height: 12, OriginX: 0.4, Bitmap: []byte{1}}
		shifted := first
		shifted.OriginX = -0.4
		second := platform.TextLabel{X: 30, Y: 4, Width: 20, Height: 12, Bitmap: []byte{1}}
		ax, ay, aw, ah := labelDeviceGeometry(first, scale)
		bx, by, bw, bh := labelDeviceGeometry(shifted, scale)
		if ax != bx || ay != by || aw != bw || ah != bh {
			t.Fatalf("scale %v: a bitmap label's origin moved with OriginX", scale)
		}
		cx, _, cw, _ := labelDeviceGeometry(second, scale)
		if ax+aw != cx || aw <= 0 || cw <= 0 {
			t.Fatalf("scale %v: adjacent images span [%d,%d) and [%d,%d), leaving a gap or overlap", scale, ax, ax+aw, cx, cx+cw)
		}
	}
}

func TestPackInstanceRectangle(t *testing.T) {
	dst := make([]float32, 20)
	packInstance(dst, render.Rectangle{
		Kind:   scene.KindRectangle,
		Bounds: scene.Rect{X: 10, Y: 20, Width: 30, Height: 40},
		Color:  scene.Color{Red: 1, Green: 2, Blue: 3, Alpha: 4},
		Radius: 6,
		Layer:  2,
	})
	want := make([]float32, 20)
	want[0], want[1], want[2], want[3] = 10, 20, 30, 40
	want[4], want[5], want[6], want[7] = 1, 2, 3, 4
	want[8] = 6
	if !reflect.DeepEqual(dst, want) {
		t.Fatalf("packed rectangle = %v, want %v", dst, want)
	}
}

func TestPackInstanceTriangle(t *testing.T) {
	dst := make([]float32, 20)
	packInstance(dst, render.Rectangle{
		Kind:     scene.KindTriangle,
		Points:   [3]scene.Point{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 5, Y: 6}},
		Color:    scene.Color{Red: 0.1, Green: 0.2, Blue: 0.3, Alpha: 1},
		Shade:    scene.Shade{On: true, Colors: [2]scene.Color{{Red: 0.4, Green: 0.5, Blue: 0.6, Alpha: 1}, {Red: 0.7, Green: 0.8, Blue: 0.9, Alpha: 1}}},
		EdgeMask: 5,
		Layer:    7,
	})
	want := make([]float32, 20)
	want[0], want[1], want[2], want[3] = 1, 2, 3, 4
	want[4], want[5], want[6], want[7] = 0.1, 0.2, 0.3, 1
	want[8], want[9], want[10], want[11] = 5, 7, 6, 6
	want[12], want[13], want[14], want[15] = 0.4, 0.5, 0.6, 1
	want[16], want[17], want[18], want[19] = 0.7, 0.8, 0.9, 1
	if !reflect.DeepEqual(dst, want) {
		t.Fatalf("packed triangle = %v, want %v", dst, want)
	}
}

func TestPackInstanceShadow(t *testing.T) {
	dst := make([]float32, 20)
	packInstance(dst, render.Rectangle{
		Kind:   scene.KindShadow,
		Bounds: scene.Rect{X: 1, Y: 2, Width: 3, Height: 4},
		Color:  scene.Color{Red: 0, Green: 0, Blue: 0, Alpha: 0.5},
		Radius: 5,
		Shadow: scene.Shadow{OffsetX: 6, OffsetY: 7, Blur: 8, Spread: 9},
	})
	want := make([]float32, 20)
	want[0], want[1], want[2], want[3] = 1, 2, 3, 4
	want[4], want[5], want[6], want[7] = 0, 0, 0, 0.5
	want[8], want[9], want[10], want[11] = 5, 0, 8, 0
	want[12], want[13], want[14], want[15] = 6, 7, 9, 0
	if !reflect.DeepEqual(dst, want) {
		t.Fatalf("packed shadow = %v, want %v", dst, want)
	}
}

// WebGL caches label textures by device height (labelDeviceExtent). Adjacent
// fractional logical heights near an integer device-row boundary must compute
// identical device heights in labelDeviceGeometry, cache keys, drawTextContext
// and gfx.Canvas.LabelBaseline so a cache hit never shifts the baseline by 1px.
func TestWebGLDeviceHeightMatchesBaselineAcrossAdjacentLogicalHeights(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		var canvas gfx.Canvas
		canvas.SetPixelScale(scale)
		for _, size := range []float32{11, 11.5, 12, 12.5} {
			// Sweep adjacent float32 logical heights around an integer device row
			// (e.g. 28 / 1.5 = 18.666666..18.666670 at 150% scale).
			targetRows := int(math.Ceil(float64((size + 7) * scale)))
			boundary := float32(targetRows) / scale
			heights := []float32{
				size + 7,
				math.Nextafter32(boundary, 0),
				boundary,
				math.Nextafter32(boundary, boundary+1),
				math.Nextafter32(math.Nextafter32(boundary, boundary+1), boundary+2),
			}
			baselineByDeviceH := make(map[int]float32)
			for _, h := range heights {
				_, _, _, deviceH := labelDeviceGeometry(platform.TextLabel{Width: 40, Height: h, FontSize: size}, scale)
				wantH := labelDeviceExtent(h, scale)
				if deviceH != wantH {
					t.Fatalf("scale %v size %v height %v: labelDeviceGeometry height = %d, want %d", scale, size, h, deviceH, wantH)
				}
				gotBaseline := labelBaselineLogical(h, size, scale)
				canvasBaseline := canvas.LabelBaseline(gfx.Rect{Height: h}, gfx.TextStyle{Size: size})
				if gotBaseline != canvasBaseline {
					t.Fatalf("scale %v size %v height %v (deviceH=%d): WebGL baseline %v != Canvas.LabelBaseline %v",
						scale, size, h, deviceH, gotBaseline, canvasBaseline)
				}
				if prev, ok := baselineByDeviceH[deviceH]; ok && prev != gotBaseline {
					t.Fatalf("scale %v size %v height %v: same deviceH=%d produced baselines %v and %v",
						scale, size, h, deviceH, prev, gotBaseline)
				}
				baselineByDeviceH[deviceH] = gotBaseline
			}
		}
	}
}

func TestPackInstanceInsetShadow(t *testing.T) {
	dst := make([]float32, 20)
	packInstance(dst, render.Rectangle{
		Kind:   scene.KindShadow,
		Bounds: scene.Rect{X: 1, Y: 2, Width: 3, Height: 4},
		Color:  scene.Color{Red: 0, Green: 0, Blue: 0, Alpha: 0.5},
		Radius: 5,
		Shadow: scene.Shadow{OffsetX: 6, OffsetY: 7, Blur: 0, Spread: 2, Inset: true},
	})
	want := make([]float32, 20)
	want[0], want[1], want[2], want[3] = 1, 2, 3, 4
	want[4], want[5], want[6], want[7] = 0, 0, 0, 0.5
	want[8], want[9], want[10], want[11] = 5, 0, 0, 0
	want[12], want[13], want[14], want[15] = 6, 7, 2, 1
	if !reflect.DeepEqual(dst, want) {
		t.Fatalf("packed inset shadow = %v, want %v", dst, want)
	}
}
