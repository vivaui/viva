//go:build !android

package linux

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestCopiedLabelsOwnRunsAndReleaseTail(t *testing.T) {
	runs := []gfx.TextRun{{Column: 2}}
	labels := []platform.TextLabel{{Value: "one", Runs: runs}, {Value: "two", Bitmap: []byte{1, 2, 3, 4}}}
	owned := copyTextLabels(nil, labels)
	runs[0].Column = 5
	if owned[0].Runs[0].Column != 2 {
		t.Fatal("borrowed caller's runs")
	}
	owned = copyTextLabels(owned, labels[:1])
	if tail := owned[:2][1]; tail.Bitmap != nil || tail.Value != "" {
		t.Fatal("retained stale picture")
	}
	if a := testing.AllocsPerRun(40, func() { owned = copyTextLabels(owned, labels[:1]) }); a != 0 {
		t.Fatalf("warm copy: %g allocations", a)
	}
}

func TestEmptyLabelUpdateClearsTheRenderer(t *testing.T) {
	var state linuxTextInput
	frame, dirty, err := state.prepare(platform.Frame{TextLabels: []platform.TextLabel{}})
	if err != nil || !dirty || frame.TextLabels == nil || len(frame.TextLabels) != 0 {
		t.Fatalf("explicit clear lost: %+v, %v, %v", frame, dirty, err)
	}
	_, dirty, err = state.prepare(platform.Frame{})
	if err != nil || dirty {
		t.Fatal("unchanged frame updated labels")
	}
}

func BenchmarkCopyTerminalLabels(b *testing.B) {
	labels := make([]platform.TextLabel, 96)
	for i := range labels {
		labels[i] = platform.TextLabel{Value: "row", Runs: make([]gfx.TextRun, 8)}
	}
	var state linuxTextInput
	b.ReportAllocs()
	for b.Loop() {
		state.baseLabels = copyTextLabels(state.baseLabels, labels)
		if err := state.rebuild(); err != nil {
			b.Fatal(err)
		}
	}
}
