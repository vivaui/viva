//go:build darwin && !ios

package darwin

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestTabularNumsCoreText(t *testing.T) {
	engine := SharedTextEngine()
	prop := gfx.TextStyle{Size: 16, Weight: gfx.WeightRegular}
	tab := gfx.TextStyle{Size: 16, Weight: gfx.WeightRegular, TabularNums: true}

	wProp1 := engine.WidthFace("11111", prop)
	wProp4 := engine.WidthFace("44444", prop)
	wTab1 := engine.WidthFace("11111", tab)
	wTab4 := engine.WidthFace("44444", tab)

	if math.Abs(float64(wTab1-wTab4)) > 0.05 {
		t.Fatalf("CoreText tabular widths differ: 11111=%v, 44444=%v (prop: 11111=%v, 44444=%v)", wTab1, wTab4, wProp1, wProp4)
	}
	if wProp1 >= wProp4 {
		t.Logf("note: system font proportional digits are already equal (11111=%v, 44444=%v)", wProp1, wProp4)
	}

	engine.mutex.Lock()
	defer engine.mutex.Unlock()
	lineProp := engine.lineFace("11111", 16, gfx.WeightRegular, false, false, 0)
	lineTab := engine.lineFace("11111", 16, gfx.WeightRegular, false, true, 0)
	if lineProp == nil || lineTab == nil || lineProp == lineTab {
		t.Fatal("tabular and proportional shared a shaped CoreText line")
	}
	if lineTab.italic != 0 {
		t.Fatalf("tabular-only CoreText line unexpectedly set italic=%d", lineTab.italic)
	}
}
