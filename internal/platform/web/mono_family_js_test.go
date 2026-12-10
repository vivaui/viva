//go:build js && wasm

package web

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/lineengine"
)

func TestAFixedPitchFaceNamesItsFallbacksToTheBrowserInOrderBeforeTheGenericFamily(t *testing.T) {
	stack := gfx.MonoStack(gfx.MonoFamily("Test Maple Mono NF"), "Test LXGW WenKai Mono Lite", "Test Symbols")
	want := "'Test Maple Mono NF', 'Test LXGW WenKai Mono Lite', 'Test Symbols', monospace"
	if got := cssMonoFamilies(stack); got != want {
		t.Errorf("font-family = %q, want %q", got, want)
	}
	if got := cssMonoFamilies(gfx.MonoClassic); got != "'Courier New', Courier, monospace" {
		t.Errorf("classic = %q", got)
	}
	if got := cssMonoFamilies(gfx.MonoSystem); got != "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace" {
		t.Errorf("system = %q", got)
	}
}

func TestProportionalCSSKeepsNamedFacesIndependentOfInterfaceFamily(t *testing.T) {
	engine := lineengine.New(&domMeasurer{})
	original := lineengine.InterfaceFamily()
	defer engine.SetFontFamily(original)
	face := gfx.FontStack(gfx.FontFamily("Test Prose"), "Test CJK")
	engine.SetFontFamily("Test UI")
	before := cssFaceFont(18, gfx.WeightBold, true, face)
	engine.SetFontFamily("Other UI")
	if got := cssFaceFont(18, gfx.WeightBold, true, face); got != before {
		t.Fatalf("interface family changed an explicit face: %q -> %q", before, got)
	}
	want := "italic 700 18px 'Test Prose', 'Test CJK', system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif"
	if before != want {
		t.Fatalf("explicit face CSS=%q, want %q", before, want)
	}
}
