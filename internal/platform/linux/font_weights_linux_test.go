//go:build !android

package linux

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// familyWithWeights returns an installed family that ships more than one weight,
// with its weights ascending, or skips when the machine has none.
func familyWithWeights(t *testing.T) (string, []int) {
	t.Helper()
	for _, family := range FontFamilies() {
		weights := FontWeights(family)
		if len(weights) >= 2 && weights[0] < weights[len(weights)-1] {
			return family, weights
		}
	}
	t.Skip("no installed family ships more than one weight")
	return "", nil
}

// A family's weights are what the settings page offers: the installed faces,
// ascending and without repeats, and none for a family the system does not have.
func TestFontWeightsListsTheFamiliesOwnWeights(t *testing.T) {
	_, weights := familyWithWeights(t)
	for index, weight := range weights {
		if weight <= 0 || weight > 1000 {
			t.Errorf("weight %d is outside the OpenType range", weight)
		}
		if index > 0 && weights[index-1] >= weight {
			t.Errorf("weights are not strictly ascending: %v", weights)
		}
	}
	if got := FontWeights("No such family, certainly not installed"); len(got) != 0 {
		t.Errorf("a missing family lists %v", got)
	}
	if got := MonoFaceWeights(gfx.MonoSystem); len(got) == 0 {
		t.Errorf("the system mono lists no weights")
	}
}

// The interface weights reach the shaped text: the main band moves to the weight
// named, the bold band to its own, and naming a weight twice shapes the same line
// again.
func TestTheInterfaceWeightsShapeTheText(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango on this machine")
	}
	family, weights := familyWithWeights(t)
	light, heavy := weights[0], weights[len(weights)-1]
	engine.SetFontFamily(family)
	t.Cleanup(func() {
		engine.SetFontFamily("")
		engine.SetFontWeights(0, 0)
	})
	width := func(weight float32) float32 { return engine.Width("WWWWWWWWWW", 14, weight) }
	engine.SetFontWeights(0, 0)
	regular, bold := width(gfx.WeightRegular), width(gfx.WeightBold)
	if regular == bold {
		t.Skipf("%s draws regular and bold the same", family)
	}
	engine.SetFontWeights(heavy, 0)
	heavyRegular := width(gfx.WeightRegular)
	if heavyRegular == regular {
		t.Fatalf("main text at weight %d measures like regular (%.3f)", heavy, regular)
	}
	if medium := width(gfx.WeightMedium); medium != heavyRegular {
		t.Fatalf("medium text is %.3f, not the main band's %.3f", medium, heavyRegular)
	}
	engine.SetFontWeights(0, light)
	lightBold := width(gfx.WeightBold)
	if lightBold == bold {
		t.Fatalf("bold text at weight %d measures like its own (%.3f)", light, bold)
	}
	if semibold := width(gfx.WeightSemibold); semibold != lightBold {
		t.Fatalf("semibold text is %.3f, not the bold band's %.3f", semibold, lightBold)
	}
	engine.SetFontWeights(0, light)
	generation := engine.FontGeneration()
	engine.SetFontWeights(0, light)
	if engine.FontGeneration() != generation {
		t.Fatal("naming the weights already in use moved the generation")
	}
}

// The fixed-pitch weights are the terminal's own: the cell it is laid out on is
// measured in the weight it draws with, so a family whose faces differ in advance
// changes the cell when the weight changes, and back when it is taken away.
func TestTheMonoWeightsChooseTheCell(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango on this machine")
	}
	family, weights := familyWithWeights(t)
	heavy := weights[len(weights)-1]
	// A proportional family used as a grid face: its regular and bold faces differ
	// in advance, where a fixed-pitch family's would not.
	face := gfx.MonoFamily(family)
	t.Cleanup(func() { engine.SetMonoWeights(0, 0) })
	engine.SetMonoWeights(0, 0)
	regular := engine.MonoCell(14, face)
	engine.SetMonoWeights(heavy, 0)
	chosen := engine.MonoCell(14, face)
	generation := engine.FontGeneration()
	engine.SetMonoWeights(heavy, 0)
	if engine.FontGeneration() != generation {
		t.Fatal("naming the weights already in use moved the generation")
	}
	engine.SetMonoWeights(0, 0)
	again := engine.MonoCell(14, face)
	if regular.Advance <= 0 {
		t.Fatal("the regular cell has no advance")
	}
	if chosen.Advance == regular.Advance {
		t.Skipf("%s's cell does not change with weight %d", family, heavy)
	}
	if again.Advance != regular.Advance {
		t.Fatalf("taking the weight away left the cell at %.3f, not %.3f", again.Advance, regular.Advance)
	}
}

func renderMonoText(t *testing.T, services *textServices, face gfx.MonoFace) []byte {
	t.Helper()
	label := platform.TextLabel{
		Value: "MMMM MMMM", Width: 260, Height: 40, FontSize: 16,
		Mono: true, MonoFace: face, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	pixels, _, err := services.Rasterize(label, 1, 0, 260, 40, false)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Clone(pixels)
}

// Fixed-pitch text follows the terminal's chosen weights through the renderer:
// the built-in system face and an installed family draw differently at their
// listed weights, and taking the choice away restores the platform's own.
func TestTheMonoWeightsRenderTheTerminalText(t *testing.T) {
	engine := sharedTextEngine()
	if engine == nil {
		t.Skip("no Pango on this machine")
	}
	services, err := newTextServices()
	if err != nil {
		t.Skipf("no text services: %v", err)
	}
	defer services.close()
	family, weights := familyWithWeights(t)
	t.Cleanup(func() { engine.SetMonoWeights(0, 0) })
	for _, test := range []struct {
		name    string
		face    gfx.MonoFace
		weights []int
	}{
		{"system mono", gfx.MonoSystem, MonoFaceWeights(gfx.MonoSystem)},
		{"installed family", gfx.MonoFamily(family), weights},
	} {
		t.Run(test.name, func(t *testing.T) {
			if len(test.weights) < 2 {
				t.Skipf("%s lists %v", test.name, test.weights)
			}
			engine.SetMonoWeights(0, 0)
			platformOwn := renderMonoText(t, services, test.face)
			engine.SetMonoWeights(test.weights[len(test.weights)-1], 0)
			heavy := renderMonoText(t, services, test.face)
			if bytes.Equal(platformOwn, heavy) {
				t.Fatalf("%s draws the same at weight %d as at its own", test.name, test.weights[len(test.weights)-1])
			}
			engine.SetMonoWeights(0, 0)
			if again := renderMonoText(t, services, test.face); !bytes.Equal(platformOwn, again) {
				t.Fatalf("taking the weight away left %s drawing differently", test.name)
			}
		})
	}
}
