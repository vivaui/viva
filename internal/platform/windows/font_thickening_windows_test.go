package windows

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestFontThickeningWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := newDirectRasterizer()
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	engine := r.engine
	if engine.thicken.Load() {
		t.Fatal("expected opt-in thickening")
	}
	defer engine.SetFontThickening(false)
	for _, lcd := range []bool{false, true} {
		for _, mono := range []bool{false, true} {
			label := wideMonoLine("Codex 123", 0, nil)
			label.Mono = mono
			if !mono {
				label.Value = "Codex 中文 123"
			}
			draw := func() []byte {
				pixels, usedLCD, err := r.rasterize(label, 1, 240, 28, lcd, 0)
				if err != nil || usedLCD != lcd {
					t.Fatal(err, usedLCD)
				}
				return bytes.Clone(pixels)
			}
			before := draw()
			gen := engine.FontGeneration()
			engine.SetFontThickening(true)
			engine.SetFontThickening(true)
			if engine.FontGeneration() != gen+1 {
				t.Fatal("expected exactly one invalidation")
			}
			after := draw()
			changed := 0
			for i := 3; i < len(before); i += 4 {
				if before[i] > after[i] || before[i] == 0 && after[i] != 0 {
					t.Fatalf("unexpected coverage at %d", i)
				}
				if before[i] != after[i] {
					changed++
				}
			}
			if changed == 0 {
				t.Fatal("expected increased edge coverage")
			}
			engine.SetFontThickening(false)
			if !bytes.Equal(before, draw()) {
				t.Fatal("original pixels not restored")
			}
			t.Logf("LCD=%t mono=%t: %d pixels gained coverage, original restored", lcd, mono, changed)
		}
	}
}

func TestFontThickeningWindowsBatch(t *testing.T) {
	engine, err := theTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.SetFontThickening(false)
	labels := pageLabels(0, platform.Color{Red: .93, Green: .94, Blue: .96, Alpha: 1})
	labels[0] = wideMonoLine("Codex 123", 24, nil)
	for _, alpha := range []float64{1, .5} {
		clear := platform.Color{Alpha: alpha}
		engine.SetFontThickening(false)
		base, before := renderPage(t, 700, 900, clear, true, labels)
		base.Close()
		engine.SetFontThickening(true)
		single, want := renderPage(t, 700, 900, clear, false, labels)
		single.Close()
		batch, got := renderPage(t, 700, 900, clear, true, labels)
		batch.Close()
		comparePixels(t, want, got)
		if bytes.Equal(before.Pix, got.Pix) {
			t.Fatal("batch did not apply thickening")
		}
	}
}
