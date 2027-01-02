package components

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// TreeDisclosure replaces the chevrons a tree draws for its branches: the icon of a
// closed and of an open branch, their size, and the width of the column they occupy
// before the row's content. Zero fields keep Viva's own chevrons (16 points in a 24
// point column), so custom icons can be used without moving the rows.
type TreeDisclosure = base.TreeDisclosure

// Tree paints a compact vertical hierarchy. Applications own the hierarchy,
// expansion, selection, and scrolling; the component owns indentation,
// disclosure geometry, focus/hover feedback, and typed hit semantics.
type Tree struct {
	canvas     *gfx.Canvas
	theme      gfx.Theme
	bounds     gfx.Rect
	cursorY    float32
	rowHeight  float32
	indent     float32
	disclosure TreeDisclosure
	selected   gfx.Color // zero is the theme's Accent
	// selectedForeground is the selected row's disclosure ink; zero is the
	// theme's MutedForeground.
	selectedForeground gfx.Color
	inset              float32
	highlight          func(canvas *gfx.Canvas, row gfx.Rect, i int, look base.TreeHighlight)
	index              int // the row the next Item is, for highlight
}

// TreeRow is the geometry reserved for caller-owned row content.
type TreeRow struct {
	Bounds     gfx.Rect
	Content    gfx.Rect
	Disclosure gfx.Rect
}

// BeginTree starts a tree declaration. Keep item IDs and flattened order stable
// between paints so retained commands, hover, and focus remain stable.
//
// Rows default to one control tall and children are indented by half a control
// height. RowHeight and Indent override those defaults.
func BeginTree(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect) Tree {
	return Tree{
		canvas: canvas, theme: theme, bounds: bounds, cursorY: bounds.Y,
		rowHeight: theme.Metrics.ControlHeight,
		indent:    16 * theme.Metrics.ControlHeight / 32,
	}
}

// RowHeight changes the height of subsequent rows.
func (tree Tree) RowHeight(height float32) Tree {
	if height > 0 {
		tree.rowHeight = height
	}
	return tree
}

// Indent changes the offset applied for each hierarchy depth.
func (tree Tree) Indent(width float32) Tree {
	if width >= 0 {
		tree.indent = width
	}
	return tree
}

// Disclosure replaces the arrows the tree draws for branches and the width of the
// column they occupy. Zero fields keep the tree's own chevrons.
func (tree Tree) Disclosure(style TreeDisclosure) Tree {
	tree.disclosure = style
	return tree
}

// disclosureSlot is the width of the column before a branch's content: the requested
// slot, or the 24 points Viva's own chevrons take.
func (tree *Tree) disclosureSlot() float32 {
	if tree.disclosure.Hidden {
		return 0
	}
	if tree.disclosure.Slot > 0 {
		return tree.disclosure.Slot
	}
	return 24
}

// SelectedColor paints the selected row's background in color instead of the theme's
// Accent. A zero color keeps the theme's, so a theme that is faded or tinted still
// reads as its own.
func (tree Tree) SelectedColor(color gfx.Color) Tree {
	tree.selected = color
	return tree
}

// SelectedForeground inks the selected row's disclosure in color instead of the
// theme's MutedForeground, for a selected fill too light to read that ink on. A
// zero color keeps the theme's; rows that are not selected keep it either way.
func (tree Tree) SelectedForeground(color gfx.Color) Tree {
	tree.selectedForeground = color
	return tree
}

// Inset is the space before the disclosure of the first level.
func (tree Tree) Inset(width float32) Tree {
	tree.inset = width
	return tree
}

// Highlight paints the state of each row in place of the tree's own fills and ring.
// The rows are numbered from first.
func (tree Tree) Highlight(first int, paint func(canvas *gfx.Canvas, row gfx.Rect, i int, look base.TreeHighlight)) Tree {
	tree.index, tree.highlight = first, paint
	return tree
}

// Item paints one visible row and returns its caller-owned content area. The
// component never walks children or allocates a backing model.
func (tree *Tree) Item(item TreeItem) TreeRow {
	if tree.canvas == nil || tree.bounds.Width <= 0 || tree.rowHeight <= 0 {
		return TreeRow{}
	}
	depth := min(int(item.Depth), 31)
	row := gfx.Rect{X: tree.bounds.X, Y: tree.cursorY, Width: tree.bounds.Width, Height: tree.rowHeight}
	tree.cursorY += tree.rowHeight

	enabled := !item.Disabled && !item.ID.IsZero()
	pointed := tree.canvas.Hovered()
	hovered := enabled && (pointed == item.ID || item.Branch && !item.DisclosureID.IsZero() && pointed == item.DisclosureID)
	focused := enabled && !item.Dragging && tree.canvas.FocusVisible() == item.ID
	radius := tree.theme.Metrics.RadiusControl
	if item.Background.Alpha > 0 {
		tree.canvas.Fill(row, item.Background)
	}
	if tree.highlight != nil {
		tree.highlight(tree.canvas, row, tree.index, base.TreeHighlight{Selected: item.Selected, Hovered: hovered, Focused: focused})
		tree.index++
	} else {
		if item.Selected || hovered {
			background := tree.theme.Muted
			if item.Selected {
				background = tree.theme.Accent
				if tree.selected != (gfx.Color{}) {
					background = tree.selected
				}
			}
			tree.canvas.Rounded(row, radius, background)
		}
		if focused {
			ring := tree.theme.Ring
			ring.Alpha *= 0.50
			tree.canvas.Rounded(treeExpand(row, 2), radius+2, ring)
		}
	}

	leading := row.X + tree.inset + float32(depth)*tree.indent
	if item.Branch && leading > row.X && !item.ID.IsZero() {
		// The space before the disclosure is the row's too.
		tree.canvas.HitLabel(item.ID, gfx.Rect{X: row.X, Y: row.Y, Width: leading - row.X, Height: row.Height}, "", item.Disabled)
	}
	disclosure := gfx.Rect{X: leading, Y: row.Y + (row.Height-20)/2, Width: 20, Height: 20}
	if tree.disclosure.Hidden {
		disclosure.Width = 0
	}
	contentX := leading
	if item.Branch {
		contentX += tree.disclosureSlot()
		color := tree.theme.MutedForeground
		if item.Selected && tree.selectedForeground != (gfx.Color{}) {
			color = tree.selectedForeground
		}
		if item.Disabled {
			color.Alpha *= 0.50
		}
		if item.Loading && !tree.disclosure.Hidden {
			spinner := tree.theme
			spinner.Foreground = color
			PaintSpinner(tree.canvas, spinner, disclosure, SpinnerPhase(item.Phase))
		} else if !tree.disclosure.Hidden {
			tree.paintDisclosure(disclosure, item.Expanded, color)
		}
		if !item.DisclosureID.IsZero() && !item.Loading {
			tree.canvas.HitWithOptions(item.DisclosureID, disclosure, item.Label, gfx.HitOptions{
				Role: gfx.RoleButton, Disabled: item.Disabled, Expanded: item.Expanded, Expandable: true,
			})
		}
	}
	content := gfx.Rect{X: contentX, Y: row.Y, Width: max(row.X+row.Width-contentX, float32(0)), Height: row.Height}
	if !item.ID.IsZero() {
		hit := row
		if item.Branch && !item.DisclosureID.IsZero() {
			hit.X = disclosure.X + disclosure.Width
			hit.Width = max(row.X+row.Width-hit.X, float32(0))
		}
		tree.canvas.HitWithOptions(item.ID, hit, item.Label, gfx.HitOptions{
			Role: gfx.RoleButton, Disabled: item.Disabled, Selected: item.Selected,
		})
	}
	return TreeRow{Bounds: row, Content: content, Disclosure: disclosure}
}

// paintDisclosure draws the branch arrow: the requested icon and size, or the tree's
// own chevron when the application supplied none.
func (tree *Tree) paintDisclosure(bounds gfx.Rect, expanded bool, color gfx.Color) {
	icon, size := &chevronRightIcon, float32(16)
	if expanded {
		icon = &chevronDownIcon
	}
	if tree.disclosure.Size > 0 {
		size = tree.disclosure.Size
	}
	if expanded && hasDisclosureIcon(tree.disclosure.Expanded) {
		icon = &tree.disclosure.Expanded
	}
	if !expanded && hasDisclosureIcon(tree.disclosure.Collapsed) {
		icon = &tree.disclosure.Collapsed
	}
	paintChevronSized(tree.canvas, icon, bounds, size, color)
}

func hasDisclosureIcon(icon gfx.Icon) bool {
	return len(icon.Commands) > 0 || len(icon.Layers) > 0 ||
		icon.Bitmap != nil && icon.Bitmap.Width > 0 && icon.Bitmap.Height > 0
}

func paintTreeChevron(canvas *gfx.Canvas, bounds gfx.Rect, expanded bool, color gfx.Color) {
	icon := &chevronRightIcon
	if expanded {
		icon = &chevronDownIcon
	}
	paintChevron(canvas, icon, bounds, color)
}

func treeExpand(bounds gfx.Rect, amount float32) gfx.Rect {
	return gfx.Rect{X: bounds.X - amount, Y: bounds.Y - amount, Width: bounds.Width + amount*2, Height: bounds.Height + amount*2}
}

// The disclosure arrows of the tree and the accordion: Lucide's chevrons, drawn
// as stroked paths like every other icon, so they match the icons beside them
// at any size and scale.
var (
	chevronDownIcon  = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{gfx.MoveTo(6, 9), gfx.LineTo(12, 15), gfx.LineTo(18, 9)}}
	chevronRightIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{gfx.MoveTo(9, 18), gfx.LineTo(15, 12), gfx.LineTo(9, 6)}}
	chevronUpIcon    = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{gfx.MoveTo(18, 15), gfx.LineTo(12, 9), gfx.LineTo(6, 15)}}
)

// paintChevron draws a 16 point chevron centered in bounds.
func paintChevron(canvas *gfx.Canvas, icon *gfx.Icon, bounds gfx.Rect, color gfx.Color) {
	paintChevronSized(canvas, icon, bounds, 16, color)
}

// paintChevronSized draws a chevron of the given size centered in bounds. It is
// what the dropdown arrows of selects, comboboxes and menus use: a text glyph for
// the arrow sits low in its line box, so centering the line is not centering the
// arrow, while the icon's own geometry is centered exactly.
func paintChevronSized(canvas *gfx.Canvas, icon *gfx.Icon, bounds gfx.Rect, size float32, color gfx.Color) {
	canvas.DrawIcon(*icon, gfx.Rect{X: bounds.X + (bounds.Width-size)/2, Y: bounds.Y + (bounds.Height-size)/2, Width: size, Height: size}, color)
}

// TreeItem describes one already-flattened visible tree row.
type TreeItem = style.TreeItem
