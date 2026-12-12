package componentdemo

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

// The overview story is the single window the site shows for Button: it must
// draw every section and every variant, not only the counter.
func TestButtonOverviewPaintsEverySection(t *testing.T) {
	state := newTestState(t, "button", "overview")
	var canvas gfx.Canvas
	paintFrame(&canvas, state, gfx.Size{Width: 760, Height: 820}, time.Second, true)
	painted := map[string]bool{}
	for _, text := range canvas.Texts() {
		painted[text.Value] = true
	}
	if len(canvas.Hits()) < 20 {
		t.Errorf("the overview painted %d button hits, want every section", len(canvas.Hits()))
	}
	for _, hit := range canvas.Hits() {
		if hit.Role != gfx.RoleButton {
			t.Errorf("overview hit %q is not a button role", hit.Label)
		}
	}
	for _, want := range []string{
		"变体", "修饰器", "禁用", "图标", "仅图标", "尺寸", "加载",
		"Default", "Primary", "Secondary", "Danger", "Warning", "Success", "Info", "Ghost", "Link", "Text",
	} {
		if !painted[want] {
			t.Errorf("the overview did not paint %q", want)
		}
	}
}
