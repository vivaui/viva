package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestSetInterfaceFontFallbacksValidationAndGeneration(t *testing.T) {
	engine := PlatformTextEngine()
	aware, hasAware := engine.(gfx.FontFamilyAware)
	_, hasFallbacks := engine.(gfx.FontFallbackAware)
	if !hasFallbacks || !hasAware {
		if SetInterfaceFontFallbacks("Example Fallback") {
			t.Fatal("SetInterfaceFontFallbacks reported true on an engine without FontFallbackAware")
		}
		return
	}
	t.Cleanup(func() { SetInterfaceFontFallbacks() })
	SetInterfaceFontFallbacks()

	gen0 := aware.FontGeneration()
	// Invalid entries (empty, commas, control characters, overlong) are ignored and leave generation unchanged.
	if !SetInterfaceFontFallbacks("", "   ", "Bad,Name", "Bad\x00Name", "Bad\nName") {
		t.Fatal("SetInterfaceFontFallbacks reported false on a FontFallbackAware engine")
	}
	if aware.FontGeneration() != gen0 {
		t.Fatalf("invalid fallback entries advanced FontGeneration: %d -> %d", gen0, aware.FontGeneration())
	}

	// Valid fallback advances FontGeneration once; duplicate/equivalent calls are idempotent.
	if !SetInterfaceFontFallbacks("  Viva Fallback One  ", "Viva Fallback One", "Bad,Comma", "Viva Fallback Two") {
		t.Fatal("SetInterfaceFontFallbacks reported false")
	}
	gen1 := aware.FontGeneration()
	if gen1 == gen0 {
		t.Fatal("SetInterfaceFontFallbacks did not advance FontGeneration")
	}
	if !SetInterfaceFontFallbacks("Viva Fallback One", "Viva Fallback Two") {
		t.Fatal("repeat SetInterfaceFontFallbacks reported false")
	}
	if aware.FontGeneration() != gen1 {
		t.Fatalf("idempotent SetInterfaceFontFallbacks advanced FontGeneration: %d -> %d", gen1, aware.FontGeneration())
	}

	// Clearing with no arguments restores default and advances FontGeneration once.
	if !SetInterfaceFontFallbacks() {
		t.Fatal("clearing SetInterfaceFontFallbacks reported false")
	}
	gen2 := aware.FontGeneration()
	if gen2 == gen1 {
		t.Fatal("clearing SetInterfaceFontFallbacks did not advance FontGeneration")
	}
	if !SetInterfaceFontFallbacks() {
		t.Fatal("repeat clear reported false")
	}
	if aware.FontGeneration() != gen2 {
		t.Fatalf("repeat clear advanced FontGeneration: %d -> %d", gen2, aware.FontGeneration())
	}
}
