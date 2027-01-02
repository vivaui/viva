package web

import (
	"math"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// labelDeviceExtent rounds a logical label extent up to whole device pixels
// using the same float32 product as gfx.Canvas.LabelBaseline and the native
// renderers, so texture dimensions, cache keys and baseline rows always agree
// on adjacent fractional logical heights.
func labelDeviceExtent(extent, scale float32) int {
	return int(math.Ceil(float64(extent * scale)))
}

// labelBaselineLogical is the proportional baseline offset from the top of a
// label box, in logical pixels, derived from labelDeviceExtent so WebGL's
// texture cache key (deviceH) and rasterized baseline stay locked together.
func labelBaselineLogical(height, size, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	rows := labelDeviceExtent(height, scale)
	return float32(platform.LabelBaseline(rows, float64(size)*float64(scale))) / scale
}

// labelDeviceGeometry is where a label's texture lands on the device pixel grid
// and how large it is, both in device pixels. A GPU sampler reads one texel per
// device pixel: a label drawn between device pixels makes the sampler blend
// neighbouring texels, which softens text at scales like 125% and 150%. The
// native backends place labels the same way (platform.DevicePosition). A
// warped label maps its texture onto arbitrary corners rather than the grid, and
// an image takes the whole device pixels its logical bounds cover.
func labelDeviceGeometry(label platform.TextLabel, scale float32) (x, y, width, height int) {
	if label.HasQuad {
		return 0, 0, labelDeviceExtent(label.Width, scale), labelDeviceExtent(label.Height, scale)
	}
	if len(label.Bitmap) > 0 {
		return platform.DevicePosition(label.X, 0, scale), platform.DevicePosition(label.Y, 0, scale),
			platform.DeviceExtent(label.X, label.Width, scale), platform.DeviceExtent(label.Y, label.Height, scale)
	}
	return platform.DevicePosition(label.X, label.OriginX, scale), platform.DevicePosition(label.Y, label.OriginY, scale),
		labelDeviceExtent(label.Width, scale), labelDeviceExtent(label.Height, scale)
}

// tileRanges splits a label's device-pixel width into horizontal texture
// ranges no wider than maxTex, with a two-pixel overlap so linear sampling at
// a seam blends neighbouring texels instead of clamping.
func tileRanges(deviceWidth, maxTex int) [][2]int {
	if deviceWidth <= 0 || maxTex <= 0 {
		return nil
	}
	if deviceWidth <= maxTex {
		return [][2]int{{0, deviceWidth}}
	}
	step := max(1, maxTex-2)
	var ranges [][2]int
	for left := 0; left < deviceWidth; left += step {
		right := min(deviceWidth, left+maxTex)
		if right <= left {
			break
		}
		ranges = append(ranges, [2]int{left, right})
		if right == deviceWidth {
			break
		}
	}
	return ranges
}

// packInstance writes one render instance as the five vec4 slots the WebGL2
// scene shader reads: bounds, color, style, Shade1 and Shade2. A rectangle uses
// Bounds and Style.x (radius); a triangle packs its three points and edge mask;
// a shadow packs its casting rectangle, blur, and offset/spread.
func packInstance(dst []float32, instance render.Rectangle) {
	for index := 0; index < 20; index++ {
		dst[index] = 0
	}
	setColor := func(at int, color scene.Color) {
		dst[at], dst[at+1], dst[at+2], dst[at+3] = color.Red, color.Green, color.Blue, color.Alpha
	}
	switch instance.Kind {
	case scene.KindTriangle:
		points := instance.Points
		marker, shade1, shade2 := platform.PackTriangleCoverage(instance)
		dst[0], dst[1], dst[2], dst[3] = points[0].X, points[0].Y, points[1].X, points[1].Y
		dst[8], dst[9], dst[10], dst[11] = points[2].X, float32(instance.Layer), points[2].Y, marker
		setColor(4, instance.Color)
		copy(dst[12:16], shade1[:])
		copy(dst[16:20], shade2[:])
	case scene.KindShadow:
		var inset float32
		if instance.Shadow.Inset {
			inset = 1
		}
		dst[0], dst[1], dst[2], dst[3] = instance.Bounds.X, instance.Bounds.Y, instance.Bounds.Width, instance.Bounds.Height
		dst[8], dst[9], dst[10], dst[11] = instance.Radius, 0, instance.Shadow.Blur, 0
		setColor(4, instance.Color)
		dst[12], dst[13], dst[14], dst[15] = instance.Shadow.OffsetX, instance.Shadow.OffsetY, instance.Shadow.Spread, inset
	default:
		dst[0], dst[1], dst[2], dst[3] = instance.Bounds.X, instance.Bounds.Y, instance.Bounds.Width, instance.Bounds.Height
		dst[8] = instance.Radius
		setColor(4, instance.Color)
	}
}
