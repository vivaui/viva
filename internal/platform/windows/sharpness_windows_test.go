package windows

import (
	"image"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/framebuild"
	"github.com/vivaui/viva/internal/platform"
)

// crop returns the device pixels of a width by height rectangle at (x, y).
func crop(pixels *image.RGBA, x, y, width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for row := range height {
		for column := range width {
			out.SetRGBA(column, row, pixels.RGBAAt(x+column, y+row))
		}
	}
	return out
}

// largestDifference is the greatest per-channel distance between two equal-sized images.
func largestDifference(a, b *image.RGBA) int {
	largest := 0
	for index := range a.Pix {
		if difference := int(a.Pix[index]) - int(b.Pix[index]); difference > largest {
			largest = difference
		} else if -difference > largest {
			largest = -difference
		}
	}
	return largest
}

// At 150% a label placed at an odd logical x starts half a device pixel in. Drawn there,
// the sampler blended every pair of texels and the text went soft; the label now starts
// on a whole device pixel, so the same text at any logical position is the very same
// pixels, only moved.
func TestTextAtAFractionalScaleIsNotResampled(t *testing.T) {
	const scale = 1.5
	label := platform.TextLabel{Value: "Hello Hello", Width: 90, Height: 20, FontSize: 14, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
	width, height := 135, 30 // the label's device size
	render := func(x, y float32) *image.RGBA {
		offscreen := newOffscreen(t, 160, 60, scale)
		label.X, label.Y = x, y
		pixels := renderScene(t, offscreen, nil, []platform.TextLabel{label})
		return crop(pixels, platform.DevicePosition(x, 0, scale), platform.DevicePosition(y, 0, scale), width, height)
	}
	reference := render(10, 10) // on whole device pixels already: 15, 15
	lit := 0
	for index := 0; index < len(reference.Pix); index += 4 {
		if int(reference.Pix[index])+int(reference.Pix[index+1])+int(reference.Pix[index+2]) > 60 {
			lit++
		}
	}
	if lit < 100 {
		t.Fatalf("the reference label drew %d lit pixels", lit)
	}
	for _, at := range [][2]float32{{11, 10}, {13, 11}, {10, 13}} {
		if difference := largestDifference(reference, render(at[0], at[1])); difference > 2 {
			t.Errorf("label at %v differs from the one on whole pixels by %d: it was resampled", at, difference)
		}
	}
}

// A bitmap shown smaller than it is stored is averaged over the pixels it covers, not
// sampled at a few points, so a one-pixel dot in it does not vanish.
func TestBitmapShownSmallerKeepsItsDetail(t *testing.T) {
	const size = 12
	bitmap := make([]byte, size*size*4)
	for index := 3; index < len(bitmap); index += 4 {
		bitmap[index] = 255
	}
	copy(bitmap[0:4], []byte{255, 255, 255, 255}) // a white dot in the top left corner
	offscreen := newOffscreen(t, 8, 8, 1)
	pixels := renderScene(t, offscreen, nil, []platform.TextLabel{{
		X: 2, Y: 2, Width: 4, Height: 4,
		Bitmap: bitmap, BitmapWidth: size, BitmapHeight: size, BitmapStride: size * 4, BitmapID: 1,
	}})
	if got := pixels.RGBAAt(2, 2); got.R < 15 {
		t.Fatalf("the corner pixel is %v: the dot was lost", got)
	}
}

// fringed counts the pixels in a column range whose channels differ, which only
// ClearType text has: grayscale antialiasing leaves red, green and blue equal.
func fringed(pixels *image.RGBA, x0, x1 int) int {
	count := 0
	for y := 0; y < pixels.Bounds().Dy(); y++ {
		for x := x0; x < x1; x++ {
			color := pixels.RGBAAt(x, y)
			if max(color.R, color.G, color.B)-min(color.R, color.G, color.B) > 24 {
				count++
			}
		}
	}
	return count
}

// A terminal line is ClearType text like any other, and each run of it keeps its own
// color: red text has no green in it however its edges are filtered.
func TestTerminalLineIsClearTypeInTheColorOfEachRun(t *testing.T) {
	offscreen := newOffscreen(t, 120, 24, 1)
	plain := renderScene(t, offscreen, nil, []platform.TextLabel{{Value: "AAAAAAAA", X: 4, Y: 2, Width: 100, Height: 20, FontSize: 14, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}})
	if fringed(plain, 0, 120) == 0 {
		t.Skip("ClearType is off on this machine")
	}
	white, red := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, gfx.Color{Red: 1, Alpha: 1}
	pixels := renderScene(t, offscreen, nil, []platform.TextLabel{{
		Value: "AAAAAAAABBBBBBBB", Mono: true, CellWidth: 8, X: 4, Y: 2, Width: 112, Height: 20, FontSize: 14, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		Runs: []gfx.TextRun{{Column: 0, Bytes: 8, Cells: 8, Color: white}, {Column: 8, Bytes: 8, Cells: 8, Color: red}},
	}})
	if fringed(pixels, 4, 68) < 10 {
		t.Error("the white run of the terminal line has no ClearType fringes: it was drawn grayscale")
	}
	lit := 0
	for y := 0; y < 24; y++ {
		for x := 70; x < 116; x++ {
			color := pixels.RGBAAt(x, y)
			if color.R > 60 {
				lit++
			}
			if color.G > 8 || color.B > 8 {
				t.Fatalf("pixel (%d,%d) of the red run is %v: it has green or blue", x, y, color)
			}
		}
	}
	if lit < 20 {
		t.Errorf("the red run drew %d red pixels", lit)
	}
}

// VIVA_SCALE is read as the Linux backend reads it: quarters, never below 1.
func TestScaleOverrideSnapsToQuartersAndNeverShrinks(t *testing.T) {
	for value, want := range map[string]float32{"1.5": 1.5, " 1.25 ": 1.25, "1.3": 1.25, "0.5": 1, "2": 2, "20": 8} {
		if got, ok := scaleOverride(value); !ok || got != want {
			t.Errorf("VIVA_SCALE=%q: %v %v, want %v", value, got, ok, want)
		}
	}
	for _, value := range []string{"", "x", "-2", "0", "NaN"} {
		if _, ok := scaleOverride(value); ok {
			t.Errorf("VIVA_SCALE=%q was accepted", value)
		}
	}
}

// bottomInkRow returns the lowest device row with visible ink in [x0, x1).
func bottomInkRow(pixels *image.RGBA, x0, x1 int) int {
	bottom := -1
	for y := 0; y < pixels.Bounds().Dy(); y++ {
		for x := x0; x < x1; x++ {
			c := pixels.RGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B) > 90 {
				if y > bottom {
					bottom = y
				}
			}
		}
	}
	return bottom
}

// At 150% DPI, rendering 11pt (height 18) next to 11.5pt (height 18.5) through
// framebuild must keep their inked baselines aligned in Baseline mode and avoid
// a 2px jump in Center mode.
func TestHalfPointSizesKeepConsistentBaselineAt150Percent(t *testing.T) {
	const scale = 1.5
	white := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	measureRenderedBottoms := func(y11, y115 float32) (b0, b1, b2 int) {
		var canvas gfx.Canvas
		canvas.SetPixelScale(scale)
		canvas.Label("HH", gfx.Rect{X: 8, Y: y11, Width: 32, Height: 18}, gfx.TextStyle{Size: 11, Color: white})
		canvas.Label("HH", gfx.Rect{X: 48, Y: y115, Width: 32, Height: 18.5}, gfx.TextStyle{Size: 11.5, Color: white})
		canvas.Label("HH", gfx.Rect{X: 88, Y: y11, Width: 32, Height: 18}, gfx.TextStyle{Size: 11, Color: white})
		builder := framebuild.New(&canvas)
		if _, err := builder.Build(); err != nil {
			t.Fatalf("Build: %v", err)
		}
		offscreen := newOffscreen(t, 140, 48, scale)
		pixels := renderScene(t, offscreen, nil, builder.Labels())
		b0 = bottomInkRow(pixels, 10, 60)
		b1 = bottomInkRow(pixels, 70, 120)
		b2 = bottomInkRow(pixels, 130, 180)
		if b0 < 0 || b1 < 0 || b2 < 0 {
			t.Fatalf("missing inked glyphs: b0=%d b1=%d b2=%d", b0, b1, b2)
		}
		return b0, b1, b2
	}

	// Baseline alignment with snapped common baseline across both clean and
	// half-pixel boundary starts (such as 0.333 at 150%): all three labels
	// must land on the exact same physical row.
	var canvas gfx.Canvas
	canvas.SetPixelScale(scale)
	lb11 := canvas.LabelBaseline(gfx.Rect{Height: 18}, gfx.TextStyle{Size: 11})
	lb115 := canvas.LabelBaseline(gfx.Rect{Height: 18.5}, gfx.TextStyle{Size: 11.5})
	for _, start := range []float32{0.333, 8} {
		snapped := float32(int(float64(start+lb115)*float64(scale)+0.5)) / scale
		b0, b1, b2 := measureRenderedBottoms(snapped-lb11, snapped-lb115)
		if b0 != b1 || b0 != b2 {
			t.Errorf("150%% Baseline start=%v rendered bottoms = (%d, %d, %d), want all equal", start, b0, b1, b2)
		}
	}

	// Center alignment in a 26px row starting at y=4 (y11=8.0, y115=7.75):
	// previously jumped by 2px (RoundPixel(18.5)=19 -> rows=29 -> baseline=21 vs 19).
	c0, c1, c2 := measureRenderedBottoms(8, 7.75)
	if c0 != c2 {
		t.Errorf("150%% Center equal 11pt bottoms = %d vs %d", c0, c2)
	}
	if diff := c1 - c0; diff > 1 || diff < -1 {
		t.Errorf("150%% Center 11pt (%d) vs 11.5pt (%d) jumped by %d physical px", c0, c1, diff)
	}
}
