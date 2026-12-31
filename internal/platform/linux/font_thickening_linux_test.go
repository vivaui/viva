//go:build !android

package linux

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestFontThickeningRepaintsWithoutChangingLayout(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("Pango unavailable")
	}
	defer engine.SetFontThickening(engine.thicken.Load())
	services, err := newTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer services.close()
	label := interfaceFontLabel(engine.FontGeneration())
	label.Value = "Codex 中文 123"
	draw := func(on bool) []byte {
		engine.SetFontThickening(on)
		generation := engine.FontGeneration()
		engine.SetFontThickening(on)
		if generation != engine.FontGeneration() {
			t.Fatal("unchanged option invalidated labels")
		}
		pixels, _, err := services.rasterize(label, 1, 220, 28, false)
		if err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	before := draw(false)
	gen := engine.FontGeneration()
	after := draw(true)
	if gen == engine.FontGeneration() || bytes.Equal(before, after) {
		t.Fatal("expected a new glyph image")
	}
	for i := 3; i < len(before); i += 4 {
		if after[i] < before[i] || (before[i] == 0 && after[i] != 0) {
			t.Fatal("changed glyph bounds or reduced coverage")
		}
	}
	if !bytes.Equal(before, draw(false)) {
		t.Fatal("original coverage not restored")
	}
}

func TestThickeningLCDChannels(t *testing.T) {
	p := []byte{0, 128, 255, 0}
	label := interfaceFontLabel(0)
	platform.ThickenCoverage(p, true, &label)
	if p[0] != 0 || p[1] <= 128 || p[2] != 255 {
		t.Fatal(p)
	}
}

func TestFontThickeningIsOptIn(t *testing.T) {
	engine, err := newTextEngine()
	if err != nil {
		t.Skipf("Pango unavailable: %v", err)
	}
	defer engine.close()
	if engine.thicken.Load() {
		t.Fatal("font thickening should start disabled")
	}
	generation := engine.FontGeneration()
	engine.SetFontThickening(false)
	if engine.FontGeneration() != generation {
		t.Fatal("disabling the default should not invalidate labels")
	}
}
