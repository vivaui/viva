package gfx

import (
	"math"
	"testing"
)

func TestDrawIconBitmapPaintsAspectFittedAndFaded(t *testing.T) {
	pix := make([]byte, 4*2*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = 0x31
		pix[i+1] = 0x86
		pix[i+2] = 0xff
		pix[i+3] = 0xff
	}
	bmp := Bitmap{
		Width:  4,
		Height: 2,
		Stride: 4 * 4,
		Pix:    pix,
	}
	icon := Icon{
		ViewBox:    4,
		ViewHeight: 2,
		Bitmap:     &bmp,
	}

	var canvas Canvas
	canvas.DrawIcon(icon, Rect{X: 10, Y: 20, Width: 20, Height: 20}, Color{Red: 1, Green: 1, Blue: 1, Alpha: 0.75})

	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("expected 1 image draw, got %d", len(images))
	}
	img := images[0]
	if img.Source != (Rect{Width: 4, Height: 2}) {
		t.Fatalf("unexpected source rect: %+v", img.Source)
	}
	if img.Bounds.Width != 20 || img.Bounds.Height != 10 {
		t.Fatalf("expected aspect-fitted 20x10 bounds, got %+v", img.Bounds)
	}
	if img.Fade != 0.25 {
		t.Fatalf("expected fade 0.25 from alpha 0.75, got %v", img.Fade)
	}

	// Zero alpha paints nothing.
	var empty Canvas
	empty.DrawIcon(icon, Rect{Width: 20, Height: 20}, Color{Alpha: 0})
	if len(empty.Images()) != 0 {
		t.Fatalf("expected 0 image draws for transparent tint, got %d", len(empty.Images()))
	}
}

func TestDrawIconTransformedBitmapAppliesScaleAndOffset(t *testing.T) {
	bmp := Bitmap{
		Width:  2,
		Height: 2,
		Stride: 8,
		Pix:    make([]byte, 16),
	}
	icon := Icon{ViewBox: 2, Bitmap: &bmp}

	var canvas Canvas
	canvas.DrawIconTransformed(icon, Rect{X: 0, Y: 0, Width: 16, Height: 16}, Color{Alpha: 1}, IconTransform{
		Scale:  0.5,
		Offset: Point{X: 2, Y: 3},
	})
	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("expected 1 image draw, got %d", len(images))
	}
	got := images[0].Bounds
	want := Rect{X: 6, Y: 7, Width: 8, Height: 8}
	if got != want {
		t.Fatalf("got bounds %+v, want %+v", got, want)
	}
}

// Quadrant colors of testQuadrantBitmap, premultiplied BGRA and opaque.
var (
	quadrantRed   = [4]byte{0, 0, 255, 255}
	quadrantGreen = [4]byte{0, 255, 0, 255}
	quadrantBlue  = [4]byte{255, 0, 0, 255}
	quadrantWhite = [4]byte{255, 255, 255, 255}
)

// testQuadrantBitmap is a 4×4 picture whose quadrants are, clockwise from the
// top left, red, green, blue and white, so where each lands shows how it moved.
func testQuadrantBitmap(id uint64) Bitmap {
	bitmap := Bitmap{Width: 4, Height: 4, Stride: 16, Pix: make([]byte, 64), ID: id, Version: 1}
	for y := range 4 {
		for x := range 4 {
			color := quadrantRed
			switch {
			case x >= 2 && y < 2:
				color = quadrantGreen
			case x >= 2:
				color = quadrantBlue
			case y >= 2:
				color = quadrantWhite
			}
			copy(bitmap.Pix[y*16+x*4:], color[:])
		}
	}
	return bitmap
}

// paintedBitmapIcon draws a 4×4 bitmap icon into an 8×8 box at (10, 10), one
// logical pixel to one device pixel, and returns the one image it painted.
func paintedBitmapIcon(t *testing.T, bitmap Bitmap, transform IconTransform) Image {
	t.Helper()
	var canvas Canvas
	canvas.SetPixelScale(1)
	canvas.DrawIconTransformed(Icon{ViewBox: 4, Bitmap: &bitmap}, Rect{X: 10, Y: 10, Width: 8, Height: 8}, Color{Alpha: 1}, transform)
	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("painted %d images, want 1", len(images))
	}
	return images[0]
}

// iconPixelAt reads the device pixel of a resampled bitmap icon at a logical point,
// at pixel scale 1; outside the picture it is transparent.
func iconPixelAt(t *testing.T, image Image, point Point) [4]byte {
	t.Helper()
	if !image.DevicePixels || image.Source != (Rect{Width: float32(image.Bitmap.Width), Height: float32(image.Bitmap.Height)}) || image.Bounds.Width != image.Source.Width || image.Bounds.Height != image.Source.Height {
		t.Fatalf("image is not one bitmap pixel to one device pixel: %+v", image)
	}
	x, y := int(math.Floor(float64(point.X-image.Bounds.X))), int(math.Floor(float64(point.Y-image.Bounds.Y)))
	if x < 0 || y < 0 || x >= image.Bitmap.Width || y >= image.Bitmap.Height {
		return [4]byte{}
	}
	var pixel [4]byte
	copy(pixel[:], image.Bitmap.Pix[y*image.Bitmap.Stride+x*4:])
	return pixel
}

// checkQuadrants checks the color at the middle of each quadrant of the 8×8 box
// at (10, 10), clockwise from the top left, within one step of rounding.
func checkQuadrants(t *testing.T, image Image, want [4][4]byte) {
	t.Helper()
	middles := [4]Point{{X: 12, Y: 12}, {X: 16, Y: 12}, {X: 16, Y: 16}, {X: 12, Y: 16}}
	names := [4]string{"top left", "top right", "bottom right", "bottom left"}
	for index, middle := range middles {
		got := iconPixelAt(t, image, middle)
		for channel := range got {
			if diff := int(got[channel]) - int(want[index][channel]); diff < -1 || diff > 1 {
				t.Errorf("%s is %v, want %v", names[index], got, want[index])
				break
			}
		}
	}
}

// opaqueBounds is the box around the pixels of a resampled image that are at
// least half covered, in logical pixels.
func opaqueBounds(image Image, scale float32) Rect {
	bitmap := image.Bitmap
	left, top, right, bottom := bitmap.Width, bitmap.Height, -1, -1
	for y := range bitmap.Height {
		for x := range bitmap.Width {
			if bitmap.Pix[y*bitmap.Stride+x*4+3] >= 128 {
				left, top = min(left, x), min(top, y)
				right, bottom = max(right, x), max(bottom, y)
			}
		}
	}
	if right < 0 {
		return Rect{}
	}
	return Rect{
		X: image.Bounds.X + float32(left)/scale, Y: image.Bounds.Y + float32(top)/scale,
		Width: float32(right-left+1) / scale, Height: float32(bottom-top+1) / scale,
	}
}

// A quarter turn carries each quadrant to the next one clockwise, about the
// middle of the box, as it turns a glyph.
func TestBitmapIconTurnsLikeAGlyph(t *testing.T) {
	image := paintedBitmapIcon(t, testQuadrantBitmap(1), IconTransform{Rotate: math.Pi / 2})
	checkQuadrants(t, image, [4][4]byte{quadrantWhite, quadrantRed, quadrantGreen, quadrantBlue})
	if got := opaqueBounds(image, 1); got != (Rect{X: 10, Y: 10, Width: 8, Height: 8}) {
		t.Fatalf("a square turned a quarter about its middle covers %+v, want the box", got)
	}
}

// A negative scale mirrors the bitmap in place. It used to give the image a
// negative size, which every renderer drops, so the icon vanished.
func TestBitmapIconMirrors(t *testing.T) {
	for _, test := range []struct {
		name      string
		transform IconTransform
		want      [4][4]byte
	}{
		{"left to right", IconTransform{Scale: -1, ScaleY: -1}, [4][4]byte{quadrantGreen, quadrantRed, quadrantWhite, quadrantBlue}},
		{"top to bottom", IconTransform{ScaleY: -1}, [4][4]byte{quadrantWhite, quadrantBlue, quadrantGreen, quadrantRed}},
		{"both", IconTransform{Scale: -1}, [4][4]byte{quadrantBlue, quadrantWhite, quadrantRed, quadrantGreen}},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := paintedBitmapIcon(t, testQuadrantBitmap(1), test.transform)
			if image.Bounds != (Rect{X: 10, Y: 10, Width: 8, Height: 8}) {
				t.Fatalf("mirrored icon covers %+v, want the box", image.Bounds)
			}
			checkQuadrants(t, image, test.want)
		})
	}
}

// The anchor is the point the bitmap turns about, as for a glyph: a quarter turn
// about the top-left corner of the view box swings the box out to its left.
func TestBitmapIconTurnsAboutItsAnchor(t *testing.T) {
	corner := Point{}
	image := paintedBitmapIcon(t, testQuadrantBitmap(1), IconTransform{Rotate: math.Pi / 2, Anchor: &corner})
	if got := opaqueBounds(image, 1); got != (Rect{X: 2, Y: 10, Width: 8, Height: 8}) {
		t.Fatalf("turned about its corner the icon covers %+v, want (2, 10) 8×8", got)
	}
	got := iconPixelAt(t, image, Point{X: 8, Y: 12})
	if got != quadrantRed {
		t.Fatalf("the red quadrant should turn to the top right of the swung box, found %v", got)
	}
}

// The view-box clip cuts the bitmap where it cuts a glyph, and moves with it.
func TestBitmapIconClips(t *testing.T) {
	transparent := [4]byte{}
	leftHalf := &IconClip{Bounds: Rect{Width: 2, Height: 4}}

	image := paintedBitmapIcon(t, testQuadrantBitmap(1), IconTransform{Clip: leftHalf})
	checkQuadrants(t, image, [4][4]byte{quadrantRed, transparent, transparent, quadrantWhite})

	turned := paintedBitmapIcon(t, testQuadrantBitmap(1), IconTransform{Rotate: math.Pi / 2, Clip: leftHalf})
	checkQuadrants(t, turned, [4][4]byte{quadrantWhite, quadrantRed, transparent, transparent})

	round := paintedBitmapIcon(t, testQuadrantBitmap(1), IconTransform{Clip: &IconClip{Bounds: Rect{Width: 4, Height: 4}, Radius: 2}})
	if got := iconPixelAt(t, round, Point{X: 10.5, Y: 10.5}); got[3] != 0 {
		t.Fatalf("a round clip leaves the corner painted: %v", got)
	}
	if got := iconPixelAt(t, round, Point{X: 13.5, Y: 11.5}); got[3] != 255 {
		t.Fatalf("a round clip cuts into the middle of the top edge: %v", got)
	}

	var empty Canvas
	bitmap := testQuadrantBitmap(1)
	empty.DrawIconTransformed(Icon{ViewBox: 4, Bitmap: &bitmap}, Rect{Width: 8, Height: 8}, Color{Alpha: 1}, IconTransform{Clip: &IconClip{Bounds: Rect{Height: 4}}})
	if len(empty.Images()) != 0 {
		t.Fatalf("an empty clip painted %d images", len(empty.Images()))
	}
}

// A bitmap and a glyph that fills the same view box land on the same pixels
// under any transform, because both are painted through the same placement.
func TestBitmapIconLandsWhereTheGlyphDoes(t *testing.T) {
	square := Icon{ViewBox: 4, Layers: []IconLayer{{Fill: Color{Alpha: 1}, Commands: []PathCommand{MoveTo(0, 0), LineTo(4, 0), LineTo(4, 4), LineTo(0, 4), ClosePath()}}}}
	anchor := Point{X: 1, Y: 3}
	for _, transform := range []IconTransform{
		{Rotate: 0.3},
		{Rotate: -1.2, Anchor: &anchor},
		{Scale: -1.5, ScaleY: 0.5},
		{Scale: 0.75, Rotate: math.Pi, Translate: Point{X: 1}, Offset: Point{Y: -2}},
		{ScaleY: -1, Anchor: &anchor, Clip: &IconClip{Bounds: Rect{X: 1, Y: 1, Width: 2, Height: 3}}},
	} {
		bounds := Rect{X: 20, Y: 30, Width: 16, Height: 16}
		var glyph, raster Canvas
		glyph.DrawIconTransformed(square, bounds, Color{Alpha: 1}, transform)
		bitmap := testQuadrantBitmap(1)
		raster.DrawIconTransformed(Icon{ViewBox: 4, Bitmap: &bitmap}, bounds, Color{Alpha: 1}, transform)
		if len(raster.Images()) != 1 {
			t.Fatalf("%+v: painted %d images", transform, len(raster.Images()))
		}
		minimum, maximum := triangleBounds(&glyph)
		got := opaqueBounds(raster.Images()[0], raster.PixelScale())
		// The glyph's edge is feathered over a device pixel and the bitmap's
		// edge rounds to whole ones: they agree to within one device pixel.
		tolerance := 1 / raster.PixelScale()
		if diff := max(
			abs32(got.X-minimum.X), abs32(got.Y-minimum.Y),
			abs32(got.X+got.Width-maximum.X), abs32(got.Y+got.Height-maximum.Y),
		); diff > tolerance {
			t.Errorf("%+v: bitmap covers %+v, glyph %v to %v", transform, got, minimum, maximum)
		}
	}
}

// A resampled picture keeps one identity while it is painted the same way, so
// the renderer uploads it once; moving it by whole device pixels keeps it too,
// and new pixels in the source make a new one.
func TestBitmapIconResampleIsReused(t *testing.T) {
	mirror := IconTransform{Scale: -1, ScaleY: -1}
	bitmap := testQuadrantBitmap(7)
	icon := Icon{ViewBox: 4, Bitmap: &bitmap}
	var canvas Canvas
	paint := func(bounds Rect) Image {
		t.Helper()
		canvas.Reset()
		canvas.DrawIconTransformed(icon, bounds, Color{Alpha: 1}, mirror)
		if len(canvas.Images()) != 1 {
			t.Fatalf("painted %d images", len(canvas.Images()))
		}
		return canvas.Images()[0]
	}
	first := paint(Rect{X: 10, Y: 10, Width: 8, Height: 8})
	if first.Bitmap.ID < surfaceIDSpace || first.Bitmap.Version == 0 {
		t.Fatalf("resampled picture has no identity of its own: ID %#x version %d", first.Bitmap.ID, first.Bitmap.Version)
	}
	again := paint(Rect{X: 10, Y: 10, Width: 8, Height: 8})
	moved := paint(Rect{X: 13, Y: 4.5, Width: 8, Height: 8})
	for name, image := range map[string]Image{"again": again, "moved": moved} {
		if image.Bitmap.ID != first.Bitmap.ID || &image.Bitmap.Pix[0] != &first.Bitmap.Pix[0] {
			t.Fatalf("%s: picture was resampled again (ID %#x, was %#x)", name, image.Bitmap.ID, first.Bitmap.ID)
		}
	}
	if moved.Bounds.X != 13 || moved.Bounds.Y != 4.5 {
		t.Fatalf("moved picture is at %+v", moved.Bounds)
	}

	bitmap.Version++
	if changed := paint(Rect{X: 10, Y: 10, Width: 8, Height: 8}); changed.Bitmap.ID == first.Bitmap.ID {
		t.Fatal("a new version of the source kept the old picture")
	}

	anonymous := testQuadrantBitmap(0)
	icon.Bitmap = &anonymous
	if image := paint(Rect{X: 10, Y: 10, Width: 8, Height: 8}); image.Bitmap.ID != 0 {
		t.Fatalf("a source with no ID gave its picture ID %#x", image.Bitmap.ID)
	}
}

// A bitmap turned at an eighth of its size is sampled from a halved copy: a
// one-pixel checkerboard comes out an even gray, not a pattern of samples.
func TestBitmapIconShrinksWithoutAliasing(t *testing.T) {
	board := Bitmap{Width: 64, Height: 64, Stride: 256, Pix: make([]byte, 64*256), ID: 9, Version: 1}
	for y := range 64 {
		for x := range 64 {
			pixel := board.Pix[y*256+x*4:]
			if (x+y)%2 == 0 {
				pixel[0], pixel[1], pixel[2] = 255, 255, 255
			}
			pixel[3] = 255
		}
	}
	image := paintedBitmapIcon(t, board, IconTransform{Rotate: math.Pi / 4})
	covered := 0
	for y := range image.Bitmap.Height {
		for x := range image.Bitmap.Width {
			pixel := image.Bitmap.Pix[y*image.Bitmap.Stride+x*4:]
			if pixel[3] != 255 {
				continue
			}
			covered++
			if pixel[0] < 120 || pixel[0] > 136 {
				t.Fatalf("pixel (%d, %d) is %v, want gray", x, y, pixel[:4])
			}
		}
	}
	if covered == 0 {
		t.Fatal("no pixel is fully covered")
	}
}

func TestBitmapIconRejectsOversizeTransform(t *testing.T) {
	bitmap := testQuadrantBitmap(1)
	var canvas Canvas
	canvas.SetPixelScale(2)
	canvas.DrawIconTransformed(Icon{ViewBox: 4, Bitmap: &bitmap}, Rect{Width: 8, Height: 8},
		Color{Alpha: 1}, IconTransform{Scale: 250_000_000, Rotate: 0.1})
	if len(canvas.Images()) != 0 {
		t.Fatalf("oversized transform painted %d images", len(canvas.Images()))
	}
}

func TestIconGenerationsDoNotCacheOversizeEntries(t *testing.T) {
	var cache iconGenerations[int, []byte]
	value := make([]byte, iconBitmapCacheBytes+1)
	cache.put(1, value, len(value))
	if cache.bytes != 0 || len(cache.entries) != 0 || len(cache.previous) != 0 {
		t.Fatalf("oversized entry was retained: bytes=%d current=%d previous=%d",
			cache.bytes, len(cache.entries), len(cache.previous))
	}
}

// HasContent is the one check controls use to decide whether an icon shows: a
// raster icon with no vector commands counts, an empty bitmap does not.
func TestIconHasContent(t *testing.T) {
	bitmap := testQuadrantBitmap(1)
	tests := []struct {
		name string
		icon Icon
		want bool
	}{
		{"zero", Icon{}, false},
		{"view box only", Icon{ViewBox: 24}, false},
		{"commands", Icon{ViewBox: 24, Commands: []PathCommand{MoveTo(0, 0), LineTo(24, 24)}}, true},
		{"layers", Icon{ViewBox: 24, Layers: []IconLayer{{Fill: Color{Alpha: 1}, Commands: []PathCommand{MoveTo(0, 0), LineTo(24, 24)}}}}, true},
		{"bitmap", Icon{ViewBox: 4, Bitmap: &bitmap}, true},
		{"empty bitmap", Icon{ViewBox: 4, Bitmap: &Bitmap{}}, false},
	}
	for _, test := range tests {
		if got := test.icon.HasContent(); got != test.want {
			t.Errorf("%s: HasContent() = %v, want %v", test.name, got, test.want)
		}
	}
}

// testBenchBitmap is a 64×64 picture with soft edges, the size of a raster
// icon an application ships for 32 point at 2x.
func testBenchBitmap(id uint64) Bitmap {
	bitmap := Bitmap{Width: 64, Height: 64, Stride: 256, Pix: make([]byte, 64*256), ID: id, Version: 1}
	for y := range 64 {
		for x := range 64 {
			alpha := byte(min(x, y, 63-x, 63-y) * 8)
			copy(bitmap.Pix[y*256+x*4:], []byte{byte(x * 4), byte(y * 4), 128, 255})
			bitmap.Pix[y*256+x*4+3] = max(alpha, 1)
		}
	}
	return bitmap
}

// A raster icon that does not stay upright is resampled on the CPU. With an ID
// the picture is resampled once and replayed (also when it scrolls by whole
// device pixels); with ID 0 it is resampled every frame, which is what the
// Bitmap documentation warns about.
func BenchmarkDrawIconTransformedBitmap(b *testing.B) {
	tint := Color{Alpha: 1}
	tests := []struct {
		name      string
		id        uint64
		transform IconTransform
		scroll    bool
	}{
		{"upright", 1, IconTransform{Offset: Point{X: 1}}, false},
		{"rotate/resample", 0, IconTransform{Rotate: 0.4}, false},
		{"rotate/cached", 1, IconTransform{Rotate: 0.4}, false},
		{"rotate/cached-scroll", 1, IconTransform{Rotate: 0.4}, true},
		{"mirror/resample", 0, IconTransform{Scale: -1}, false},
		{"mirror/cached", 1, IconTransform{Scale: -1}, false},
		{"clip/resample", 0, IconTransform{Clip: &IconClip{Bounds: Rect{X: 8, Y: 8, Width: 48, Height: 48}, Radius: 12}}, false},
		{"clip/cached", 1, IconTransform{Clip: &IconClip{Bounds: Rect{X: 8, Y: 8, Width: 48, Height: 48}, Radius: 12}}, false},
		{"shrink/resample", 0, IconTransform{Rotate: 0.4, Scale: 0.25}, false},
		{"shrink/cached", 1, IconTransform{Rotate: 0.4, Scale: 0.25}, false},
	}
	for _, test := range tests {
		b.Run(test.name, func(b *testing.B) {
			bitmap := testBenchBitmap(test.id)
			icon := Icon{ViewBox: 64, Bitmap: &bitmap}
			var canvas Canvas
			canvas.SetPixelScale(2)
			bounds := Rect{X: 40, Y: 40, Width: 32, Height: 32}
			b.ReportAllocs()
			frame := 0
			for b.Loop() {
				canvas.Reset()
				if test.scroll {
					bounds.Y = 40 + float32(frame%64)*0.5
					frame++
				}
				canvas.DrawIconTransformed(icon, bounds, tint, test.transform)
			}
			if len(canvas.Images()) != 1 {
				b.Fatalf("painted %d images, want 1", len(canvas.Images()))
			}
		})
	}
}
