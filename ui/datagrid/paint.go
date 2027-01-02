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
	color(&s.HeaderHover, theme.Hover)
	color(&s.Accent, theme.Primary)
	color(&s.AccentText, theme.PrimaryForeground)
	color(&s.SelectedRow, s.Selected)
	color(&s.Reached, s.Selected)
	color(&s.Marker, theme.Primary)
	color(&s.Heading, s.Background)
	color(&s.FrozenEdge, theme.MutedForeground)
	color(&s.FrozenHeader, s.Header)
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
	g.body, g.bounds = body, r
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
	frozen := g.frozen()
	from, to := frozen, columns
	for from < columns-1 && g.lefts[from+1]-g.Scroll.OffsetX <= g.lefts[frozen] {
		from++
	}
	for to > from+1 && g.lefts[to-1]-g.Scroll.OffsetX >= body.Width {
		to--
	}
	selected, any := g.Selection.Range()
	// A block that runs through every row but not every column reads as columns: it
	// marks the rows' headings, and leaves their other cells alone.
	reaches := len(g.Selection.columns) > 0
	if any && selected.Rows() == g.spec.Rows && selected.Columns() < columns {
		any, reaches = false, true
	}
	// A row ends with the last column.
	width := min(body.Width, g.end())
	c.Clip(body)
	for row := first; row < end; row++ {
		y := body.Y + g.rowTop(row)
		var look RowLook
		if g.spec.RowLook != nil {
			look = g.spec.RowLook(row)
		}
		if look.Opacity <= 0 {
			look.Opacity = 1
		}
		mark := unmarked
		switch {
		case g.Selection.rows[row]:
			mark = selectedRow
		case any && row >= selected.From.Row && row <= selected.To.Row:
			mark = activeRow
		case reaches:
			mark = reachedRow
		}
		fill := s.Background
		switch {
		case mark == selectedRow:
			fill = s.SelectedRow
		case look.Fill.Alpha > 0:
			fill = look.Fill
		case mark == activeRow:
			fill = s.ActiveRow
		case row%2 == 1:
			fill = s.Stripe
		}
		surface := gfx.Rect{X: body.X, Y: y, Width: width, Height: s.RowHeight}
		c.Fill(surface, s.Background)
		c.Fill(surface, faded(fill, look.Opacity))
		g.paintHeading(c, row, y, look, mark)
		c.Clip(g.region(frozen, body))
		for column := from; column < to; column++ {
			g.paintCell(c, Cell{row, column}, y, look, mark == selectedRow)
		}
		c.Unclip()
		c.Clip(gfx.Rect{X: body.X + s.HeadingWidth, Y: body.Y, Width: max(body.Width-s.HeadingWidth, 0), Height: body.Height})
		for column := range frozen {
			g.paintCell(c, Cell{row, column}, y, look, mark == selectedRow)
		}
		c.Fill(gfx.Rect{X: body.X + s.HeadingWidth, Y: y + s.RowHeight - 1, Width: width - s.HeadingWidth, Height: 1}, s.Line)
		c.Unclip()
	}
	g.paintOutlines(c)
	g.paintFill(c)
	g.paintFrozenEdge(c, body.Y, min(g.rowTop(g.spec.Rows), body.Height))
	c.Unclip()
}

// end is where the last column ends, from the left of the grid.
func (g *State) end() float32 {
	columns := len(g.spec.Columns)
	if g.frozen() == columns {
		return g.lefts[columns]
	}
	return max(g.lefts[columns]-g.Scroll.OffsetX, g.lefts[g.frozen()])
}

// region is the part of area where a column is seen.
func (g *State) region(column int, area gfx.Rect) gfx.Rect {
	left := g.style.HeadingWidth
	if frozen := g.frozen(); column >= frozen {
		left = g.lefts[frozen]
	}
	return gfx.Rect{X: g.body.X + left, Y: area.Y, Width: max(g.body.Width-left, 0), Height: area.Height}
}

// paintFrozenEdge rules the frozen columns off from those that scroll.
func (g *State) paintFrozenEdge(c *gfx.Canvas, y, height float32) {
	if frozen := g.frozen(); frozen > 0 && height > 0 {
		c.Fill(gfx.Rect{X: g.body.X + g.lefts[frozen] - 2, Y: y, Width: 2, Height: height}, g.style.FrozenEdge)
	}
}

// rowMark is what the selection makes of a row.
type rowMark uint8

const (
	unmarked    rowMark = iota
	activeRow           // cells of it are selected
	reachedRow          // a selected column runs through it
	selectedRow         // it is selected by its heading
)

func faded(c gfx.Color, opacity float32) gfx.Color {
	c.Alpha *= opacity
	return c
}

func (g *State) paintHeading(c *gfx.Canvas, row int, y float32, look RowLook, mark rowMark) {
	s := &g.style
	r := gfx.Rect{X: g.body.X, Y: y, Width: s.HeadingWidth, Height: s.RowHeight}
	fill := s.Heading // the stripe is the cells'
	switch {
	case mark == selectedRow:
		fill = s.Selected
	case look.HeadingFill.Alpha > 0:
		fill = look.HeadingFill
	case mark == activeRow:
		fill = s.ActiveRow
	case mark == reachedRow:
		fill = s.Reached
	case look.Fill.Alpha > 0:
		fill = look.Fill
	}
	c.Fill(r, s.Background)
	c.Fill(r, faded(fill, look.Opacity))
	if mark == selectedRow {
		c.Fill(gfx.Rect{X: r.X, Y: y, Width: 3, Height: r.Height}, faded(s.Marker, look.Opacity))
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
	} else if mark == selectedRow {
		style.Color = s.Text
	}
	style.Color = faded(style.Color, look.Opacity)
	if look.HeadingBold {
		style.Weight = gfx.WeightSemibold
	}
	if look.HeadingNote == "" {
		c.LabelCenter(text, gfx.Rect{X: r.X, Y: y, Width: r.Width - 1, Height: r.Height}, style)
		return
	}
	line, small := s.FontSize+3, s.SubtitleSize*1.2
	top := y + (r.Height-line-small)/2
	g.label(c, text, gfx.Rect{X: r.X + headerPad, Y: top, Width: r.Width - 1 - 2*headerPad, Height: line}, style, false, false)
	style.Size, style.Weight, style.Color = s.SubtitleSize, gfx.WeightRegular, look.HeadingNoteColor
	g.label(c, look.HeadingNote, gfx.Rect{X: r.X + headerPad, Y: top + line, Width: r.Width - 1 - 2*headerPad, Height: small}, style, false, false)
}

// markLine is how wide the frame of a marked cell or heading is.
const markLine = 2

func (g *State) paintCell(c *gfx.Canvas, cell Cell, y float32, row RowLook, whole bool) {
	s := &g.style
	selected := !whole && g.Selection.Contains(cell)
	r := gfx.Rect{X: g.columnX(cell.Column), Y: y, Width: g.lefts[cell.Column+1] - g.lefts[cell.Column], Height: s.RowHeight}
	var look Look
	if g.spec.Look != nil {
		look = g.spec.Look(cell)
	}
	switch {
	case (selected || whole) && look.SelectedFill.Alpha > 0:
		c.Fill(r, look.SelectedFill)
	case selected && !row.Strike:
		c.Fill(r, s.Selected)
	case whole || selected:
	case look.Fill.Alpha > 0:
		c.Fill(r, look.Fill)
	case g.hovering && g.hover == cell && !g.pressed:
		c.Fill(r, s.Hover)
	}
	button := g.spec.CellButton
	if !g.hovering || g.hover != cell || g.pressed || g.filling || (g.editing || g.choosing) && g.editAt == cell {
		button = nil
	}
	if look.Outline.Alpha > 0 {
		c.RoundedOutline(gfx.Rect{X: r.X, Y: r.Y, Width: r.Width - 1, Height: r.Height}, 0, markLine, look.Outline)
	}
	if !((g.editing || g.choosing) && g.editAt == cell) || g.choosing {
		style := gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightRegular, Color: s.Text, Italic: look.Italic}
		if look.Color.Alpha > 0 {
			style.Color = look.Color
		}
		style.Color = faded(style.Color, row.Opacity)
		inner := gfx.Rect{X: r.X + s.CellPadding, Y: r.Y, Width: r.Width - 2*s.CellPadding, Height: r.Height}
		if button != nil && g.spec.Columns[cell.Column].Right {
			inner.Width -= cellButtonSize + headerGap // the end of a number stays in sight
		}
		g.label(c, g.spec.Text(cell), inner, style, g.spec.Columns[cell.Column].Right, row.Strike)
	}
	c.Fill(gfx.Rect{X: r.X + r.Width - 1, Y: y, Width: 1, Height: r.Height}, s.Line)
	if button != nil {
		g.paintCellButton(c, button, r)
	}
}

const cellButtonSize, cellButtonInset = 20, 7

func (g *State) paintCellButton(c *gfx.Canvas, button *CellButton, cell gfx.Rect) {
	s := &g.style
	r := gfx.Rect{X: cell.X + cell.Width - cellButtonInset - cellButtonSize, Y: cell.Y + (cell.Height-cellButtonSize)/2, Width: cellButtonSize, Height: cellButtonSize}
	id := g.headingID(len(g.spec.Columns), cellPart)
	c.HitWithOptions(id, r, button.Label, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true})
	fill, ink := s.Background, s.Muted
	if c.StateOf(id).Hovered {
		fill, ink = s.Hover, s.Text
	}
	c.Rounded(r, 6, fill)
	c.RoundedOutline(r, 6, 1, s.Line)
	inset := float32(cellButtonSize-headerIcon) / 2
	c.DrawIcon(*button.Icon, gfx.Rect{X: r.X + inset, Y: r.Y + inset, Width: headerIcon, Height: headerIcon}, ink)
}

// paintOutlines rules the selection off: a hairline around a cell on its own, a
// firmer one around several. Selected rows have none.
func (g *State) paintOutlines(c *gfx.Canvas) {
	s, body := &g.style, g.body
	if len(g.Selection.rows) > 0 {
		return
	}
	cells := gfx.Rect{X: body.X + s.HeadingWidth, Y: body.Y, Width: max(body.Width-s.HeadingWidth, 0), Height: body.Height}
	c.Clip(cells)
	for _, selected := range g.Selection.Area() {
		from, to := g.rectOf(selected.From), g.rectOf(selected.To)
		// A block from a frozen column to one scrolled under them ends where they do.
		right := to.X + to.Width
		if frozen := g.frozen(); selected.From.Column < frozen && selected.To.Column >= frozen {
			right = max(right, body.X+g.lefts[frozen])
		}
		r := gfx.Rect{X: from.X, Y: from.Y, Width: right - from.X, Height: to.Y + to.Height - from.Y}
		// A side that is scrolled away is drawn at the edge, so the block still reads closed.
		x0, x1 := max(from.X, body.X+g.fixed(selected.From.Column)), min(right, cells.X+cells.Width)
		y0, y1 := max(r.Y, cells.Y), min(r.Y+r.Height, cells.Y+cells.Height)
		if selected.Cells() == 1 {
			r.Width--
			if x1 > x0 && y1 > y0 {
				c.Clip(g.region(selected.From.Column, cells))
				c.RoundedOutline(r, 0, 1, s.Outline)
				c.Unclip()
			}
		} else if x1-x0 >= 2 && y1-y0 >= 2 {
			line := s.Outline
			line.Alpha *= 0.75
			c.RoundedOutline(gfx.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, 0, 2, line)
		}
	}
	c.Unclip()
}

// paintFill draws the fill handle, and a dashed frame around the rows a drag of it reaches.
func (g *State) paintFill(c *gfx.Canvas) {
	const handle, over = 10, 4 // it hangs over the corner of its cell
	cell, ok := g.fillable()
	if !ok {
		return
	}
	s, body := &g.style, g.body
	r := g.rectOf(cell)
	left := max(r.X, body.X+g.fixed(cell.Column))
	right, bottom := r.X+r.Width, r.Y+r.Height
	if right <= left || right > body.X+body.Width || bottom <= body.Y || bottom > body.Y+body.Height {
		return
	}
	if g.filling && g.filled > cell.Row {
		area := gfx.Rect{X: left, Y: bottom, Width: right - left, Height: float32(g.filled-cell.Row) * s.RowHeight}
		c.Fill(area, faded(s.Outline, 0.1))
		c.DashedRoundedOutline(area, 0, 1, s.Outline)
	}
	corner := gfx.Rect{X: right + over - handle, Y: bottom - over, Width: handle, Height: handle}
	c.Fill(corner, s.Background)
	c.Fill(gfx.Rect{X: corner.X + 1, Y: corner.Y + 1, Width: handle - 2, Height: handle - 2}, s.Outline)
	c.HitWithOptions(g.headingID(len(g.spec.Columns), fillPart), corner, "Fill down", gfx.HitOptions{Cursor: gfx.PointerCursorCrosshair, SkipTab: true})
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
func (g *State) label(c *gfx.Canvas, value string, r gfx.Rect, style gfx.TextStyle, right, strike bool) {
	fit := g.fit(c, value, style, r.Width, right)
	align := gfx.AlignStart
	if right {
		align = gfx.AlignRight
	}
	if strike && fit.text != "" {
		line := gfx.Rect{X: r.X, Y: r.Y + r.Height/2, Width: fit.width, Height: 1}
		if fit.cut {
			line.Width += c.TextWidthStyle(g.style.Ellipsis, style)
		}
		if right {
			line.X += r.Width - line.Width
		}
		defer c.Fill(line, style.Color)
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
	buttonSize = float32(16)
	edgeWidth  = float32(6)
)

// buttonRect is where a button of a column's heading is painted.
func (g *State) buttonRect(column, button int) gfx.Rect {
	left := g.columnX(column) + g.lefts[column+1] - g.lefts[column] - 1 - headerPad
	left -= float32(len(g.spec.Columns[column].Buttons)-button)*(buttonSize+headerGap) - headerGap
	line := g.style.FontSize + 3
	return gfx.Rect{X: left, Y: g.body.Y - g.style.HeaderHeight + headerTop + (line-buttonSize)/2, Width: buttonSize, Height: buttonSize}
}

func (g *State) paintHeader(c *gfx.Canvas, r gfx.Rect) {
	s := &g.style
	header := gfx.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: s.HeaderHeight}
	c.Clip(header)
	width := min(g.body.Width, g.end())
	c.Fill(gfx.Rect{X: r.X, Y: r.Y, Width: width, Height: s.HeaderHeight}, s.Header)
	for i := range g.spec.Columns {
		shown := g.region(i, header)
		cell := gfx.Rect{X: g.columnX(i), Y: r.Y, Width: g.lefts[i+1] - g.lefts[i], Height: s.HeaderHeight}
		if cell.X+cell.Width <= shown.X || cell.X >= shown.X+shown.Width {
			continue
		}
		c.Clip(shown)
		g.paintColumn(c, i, cell)
		c.Unclip()
	}
	g.paintFrozenEdge(c, header.Y, header.Height)
	g.paintDrop(c, header)
	line := s.FontSize + 3
	corner := gfx.Rect{X: r.X, Y: r.Y + headerTop, Width: s.HeadingWidth - 1, Height: line + 4}
	c.HitWithOptions(g.cornerID(), gfx.Rect{X: r.X, Y: r.Y, Width: s.HeadingWidth, Height: s.HeaderHeight}, "Select all", gfx.HitOptions{SkipTab: true})
	title := g.spec.Corner
	if title == "" {
		title = "#"
	}
	c.LabelCenter(title, corner, gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightSemibold, Color: s.Muted})
	c.Fill(gfx.Rect{X: r.X + s.HeadingWidth - 1, Y: r.Y, Width: 1, Height: s.HeaderHeight}, s.Line)
	c.Fill(gfx.Rect{X: r.X, Y: r.Y + s.HeaderHeight - 1, Width: r.Width, Height: 1}, s.Line)
	c.Unclip()
}

// paintDrop marks where the carried column would go.
func (g *State) paintDrop(c *gfx.Canvas, header gfx.Rect) {
	if !g.carrying {
		return
	}
	to := g.dropAt()
	x := g.columnX(to)
	if to > g.carried {
		x += g.lefts[to+1] - g.lefts[to]
	}
	c.Clip(g.region(to, header))
	if to != g.carried {
		c.Fill(gfx.Rect{X: x - 2, Y: header.Y, Width: 3, Height: header.Height}, g.style.Marker)
	}
	c.Unclip()
}

func (g *State) paintColumn(c *gfx.Canvas, index int, cell gfx.Rect) {
	s, column := &g.style, &g.spec.Columns[index]
	id, edge := g.headingID(index, 0), g.headingID(index, edgePart)
	c.HitWithOptions(id, cell, column.Title, gfx.HitOptions{Role: gfx.RoleColumnHeader, Hint: column.Hint, SkipTab: true})
	if index < g.frozen() {
		c.Fill(cell, s.FrozenHeader)
	}
	if g.carrying && g.carried == index {
		c.Fill(cell, s.HeaderHover)
	} else if g.Selection.columns[index] {
		c.Fill(cell, s.Selected)
	} else if c.StateOf(id).Hovered {
		c.Fill(cell, s.HeaderHover)
	} else if column.Fill.Alpha > 0 {
		c.Fill(cell, column.Fill)
	}
	if column.Outline.Alpha > 0 {
		c.RoundedOutline(gfx.Rect{X: cell.X, Y: cell.Y, Width: cell.Width - 1, Height: cell.Height}, 0, markLine, column.Outline)
	}
	line := s.FontSize + 3
	x, right := cell.X+headerPad, cell.X+cell.Width-1-headerPad
	y := cell.Y + headerTop
	if column.Icon != nil {
		c.DrawIcon(*column.Icon, gfx.Rect{X: x, Y: y + (line-headerIcon)/2, Width: headerIcon, Height: headerIcon}, column.IconColor)
		x += headerIcon + headerGap
	}
	end := right
	for i := range column.Buttons {
		r := g.buttonRect(index, i)
		if i == 0 {
			end = r.X - headerGap
		}
		g.paintButton(c, g.headingID(index, buttonPart+i), &column.Buttons[i], r)
	}
	// A mark takes the place of a button, and no presses.
	for i := len(column.Marks) - 1; i >= 0; i-- {
		mark := column.Marks[i]
		end -= buttonSize
		inset := (buttonSize - headerIcon) / 2
		c.DrawIcon(*mark.Icon, gfx.Rect{X: end + inset, Y: y + (line-headerIcon)/2, Width: headerIcon, Height: headerIcon}, mark.Color)
		end -= headerGap
	}
	title := gfx.TextStyle{Face: s.Face, Size: s.FontSize, Weight: gfx.WeightSemibold, Color: s.Text}
	g.label(c, column.Title, gfx.Rect{X: x, Y: y, Width: max(end-x, 0), Height: line}, title, false, false)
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
			g.label(c, value, gfx.Rect{X: x, Y: y, Width: right - x, Height: small}, style, false, false)
		}
		y += small
	}
	c.Fill(gfx.Rect{X: cell.X + cell.Width - 1, Y: cell.Y, Width: 1, Height: cell.Height}, s.Line)
	if g.spec.Resize != nil {
		grip := gfx.Rect{X: cell.X + cell.Width - 1 - edgeWidth, Y: cell.Y, Width: edgeWidth, Height: cell.Height}
		c.HitWithOptions(edge, grip, "Resize "+column.Title, gfx.HitOptions{Cursor: gfx.PointerCursorResizeHorizontal, SkipTab: true})
		if c.StateOf(edge).Hovered || g.resizing && g.resized == index {
			c.Fill(grip, faded(s.Accent, 0.3))
		}
	}
}

func (g *State) paintButton(c *gfx.Canvas, id gfx.ID, button *HeaderButton, r gfx.Rect) {
	s := &g.style
	c.HitWithOptions(id, r, button.Label, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true})
	ink := faded(s.Muted, 0.8)
	if button.On {
		ink = s.AccentText
		c.Rounded(r, 4, s.Accent)
	} else if c.StateOf(id).Hovered {
		ink = s.Text
		c.Rounded(r, 4, s.Hover)
	}
	inset := (buttonSize - headerIcon) / 2
	c.DrawIcon(*button.Icon, gfx.Rect{X: r.X + inset, Y: r.Y + inset, Width: headerIcon, Height: headerIcon}, ink)
}

// paintBars paints the scrollbars in their gutters and follows a drag of them.
func (g *State) paintBars(d *ui.DrawContext, r gfx.Rect) {
	columns := len(g.spec.Columns)
	vertical, horizontal := g.headingID(columns, 1), g.headingID(columns, 2)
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
