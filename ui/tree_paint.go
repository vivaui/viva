package ui

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// row declares row i: the row element, painted by components.Tree, holding what
// the caller declares after the chevron.
func treeStateRow(s *TreeState, i int, rowBox Box) {
	f := base.CurrentFrame()
	node := s.Node(i)
	key := s.GetKey()(i)
	depth := node.Depth
	if s.DisplayDepth != nil {
		depth = s.DisplayDepth(depth)
	}
	item := components.TreeItem{
		ID: s.GetRows().At(key), Label: s.GetRowLabel()(i), Depth: uint8(min(max(depth, 0), 31)),
		Branch: node.Branch, Expanded: node.Expanded, Selected: node.Selected, Disabled: node.Disabled,
		Loading: node.Branch && node.Loading,
	}
	if node.Branch {
		item.DisclosureID = s.GetChevrons().At(key)
	}
	if s.RowBackground != nil {
		item.Background = s.RowBackground(i)
	}
	theme := &f.Palette
	left := float32(item.Depth) * s.IndentValue(theme)
	if node.Branch {
		slot := float32(24) // the chevron, as components.Tree places it
		if s.Disclosure != nil && s.Disclosure.Slot > 0 {
			slot = s.Disclosure.Slot
		}
		left += slot
	}
	rowBox.Children(func() {
		b := Row().Height(s.HeightOf(node, theme)).Shrink(0).PadRight(8).PadLeft(left).Gap(theme.Metrics.GapItem).Items(Center).Draw(s.GetPaint())
		s.SetDeclaredRows(append(s.GetDeclared(), base.NewTreeRow(i, key, b.GetI(), b.GetGen(), item, s.GetPinning())))
		b.Children(func() {
			if s.Content != nil {
				s.Content(i)
			} else {
				Text(item.Label)
			}
		})
	})
}

// draw paints the row the context is for: its highlight, chevron and hits, and
// where a drag over it would drop.
func treeStateDraw(s *TreeState, d *DrawContext) {
	for i := range s.GetDeclared() {
		row := &s.GetDeclared()[i]
		if row.GetGen() != d.Frame.GetGen() || &d.Frame.Nodes[row.Node] != d.Node {
			continue
		}
		tree := components.BeginTree(d.Canvas, *d.Theme, d.Rect).RowHeight(d.Rect.Height).Indent(s.IndentValue(d.Theme)).SelectedColor(s.SelectedColor).SelectedForeground(s.SelectedForeground)
		if s.Disclosure != nil {
			tree = tree.Disclosure(*s.Disclosure)
		}
		item := row.GetItem()
		if item.Loading {
			item.Phase = spinnerPhase(d)
		}
		tree.Item(item)
		if row.Pinned {
			// The pinned row ends at a hairline: what scrolls under it stops at a
			// visible edge rather than at the row's own bottom.
			d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y + d.Rect.Height - 1, Width: d.Rect.Width, Height: 1}, d.Theme.Border)
		}
		if s.DragPtr().GetActive() {
			s.DragOver(row, d)
		}
		return
	}
}

// spinnerPhase is the frame of the indicator of a branch whose children are being
// fetched: it turns while the row is on screen and holds still when the system asks
// for reduced motion.
func spinnerPhase(d *DrawContext) uint8 {
	if d.Canvas.ReduceMotion() {
		return 0
	}
	if d.Frame.Visible(d.Node) {
		d.Canvas.RequestFrameIn(SpinnerStep)
	}
	return uint8(d.Canvas.Now() / SpinnerStep % 8)
}
