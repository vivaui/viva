//go:build !android

package linux

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textenginetest"
	"github.com/vivaui/viva/text"
)

var _ gfx.StyledTextEngine = (*textEngine)(nil)

func TestProportionalFacesPassNativeShapingContract(t *testing.T) {
	textenginetest.RunFaces(t, newTestEngine(t), "DejaVu Sans", "DejaVu Serif")
}

func TestProportionalFaceReachesNativeEditorAndCandidateGeometry(t *testing.T) {
	engine := newTestEngine(t)
	face := gfx.FontFamily("DejaVu Serif")
	style := gfx.TextStyle{Size: 20, Face: face}
	input := platform.TextInput{
		X: 10, Width: 300, Height: 40, FontSize: style.Size, Face: face,
		State: platform.TextState{Value: "Wim 012345中文", Selection: text.Range{Start: 1, End: 3}},
	}
	state := &linuxTextInput{enabled: true, engine: engine, input: input, state: input.State}
	if err := state.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(state.labels) != 1 || state.labels[0].Face != face {
		t.Fatalf("native editor label lost its face: %+v", state.labels)
	}
	caret := engine.CaretFace(input.State.Value, style, 3)
	if math.Abs(float64(state.caret.Bounds.X-input.X-caret)) > .01 {
		t.Fatalf("candidate anchor x=%g, want %g", state.caret.Bounds.X, input.X+caret)
	}
	if index, err := state.nearestTextIndex(caret); err != nil || index != 3 {
		t.Fatalf("native pointer hit=%d err=%v, want boundary 3", index, err)
	}
}

func TestItalicPangoLineHasSeparateCacheEntry(t *testing.T) {
	engine := newTestEngine(t)
	engine.mu.Lock()
	regular, regularErr := engine.lineStyleLocked("Italic 本文", 16, 0, false)
	italic, italicErr := engine.lineStyleLocked("Italic 本文", 16, 0, true)
	engine.mu.Unlock()
	if regularErr != nil || italicErr != nil || regular == italic {
		t.Fatalf("Pango regular/italic lines = %p/%p, errs=%v/%v", regular, italic, regularErr, italicErr)
	}
}

func newTestEngine(t *testing.T) *textEngine {
	t.Helper()
	engine, err := newTextEngine()
	if err != nil {
		t.Skipf("no Pango: %v", err)
	}
	t.Cleanup(engine.close)
	return engine
}

func TestEnginePassesTheTextEngineContract(t *testing.T) {
	textenginetest.Run(t, newTestEngine(t))
}

func TestFittedPangoCaretsKeepTheEdgesOfADirectionChange(t *testing.T) {
	const prefix, value = "a\u0301\U00010437 ", "a\u0301\U00010437 \u0633\u0644\u0627\u0645 z"
	const span, size = 108, 20
	engine := newTestEngine(t)
	var canvas gfx.Canvas
	canvas.SetTextEngine(engine)
	keep := gfx.FittedMonoCaret{Offset: -1, Leading: -1, Trailing: -1}
	carets, ok := canvas.FittedBidiMonoCarets([]gfx.FittedMonoCaret{keep}, value, gfx.TextStyle{Size: size}, span)
	if !ok || len(carets) != 11 || carets[0] != keep {
		t.Fatalf("did not append fitted grapheme carets: %+v, %v", carets, ok)
	}
	carets = carets[1:]
	if left, right := carets[0], carets[len(carets)-1]; left.Offset != 0 || math.Abs(float64(left.Leading)) > 0.01 ||
		right.Offset != len(value) || math.Abs(float64(right.Trailing-span)) > 0.01 {
		t.Errorf("fitted run edges %+v and %+v should span 0 to %d", left, right, span)
	}
	start, end := carets[3], carets[7]
	if start.Offset != len(prefix) || start.Leading <= start.Trailing || end.Offset != len(value)-2 ||
		math.Abs(float64(start.Leading-end.Leading)) > 0.01 || math.Abs(float64(start.Trailing-end.Trailing)) > 0.01 {
		t.Errorf("unexpected edges of the Arabic run: start %+v end %+v", start, end)
	}
	first := carets[4].Trailing - carets[3].Leading
	last := carets[7].Trailing - carets[6].Leading
	if first >= 0 || last >= 0 || carets[5].Leading <= carets[7].Trailing {
		t.Errorf("Arabic internal advances did not run right to left: %+v", carets[3:8])
	}
}

func TestMixedDirectionHitUsesTheClickedClusterEdge(t *testing.T) {
	engine := newTestEngine(t)
	const prefix, first, second, tail = "ab ", "\u05d0\u05b7", "\u05d1", " cd"
	const value = prefix + first + second + tail
	const start, middle, end = len(prefix), len(prefix + first), len(prefix + first + second)
	const size = 20
	span := func(from, to int) gfx.TextSpan {
		t.Helper()
		spans := engine.Selection(nil, value, size, 0, from, to)
		if len(spans) != 1 || spans[0].Width <= 0 {
			t.Fatalf("selection [%d,%d) spans = %+v", from, to, spans)
		}
		return spans[0]
	}
	leftLatin := span(start-1, start)
	leftRTL := span(middle, end)
	rightRTL := span(start, middle)
	rightLatin := span(end, end+1)
	for _, check := range []struct {
		name string
		x    float32
		want int
	}{
		{"Latin before RTL", leftLatin.X + 0.9*leftLatin.Width, start},
		{"RTL at left boundary", leftRTL.X + 0.1*leftRTL.Width, end},
		{"RTL at right boundary", rightRTL.X + 0.9*rightRTL.Width, start},
		{"Latin after RTL", rightLatin.X + 0.1*rightLatin.Width, end},
		{"RTL between graphemes", rightRTL.X + 0.1*rightRTL.Width, middle},
	} {
		if got := engine.OffsetAt(value, size, 0, check.x); got != check.want {
			t.Errorf("%s: hit at %.2f returned byte %d, want %d", check.name, check.x, got, check.want)
		}
	}
}

func TestTextEngineRasterizesProportionalText(t *testing.T) {
	engine := newTestEngine(t)
	textenginetest.TransparentColorGlyphs(t, engine)
	bitmap, err := engine.RasterizeText("Privacy 中文", gfx.TextStyle{
		Size: 14, Weight: gfx.WeightSemibold, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}, 2, 240, 56)
	if err != nil {
		t.Fatal(err)
	}
	ink := false
	for index := 3; index < len(bitmap.Pix); index += 4 {
		ink = ink || bitmap.Pix[index] != 0
	}
	if bitmap.Width != 240 || bitmap.Height != 56 || bitmap.Stride != 960 || !ink {
		t.Fatalf("rasterized bitmap = %dx%d stride %d, ink=%v", bitmap.Width, bitmap.Height, bitmap.Stride, ink)
	}
}

// The Linux editor must measure what the label draws: a line's ink ends where its width
// says, with the same layout shaping both.
func TestAnEngineWidthIsWhereTheDrawnGlyphsEnd(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango")
	}
	services, err := newTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer services.close()
	for _, scale := range []float32{1, 2} {
		for _, value := range []string{"Hello world", "2213123中文", "192.168.1.1 主机", "office affine ffi"} {
			label := platform.TextLabel{Value: value, Width: 300, Height: 28, FontSize: 14, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
			bounds := rasterAlphaBoundsAt(t, services, label, scale)
			width := engine.Width(value, 14, 0) * scale
			// The ink lies inside the advance box to within a glyph's side bearing.
			if float64(bounds.maxX+1) > float64(width)+3 || float64(bounds.maxX+1) < float64(width)-6*float64(scale) {
				t.Errorf("%q at %gx: ink ends at %d, the engine's width is %v device pixels", value, scale, bounds.maxX+1, width)
			}
		}
	}
}

// A digit run is drawn the same whether or not another piece follows it (the squeeze that
// laid out 2213123 narrower before 中文 is gone): the columns the digits cover are
// identical in both bitmaps.
func TestADigitRunIsNotSqueezedByWhatFollowsIt(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango")
	}
	services, err := newTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer services.close()
	for _, scale := range []float32{1, 1.5, 2} {
		alone := platform.TextLabel{Value: "2213123", Width: 200, Height: 28, FontSize: 14, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
		followed := alone
		followed.Value = "2213123中文"
		width, height := int(math.Ceil(float64(alone.Width*scale))), int(math.Ceil(float64(alone.Height*scale)))
		aloneBits, _, err := services.rasterize(alone, scale, width, height, false)
		if err != nil {
			t.Fatal(err)
		}
		followedBits, _, err := services.rasterize(followed, scale, width, height, false)
		if err != nil {
			t.Fatal(err)
		}
		// Stay clear of the last digit's antialiasing against the first character.
		columns := int(engine.Width("2213123", 14, 0)*scale) - 2
		for row := range height {
			left := aloneBits[row*width*4 : (row*width+columns)*4]
			right := followedBits[row*width*4 : (row*width+columns)*4]
			if !bytes.Equal(left, right) {
				t.Fatalf("at %gx the digits differ when 中文 follows them (row %d)", scale, row)
			}
		}
	}
}

func BenchmarkEngine(b *testing.B) {
	engine, err := newTextEngine()
	if err != nil {
		b.Skipf("no Pango: %v", err)
	}
	defer engine.close()
	const line = "192.168.1.1 主机 Settings and preferences"
	distinct := make([]string, 4096) // more than the cache holds, so each is shaped
	for index := range distinct {
		distinct[index] = fmt.Sprintf("%s %d", line, index)
	}
	engine.Width(line, 14, 0)
	engine.Caret(line, 14, 0, 12)
	b.Run("WidthHit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			engine.Width(line, 14, 0)
		}
	})
	b.Run("CaretHit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			engine.Caret(line, 14, 0, 12)
		}
	})
	b.Run("OffsetAtHit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			engine.OffsetAt(line, 14, 0, 60)
		}
	})
	b.Run("WidthMiss", func(b *testing.B) {
		b.ReportAllocs()
		for index := 0; b.Loop(); index++ {
			engine.Width(distinct[index%len(distinct)], 14, 0)
		}
	})
	b.Run("CaretMiss", func(b *testing.B) {
		b.ReportAllocs()
		for index := 0; b.Loop(); index++ {
			engine.Caret(distinct[index%len(distinct)], 14, 0, 12)
		}
	})
}

func TestSelectionIncludesEveryGlyphInFallbackCluster(t *testing.T) {
	engine := newTestEngine(t)
	for _, cluster := range []string{"👍🏽", "👩‍👩‍👦", "a\u0301"} {
		value := cluster + " ok"
		spans := engine.Selection(nil, value, 14, 0, 0, len(cluster))
		end := engine.Caret(value, 14, 0, len(cluster))
		if len(spans) != 1 || spans[0].X != 0 || math.Abs(float64(spans[0].Width-end)) > .01 {
			t.Errorf("%q spans = %v, caret at %g", cluster, spans, end)
		}
	}
}
