//go:build dev || vivadev

package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestTabularNumsOnNonTextElementIsReported(t *testing.T) {
	drawBase(func(f *Frame) {
		f.Column().Children(func() {
			f.Text("12345").TabularNums()
		})
	})
	expectAttributePanic(t, func(f *Frame) {
		f.Column().TabularNums()
	}, "Column", "TabularNums")
	expectAttributePanic(t, func(f *Frame) {
		f.Button(gfx.Item(9), "Save").TabularNums()
	}, "Button", "TabularNums")
}
