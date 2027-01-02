package datagrid

import (
	"math"
	"strconv"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// resolve fills what the style leaves unset from the page's theme.
func (s Style) resolve(theme *ui.Theme) Style {
	size := func(value *float32, fallback float32) {
		if *value <= 0 {
			*value = fallback
		}
	}
	color := func(value *gfx.Color, fallback gfx.Color) {
		if value.Alpha <= 0 {
			*value = fallback
		}
	}
	size(&s.RowHeight, 26)
	size(&s.HeaderHeight, 30)
	size(&s.HeadingWidth, 48)
	size(&s.CellPadding, 12)
	size(&s.FontSize, theme.Metrics.FontSizeM)
	size(&s.SubtitleSize, s.FontSize-2)
	size(&s.Bars.Size, 10)
	if s.Ellipsis == "" {
		s.Ellipsis = "…"
	}
	tint := func(alpha float32) gfx.Color {
		c := theme.Primary
		c.Alpha *= alpha
		return c
	}
	color(&s.Background, theme.Background)
	color(&s.Stripe, theme.Background)
	color(&s.Line, theme.Border)
	color(&s.Text, theme.Foreground)
	color(&s.Muted, theme.MutedForeground)
	color(&s.Header, theme.Muted)
	color(&s.Hover, theme.Hover)
	color(&s.ActiveRow, tint(0.06))
	color(&s.Selected, tint(0.18))
	color(&s.Outline, theme.Primary)
	color(&s.EditLine, theme.Primary)
	color(&s.Thumb, theme.Border)
	return s
}

func (g *State) paint(d *ui.DrawContext) {
	c, r, s := d.Canvas, d.Rect, &g.style
	body := gfx.Rect{X: r.X, Y: r.Y + s.HeaderHeight, Width: r.Width, Height: max(r.Height-s.HeaderHeight, 0)}
	// A bar on one axis takes room from the other, which can make it overflow too.
	tall, wide := false, false
	for range 2 {
		tall = g.Scroll.Content > r.Height-s.HeaderHeight-gutter(wide, s.Bars.Size)+0.5
		wide = g.Scroll.ContentWidth > r.Width-gutter(tall, s.Bars.Size)+0.5
	}
	body.Width = max(body.Width-gutter(tall, s.Bars.Size), 0)
	body.Height = max(body.Height-gutter(wide, s.Bars.Size), 0)
	g.body = body
	g.Scroll.Viewport, g.Scroll.ViewportWidth = body.Height, body.Width
	g.Scroll.Offset = min(max(g.Scroll.Offset, 0), g.Scroll.Max())
	g.Scroll.OffsetX = min(max(g.Scroll.OffsetX, 0), g.Scroll.MaxX())

	c.Fill(r, s.Background)
	g.paintRows(c)
	g.paintHeader(c, r)
	if tall || wide {
		g.paintBars(d, r)
	}
}

func gutter(on bool, size float32) float32 {
	if on {
		return size
	}
	return 0
}

func (g *State) paintRows(c *gfx.Canvas) {
	s, body := &g.style, g.body
	columns := len(g.spec.Columns)
	if g.spec.Rows == 0 || columns == 0 || body.Height <= 0 {
		return
	}
	first := int(g.Scroll.Offset / s.RowHeight)
	end := min(int(math.Ceil(float64((g.Scroll.Offset+body.Height)/s.RowHeight))), g.spec.Rows)
	from, to := 0, columns
	for from < columns-1 && g.lefts[from+1]-g.Scroll.OffsetX <= s.HeadingWidth {
		from++
	}
	for to > from+1 && g.lefts[to-1]-g.Scroll.OffsetX >= body.Width {
		to--
	}
	selected, any := g.Selection.Range()
	// Rows past the last column keep their surface across the grid.
	width := body.Width
	c.Clip(body)
	for row := first; row < end; row++ {
		y := body.Y + g.rowTop(row)
		active := any && row >= selected.From.Row && row <= selected.To.Row
		var look RowLook
		if g.spec.RowLook != nil {
			look = g.spec.RowLook(row)
		}
		fill := s.Background
		switch {
		case look.Fill.Alpha > 0:
			fill = look.Fill
		case active:
			fill = s.ActiveRow
		case row%2 == 1:
			fill = s.Stripe
		}
		c.Fill(gfx.Rect{X: body.X, Y: y, Width: width, Height: s.RowHeight}, fill)
		g.paintHeading(c, row, y, look, active)
		c.Clip(gfx.Rect{X: body.X + s.HeadingWidth, Y: body.Y, Width: max(body.Width-s.HeadingWidth, 0), Height: body.Height})
		for column := from; column < to; column++ {
			g.paintCell(c, Cell{row, column}, y, any && selected.Contains(Cell{row, column}))
		}
		c.Fill(gfx.Rect{X: body.X + s.HeadingWidth, Y: y + s.RowHeight - 1, Width: width, Height: 1}, s.Line)
		c.Unclip()
	}
	if any {
		g.paintOutline(c, selected)
	}
	c.Unclip()
}

func (g *State) paintHeading(c *gfx.Canvas, row int, y float32, look RowLook, active bool) {
	s := &g.style
	r := gfx.Rect{X: g.body.X, Y: y, Width: s.HeadingWidth, Height: s.RowHeight}
	switch {
	case look.HeadingFill.Alpha > 0:
		c.Fill(r, s.Background)
		c.Fill(r, look.HeadingFill)
	case active || look.Fill.Alpha > 0:
	default:
		c.Fill(r, s.Background) // the stripe is the cells'
	}
	c.Fill(gfx.Rect{X: r.X + r.Width - 1, Y: y, Width: 1, Height: r.Height}, s.Line)
	c.Fill(gfx.Rect{X: r.X, Y: y + r.Height - 1, Width: r.Width, Height: 1}, s.Line)
	text := look.Heading
	if text == "" {
		text = strconv.Itoa(row + 1)
	}
	style := gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightRegular, Color: s.Muted}
	if look.HeadingColor.Alpha > 0 {
		style.Color = look.HeadingColor
	}
	if look.HeadingBold {
		style.Weight = gfx.WeightSemibold
	}
	c.LabelCenter(text, gfx.Rect{X: r.X, Y: y, Width: r.Width - 1, Height: r.Height}, style)
}

func (g *State) paintCell(c *gfx.Canvas, cell Cell, y float32, selected bool) {
	s := &g.style
	left := g.lefts[cell.Column]
	r := gfx.Rect{X: g.body.X + left - g.Scroll.OffsetX, Y: y, Width: g.lefts[cell.Column+1] - left, Height: s.RowHeight}
	var look Look
	if g.spec.Look != nil {
		look = g.spec.Look(cell)
	}
	switch {
	case selected && look.SelectedFill.Alpha > 0:
		c.Fill(r, look.SelectedFill)
	case selected:
		c.Fill(r, s.Selected)
	case look.Fill.Alpha > 0:
		c.Fill(r, look.Fill)
	case g.hovering && g.hover == cell && !g.pressed:
		c.Fill(r, s.Hover)
	}
	if !(g.editing && g.editAt == cell) {
		style := gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightRegular, Color: s.Text, Italic: look.Italic}
		if look.Color.Alpha > 0 {
			style.Color = look.Color
		}
		inner := gfx.Rect{X: r.X + s.CellPadding, Y: r.Y, Width: r.Width - 2*s.CellPadding, Height: r.Height}
		g.label(c, g.spec.Text(cell), inner, style, g.spec.Columns[cell.Column].Right)
	}
	c.Fill(gfx.Rect{X: r.X + r.Width - 1, Y: y, Width: 1, Height: r.Height}, s.Line)
}

// paintOutline rules the selection off: a hairline around one cell, a firmer one
// around several.
func (g *State) paintOutline(c *gfx.Canvas, selected Range) {
	s, body := &g.style, g.body
	from, to := g.rectOf(selected.From), g.rectOf(selected.To)
	r := gfx.Rect{X: from.X, Y: from.Y, Width: to.X + to.Width - from.X, Height: to.Y + to.Height - from.Y}
	c.Clip(gfx.Rect{X: body.X + s.HeadingWidth, Y: body.Y, Width: max(body.Width-s.HeadingWidth, 0), Height: body.Height})
	if selected.Cells() == 1 {
		r.Width--
		c.RoundedOutline(r, 0, 1, s.Outline)
	} else {
		// A side that is scrolled away is drawn at the edge, so the block still reads closed.
		x0, x1 := max(r.X, body.X+s.HeadingWidth), min(r.X+r.Width, body.X+body.Width)
		y0, y1 := max(r.Y, body.Y), min(r.Y+r.Height, body.Y+body.Height)
		if x1-x0 >= 2 && y1-y0 >= 2 {
			line := s.Outline
			line.Alpha *= 0.75
			c.RoundedOutline(gfx.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, 0, 2, line)
		}
	}
	c.Unclip()
}

type fitKey struct {
	text                string
	width, size, weight float32
	right, italic       bool
}

// fitted is the part of a value there is room for and its width, and whether an
// ellipsis stands for the rest.
type fitted struct {
	text  string
	width float32
	cut   bool
}

// label writes one line in r, cut to its width. The ellipsis is a label of its own:
// shaped with the text beside it, dots take that text's font.
func (g *State) label(c *gfx.Canvas, value string, r gfx.Rect, style gfx.TextStyle, right bool) {
	fit := g.fit(c, value, style, r.Width, right)
	align := gfx.AlignStart
	if right {
		align = gfx.AlignRight
	}
	if !fit.cut {
		if fit.text != "" {
			c.LabelAligned(fit.text, r, style, align)
		}
		return
	}
	dots := r
	if right {
		dots.Width -= fit.width
	} else {
		dots.X += fit.width
		dots.Width -= fit.width
	}
	c.LabelAligned(fit.text, r, style, align)
	c.LabelAligned(g.style.Ellipsis, dots, style, align)
}

// fit cuts a value to width: its end, or for a right-aligned one its start, so
// the digits that matter least go. Line breaks end what a cell shows.
func (g *State) fit(c *gfx.Canvas, value string, style gfx.TextStyle, width float32, right bool) fitted {
	if value == "" || width <= 0 {
		return fitted{}
	}
	key := fitKey{value, width, style.Size, style.Weight, right, style.Italic}
	if fit, ok := g.fits[key]; ok {
		return fit
	}
	fit := fitted{text: firstLine(value)}
	fit.width = c.TextWidthStyle(fit.text, style)
	if fit.width > width {
		runes := []rune(fit.text)
		room := width - c.TextWidthStyle(g.style.Ellipsis, style)
		part := func(count int) string {
			if right {
				return string(runes[len(runes)-count:])
			}
			return string(runes[:count])
		}
		low, high := 0, len(runes)
		for low < high {
			mid := (low + high + 1) / 2
			if c.TextWidthStyle(part(mid), style) <= room {
				low = mid
			} else {
				high = mid - 1
			}
		}
		fit = fitted{text: part(low), cut: true}
		if low > 0 {
			fit.width = c.TextWidthStyle(fit.text, style)
		}
	}
	if g.fits == nil || len(g.fits) >= 4096 {
		g.fits = make(map[fitKey]fitted)
	}
	g.fits[key] = fit
	return fit
}

func firstLine(value string) string {
	for i := 0; i < len(value); i++ {
		if value[i] == '\n' || value[i] == '\r' {
			return value[:i]
		}
	}
	return value
}

const (
	headerPad  = float32(8)
	headerTop  = float32(6)
	headerIcon = float32(12)
	headerGap  = float32(4)
)

func (g *State) paintHeader(c *gfx.Canvas, r gfx.Rect) {
	s := &g.style
	header := gfx.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: s.HeaderHeight}
	c.Clip(header)
	c.Fill(gfx.Rect{X: r.X, Y: r.Y, Width: g.body.Width, Height: s.HeaderHeight}, s.Header)
	columns := gfx.Rect{X: r.X + s.HeadingWidth, Y: r.Y, Width: max(g.body.Width-s.HeadingWidth, 0), Height: s.HeaderHeight}
	c.Clip(columns)
	for i := range g.spec.Columns {
		cell := gfx.Rect{X: r.X + g.lefts[i] - g.Scroll.OffsetX, Y: r.Y, Width: g.lefts[i+1] - g.lefts[i], Height: s.HeaderHeight}
		if cell.X+cell.Width <= columns.X || cell.X >= columns.X+columns.Width {
			continue
		}
		g.paintColumn(c, i, cell)
	}
	c.Unclip()
	line := s.FontSize + 3
	corner := gfx.Rect{X: r.X, Y: r.Y + headerTop, Width: s.HeadingWidth - 1, Height: line + 4}
	c.LabelCenter("#", corner, gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightSemibold, Color: s.Muted})
	c.Fill(gfx.Rect{X: r.X + s.HeadingWidth - 1, Y: r.Y, Width: 1, Height: s.HeaderHeight}, s.Line)
	c.Fill(gfx.Rect{X: r.X, Y: r.Y + s.HeaderHeight - 1, Width: r.Width, Height: 1}, s.Line)
	c.Unclip()
}

func (g *State) paintColumn(c *gfx.Canvas, index int, cell gfx.Rect) {
	s, column := &g.style, &g.spec.Columns[index]
	line := s.FontSize + 3
	x, right := cell.X+headerPad, cell.X+cell.Width-1-headerPad
	y := cell.Y + headerTop
	if column.Icon != nil {
		c.DrawIcon(*column.Icon, gfx.Rect{X: x, Y: y + (line-headerIcon)/2, Width: headerIcon, Height: headerIcon}, column.IconColor)
		x += headerIcon + headerGap
	}
	end := right
	faint := s.Muted
	faint.Alpha *= 0.7
	for i := len(column.Trailing) - 1; i >= 0; i-- {
		end -= headerIcon + 2
		c.DrawIcon(*column.Trailing[i], gfx.Rect{X: end, Y: y + (line-headerIcon)/2, Width: headerIcon, Height: headerIcon}, faint)
		end -= 6
	}
	title := gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightSemibold, Color: s.Text}
	g.label(c, column.Title, gfx.Rect{X: x, Y: y, Width: max(end-x, 0), Height: line}, title, false)
	y += line
	x = cell.X + headerPad
	small := s.SubtitleSize * 1.2
	for i, value := range [2]string{column.Subtitle, column.Note} {
		style := gfx.TextStyle{Face: s.Face, Size: s.SubtitleSize, Weight: gfx.WeightRegular, Color: s.Text}
		if i == 0 && column.SubtitleColor.Alpha > 0 {
			style.Color = column.SubtitleColor
		} else if i == 1 {
			style.Color.Alpha *= 0.75
		}
		if value != "" {
			g.label(c, value, gfx.Rect{X: x, Y: y, Width: right - x, Height: small}, style, false)
		}
		y += small
	}
	c.Fill(gfx.Rect{X: cell.X + cell.Width - 1, Y: cell.Y, Width: 1, Height: cell.Height}, s.Line)
	c.HitWithOptions(g.input.Parts().At(index), cell, column.Title, gfx.HitOptions{Role: gfx.RoleColumnHeader, Hint: column.Hint, SkipTab: true})
}

// paintBars paints the scrollbars in their gutters and follows a drag of them.
func (g *State) paintBars(d *ui.DrawContext, r gfx.Rect) {
	columns := len(g.spec.Columns)
	vertical, horizontal := g.input.Parts().At(columns), g.input.Parts().At(columns+1)
	bounds := gfx.Rect{X: r.X, Y: g.body.Y, Width: r.Width, Height: r.Y + r.Height - g.body.Y}
	theme := *d.Theme
	theme.Border = d.Fade(g.style.Thumb) // what a bar at rest is painted in
	area := components.BeginScrollArea(d.Canvas, theme, bounds, gfx.Size{Width: g.Scroll.ContentWidth, Height: g.Scroll.Content}).
		Offset(g.Scroll.OffsetX, g.Scroll.Offset).Bars(g.style.Bars).ReserveScrollbars().
		VerticalScrollbar(vertical, g.spec.Label+" rows", "").HorizontalScrollbar(horizontal, g.spec.Label+" columns", "")
	geometry := area.Geometry()
	area.EndContent()
	if geometry.MaxOffsetY > 0 {
		d.Frame.DragScrollbar(&g.Scroll, vertical, geometry, ui.AxisY)
	}
	if geometry.MaxOffsetX > 0 {
		d.Frame.DragScrollbar(&g.Scroll, horizontal, geometry, ui.AxisX)
	}
}
