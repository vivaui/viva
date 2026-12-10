package textenginetest

import (
	"bytes"
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// RunFaces applies the shaped-line contract to two installed proportional fonts,
// including their bold/italic variants, fallback scripts and warmed cache entries.
func RunFaces(t *testing.T, engine gfx.FaceTextEngine, first, second string) {
	t.Helper()
	faces := []gfx.FontFace{gfx.FontFamily(first), gfx.FontFamily(second)}
	width := func(face gfx.FontFace) float32 {
		return engine.WidthFace("Wim 012345", gfx.TextStyle{Size: 20, Face: face})
	}
	a, b := width(faces[0]), width(faces[1])
	if a <= 0 || b <= 0 || math.Abs(float64(a-b)) < .1 {
		t.Fatalf("two installed faces measured identically: %s=%g %s=%g", first, a, second, b)
	}
	for _, face := range faces {
		for _, italic := range []bool{false, true} {
			name := gfx.FontFamilyName(face) + "/regular"
			if italic {
				name = gfx.FontFamilyName(face) + "/italic"
			}
			t.Run(name, func(t *testing.T) {
				Run(t, faceEngine{engine, face, italic})
			})
		}
	}
	if width(faces[0]) != a || width(faces[1]) != b {
		t.Fatal("another face's queries replaced a cached line")
	}
	missing := gfx.FontStack(gfx.FontFamily("Viva nonexistent proportional test family"), first)
	if engine.WidthFace("中文 office 👍🏽", gfx.TextStyle{Size: 16, Face: missing}) <= 0 {
		t.Fatal("a missing primary family prevented platform fallback")
	}
	if got := width(missing); math.Abs(float64(got-a)) > tolerance {
		t.Fatalf("missing primary ignored its explicit fallback: got %g, want %s at %g", got, first, a)
	}
	if rasterizer, ok := engine.(gfx.TextRasterizer); ok {
		render := func(face gfx.FontFace) []byte {
			t.Helper()
			bitmap, err := rasterizer.RasterizeText("Wim 012345 中文", gfx.TextStyle{
				Size: 20, Face: face, Color: gfx.Color{Alpha: 1},
			}, 1, 300, 48)
			if err != nil {
				t.Fatal(err)
			}
			return bitmap.Pix
		}
		if bytes.Equal(render(faces[0]), render(faces[1])) {
			t.Fatal("two proportional faces rasterized identical glyphs")
		}
	}
}

type faceEngine struct {
	engine gfx.FaceTextEngine
	face   gfx.FontFace
	italic bool
}

func (engine faceEngine) Width(value string, size, weight float32) float32 {
	return engine.engine.WidthFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: engine.italic, Face: engine.face})
}

func (engine faceEngine) Caret(value string, size, weight float32, offset int) float32 {
	return engine.engine.CaretFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: engine.italic, Face: engine.face}, offset)
}

func (engine faceEngine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	return engine.engine.SelectionFace(dst, value, gfx.TextStyle{Size: size, Weight: weight, Italic: engine.italic, Face: engine.face}, start, end)
}

func (engine faceEngine) OffsetAt(value string, size, weight, x float32) int {
	return engine.engine.HitFace(value, gfx.TextStyle{Size: size, Weight: weight, Italic: engine.italic, Face: engine.face}, x).Offset
}
