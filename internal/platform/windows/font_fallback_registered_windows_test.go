package windows

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// A font registered at run time is not in DirectWrite's system collection. A face
// that names it as a fallback therefore used to draw .notdef, as if the family
// were not installed, while the same family as the primary drew its glyphs. The
// fallback has to search the collection the text format is made from.
func TestRegisteredFontDrawsFallbackCharacters(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := theTextEngine()
	if err != nil {
		t.Skipf("no DirectWrite: %v", err)
	}
	family, unregister, err := engine.RegisterFont(testIconsFont)
	if err != nil {
		t.Fatalf("register the test font: %v", err)
	}
	defer unregister()
	rasterizer, err := newDirectRasterizer()
	if err != nil {
		t.Skipf("no DirectWrite: %v", err)
	}
	defer rasterizer.close()

	white := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	draw := func(face gfx.MonoFace, value string, cells int32) []byte {
		runs := []gfx.TextRun{{Bytes: int32(len(value)), Cells: cells, Color: white}}
		label := platform.TextLabel{Value: value, Width: 48, Height: 32, FontSize: 20, CellWidth: 12, Mono: true, MonoFace: face, Runs: runs}
		pixels, _, err := rasterizer.rasterize(label, 1, 48, 32, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		return append([]byte(nil), pixels...)
	}
	base := gfx.MonoFamily("Consolas")
	// A code point in a private-use plane the test font does not map: every
	// family in the test draws it as the last-resort box.
	boxed := draw(base, "\U0010FFFE", 1)
	if bytes.Equal(draw(gfx.MonoFamily(family), testIcon, 1), boxed) {
		t.Fatal("the registered family as the primary drew the box")
	}
	stacked := draw(gfx.MonoStack(base, family), testIcon, 1)
	if bytes.Equal(stacked, boxed) {
		t.Fatal("the registered family as a fallback drew the box")
	}
	if bytes.Equal(stacked, draw(base, testIcon, 1)) {
		t.Fatal("the registered fallback changed no pixels")
	}
	// What the primary draws must not change because of the fallback.
	if !bytes.Equal(draw(gfx.MonoStack(base, family), "abc", 3), draw(base, "abc", 3)) {
		t.Fatal("the fallback changed how the primary draws the characters it has")
	}
}

func TestInterfaceFontFallbacksDrawRegisteredCharacters(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := theTextEngine()
	if err != nil {
		t.Skipf("no DirectWrite: %v", err)
	}
	family, unregister, err := engine.RegisterFont(testIconsFont)
	if err != nil {
		t.Fatalf("register the test font: %v", err)
	}
	defer unregister()
	defer engine.SetFontFallbacks()

	style := gfx.TextStyle{Size: 20, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
	boxed, err := engine.RasterizeText("\U0010FFFE", style, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	before, err := engine.RasterizeText(testIcon, style, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	genBefore := engine.FontGeneration()
	engine.SetFontFallbacks(family)
	if engine.FontGeneration() == genBefore {
		t.Fatal("SetFontFallbacks did not advance FontGeneration")
	}
	after, err := engine.RasterizeText(testIcon, style, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(after.Pix, boxed.Pix) {
		t.Fatal("proportional interface text with registered fallback still drew the missing-glyph box")
	}
	if bytes.Equal(after.Pix, before.Pix) {
		t.Fatal("SetFontFallbacks changed no pixels for a character only in the registered fallback")
	}

	// Italic runs must also pick up the interface fallback and invalidate on clear/register.
	italicStyle := gfx.TextStyle{Size: 20, Italic: true, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
	italicWithFallback, err := engine.RasterizeText(testIcon, italicStyle, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(italicWithFallback.Pix, boxed.Pix) {
		t.Fatal("italic proportional text with registered fallback drew the missing-glyph box")
	}

	// Clearing fallbacks restores default shaping and releases cached interface fallbacks.
	engine.SetFontFallbacks()
	cleared, err := engine.RasterizeText(testIcon, style, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cleared.Pix, before.Pix) {
		t.Fatal("clearing SetFontFallbacks did not restore prior pixels")
	}
	engine.mu.Lock()
	for _, entry := range engine.fittedGrid.fallbacks {
		if entry.fallbackRev > 0 {
			engine.mu.Unlock()
			t.Fatalf("cleared interface fallback leaked COM entry: %+v", entry)
		}
	}
	engine.mu.Unlock()
}

func TestInterfaceFontFallbacksBeforeRegisterAndItalicCacheReset(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := theTextEngine()
	if err != nil {
		t.Skipf("no DirectWrite: %v", err)
	}
	defer engine.SetFontFallbacks()

	// Set the fallback chain first so warming the italic cache below populates
	// the exact cache key that RegisterFont and unregister must invalidate.
	const expectedFamily = "Viva Test Icons"
	engine.SetFontFallbacks(expectedFamily)

	italicStyle := gfx.TextStyle{Size: 20, Italic: true, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
	boxed, err := engine.RasterizeText("\U0010FFFE", italicStyle, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	before, err := engine.RasterizeText(testIcon, italicStyle, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}

	family, unregister, err := engine.RegisterFont(testIconsFont)
	if err != nil {
		t.Fatalf("register the test font: %v", err)
	}
	unregistered := false
	defer func() {
		if !unregistered {
			unregister()
		}
	}()
	if family != expectedFamily {
		t.Fatalf("registered test font family = %q, want %q", family, expectedFamily)
	}

	afterRegister, err := engine.RasterizeText(testIcon, italicStyle, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(afterRegister.Pix, boxed.Pix) || bytes.Equal(afterRegister.Pix, before.Pix) {
		t.Fatal("RegisterFont did not invalidate italic cache or resolve registered fallback for the same cache key")
	}

	unregister()
	unregistered = true

	afterUnregister, err := engine.RasterizeText(testIcon, italicStyle, 1, 48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(afterUnregister.Pix, afterRegister.Pix) {
		t.Fatal("unregistering the fallback font did not invalidate italic cache for the same cache key")
	}
	if !bytes.Equal(afterUnregister.Pix, before.Pix) {
		t.Fatal("unregistering the fallback font did not restore prior italic raster for the same cache key")
	}
}

func TestInterfaceFontFallbacksBatchWidthsConcurrent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := theTextEngine()
	if err != nil {
		t.Skipf("no DirectWrite: %v", err)
	}
	family, unregister, err := engine.RegisterFont(testIconsFont)
	if err != nil {
		t.Fatalf("register the test font: %v", err)
	}
	defer unregister()
	defer engine.SetFontFallbacks()
	engine.SetFontFallbacks(family)

	values := make([]string, 96)
	for i := range values {
		values[i] = testIcon
	}
	got := make([]float32, len(values))
	engine.Widths(got, values, 20, 400, false)
	want := engine.Width(testIcon, 20, 400)
	for i, w := range got {
		if w != want {
			t.Fatalf("Widths[%d] = %v, want %v", i, w, want)
		}
	}
}
