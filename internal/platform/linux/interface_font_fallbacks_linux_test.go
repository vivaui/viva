//go:build !android

package linux

import (
	"slices"
	"testing"
)

func TestCStringAtNilReturnsEmpty(t *testing.T) {
	if got := cStringAt(nil); got != "" {
		t.Fatalf("cStringAt(nil) = %q, want empty", got)
	}
}

func TestSetFontFallbacksValidationAndGeneration(t *testing.T) {
	engine := newTestEngine(t)
	t.Cleanup(func() { engine.SetFontFallbacks() })

	gen0 := engine.FontGeneration()
	engine.SetFontFallbacks("", "   ", "Bad,Comma", "Bad\x00Null")
	if engine.FontGeneration() != gen0 || len(engine.fallbacks) != 0 {
		t.Fatalf("invalid fallbacks mutated state: gen %d->%d fallbacks=%v", gen0, engine.FontGeneration(), engine.fallbacks)
	}

	engine.SetFontFallbacks("  GoIM Noto Emoji ", "GoIM Noto Emoji", "Second Fallback")
	gen1 := engine.FontGeneration()
	if gen1 == gen0 || !slices.Equal(engine.fallbacks, []string{"GoIM Noto Emoji", "Second Fallback"}) {
		t.Fatalf("unexpected fallback state: gen %d->%d fallbacks=%v", gen0, gen1, engine.fallbacks)
	}

	// Idempotent update must not bump generation.
	engine.SetFontFallbacks("GoIM Noto Emoji", "Second Fallback")
	if engine.FontGeneration() != gen1 {
		t.Fatalf("idempotent SetFontFallbacks advanced generation: %d -> %d", gen1, engine.FontGeneration())
	}

	engine.SetFontFallbacks()
	if engine.FontGeneration() == gen1 || len(engine.fallbacks) != 0 {
		t.Fatalf("clearing fallbacks failed: gen=%d fallbacks=%v", engine.FontGeneration(), engine.fallbacks)
	}
}
