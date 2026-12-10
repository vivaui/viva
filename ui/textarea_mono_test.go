package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestTextAreaMonoPlacesAPressByCells(t *testing.T) {
	const value = "i界ii"
	const cell = 12
	var notes ui.Field
	notes.SetText(value)
	view := func(c ui.C) {
		ui.TextArea(c, &notes, "Notes", "").Width(160).Height(90).MonoFace(gfx.MonoClassic)
	}
	canvas := benchCanvas()
	canvas.SetCellMeasurer(func(_ float32, face gfx.MonoFace) (float32, float32) {
		if face == gfx.MonoClassic {
			return cell, 19
		}
		return 8, 19
	})
	drawPage(ui.NewPage(ui.PageConfig{View: view}), canvas, view)

	for _, hit := range canvas.Hits() {
		if hit.Label != "Notes" {
			continue
		}
		text, ok := canvas.HitText(&hit)
		if !ok || text.Placement == nil {
			t.Fatal("textarea did not report placement")
		}
		point := gfx.Point{X: text.Bounds.X + 3*cell, Y: text.Bounds.Y + 1}
		if offset, ok := text.Placement.OffsetAt(point); !ok || offset != len("i界") {
			t.Errorf("third cell ends at byte %d, want %d", offset, len("i界"))
		}
		for _, line := range canvas.Texts() {
			if line.Value == value && line.Style.Mono && line.Style.MonoFace == gfx.MonoClassic && line.CellWidth == cell {
				return
			}
		}
		t.Fatal("textarea did not paint the same fixed-pitch face")
	}
	t.Fatal("textarea has no hit")
}

func TestTextAreaMonoAutoGrowCountsCellRows(t *testing.T) {
	const fontSize, cell = 15, 9
	var notes ui.Field
	notes.SetText(strings.Repeat("i", 32))
	var box ui.Box
	view := func(c ui.C) {
		box = ui.TextArea(c, &notes, "Notes", "").Width(120).PadX(19).FontSize(fontSize).Mono().AutoGrow(6)
	}
	canvas := benchCanvas()
	canvas.SetCellMeasurer(func(float32, gfx.MonoFace) (float32, float32) { return cell, 19 })
	drawPage(ui.NewPage(ui.PageConfig{View: view}), canvas, view)

	const rows = 4 // Eight cells fit between the custom left and right pads.
	if got, want := box.Rect().Height, float32(rows*(fontSize+7)+2*base.TextareaPadY); got != want {
		t.Errorf("AutoGrow height = %v, want %v", got, want)
	}
}
