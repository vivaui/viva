package gfx

import "math"

const (
	bitmapQuadSamples = 2
	bitmapQuadMaxSize = 16384
	bitmapQuadMaxArea = 16 * 1024 * 1024
)

type bitmapQuadMask struct {
	bounds        Rect
	radius        float32
	viewBoxWidth  float32
	viewBoxHeight float32
}

type bitmapQuadTriangle struct {
	originX, originY    float64
	secondX, secondY    float64
	thirdX, thirdY      float64
	u0, u1, u2          float64
	v0, v1, v2          float64
	tint0, tint1, tint2 Color
	valid               bool
}

type bitmapQuadMapping struct {
	triangles   [2]bitmapQuadTriangle
	points      [4]Point
	tint        Color
	uniformTint bool
}

// DrawBitmapQuad resamples a source region into quad and appends the result as
// an ordinary image. Warping the pixels here gives every platform the same
// transformed image behavior, including renderers that draw labels axis-aligned.
// The quad's corner tints multiply the premultiplied bitmap colors.
// Degenerate input and output larger than 16384 pixels on an axis or 16 million
// pixels total are ignored.
func (canvas *Canvas) DrawBitmapQuad(bitmap Bitmap, source Rect, quad Quad, fade float32) {
	canvas.drawBitmapQuad(bitmap, source, quad, fade, nil)
}

func (canvas *Canvas) drawBitmapQuad(bitmap Bitmap, source Rect, quad Quad, fade float32, mask *bitmapQuadMask) {
	if !validBitmap(bitmap) || !finiteRect(source) || source.Width <= 0 || source.Height <= 0 ||
		!quadHasArea(quad) || !quadHasTint(quad) {
		return
	}
	if mask != nil && (!finiteRect(mask.bounds) || !finiteFloat(mask.radius) ||
		mask.bounds.Width <= 0 || mask.bounds.Height <= 0 ||
		mask.viewBoxWidth <= 0 || mask.viewBoxHeight <= 0) {
		return
	}
	left := max(source.X, 0)
	top := max(source.Y, 0)
	right := min(source.X+source.Width, float32(bitmap.Width))
	bottom := min(source.Y+source.Height, float32(bitmap.Height))
	if left >= right || top >= bottom {
		return
	}
	source = Rect{X: left, Y: top, Width: right - left, Height: bottom - top}

	points := quad.Points
	minX, maxX := points[0].X, points[0].X
	minY, maxY := points[0].Y, points[0].Y
	for _, point := range points[1:] {
		minX, maxX = min(minX, point.X), max(maxX, point.X)
		minY, maxY = min(minY, point.Y), max(maxY, point.Y)
	}
	bounds := Rect{X: minX, Y: minY, Width: maxX - minX, Height: maxY - minY}
	topLength := math.Hypot(float64(points[1].X-points[0].X), float64(points[1].Y-points[0].Y))
	leftLength := math.Hypot(float64(points[2].X-points[0].X), float64(points[2].Y-points[0].Y))
	if bounds.Width <= 0 || bounds.Height <= 0 || topLength <= 0 || leftLength <= 0 {
		return
	}
	density := max(float64(source.Width)/topLength, float64(source.Height)/leftLength)
	density = max(density, float64(canvas.PixelScale()))
	width, height, ok := bitmapQuadSize(bounds, density)
	if !ok {
		return
	}
	mapping := newBitmapQuadMapping(quad)

	pixels := make([]byte, width*height*4)
	halfPixelDiagonal := math.Sqrt2 * 0.5 / density
	for y := range height {
		for x := range width {
			var color [4]float64
			center := Point{
				X: minX + float32((float64(x)+0.5)/density),
				Y: minY + float32((float64(y)+0.5)/density),
			}
			u, v, tint, inside := mapping.coordinates(center)
			edgeDistance := mapping.edgeDistance(center)
			if mask == nil && edgeDistance > halfPixelDiagonal {
				if inside {
					color = bitmapQuadColor(bitmap, source, u, v, tint)
				}
				writeBitmapQuadPixel(pixels, width, x, y, color)
				continue
			}
			for sampleY := range bitmapQuadSamples {
				for sampleX := range bitmapQuadSamples {
					point := Point{
						X: minX + float32((float64(x)+(float64(sampleX)+0.5)/bitmapQuadSamples)/density),
						Y: minY + float32((float64(y)+(float64(sampleY)+0.5)/bitmapQuadSamples)/density),
					}
					u, v, tint, inside := mapping.coordinates(point)
					if !inside || mask != nil && !mask.contains(u, v) {
						continue
					}
					sampled := bitmapQuadColor(bitmap, source, u, v, tint)
					for channel := range color {
						color[channel] += sampled[channel]
					}
				}
			}
			divisor := float64(bitmapQuadSamples * bitmapQuadSamples)
			writeBitmapQuadPixel(pixels, width, x, y, [4]float64{
				color[0] / divisor, color[1] / divisor, color[2] / divisor, color[3] / divisor,
			})
		}
	}

	warped := Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4}
	canvas.DrawBitmapShaded(warped, Rect{Width: float32(width), Height: float32(height)}, bounds, 0, fade)
}

func validBitmap(bitmap Bitmap) bool {
	if bitmap.Width <= 0 || bitmap.Height <= 0 || bitmap.Width > math.MaxInt/4 || bitmap.Stride < bitmap.Width*4 {
		return false
	}
	if bitmap.Height-1 > (math.MaxInt-bitmap.Width*4)/bitmap.Stride {
		return false
	}
	return len(bitmap.Pix) >= (bitmap.Height-1)*bitmap.Stride+bitmap.Width*4
}

func finiteRect(rect Rect) bool {
	return finiteFloat(rect.X) && finiteFloat(rect.Y) && finiteFloat(rect.Width) && finiteFloat(rect.Height)
}

func finiteFloat(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func quadHasArea(quad Quad) bool {
	if !finiteRectPoints(quad.Points) || !finiteTints(quad.Tint) {
		return false
	}
	return math.Abs(float64(quad.area())) > 1e-6
}

func finiteRectPoints(points [4]Point) bool {
	for _, point := range points {
		if !finiteFloat(point.X) || !finiteFloat(point.Y) {
			return false
		}
	}
	return true
}

func finiteTints(tints [4]Color) bool {
	for _, tint := range tints {
		if !finiteFloat(tint.Red) || !finiteFloat(tint.Green) || !finiteFloat(tint.Blue) || !finiteFloat(tint.Alpha) {
			return false
		}
	}
	return true
}

func quadHasTint(quad Quad) bool {
	for _, tint := range quad.Tint {
		if tint.Alpha > 0 {
			return true
		}
	}
	return false
}

func bitmapQuadSize(bounds Rect, density float64) (int, int, bool) {
	if density <= 0 || math.IsNaN(density) || math.IsInf(density, 0) {
		return 0, 0, false
	}
	width := math.Ceil(float64(bounds.Width) * density)
	height := math.Ceil(float64(bounds.Height) * density)
	if width < 1 || height < 1 || width > bitmapQuadMaxSize || height > bitmapQuadMaxSize ||
		width*height > bitmapQuadMaxArea {
		return 0, 0, false
	}
	return int(width), int(height), true
}

func newBitmapQuadMapping(quad Quad) bitmapQuadMapping {
	mapping := bitmapQuadMapping{points: quad.Points, tint: quad.Tint[0], uniformTint: true}
	for _, tint := range quad.Tint[1:] {
		if tint != mapping.tint {
			mapping.uniformTint = false
			break
		}
	}
	uv := [4]Point{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}}
	for index, corners := range quad.triangles() {
		a, b, c := quad.Points[corners[0]], quad.Points[corners[1]], quad.Points[corners[2]]
		abX, abY := float64(b.X-a.X), float64(b.Y-a.Y)
		acX, acY := float64(c.X-a.X), float64(c.Y-a.Y)
		denominator := abX*acY - abY*acX
		if math.Abs(denominator) < 1e-12 {
			continue
		}
		mapping.triangles[index] = bitmapQuadTriangle{
			originX: float64(a.X), originY: float64(a.Y),
			secondX: acY / denominator, secondY: -acX / denominator,
			thirdX: -abY / denominator, thirdY: abX / denominator,
			u0: float64(uv[corners[0]].X), u1: float64(uv[corners[1]].X), u2: float64(uv[corners[2]].X),
			v0: float64(uv[corners[0]].Y), v1: float64(uv[corners[1]].Y), v2: float64(uv[corners[2]].Y),
			tint0: quad.Tint[corners[0]], tint1: quad.Tint[corners[1]], tint2: quad.Tint[corners[2]],
			valid: true,
		}
	}
	return mapping
}

func (mapping bitmapQuadMapping) edgeDistance(point Point) float64 {
	minimum := math.Inf(1)
	for index, corner := range quadWinding {
		next := mapping.points[quadWinding[(index+1)%len(quadWinding)]]
		current := mapping.points[corner]
		edgeX, edgeY := float64(next.X-current.X), float64(next.Y-current.Y)
		length := math.Hypot(edgeX, edgeY)
		if length == 0 {
			continue
		}
		deltaX := float64(point.X - mapping.points[corner].X)
		deltaY := float64(point.Y - mapping.points[corner].Y)
		minimum = min(minimum, math.Abs(edgeX*deltaY-edgeY*deltaX)/length)
	}
	return minimum
}

func (mapping bitmapQuadMapping) coordinates(point Point) (float64, float64, Color, bool) {
	for _, triangle := range mapping.triangles {
		if !triangle.valid {
			continue
		}
		dx, dy := float64(point.X)-triangle.originX, float64(point.Y)-triangle.originY
		second := dx*triangle.secondX + dy*triangle.secondY
		third := dx*triangle.thirdX + dy*triangle.thirdY
		first := 1 - second - third
		const epsilon = 1e-7
		if first < -epsilon || second < -epsilon || third < -epsilon {
			continue
		}
		u := first*triangle.u0 + second*triangle.u1 + third*triangle.u2
		v := first*triangle.v0 + second*triangle.v1 + third*triangle.v2
		if mapping.uniformTint {
			return u, v, mapping.tint, true
		}
		tint := Color{
			Red:   float32(first)*triangle.tint0.Red + float32(second)*triangle.tint1.Red + float32(third)*triangle.tint2.Red,
			Green: float32(first)*triangle.tint0.Green + float32(second)*triangle.tint1.Green + float32(third)*triangle.tint2.Green,
			Blue:  float32(first)*triangle.tint0.Blue + float32(second)*triangle.tint1.Blue + float32(third)*triangle.tint2.Blue,
			Alpha: float32(first)*triangle.tint0.Alpha + float32(second)*triangle.tint1.Alpha + float32(third)*triangle.tint2.Alpha,
		}
		return u, v, tint, true
	}
	return 0, 0, Color{}, false
}

func bitmapQuadColor(bitmap Bitmap, source Rect, u, v float64, tint Color) [4]float64 {
	sampled := sampleBitmap(bitmap, source, u, v)
	return [4]float64{
		sampled[0] * float64(tint.Blue*tint.Alpha),
		sampled[1] * float64(tint.Green*tint.Alpha),
		sampled[2] * float64(tint.Red*tint.Alpha),
		sampled[3] * float64(tint.Alpha),
	}
}

func writeBitmapQuadPixel(pixels []byte, width, x, y int, color [4]float64) {
	offset := (y*width + x) * 4
	for channel := range color {
		pixels[offset+channel] = bitmapQuadByte(color[channel])
	}
}

func sampleBitmap(bitmap Bitmap, source Rect, u, v float64) [4]float64 {
	x := float64(source.X) + u*float64(source.Width) - 0.5
	y := float64(source.Y) + v*float64(source.Height) - 0.5
	minX := max(int(math.Ceil(float64(source.X)-0.5)), 0)
	maxX := min(int(math.Floor(float64(source.X+source.Width-0.5))), bitmap.Width-1)
	minY := max(int(math.Ceil(float64(source.Y)-0.5)), 0)
	maxY := min(int(math.Floor(float64(source.Y+source.Height-0.5))), bitmap.Height-1)
	if maxX < minX {
		minX, maxX = min(max(int(math.Round(x)), 0), bitmap.Width-1), min(max(int(math.Round(x)), 0), bitmap.Width-1)
	}
	if maxY < minY {
		minY, maxY = min(max(int(math.Round(y)), 0), bitmap.Height-1), min(max(int(math.Round(y)), 0), bitmap.Height-1)
	}
	x, y = min(max(x, float64(minX)), float64(maxX)), min(max(y, float64(minY)), float64(maxY))
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	x1, y1 := min(x0+1, maxX), min(y0+1, maxY)
	fx, fy := x-float64(x0), y-float64(y0)
	var result [4]float64
	for channel := range result {
		topLeft := float64(bitmap.Pix[y0*bitmap.Stride+x0*4+channel])
		topRight := float64(bitmap.Pix[y0*bitmap.Stride+x1*4+channel])
		bottomLeft := float64(bitmap.Pix[y1*bitmap.Stride+x0*4+channel])
		bottomRight := float64(bitmap.Pix[y1*bitmap.Stride+x1*4+channel])
		top := topLeft + (topRight-topLeft)*fx
		bottom := bottomLeft + (bottomRight-bottomLeft)*fx
		result[channel] = top + (bottom-top)*fy
	}
	return result
}

func bitmapQuadByte(value float64) byte {
	return byte(min(max(math.Round(value), 0), 255))
}

func (mask bitmapQuadMask) contains(u, v float64) bool {
	x := float64(u) * float64(mask.viewBoxWidth)
	y := float64(v) * float64(mask.viewBoxHeight)
	bounds := mask.bounds
	left, top := float64(bounds.X), float64(bounds.Y)
	right, bottom := left+float64(bounds.Width), top+float64(bounds.Height)
	if x < left || x > right || y < top || y > bottom {
		return false
	}
	radius := min(max(float64(mask.radius), 0), min(float64(bounds.Width), float64(bounds.Height))*0.5)
	if radius == 0 {
		return true
	}
	dx := math.Abs(x-(left+right)*0.5) - (float64(bounds.Width)*0.5 - radius)
	dy := math.Abs(y-(top+bottom)*0.5) - (float64(bounds.Height)*0.5 - radius)
	distance := math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - radius
	return distance <= 0
}
