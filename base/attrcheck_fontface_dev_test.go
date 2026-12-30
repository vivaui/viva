//go:build dev || vivadev

package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// FontFace styles proportional Text, Wrap and Paragraph elements. Non-text
// elements report it in dev builds instead of ignoring it.
func TestFontFaceOnAnElementThatDrawsNoProportionalTextIsReported(t *testing.T) {
	face := gfx.FontFace(1)
	drawBase(func(f *Frame) {
		f.Column().Children(func() {
			f.Text("plain").FontFace(face)
			f.Wrap("wrapped").FontFace(face)
			f.Paragraph("paragraph", 2).FontFace(face)
		})
	})

	cases := []struct {
		name string
		kind string
		run  func(f *Frame)
	}{
		{"Column", "Column", func(f *Frame) { f.Column().FontFace(face) }},
		{"Row", "Row", func(f *Frame) { f.Row().FontFace(face) }},
		{"Slot", "Slot", func(f *Frame) { f.Slot().FontFace(face) }},
		{"Button", "Button", func(f *Frame) { f.Button(gfx.Item(9), "Save").FontFace(face) }},
		{"Badge", "Badge", func(f *Frame) { f.Badge("New").FontFace(face) }},
		{"Toggle", "Toggle", func(f *Frame) { f.Toggle(gfx.Item(9), "Bold", true).FontFace(face) }},
		{"Tabs", "Tabs", func(f *Frame) { f.Tabs(attrTabsScope, []string{"A", "B"}, 0).FontFace(face) }},
		{"Select", "Select", func(f *Frame) { f.Select(attrSelectScope, &SelectState{}, []string{"A"}, 0).FontFace(face) }},
		{"Input", "Input", func(f *Frame) { f.Input(InputSnapshot{ID: gfx.Item(9), Label: "Name"}).FontFace(face) }},
		{"Textarea", "Textarea", func(f *Frame) { f.Textarea(TextareaSnapshot{ID: gfx.Item(9), Label: "Notes"}).FontFace(face) }},
		{"Checkbox", "Checkbox", func(f *Frame) { f.Checkbox(gfx.Item(9), true).Caption("Sync").FontFace(face) }},
		{"Switch", "Switch", func(f *Frame) { f.Switch(gfx.Item(9), false).Caption("Run").FontFace(face) }},
		{"Slider", "Slider", func(f *Frame) { f.SliderBase(gfx.Item(9), &SliderState{}).FontFace(face) }},
		{"Table", "Table", func(f *Frame) { f.Table(&TableState{}, devTableSpec).FontFace(face) }},
		{"Progress", "Progress", func(f *Frame) { f.Progress(gfx.ID{}, 0.5).FontFace(face) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectAttributePanic(t, tc.run, tc.kind, "FontFace")
		})
	}
}
