//go:build darwin && vivahead && !ios

package darwin

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textenginetest"
)

func proportionalTestFaces(t *testing.T) (gfx.FontFace, gfx.FontFace) {
	t.Helper()
	families := FontFamilies()
	if !slices.Contains(families, "Arial") || !slices.Contains(families, "Georgia") {
		t.Skip("Arial and Georgia are required for the native font comparison")
	}
	return gfx.FontFamily("Arial"), gfx.FontFamily("Georgia")
}

func TestProportionalFacesPassNativeShapingContract(t *testing.T) {
	first, second := proportionalTestFaces(t)
	textenginetest.RunFaces(t, SharedTextEngine(), gfx.FontFamilyName(first), gfx.FontFamilyName(second))
}

func TestNamedProportionalFaceDoesNotFollowInterfaceFontChanges(t *testing.T) {
	first, second := proportionalTestFaces(t)
	engine := SharedTextEngine()
	original := engine.family
	defer engine.SetFontFamily(original)
	style := gfx.TextStyle{Size: 20, Face: first}
	before := engine.WidthFace("Wim 012345 中文", style)
	engine.SetFontFamily(gfx.FontFamilyName(second))
	if after := engine.WidthFace("Wim 012345 中文", style); before != after {
		t.Fatalf("interface font changed an explicit face: %g -> %g", before, after)
	}
}

func TestProportionalFacesKeepMeasurementsAndHitsIndependent(t *testing.T) {
	first, second := proportionalTestFaces(t)
	engine := SharedTextEngine()
	var canvas gfx.Canvas
	canvas.SetTextEngine(engine)
	const value = "Wim 012345"
	a := gfx.TextStyle{Size: 20, Face: first}
	b := gfx.TextStyle{Size: 20, Face: second}
	ui := canvas.TextWidth(value, 20)
	generation := engine.FontGeneration()
	wa, wb := canvas.TextWidthStyle(value, a), canvas.TextWidthStyle(value, b)
	if wa <= 0 || wb <= 0 || math.Abs(float64(wa-wb)) < .1 {
		t.Fatalf("distinct proportional faces measured identically: Arial=%g Georgia=%g", wa, wb)
	}
	for range 3 {
		for _, tc := range []struct {
			style gfx.TextStyle
			width float32
		}{{b, wb}, {a, wa}} {
			if got := canvas.TextWidthStyle(value, tc.style); got != tc.width {
				t.Fatalf("another face changed a warm line: got %g, want %g", got, tc.width)
			}
			if end := canvas.TextCaretStyle(value, tc.style, len(value)); math.Abs(float64(end-tc.width)) > .01 {
				t.Fatalf("caret ended at %g, width %g", end, tc.width)
			}
			if at := canvas.TextOffsetAtStyle(value, tc.style, tc.width+10); at != len(value) {
				t.Fatalf("right-edge hit = %d, want %d", at, len(value))
			}
			spans := canvas.TextSelectionStyle(nil, value, tc.style, 0, len(value))
			if len(spans) != 1 || math.Abs(float64(spans[0].Width-tc.width)) > .01 {
				t.Fatalf("full selection disagrees with glyphs: spans=%v width=%g", spans, tc.width)
			}
		}
	}
	if got := canvas.TextWidth(value, 20); got != ui || engine.FontGeneration() != generation {
		t.Fatalf("per-run face changed the interface font: width=%g want=%g generation=%d want=%d", got, ui, engine.FontGeneration(), generation)
	}
}

func TestProportionalFaceChangesInvalidateRetainedLabels(t *testing.T) {
	first, second := proportionalTestFaces(t)
	offscreen, err := NewCPUOffscreen(240, 40, 1, Color{Alpha: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer offscreen.Close()
	labels := []platform.TextLabel{{
		Value: "Wim 012345", Identity: gfx.TextIdentity{Owner: 1, Item: 1},
		Width: 240, Height: 40, FontSize: 20, Face: first,
		Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}}
	render := func() []byte {
		t.Helper()
		if err := offscreen.Set(nil, labels, nil); err != nil {
			t.Fatal(err)
		}
		pixels, _, _, err := offscreen.Render()
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Clone(pixels)
	}
	before := render()
	labels[0].Face = second
	if bytes.Equal(before, render()) {
		t.Fatal("changing only the face reused the old label picture")
	}
	labels[0].Face = first
	if !bytes.Equal(before, render()) {
		t.Fatal("returning to the first face changed its glyphs")
	}
}

func TestProportionalFacesReachTheNativeEditorOverlay(t *testing.T) {
	first, second := proportionalTestFaces(t)
	offscreen, err := NewCPUOffscreen(240, 40, 1, Color{Alpha: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer offscreen.Close()
	input := &TextInput{
		Width: 240, Height: 40, FontSize: 20, Face: first,
		Color: Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		State: TextState{Value: "Wim 012345"}, HideNativeOverlays: true,
		OnEvent: func(platform.TextEvent) (platform.TextState, error) { return platform.TextState{}, nil },
	}
	render := func() []byte {
		t.Helper()
		if err := offscreen.Set(nil, nil, input); err != nil {
			t.Fatal(err)
		}
		pixels, _, _, err := offscreen.Render()
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Clone(pixels)
	}
	before := render()
	input.Face = second
	if bytes.Equal(before, render()) {
		t.Fatal("the native editor drew the interface font instead of its declared face")
	}
}
