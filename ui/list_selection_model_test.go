package ui_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/ui"
)

func TestListSelectionUsesCurrentDeclaration(t *testing.T) {
	var state ui.ListState
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	t.Cleanup(page.Close)
	n, selected := 3, -1
	view := func() {
		ui.List(&state, n, func(row ui.ListRow) {
			if row.Selected() {
				selected = row.Index
			}
			row.Element.Height(24)
		}).Height(200)
	}
	for _, step := range []struct {
		name             string
		n, request, want int
	}{
		{"before first declaration", 3, 2, 2},
		{"newly appended row", 4, 3, 3},
		{"smaller model", 2, 3, -1},
		{"empty model", 0, 2, -1},
		{"repopulated model", 3, 2, 2},
		{"explicit clear", 3, -8, -1},
		{"unrepresentable row", 3, math.MaxInt32, -1},
	} {
		t.Run(step.name, func(t *testing.T) {
			n, selected = step.n, -1
			state.Select(step.request)
			drawPage(page, canvas, view)
			if got := state.Selected(); got != step.want || selected != step.want {
				t.Fatalf("selected state=%d, painted row=%d; want %d", got, selected, step.want)
			}
			if state.Changed() {
				t.Fatal("programmatic selection reported a user change")
			}
		})
	}
}

func BenchmarkListModelSelection(b *testing.B) {
	var state ui.ListState
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	b.Cleanup(page.Close)
	view := func() {
		ui.List(&state, 8, func(row ui.ListRow) { row.Element.Height(24) }).Height(200)
	}
	for range 4 {
		drawPage(page, canvas, view)
	}
	b.ReportAllocs()
	for b.Loop() {
		state.Select(1)
		drawPage(page, canvas, view)
		state.Select(2)
		drawPage(page, canvas, view)
	}
}
