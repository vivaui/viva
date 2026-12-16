//go:build darwin && !ios

package darwin

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// A family's weights are the ones the settings page offers: the upright faces
// installed, ascending and without repeats, and none for a family the system does
// not have. The built-in fixed-pitch faces report their own.
func TestFontWeightsListsTheFamiliesOwnWeights(t *testing.T) {
	weights := FontWeights("Helvetica Neue")
	if len(weights) < 2 {
		t.Fatalf("Helvetica Neue lists %v, fewer weights than it ships", weights)
	}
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
	if builtin := MonoFaceWeights(gfx.MonoSystem); len(builtin) < 2 {
		t.Errorf("the system mono lists %v", builtin)
	}
	if classic := MonoFaceWeights(gfx.MonoClassic); len(classic) < 1 {
		t.Errorf("the classic mono lists %v", classic)
	}
	if menlo := MonoFaceWeights(gfx.MonoFamily("Menlo")); !slices.Contains(menlo, 400) && len(menlo) > 0 {
		t.Errorf("Menlo lists %v, without its regular face", menlo)
	}
}

// The interface weights reach the shaped text: the main band moves to the weight
// named, the bold band to its own, and naming a weight twice shapes the same line
// again.
func TestTheInterfaceWeightsShapeTheText(t *testing.T) {
	const family = "Helvetica Neue"
	if len(FontWeights(family)) < 2 {
		t.Skipf("%s is not installed with weights", family)
	}
	engine := SharedTextEngine()
	engine.SetFontFamily(family)
	t.Cleanup(func() {
		engine.SetFontFamily("")
		engine.SetFontWeights(0, 0)
	})
	width := func(weight float32) float32 { return engine.Width("WWWWWWWWWW", 14, weight) }
	engine.SetFontWeights(0, 0)
	regular, bold := width(gfx.WeightRegular), width(gfx.WeightBold)
	engine.SetFontWeights(400, 300) // the bold band at the family's Light face
	changed := width(gfx.WeightBold)
	if changed == bold {
		t.Fatalf("bold text is %.3f wide whether its weight is 700 or 300", bold)
	}
	if changed >= regular {
		t.Fatalf("light bold-band text (%.3f) is not lighter than regular (%.3f)", changed, regular)
	}
	engine.SetFontWeights(700, 300) // main band at Bold
	if got := width(gfx.WeightRegular); got != bold {
		t.Fatalf("main text at weight 700 is %.3f wide, want %s's Bold %.3f", got, family, bold)
	}
	if got := width(gfx.WeightMedium); got != bold {
		t.Fatalf("medium text is %.3f, not the main band's %.3f", got, bold)
	}
	generation := engine.FontGeneration()
	engine.SetFontWeights(700, 300)
	if engine.FontGeneration() != generation {
		t.Fatal("naming the weights already in use moved the generation")
	}
}

// The fixed-pitch weights are the terminal's own: the cell it is laid out on is
// measured in the weight it draws with, so a family whose faces differ in advance
// changes the cell when the weight changes, and back when it is taken away.
func TestTheMonoWeightsChooseTheCell(t *testing.T) {
	engine := SharedTextEngine()
	t.Cleanup(func() { engine.SetMonoWeights(0, 0) })
	// A proportional family used as a grid face: its regular and bold faces differ
	// in advance, where a fixed-pitch family's would not.
	face := gfx.MonoFamily("Helvetica Neue")
	weights := MonoFaceWeights(face)
	if len(weights) < 2 {
		t.Skipf("Helvetica Neue lists %v weights", weights)
	}
	engine.SetMonoWeights(0, 0)
	regular := engine.MonoCell(14, face)
	if regular.Advance <= 0 {
		t.Fatal("the regular cell has no advance")
	}
	chosen := 0
	for _, weight := range weights {
		if weight == 400 {
			continue
		}
		engine.SetMonoWeights(weight, 0)
		if engine.MonoCell(14, face).Advance != regular.Advance {
			chosen = weight
			break
		}
	}
	engine.SetMonoWeights(0, 0)
	if chosen == 0 {
		t.Skip("no installed weight of Helvetica Neue changes the cell from regular")
	}
	engine.SetMonoWeights(chosen, 0)
	if heavy := engine.MonoCell(14, face); heavy.Advance == regular.Advance {
		t.Fatalf("the cell is %.3f wide at both regular and weight %d", regular.Advance, chosen)
	}
	engine.SetMonoWeights(0, 0)
	if again := engine.MonoCell(14, face); again.Advance != regular.Advance {
		t.Fatalf("taking the weight away left the cell at %.3f, not %.3f", again.Advance, regular.Advance)
	}
}
