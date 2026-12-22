//go:build darwin && !ios

package darwin

import (
	"bytes"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// The text language chooses the fallback faces for glyphs the system face lacks:
// the same Han character draws with the Simplified or the Traditional cascade.
func TestTextLanguageChoosesTheFallbackFaces(t *testing.T) {
	families := FontFamilies()
	if !slices.Contains(families, "PingFang SC") || !slices.Contains(families, "PingFang TC") || !slices.Contains(families, "Helvetica Neue") {
		t.Skipf("PingFang SC, PingFang TC and Helvetica Neue are not all installed")
	}
	engine := SharedTextEngine()
	// The system UI face shares glyphs across its regional variants today; a
	// chosen family hands the character to PingFang SC or TC as the language asks.
	engine.SetFontFamily("Helvetica Neue")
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
