package media

import (
	"slices"
	"testing"
)

func TestStreamRegionsKeepGapsAndEarlierSamples(t *testing.T) {
	picture := Rect{X: 4, Y: 6, Width: 20, Height: 15}
	prior := Rect{Width: 3, Height: 3}
	mask := []Rect{{X: 2, Y: 3, Width: 5, Height: 8}, {X: 20, Y: 10, Width: 8, Height: 16}, {X: 30, Width: 4, Height: 8}, {X: 15, Y: 8, Height: 2}}
	got := appendStreamRegions([]Rect{prior}, picture, mask)
	want := []Rect{prior, {X: 4, Y: 6, Width: 3, Height: 5}, {X: 20, Y: 10, Width: 4, Height: 11}}
	if !slices.Equal(got, want) {
		t.Fatalf("updated regions %v, want %v", got, want)
	}
	if len(appendStreamRegions(nil, picture, mask[2:])) != 0 {
		t.Fatal("outside mask updated the picture")
	}
	if !slices.Equal(appendStreamRegions(nil, picture, nil), []Rect{picture}) {
		t.Fatal("missing mask should update the whole picture")
	}
}

func BenchmarkStreamRegions(b *testing.B) {
	mask := []Rect{{Width: 40, Height: 64}, {X: 60, Width: 80, Height: 64}}
	dst := make([]Rect, 0, len(mask))
	b.ReportAllocs()
	for b.Loop() {
		dst = appendStreamRegions(dst[:0], Rect{Width: 128, Height: 64}, mask)
	}
}
