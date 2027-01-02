//go:build darwin || windows || linux

package headless

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// Inset shadows and collapsed cavities (Spread >= min(Width, Height)/2) must
// render identically across D3D11, Vulkan and Metal.
func TestVectorInsetShadowCollapsedCavity(t *testing.T) {
	if !rendererAvailable {
		t.Skip("native screenshots need the platform headless renderer")
	}
	r := newRenderer(app.Config{})
	defer r.close()

	white := app.Primitive{
		Kind:   app.RectanglePrimitive,
		Bounds: gfx.Rect{Width: 200, Height: 200},
		Color:  gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	draw := func(t *testing.T, sh app.Primitive) func(x, y int) int {
		t.Helper()
		pixels, err := r.render(app.Snapshot{
			Width:      200,
			Height:     200,
			Clear:      app.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
			Primitives: []app.Primitive{white, sh},
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		return func(x, y int) int { return int(pixels.RGBAAt(x, y).G) }
	}
	absDiff := func(a, b int) int {
		if a > b {
			return a - b
		}
		return b - a
	}

	t.Run("blurred inset", func(t *testing.T) {
		level := draw(t, app.Primitive{
			Kind:   app.ShadowPrimitive,
			Bounds: gfx.Rect{X: 60, Y: 60, Width: 80, Height: 80},
			Radius: 8,
			Color:  gfx.Color{Alpha: 0.6},
			Shadow: gfx.ShadowStyle{OffsetY: 6, Blur: 12, Inset: true},
		})
		for _, pt := range [][2]int{{59, 100}, {140, 100}, {100, 59}, {100, 140}, {61, 61}} {
			if got := level(pt[0], pt[1]); got != 255 {
				t.Errorf("exterior pixel (%d,%d) = %d, want untouched 255", pt[0], pt[1], got)
			}
		}
		topInner, center, bottomInner := level(100, 62), level(100, 100), level(100, 137)
		if topInner >= 180 {
			t.Errorf("top inner edge = %d, want a clearly darkened pixel", topInner)
		}
		if center != 255 {
			t.Errorf("center cavity = %d, want untouched 255", center)
		}
		if topInner >= bottomInner {
			t.Errorf("top inner edge (%d) is not darker than bottom inner edge (%d) for OffsetY=6", topInner, bottomInner)
		}
	})

	t.Run("crisp zero blur inset", func(t *testing.T) {
		level := draw(t, app.Primitive{
			Kind:   app.ShadowPrimitive,
			Bounds: gfx.Rect{X: 60, Y: 60, Width: 80, Height: 80},
			Radius: 0,
			Color:  gfx.Color{Alpha: 0.5},
			Shadow: gfx.ShadowStyle{Spread: 4, Blur: 0, Inset: true},
		})
		if got := level(59, 100); got != 255 {
			t.Errorf("crisp inset exterior = %d, want 255", got)
		}
		if got := level(62, 100); got >= 180 {
			t.Errorf("crisp inset inner band = %d, want clearly darkened", got)
		}
		if got := level(100, 100); got != 255 {
			t.Errorf("crisp inset center = %d, want untouched 255", got)
		}
	})

	collapsed := []struct {
		name   string
		bounds gfx.Rect
		shadow gfx.ShadowStyle
		maxY   int
	}{
		{
			name:   "collapsed cavity blurred odd height",
			bounds: gfx.Rect{X: 40, Y: 40, Width: 60, Height: 21},
			shadow: gfx.ShadowStyle{Blur: 8, Spread: 11, Inset: true},
			maxY:   58,
		},
		{
			name:   "collapsed cavity zero blur odd height",
			bounds: gfx.Rect{X: 40, Y: 40, Width: 60, Height: 21},
			shadow: gfx.ShadowStyle{Blur: 0, Spread: 11, Inset: true},
			maxY:   58,
		},
		{
			name:   "collapsed cavity exact boundary even height",
			bounds: gfx.Rect{X: 40, Y: 40, Width: 60, Height: 20},
			shadow: gfx.ShadowStyle{Blur: 8, Spread: 10, Inset: true},
			maxY:   57,
		},
	}
	for _, tc := range collapsed {
		t.Run(tc.name, func(t *testing.T) {
			level := draw(t, app.Primitive{
				Kind:   app.ShadowPrimitive,
				Bounds: tc.bounds,
				Radius: 6,
				Color:  gfx.Color{Alpha: 0.5},
				Shadow: tc.shadow,
			})
			top := int(tc.bounds.Y)
			bottom := int(tc.bounds.Y + tc.bounds.Height)
			left := int(tc.bounds.X)
			right := int(tc.bounds.X + tc.bounds.Width)
			midX := (left + right) / 2
			midY := top + int(tc.bounds.Height)/2
			for _, pt := range [][2]int{{left - 1, midY}, {right, midY}, {midX, top - 1}, {midX, bottom}, {left, top}} {
				if got := level(pt[0], pt[1]); got != 255 {
					t.Errorf("exterior pixel (%d,%d) = %d, want untouched 255", pt[0], pt[1], got)
				}
			}
			ref := level(midX, top+2)
			if ref >= 180 {
				t.Fatalf("interior reference pixel = %d, want darkened < 180", ref)
			}
			for y := top + 2; y <= tc.maxY; y++ {
				for x := left + 8; x <= right-8; x++ {
					if got := level(x, y); absDiff(got, ref) > 1 {
						t.Fatalf("interior pixel (%d,%d) = %d, want %d±1 (solid collapsed cavity)", x, y, got, ref)
					}
				}
			}
		})
	}
}
