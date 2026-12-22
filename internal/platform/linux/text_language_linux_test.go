//go:build !android

package linux

import (
	"bytes"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// The text language chooses Pango's fallback faces for glyphs the interface
// face lacks: the same Han character draws with the Simplified or the
// Traditional cascade.
func TestTextLanguageChoosesTheFallbackFaces(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango on this machine")
	}
	families := FontFamilies()
	hasSimplified := slices.ContainsFunc(families, func(family string) bool {
		return family == "Noto Sans CJK SC" || family == "Noto Serif CJK SC"
	})
	hasTraditional := slices.ContainsFunc(families, func(family string) bool {
		return family == "Noto Sans CJK TC" || family == "Noto Serif CJK TC"
	})
	if !hasSimplified || !hasTraditional {
		t.Skipf("Simplified and Traditional CJK families are not both installed")
	}
	engine.SetFontFamily("")
	engine.SetTextLanguage("")
	t.Cleanup(func() {
		engine.SetTextLanguage("")
		engine.SetFontFamily("")
	})
	render := func(language string) []byte {
		t.Helper()
		engine.SetTextLanguage(language)
		bitmap, err := engine.RasterizeText("歷", gfx.TextStyle{
			Size: 32, Weight: gfx.WeightRegular, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		}, 1, 64, 64)
		if err != nil {
			t.Fatal(err)
		}
		return bitmap.Pix
	}
	simplified := render("zh-CN")
	generation := engine.FontGeneration()
	engine.SetTextLanguage("zh-CN")
	if engine.FontGeneration() != generation {
		t.Fatal("naming the language already in use moved the generation")
	}
	traditional := render("zh-TW")
	if bytes.Equal(simplified, traditional) {
		t.Fatal("Simplified and Traditional Chinese drew the same fallback glyph")
	}
	if engine.FontGeneration() == generation {
		t.Fatal("changing the text language did not move the generation")
	}
	if restored := render("zh-CN"); !bytes.Equal(restored, simplified) {
		t.Fatal("returning to Simplified Chinese did not restore its glyph")
	}
}
