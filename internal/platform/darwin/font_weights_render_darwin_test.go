//go:build darwin && vivahead && !ios

package darwin

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// renderMonoLabel draws value in a fixed-pitch face through the native renderer.
func renderMonoLabel(t *testing.T, face gfx.MonoFace, fontGeneration uint32) []byte {
	t.Helper()
	offscreen, err := NewOffscreen(260, 40, 1, Color{Alpha: 1})
	if err != nil {
		t.Skipf("no Metal device: %v", err)
	}
	defer offscreen.Close()
	label := platform.TextLabel{
		Value: "MMMM MMMM", X: 4, Y: 4, Width: 250, Height: 30, FontSize: 16,
		Mono: true, MonoFace: face, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		FontGeneration: fontGeneration,
	}
	if err := offscreen.Set(nil, []TextLabel{label}, nil); err != nil {
		t.Fatal(err)
	}
	pixels, _, _, err := offscreen.Render()
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Clone(pixels)
}

// The built-in faces follow the terminal's chosen weights through the renderer:
// the weights the system mono lists draw different pixels, and taking the choice
// away restores the platform's own.
func TestTheBuiltInMonoFaceFollowsItsChosenWeight(t *testing.T) {
	engine := SharedTextEngine()
	engine.SetMonoWeights(0, 0)
	t.Cleanup(func() { engine.SetMonoWeights(0, 0) })
	weights := MonoFaceWeights(gfx.MonoSystem)
	if len(weights) < 2 {
		t.Skipf("the system mono lists %v", weights)
	}
	platformOwn := renderMonoLabel(t, gfx.MonoSystem, engine.FontGeneration())
	engine.SetMonoWeights(weights[len(weights)-1], 0)
	heavy := renderMonoLabel(t, gfx.MonoSystem, engine.FontGeneration())
	if bytes.Equal(platformOwn, heavy) {
		t.Fatalf("the system mono draws the same at weight %d as at its own", weights[len(weights)-1])
	}
	engine.SetMonoWeights(0, 0)
	if again := renderMonoLabel(t, gfx.MonoSystem, engine.FontGeneration()); !bytes.Equal(platformOwn, again) {
		t.Fatal("taking the weight away left the system mono drawing differently")
	}
}

// An installed family's terminal text follows its chosen weight too, and the
// built-in classic face follows its own.
func TestAnInstalledAndTheClassicMonoFaceFollowTheirChosenWeight(t *testing.T) {
	engine := SharedTextEngine()
	engine.SetMonoWeights(0, 0)
	t.Cleanup(func() { engine.SetMonoWeights(0, 0) })
	for _, face := range []gfx.MonoFace{gfx.MonoClassic, gfx.MonoFamily("Menlo")} {
		weights := MonoFaceWeights(face)
		if len(weights) < 2 {
			t.Skipf("the face lists %v weights", weights)
		}
		light := weights[0]
		heavy := weights[len(weights)-1]
		if light == heavy || light > 400 {
			light = 400
		}
		engine.SetMonoWeights(light, light)
		thin := renderMonoLabel(t, face, engine.FontGeneration())
		engine.SetMonoWeights(heavy, heavy)
		thick := renderMonoLabel(t, face, engine.FontGeneration())
		engine.SetMonoWeights(0, 0)
		if bytes.Equal(thin, thick) {
			t.Fatalf("the face draws the same at weights %d and %d", light, heavy)
		}
	}
}
