package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// wheelPanel must pick the highest-layered overlay covering the pointer
// regardless of declaration order, and break equal-layer ties by picking the
// last declared overlay.
func TestWheelPanelRespectsLayerAndBreaksTiesByDeclarationOrder(t *testing.T) {
	t.Run("HigherLayerWinsOverLaterDeclaration", func(t *testing.T) {
		var view View
		canvas := &gfx.Canvas{}
		var high, low int32
		view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 640, Height: 480}, func(f *Frame) {
			high = f.Drawer(DrawerDeclaration{
				DrawerSpec: DrawerSpec{Side: DrawerRight, Size: 300, NonModal: true, Layer: 30},
				title:      "High",
			}, false).i
			low = f.Drawer(DrawerDeclaration{
				DrawerSpec: DrawerSpec{Side: DrawerRight, Size: 300, NonModal: true, Layer: 15},
				title:      "Low",
			}, false).i
		})
		if got := view.Frame.wheelPanel(500, 200); got != high {
			t.Fatalf("wheelPanel = %d, want higher-layer drawer %d (not later low %d)", got, high, low)
		}
	})

	t.Run("EqualLayerPicksLastDeclared", func(t *testing.T) {
		var view View
		canvas := &gfx.Canvas{}
		var first, second int32
		view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 640, Height: 480}, func(f *Frame) {
			first = f.Drawer(DrawerDeclaration{
				DrawerSpec: DrawerSpec{Side: DrawerRight, Size: 300, NonModal: true, Layer: 20},
				title:      "First",
			}, false).i
			second = f.Drawer(DrawerDeclaration{
				DrawerSpec: DrawerSpec{Side: DrawerRight, Size: 300, NonModal: true, Layer: 20},
				title:      "Second",
			}, false).i
		})
		if got := view.Frame.wheelPanel(500, 200); got != second {
			t.Fatalf("wheelPanel = %d, want last declared %d (not first %d)", got, second, first)
		}
	})
}
