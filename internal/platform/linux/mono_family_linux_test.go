package linux

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// The list is split on commas without trimming (pango_font_description_set_family),
// so a space after a comma would become part of the next name: " monospace" is no
// generic family to fontconfig, which then fell back to sans-serif (motty#2321).
// A System stack names the family fontconfig resolves "monospace" to first, its
// own primary, so its fallbacks draw only what the primary lacks and the stack
// keeps the System face's cell.
func TestAFixedPitchFaceNamesItsFallbacksToPangoInOrderBeforeTheGenericFamily(t *testing.T) {
	mono := systemMonoFamily()
	if mono == "" || mono == "monospace" {
		t.Fatalf("fontconfig resolved the generic monospace alias to %q", mono)
	}
	maple := gfx.MonoFamily("Test Maple Mono NF")
	stack := gfx.MonoStack(maple, "Test LXGW WenKai Mono Lite", "Test Symbols")
	for _, test := range []struct {
		name string
		face gfx.MonoFace
		want string
	}{
		{"system", gfx.MonoSystem, "monospace"},
		{"classic", gfx.MonoClassic, "DejaVu Sans Mono"},
		{"family", maple, "Test Maple Mono NF,monospace"},
		{"stack", stack, "Test Maple Mono NF,Test LXGW WenKai Mono Lite,Test Symbols,monospace"},
		{"system stack", gfx.MonoStack(gfx.MonoSystem, "Test CJK"), mono + ",Test CJK,monospace"},
		{"classic stack", gfx.MonoStack(gfx.MonoClassic, "Test CJK"), "DejaVu Sans Mono,Test CJK,monospace"},
	} {
		if got := monoFamily(test.face); got != test.want {
			t.Errorf("%s: family list = %q, want %q", test.name, got, test.want)
		}
	}
}

// Fontconfig ranks a concrete family above the generic monospace alias when both
// are named in one family list, so before the System stack named the resolved
// monospace family first, its first fallback became the stack's primary font and
// the cell changed with it.
func TestSystemMonoStackKeepsTheSystemCell(t *testing.T) {
	baseWidth, baseHeight, err := MeasureMono(13, gfx.MonoSystem)
	if err != nil {
		t.Fatal(err)
	}
	stackWidth, stackHeight, err := MeasureMono(13, gfx.MonoStack(gfx.MonoSystem, "Noto Sans CJK SC"))
	if err != nil {
		t.Fatal(err)
	}
	if stackWidth != baseWidth || stackHeight != baseHeight {
		t.Fatalf("system stack cell = %vx%v, system cell = %vx%v", stackWidth, stackHeight, baseWidth, baseHeight)
	}
}
