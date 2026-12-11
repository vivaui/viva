package gfx

import "math"

// A raster icon follows IconTransform the way a glyph does: it goes through the
// same placement (IconTransform.placement) and is cut by the same view-box clip
// (iconClipShapeAt). An Image is an axis-aligned rectangle that no renderer
// turns or mirrors, so only a transform that keeps the bitmap upright, unmirrored
// and unclipped draws it as the image itself. Any other transform resamples it
// on the CPU into a picture on the device pixel grid: every device pixel is
// mapped back through the inverse placement, sampled bilinearly from the bitmap,
// or from a halved copy when the bitmap is drawn smaller than half its size, and
// weighted by how much of the pixel the placed bitmap and the clip cover.
//
// A resampled picture is kept with an identity of its own while its source,
// placement and clip stay the same, so an icon that stays turned or mirrored is
// uploaded to the renderer once, not every frame. The picture depends on where
// the icon sits only through the fraction of a device pixel its origin lands on,
// so scrolling it by whole device pixels does not resample it either. A bitmap
// with no ID cannot be told apart from new pixels and is resampled every time.

// iconBitmapMaxPixels bounds a resampled picture. A bitmap icon placed larger
// than this, about 2048 device pixels square, is not drawn when it is turned,
// mirrored or clipped.
const iconBitmapMaxPixels = 1 << 22

// iconBitmapCacheBytes is how many bytes of pictures, and of halved copies, one
// generation of the cache keeps.
const iconBitmapCacheBytes = 4 << 20

// iconBitmapCacheEntries caps the entries of one generation of the cache.
const iconBitmapCacheEntries = 256

// drawIconBitmap paints a raster icon filling target, faded by the tint's alpha.
func (canvas *Canvas) drawIconBitmap(bitmap Bitmap, target Rect, tint Color) {
	source := Rect{Width: float32(bitmap.Width), Height: float32(bitmap.Height)}
	canvas.DrawBitmapShaded(bitmap, source, target, 0, 1-tint.Alpha)
}

// drawIconBitmapTransformed paints a raster icon laid out in target through the
// placement and view-box clip transform gives a glyph laid out there.
func (canvas *Canvas) drawIconBitmapTransformed(icon Icon, target Rect, tint Color, transform IconTransform) {
	bitmap := *icon.Bitmap
	if !bitmapReadable(bitmap) {
		return
	}
	place, units := transform.placement(icon, target)
	var clip IconClip
	if transform.Clip != nil {
		clip = *transform.Clip
		// An empty clip leaves nothing of a glyph, and nothing of a bitmap.
		if !iconClipShapeAt(clip, units, place).clips() {
			return
		}
	} else if place.b == 0 && place.c == 0 && place.a > 0 && place.d > 0 {
		corner := place.apply(Point{})
		far := place.apply(Point{X: target.Width, Y: target.Height})
		canvas.drawIconBitmap(bitmap, Rect{X: corner.X, Y: corner.Y, Width: far.X - corner.X, Height: far.Y - corner.Y}, tint)
		return
	}

	scale := float64(canvas.PixelScale())
	originX, originY := float64(place.origin.X)*scale, float64(place.origin.Y)*scale
	baseX, baseY := math.Floor(originX+0.5), math.Floor(originY+0.5)
	relative := place
	relative.origin = Point{}
	key := iconBitmapKey{
		source:  iconBitmapSource{id: bitmap.ID, version: bitmap.Version, width: bitmap.Width, height: bitmap.Height},
		size:    Point{X: target.Width, Y: target.Height},
		units:   units,
		place:   relative,
		fractX:  quantizeDevicePixel(originX - baseX),
		fractY:  quantizeDevicePixel(originY - baseY),
		scale:   float32(scale),
		clip:    clip,
		clipped: transform.Clip != nil,
	}
	cache := canvas.iconBitmaps()
	placed, ok := iconBitmapPlaced{}, false
	if bitmap.ID != 0 {
		placed, ok = cache.placed.get(key)
	}
	if !ok {
		placed, ok = cache.resample(bitmap, key)
		if !ok {
			return
		}
		if bitmap.ID != 0 {
			placed.pixels.ID = surfaceIDSpace + surfaceIDs.Add(1)
			placed.pixels.Version = 1
			cache.placed.put(key, placed, len(placed.pixels.Pix))
		}
	}
	bounds := Rect{
		X:      float32((baseX + float64(placed.left)) / scale),
		Y:      float32((baseY + float64(placed.top)) / scale),
		Width:  float32(float64(placed.pixels.Width) / scale),
		Height: float32(float64(placed.pixels.Height) / scale),
	}
	before := len(canvas.images)
	canvas.drawIconBitmap(placed.pixels, bounds, tint)
	if len(canvas.images) > before {
		canvas.images[before].DevicePixels = true
	}
}

// bitmapReadable reports whether every row the bitmap claims is in Pix, the
// check DrawBitmapShaded makes before it records an image.
func bitmapReadable(bitmap Bitmap) bool {
	if bitmap.Width <= 0 || bitmap.Height <= 0 || bitmap.Stride < bitmap.Width*4 {
		return false
	}
	required := (bitmap.Height-1)*bitmap.Stride + bitmap.Width*4
	return required >= 0 && len(bitmap.Pix) >= required
}

// quantizeDevicePixel rounds the fraction of a device pixel an icon's origin
// lands on to a 256th, so rounding noise in a whole-pixel origin keeps the key.
func quantizeDevicePixel(fraction float64) float32 {
	return float32(math.Floor(fraction*256+0.5) / 256)
}

// iconBitmapSource names a bitmap's content: by its contract, the same ID and
// Version are the same pixels.
type iconBitmapSource struct {
	id            uint64
	version       uint32
	width, height int
}

// iconBitmapKey is everything a resampled picture depends on: the source, the
// placement relative to the device pixel the icon's origin snaps to, and the clip.
type iconBitmapKey struct {
	source iconBitmapSource
	size   Point
	units  iconUnits
	// place is the placement with its origin left out: the picture is the same
	// wherever the origin's device pixel is.
	place          iconPlacement
	fractX, fractY float32
	scale          float32
	clip           IconClip
	clipped        bool
}

// iconBitmapPlaced is a resampled picture, drawn one pixel to one device pixel
// with its top-left corner left and top device pixels from the device pixel the
// icon's origin snaps to.
type iconBitmapPlaced struct {
	pixels    Bitmap
	left, top int
}

// iconBitmapCache keeps resampled pictures and the halved copies of the sources
// they are sampled from. It survives Reset, as the glyph caches do.
type iconBitmapCache struct {
	placed iconGenerations[iconBitmapKey, iconBitmapPlaced]
	// mips holds a source's halved copies: the first is half its size, each next
	// one half the one before.
	mips iconGenerations[iconBitmapSource, []Bitmap]
}

func (canvas *Canvas) iconBitmaps() *iconBitmapCache {
	if canvas.iconBitmapCache == nil {
		canvas.iconBitmapCache = new(iconBitmapCache)
	}
	return canvas.iconBitmapCache
}

// iconHalfPlane is one edge of a convex outline in device pixels: the signed
// distance x*X + y*Y + c is positive inside.
type iconHalfPlane struct {
	x, y, c float64
}

// resample paints bitmap, placed as key says, onto the device pixel grid. It
// reports false when nothing of the bitmap is left to draw.
func (cache *iconBitmapCache) resample(bitmap Bitmap, key iconBitmapKey) (iconBitmapPlaced, bool) {
	scale := float64(key.scale)
	// The map from a bitmap pixel position (u, v) to a device position relative
	// to the device pixel the icon's origin snaps to.
	unitX := float64(key.size.X) / float64(bitmap.Width)
	unitY := float64(key.size.Y) / float64(bitmap.Height)
	place := key.place
	ga, gb := scale*float64(place.a)*unitX, scale*float64(place.b)*unitX
	gc, gd := scale*float64(place.c)*unitY, scale*float64(place.d)*unitY
	tx := scale*float64(place.e) + float64(key.fractX)
	ty := scale*float64(place.f) + float64(key.fractY)
	det := ga*gd - gb*gc
	if math.Abs(det) < 1e-12 {
		return iconBitmapPlaced{}, false
	}
	width, height := float64(bitmap.Width), float64(bitmap.Height)
	corners := [4][2]float64{
		{tx, ty},
		{ga*width + tx, gb*width + ty},
		{ga*width + gc*height + tx, gb*width + gd*height + ty},
		{gc*height + tx, gd*height + ty},
	}
	planes := make([]iconHalfPlane, 0, 4+iconClipMaxPoints)
	planes = appendIconHalfPlanes(planes, corners[:])
	left, top, right, bottom := iconOutlineBounds(corners[:])
	if key.clipped {
		shape := iconClipShapeAt(key.clip, key.units, place)
		points := make([][2]float64, shape.count)
		for index, point := range shape.points[:shape.count] {
			points[index] = [2]float64{scale*float64(point.X) + float64(key.fractX), scale*float64(point.Y) + float64(key.fractY)}
		}
		planes = appendIconHalfPlanes(planes, points)
		clipLeft, clipTop, clipRight, clipBottom := iconOutlineBounds(points)
		left, top = max(left, clipLeft), max(top, clipTop)
		right, bottom = min(right, clipRight), min(bottom, clipBottom)
	}
	x0f, y0f := math.Floor(left), math.Floor(top)
	x1f, y1f := math.Ceil(right), math.Ceil(bottom)
	if math.IsNaN(x0f) || math.IsInf(x0f, 0) || math.IsNaN(y0f) || math.IsInf(y0f, 0) ||
		math.IsNaN(x1f) || math.IsInf(x1f, 0) || math.IsNaN(y1f) || math.IsInf(y1f, 0) {
		return iconBitmapPlaced{}, false
	}
	maxInt := float64(int(^uint(0) >> 1))
	minInt := -maxInt - 1
	if x0f < minInt || y0f < minInt || x1f >= maxInt || y1f >= maxInt {
		return iconBitmapPlaced{}, false
	}
	pixelWidth, pixelHeight := x1f-x0f, y1f-y0f
	if pixelWidth <= 0 || pixelHeight <= 0 || pixelWidth > iconBitmapMaxPixels || pixelHeight > iconBitmapMaxPixels ||
		pixelHeight > float64(iconBitmapMaxPixels)/pixelWidth {
		return iconBitmapPlaced{}, false
	}
	x0, y0 := int(x0f), int(y0f)
	x1, y1 := int(x1f), int(y1f)

	// The inverse map, from a device position to a bitmap pixel position.
	ua, uc := gd/det, -gc/det
	va, vc := -gb/det, ga/det
	// A device pixel spans this many bitmap pixels; past two, bilinear sampling
	// would skip some of them, so the picture is sampled from a halved copy.
	span := max(math.Hypot(ua, va), math.Hypot(uc, vc))
	level := 0
	for span >= 2 && bitmap.Width>>(level+1) > 0 && bitmap.Height>>(level+1) > 0 {
		span /= 2
		level++
	}
	source := cache.mip(bitmap, level)
	toSourceX := float64(source.Width) / float64(bitmap.Width)
	toSourceY := float64(source.Height) / float64(bitmap.Height)

	out := Bitmap{Width: x1 - x0, Height: y1 - y0, Stride: (x1 - x0) * 4}
	out.Pix = make([]byte, out.Stride*out.Height)
	painted := false
	for y := y0; y < y1; y++ {
		deviceY := float64(y) + 0.5 - ty
		row := out.Pix[(y-y0)*out.Stride:]
		for x := x0; x < x1; x++ {
			centerX, centerY := float64(x)+0.5, float64(y)+0.5
			// The distance from the pixel's center to the nearest edge, in pixels,
			// is how much of the pixel the outline covers.
			cover := 1.0
			for _, plane := range planes {
				cover = min(cover, plane.x*centerX+plane.y*centerY+plane.c+0.5)
			}
			if cover <= 0 {
				continue
			}
			deviceX := centerX - tx
			u := (ua*deviceX + uc*deviceY) * toSourceX
			v := (va*deviceX + vc*deviceY) * toSourceY
			pixel := sampleBitmapBilinear(source, u, v)
			offset := (x - x0) * 4
			for channel := range pixel {
				row[offset+channel] = byte(pixel[channel]*cover + 0.5)
			}
			painted = painted || row[offset+3] != 0
		}
	}
	if !painted {
		return iconBitmapPlaced{}, false
	}
	return iconBitmapPlaced{pixels: out, left: x0, top: y0}, true
}

// appendIconHalfPlanes appends the edges of a convex outline, either winding,
// as half-planes whose positive side is inside. Repeated corners are skipped.
func appendIconHalfPlanes(dst []iconHalfPlane, points [][2]float64) []iconHalfPlane {
	area := 0.0
	for index, a := range points {
		b := points[(index+1)%len(points)]
		area += a[0]*b[1] - b[0]*a[1]
	}
	sign := 1.0
	if area < 0 {
		sign = -1
	}
	for index, a := range points {
		b := points[(index+1)%len(points)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		if length < 1e-9 {
			continue
		}
		dx, dy = sign*dx/length, sign*dy/length
		dst = append(dst, iconHalfPlane{x: -dy, y: dx, c: dy*a[0] - dx*a[1]})
	}
	return dst
}

// iconOutlineBounds is the box around an outline.
func iconOutlineBounds(points [][2]float64) (left, top, right, bottom float64) {
	left, top = math.Inf(1), math.Inf(1)
	right, bottom = math.Inf(-1), math.Inf(-1)
	for _, point := range points {
		left, right = min(left, point[0]), max(right, point[0])
		top, bottom = min(top, point[1]), max(bottom, point[1])
	}
	return left, top, right, bottom
}

// sampleBitmapBilinear reads bitmap at (u, v), in pixels from its top-left
// corner, blending the four nearest pixels and repeating the edge pixels beyond
// it. Pixels are premultiplied, so the blend needs no weighting by alpha.
func sampleBitmapBilinear(bitmap Bitmap, u, v float64) [4]float64 {
	x, y := u-0.5, v-0.5
	floorX, floorY := math.Floor(x), math.Floor(y)
	weightX, weightY := x-floorX, y-floorY
	clampX := func(value int) int { return min(max(value, 0), bitmap.Width-1) * 4 }
	clampY := func(value int) int { return min(max(value, 0), bitmap.Height-1) * bitmap.Stride }
	left, right := clampX(int(floorX)), clampX(int(floorX)+1)
	upper, lower := clampY(int(floorY)), clampY(int(floorY)+1)
	var pixel [4]float64
	for channel := range pixel {
		topValue := float64(bitmap.Pix[upper+left+channel])*(1-weightX) + float64(bitmap.Pix[upper+right+channel])*weightX
		bottomValue := float64(bitmap.Pix[lower+left+channel])*(1-weightX) + float64(bitmap.Pix[lower+right+channel])*weightX
		pixel[channel] = topValue*(1-weightY) + bottomValue*weightY
	}
	return pixel
}

// mip is bitmap halved level times. Halved copies of a bitmap with an ID are
// kept for the next resample of it.
func (cache *iconBitmapCache) mip(bitmap Bitmap, level int) Bitmap {
	if level == 0 {
		return bitmap
	}
	key := iconBitmapSource{id: bitmap.ID, version: bitmap.Version, width: bitmap.Width, height: bitmap.Height}
	var levels []Bitmap
	if bitmap.ID != 0 {
		levels, _ = cache.mips.get(key)
	}
	if len(levels) >= level {
		return levels[level-1]
	}
	for len(levels) < level {
		previous := bitmap
		if len(levels) > 0 {
			previous = levels[len(levels)-1]
		}
		levels = append(levels, halveBitmap(previous))
	}
	if bitmap.ID != 0 {
		bytes := 0
		for _, half := range levels {
			bytes += len(half.Pix)
		}
		cache.mips.put(key, levels, bytes)
	}
	return levels[level-1]
}

// halveBitmap averages each two-by-two block of bitmap into one pixel. An odd
// last row or column is averaged with itself.
func halveBitmap(bitmap Bitmap) Bitmap {
	half := Bitmap{Width: (bitmap.Width + 1) / 2, Height: (bitmap.Height + 1) / 2}
	half.Stride = half.Width * 4
	half.Pix = make([]byte, half.Stride*half.Height)
	for y := range half.Height {
		upper := 2 * y * bitmap.Stride
		lower := min(2*y+1, bitmap.Height-1) * bitmap.Stride
		for x := range half.Width {
			left := 2 * x * 4
			right := min(2*x+1, bitmap.Width-1) * 4
			for channel := range 4 {
				sum := int(bitmap.Pix[upper+left+channel]) + int(bitmap.Pix[upper+right+channel]) +
					int(bitmap.Pix[lower+left+channel]) + int(bitmap.Pix[lower+right+channel])
				half.Pix[y*half.Stride+x*4+channel] = byte((sum + 2) / 4)
			}
		}
	}
	return half
}

// iconGenerations is a cache of two generations, as the glyph paint cache is:
// filling the current one retires it, and an entry used from the retired one
// moves back, so what is painted every frame stays and the rest is dropped.
type iconGenerations[K comparable, V any] struct {
	entries, previous map[K]iconGeneration[V]
	bytes             int
}

type iconGeneration[V any] struct {
	value V
	bytes int
}

func (cache *iconGenerations[K, V]) get(key K) (V, bool) {
	if entry, ok := cache.entries[key]; ok {
		return entry.value, true
	}
	entry, ok := cache.previous[key]
	if !ok {
		var zero V
		return zero, false
	}
	delete(cache.previous, key)
	cache.put(key, entry.value, entry.bytes)
	return entry.value, true
}

func (cache *iconGenerations[K, V]) put(key K, value V, bytes int) {
	if bytes < 0 || bytes > iconBitmapCacheBytes {
		return
	}
	if old, ok := cache.entries[key]; ok {
		cache.bytes -= old.bytes
		delete(cache.entries, key)
	}
	if cache.entries == nil || len(cache.entries) >= iconBitmapCacheEntries || cache.bytes+bytes > iconBitmapCacheBytes {
		cache.previous = cache.entries
		cache.entries = make(map[K]iconGeneration[V])
		cache.bytes = 0
	}
	cache.entries[key] = iconGeneration[V]{value: value, bytes: bytes}
	cache.bytes += bytes
}
