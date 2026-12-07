package ui

import (
	"fmt"
	"sync"
	"testing"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

// A Tree is a scroll area, and Scrollbars draws its bars. A page whose first
// scroll area is a Tree has no scrollbar painter unless the Tree installs it, and
// then a list longer than its room is cut off with no bar to reach the rest.
func TestTreeInstallsItsOwnScrollbars(t *testing.T) {
	installTree, installScroll = sync.Once{}, sync.Once{}
	base.PaintScrollbars = nil
	base.PaintTreeRow = nil
	base.TreeDraw = nil

	var state TreeState
	state.Node = func(i int) TreeNode { return TreeNode{Height: 32} }
	theme := gfx.LightTheme()
	tree := gfx.Tree{}
	page := NewPage(PageConfig{Tree: &tree, Theme: &theme})
	canvas := &gfx.Canvas{}
	canvas.SetTree(&tree)
	canvas.BeginFrame()
	page.Draw(canvas, gfx.Rect{Width: 200, Height: 96}, func(c C) {
		Tree(c, &state, 10, func(i int) string { return fmt.Sprintf("row %d", i) }, nil).
			Size(200, 96).AlwaysScrollbars()
	})
	canvas.EndFrame()
	for _, hit := range canvas.Hits() {
		if hit.Label == "Vertical scrollbar" {
			return
		}
	}
	t.Fatal("the Tree painted no scrollbar over its clipped rows")
}
