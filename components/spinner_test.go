package components

import (
	"math"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// spinnerSpokeTriangles returns the contiguous triangles of one radial stroke.
// Each stroke is painted in one call with one color, so its color change is the
// boundary. The assertions also require exactly eight such runs.
func spinnerSpokeTriangles(canvas *gfx.Canvas, spoke int) []gfx.Triangle {
	triangles := canvas.Triangles()
	start := 0
	for index := range spinnerSpokes {
		end := start + 1
		for end < len(triangles) && triangles[end].Color == triangles[start].Color {
			end++
		}
		if end == len(triangles) && index != len(spinnerSpokes)-1 {
			break
		}
		if index == spoke {
			return triangles[start:end]
		}
		start = end
	}
	return nil
}

func spinnerTriangleArea(triangles []gfx.Triangle) float64 {
	area := 0.0
	for _, triangle := range triangles {
		a, b, c := triangle.Points[0], triangle.Points[1], triangle.Points[2]
		area += math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X))) / 2
	}
	return area
}

func TestSpinnerPaintsExplicitSixteenPixelFrame(t *testing.T) {
	var canvas gfx.Canvas
	layout := PaintSpinner(&canvas, gfx.LightTheme(), gfx.Rect{X: 10, Y: 20, Width: 20, Height: 24}, 10)
	if layout != (SpinnerLayout{Bounds: gfx.Rect{X: 12, Y: 24, Width: 16, Height: 16}, Phase: 2, Label: "Loading"}) {
		t.Fatalf("layout = %+v", layout)
	}
	if len(canvas.Rectangles()) != 0 || len(canvas.Triangles()) == 0 || len(canvas.Texts()) != 0 || len(canvas.Hits()) != 0 {
		t.Fatalf("spinner primitives: rectangles=%d triangles=%d texts=%d hits=%d", len(canvas.Rectangles()), len(canvas.Triangles()), len(canvas.Texts()), len(canvas.Hits()))
	}
	for index, triangle := range canvas.Triangles() {
		if triangle.Color.Alpha <= 0 || triangle.Color.Alpha > 1 {
			t.Fatalf("triangle %d alpha = %v", index, triangle.Color.Alpha)
		}
	}
	runs := 1
	for index := 1; index < len(canvas.Triangles()); index++ {
		if canvas.Triangles()[index].Color != canvas.Triangles()[index-1].Color {
			runs++
		}
	}
	if runs != len(spinnerSpokes) {
		t.Fatalf("spinner color runs = %d, want one per spoke (%d)", runs, len(spinnerSpokes))
	}
}

func TestSpinnerFadeTrailsBehindTheClockwiseHead(t *testing.T) {
	var canvas gfx.Canvas
	PaintSpinner(&canvas, gfx.LightTheme(), gfx.Rect{Width: 16, Height: 16}, 2)
	alpha := func(spoke int) float32 {
		triangles := spinnerSpokeTriangles(&canvas, spoke)
		for _, triangle := range triangles {
			if triangle.Color != triangles[0].Color {
				t.Fatalf("spoke %d is not one uniform color: %+v", spoke, triangles)
			}
		}
		return triangles[0].Color.Alpha
	}
	if head := alpha(2); head != 1 {
		t.Fatalf("head alpha = %v", head)
	}
	// Spokes the head has already passed fade in order, counterclockwise from
	// it; the spoke it is about to reach is the faintest.
	for distance := 1; distance < 8; distance++ {
		want := 1 - float32(distance)*0.10
		if got := alpha((2 - distance + 8) % 8); math.Abs(float64(got-want)) > 1e-6 {
			t.Fatalf("spoke %d behind the head has alpha %v, want %v", distance, got, want)
		}
	}
	if next, behind := alpha(3), alpha(1); next >= behind {
		t.Fatalf("the spoke ahead of the head (%v) must be fainter than the one behind it (%v)", next, behind)
	}
}

func TestSpinnerSpokesShareSmoothRoundCapsAndStayInsideTheIcon(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.DarkTheme()
	// Translucent strokes use the non-overlapping tessellation, whose area can
	// be checked against a capsule. Opaque strokes deliberately overlap at caps.
	theme.Foreground.Alpha = 0.5
	for _, bounds := range []gfx.Rect{{Width: 16, Height: 16}, {X: 3, Y: 5, Width: 8, Height: 8}, {X: 1, Y: 2, Width: 24, Height: 24}} {
		canvas.Reset()
		layout := PaintSpinner(&canvas, theme, bounds, 0)
		center := layout.Bounds.X + layout.Bounds.Width/2
		middle := layout.Bounds.Y + layout.Bounds.Height/2
		radius := layout.Bounds.Width / spinnerSize
		wantArea := float64(radius * radius * (math.Pi + 2*(spinnerSpokeOuter-spinnerSpokeInner)))
		var firstArea float64
		for spoke := range spinnerSpokes {
			triangles := spinnerSpokeTriangles(&canvas, spoke)
			area := spinnerTriangleArea(triangles)
			// The path tessellator approximates each semicircle with chords;
			// small icons have a slightly larger relative approximation error.
			if math.Abs(area-wantArea) > 0.05*wantArea {
				t.Fatalf("bounds %+v: spoke %d area = %v, want a round-capped radial stroke of area about %v", bounds, spoke, area, wantArea)
			}
			if spoke == 0 {
				firstArea = area
			} else if math.Abs(area-firstArea) > 0.001*wantArea {
				t.Fatalf("bounds %+v: spoke %d area = %v differs from the other spokes (%v)", bounds, spoke, area, firstArea)
			}
			for index, triangle := range triangles {
				for _, point := range triangle.Points {
					distance := math.Hypot(float64(point.X-center), float64(point.Y-middle))
					minRadius := float64((spinnerSpokeInner - spinnerSpokeWidth/2) * radius)
					maxRadius := float64((spinnerSpokeOuter + spinnerSpokeWidth/2) * radius)
					if distance < minRadius-0.001 || distance > maxRadius+0.001 {
						t.Fatalf("bounds %+v: spoke %d triangle %d vertex %+v is %.3f from the center, outside [%.3f, %.3f]", bounds, spoke, index, point, distance, minRadius, maxRadius)
					}
				}
			}
		}
	}
}

func TestSpinnerFitsSmallBoundsAndPaintsDeterministically(t *testing.T) {
	var canvas gfx.Canvas
	paint := func() {
		canvas.Reset()
		PaintSpinner(&canvas, gfx.DarkTheme(), gfx.Rect{X: 1, Y: 2, Width: 8, Height: 12}, 7)
	}
	paint()
	if got := len(canvas.Rectangles()); got != 0 {
		t.Fatalf("rectangles = %d, want vector strokes only", got)
	}
	triangles := slices.Clone(canvas.Triangles())
	paint()
	if !slices.Equal(triangles, canvas.Triangles()) {
		t.Fatal("spinner frame changed")
	}
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("spinner allocations = %v", allocations)
	}
}

func TestSpinnerRejectsEmptyPaint(t *testing.T) {
	var canvas gfx.Canvas
	if layout := PaintSpinner(&canvas, gfx.LightTheme(), gfx.Rect{Width: 0, Height: 16}, 0); layout != (SpinnerLayout{}) {
		t.Fatalf("empty layout = %+v", layout)
	}
	if len(canvas.Rectangles()) != 0 || len(canvas.Triangles()) != 0 {
		t.Fatalf("empty spinner painted %d rectangles and %d triangles", len(canvas.Rectangles()), len(canvas.Triangles()))
	}
}

func BenchmarkSpinner(b *testing.B) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	bounds := gfx.Rect{Width: 24, Height: 24}
	PaintSpinner(&canvas, theme, bounds, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for index := range b.N {
		canvas.Reset()
		PaintSpinner(&canvas, theme, bounds, SpinnerPhase(index))
	}
}
