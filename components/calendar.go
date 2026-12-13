package components

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

const (
	calendarColumnCount  = 7
	calendarMonthColumns = 3
	calendarYearColumns  = 5
	calendarPadding      = float32(8)
	calendarSectionGap   = float32(16)
	calendarWeekGap      = float32(4)
	calendarChoiceGap    = float32(4)
	calendarMonthGap     = float32(24)
)

// CalendarDay is one application-owned cell in display order. Label is the
// visible day text; AccessibilityLabel should contain the complete localized
// date when Label alone would be ambiguous. Date arithmetic and selection
// changes remain application responsibilities.
type CalendarDay struct {
	ID                 gfx.ID
	Label              string
	AccessibilityLabel string
	Value              string
	Hint               string
	Selected           bool
	RangeStart         bool
	RangeMiddle        bool
	RangeEnd           bool
	Today              bool
	Outside            bool
	Disabled           bool
}

// CalendarMonth is one month of the day view: the name of its grid and its
// days in display order, whole weeks of seven cells each.
type CalendarMonth struct {
	Title string
	// Year is the line under the name when several months are shown side by
	// side, as "2026" under "October"; empty keeps the name alone. A single
	// month captions itself with MonthTitle instead.
	Year string
	Days []CalendarDay
}

// CalendarChoice is one month of the month view or one year of a year-view
// page. Label is its text, Active marks the captioned month or year, and ID
// makes it a cell the caller reads a click on.
type CalendarChoice struct {
	ID       gfx.ID
	Label    string
	Active   bool
	Disabled bool
}

// CalendarView is which grid the calendar shows.
type CalendarView uint8

const (
	// CalendarViewDay shows the days of the visible months.
	CalendarViewDay CalendarView = iota
	// CalendarViewMonth offers the twelve months of the captioned year.
	CalendarViewMonth
	// CalendarViewYear offers one page of years.
	CalendarViewYear
)

// CalendarOptions is the complete snapshot of what the calendar shows. The
// first day of the week and the days that cannot be chosen are the caller's
// too: the first is the order of Weekdays and of each month's Days, the
// second is Day.Disabled.
type CalendarOptions struct {
	View CalendarView
	// MonthTitle and YearTitle are the caption between the navigation
	// buttons. MonthTitle alone captions a month as one string, and an empty
	// MonthTitle takes the first month's Title. With both, the caption is the
	// month toggle and the year toggle: a part with an ID is a button that
	// opens its view, and it shows the active surface while that view is on
	// show. Several months caption their own grids instead.
	MonthTitle string
	YearTitle  string
	MonthID    gfx.ID
	YearID     gfx.ID
	// Months are the months of the day view, side by side in order.
	Months []CalendarMonth
	// Choices are the twelve months of the month view or the years of one
	// page of the year view, in display order. ChoicesLabel names their grid.
	Choices          []CalendarChoice
	ChoicesLabel     string
	Weekdays         [7]string
	PreviousID       gfx.ID
	NextID           gfx.ID
	PreviousLabel    string
	NextLabel        string
	PreviousDisabled bool
	NextDisabled     bool
	// Size is the size of the cells and their labels; the zero value is the
	// standard size, like a control's.
	Size style.Size
	// Direction is the reading direction of the grids. The zero value is left
	// to right; RTL starts the weeks, the months and the navigation at the
	// right edge.
	Direction Direction
}

// Calendar paints the grids of a calendar: the days of the visible months,
// the months of a year, or a page of years. It has no date model: the caller
// owns the months, the caption and the navigation, and replaces
// CalendarOptions when any of them changes.
//
// It paints no background of its own, like shadcn's Calendar inside a popover
// or card: the surface it sits on (the page, a Popover, a Card) shows through,
// so it never becomes a darker rectangle on a raised surface.
type Calendar struct {
	canvas      *gfx.Canvas
	theme       gfx.Theme
	bounds      gfx.Rect
	options     CalendarOptions
	view        CalendarView
	cell        float32
	fontSize    float32
	months      int
	columns     int
	rows        int
	monthWidth  float32
	contentX    float32
	innerWidth  float32
	choiceWidth float32 // the width of a cell of the month or year view
	choiceSize  float32 // the size of its label
	captionY    float32
	weekdaysY   float32
	gridY       float32
	rowPitch    float32
	// tabStop is the one cell Tab reaches; arrows move among the others.
	tabStop gfx.ID
}

// BeginCalendar prepares the grid the options show: a seven-column month grid
// per month, or the cells of the month or year view.
func BeginCalendar(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, options CalendarOptions) Calendar {
	calendar := Calendar{
		canvas: canvas, theme: theme, options: options, view: options.View,
		columns: calendarColumnCount, months: max(len(options.Months), 1),
	}
	calendar.cell, calendar.fontSize = calendarCell(theme.Metrics, options.Size)
	calendar.choiceSize = calendar.fontSize
	for _, month := range options.Months {
		calendar.rows = max(calendar.rows, (len(month.Days)+calendarColumnCount-1)/calendarColumnCount)
	}
	switch options.View {
	case CalendarViewMonth:
		calendar.columns, calendar.months = calendarMonthColumns, 1
		calendar.rows = (len(options.Choices) + calendarMonthColumns - 1) / calendarMonthColumns
		// Month names are compact, like the weekday labels; years read as
		// days do.
		calendar.choiceSize = theme.Metrics.FontSizeS
		calendar.choiceWidth = calendar.widestChoice()
	case CalendarViewYear:
		calendar.columns, calendar.months = calendarYearColumns, 1
		calendar.rows = (len(options.Choices) + calendarYearColumns - 1) / calendarYearColumns
		calendar.choiceWidth = calendar.widestChoice()
	}
	// A missing width is the natural one: the columns at their full size.
	if bounds.Width <= 0 {
		bounds.Width = calendarPadding*2 + float32(calendar.columns)*calendar.cell
		if options.View == CalendarViewDay {
			bounds.Width = calendarPadding*2 + float32(calendar.months)*float32(calendar.columns)*calendar.cell + float32(calendar.months-1)*calendarMonthGap
		} else {
			bounds.Width = calendarPadding*2 + float32(calendar.columns)*calendar.choiceWidth + float32(calendar.columns-1)*calendarChoiceGap
		}
	}
	// A month gets its share of the width; narrower than its columns, the
	// cells shrink to fit it, and so does a cell of the month or year view.
	calendar.contentX = bounds.X + calendarPadding
	calendar.innerWidth = max(bounds.Width-calendarPadding*2, 0)
	calendar.monthWidth = (calendar.innerWidth - float32(calendar.months-1)*calendarMonthGap) / float32(calendar.months)
	calendar.rowPitch = calendar.cell + 2*calendarChoiceGap
	if options.View == CalendarViewDay {
		if calendar.monthWidth < float32(calendar.columns)*calendar.cell {
			calendar.cell = max(calendar.monthWidth, 0) / float32(calendar.columns)
		}
		calendar.rowPitch = calendar.cell + calendarWeekGap
	} else {
		share := (calendar.monthWidth - float32(calendar.columns-1)*calendarChoiceGap) / float32(calendar.columns)
		calendar.choiceWidth = min(calendar.choiceWidth, max(share, 0))
	}
	calendar.captionY = bounds.Y + calendarPadding
	calendar.gridY = calendar.captionY + calendar.cell + calendarSectionGap
	height := calendarPadding*2 + calendar.cell + calendarSectionGap + float32(calendar.rows)*calendar.rowPitch
	if options.View == CalendarViewDay {
		calendar.weekdaysY = calendar.gridY
		calendar.gridY += calendar.cell + calendarWeekGap
		height += calendar.cell + calendarWeekGap
	}
	if bounds.Height <= 0 {
		bounds.Height = height
	}
	calendar.bounds = bounds
	calendar.tabStop = calendar.rovingTabStop()
	return calendar
}

// rovingTabStop keeps one cell of the grid in the Tab order: the focused
// cell, else the selected or active one, else the first enabled.
func (calendar Calendar) rovingTabStop() gfx.ID {
	focus := gfx.ID{}
	if calendar.canvas != nil {
		focus = calendar.canvas.FocusVisible()
	}
	if calendar.view != CalendarViewDay {
		for pass := 0; pass < 3; pass++ {
			for _, choice := range calendar.options.Choices {
				if choice.Disabled || choice.ID.IsZero() {
					continue
				}
				if pass == 0 && choice.ID == focus || pass == 1 && choice.Active || pass == 2 {
					return choice.ID
				}
			}
		}
		return gfx.ID{}
	}
	for pass := 0; pass < 3; pass++ {
		for _, month := range calendar.options.Months {
			for _, day := range month.Days {
				if day.Disabled || day.ID.IsZero() {
					continue
				}
				switch pass {
				case 0:
					if day.ID == focus {
						return focus
					}
				case 1:
					if day.Selected || day.RangeStart || day.RangeMiddle || day.RangeEnd {
						return day.ID
					}
				default:
					return day.ID
				}
			}
		}
	}
	return gfx.ID{}
}

// Bounds returns the normalized outer geometry. A missing height is derived
// from the grid the options describe.
func (calendar Calendar) Bounds() gfx.Rect {
	return calendar.bounds
}

// mirror places a rect measured from the left edge of the content at the same
// distance from its right edge, which is where a right-to-left grid starts.
func (calendar Calendar) mirror(rect gfx.Rect) gfx.Rect {
	if !calendar.options.Direction.IsRTL() {
		return rect
	}
	rect.X = calendar.contentX + calendar.innerWidth - (rect.X - calendar.contentX) - rect.Width
	return rect
}

// place is the cell that runs from x0 to x1 before the grid is mirrored, at
// y. Its width is the distance between its edges, rounded once each, so the
// cells of a grid tile it exactly however the width was shared out; a width
// computed from a fractional pitch would leave slivers between neighbours.
func (calendar Calendar) place(x0, x1, y, height float32) gfx.Rect {
	if calendar.options.Direction.IsRTL() {
		x0, x1 = calendar.contentX+calendar.innerWidth-(x1-calendar.contentX), calendar.contentX+calendar.innerWidth-(x0-calendar.contentX)
	}
	return gfx.Rect{X: x0, Y: y, Width: max(x1-x0, 0), Height: height}
}

// dayGridX is the left edge of month's grid before mirroring: centered in the
// width the month is given.
func (calendar Calendar) dayGridX(month int) float32 {
	x := calendar.contentX + float32(month)*(calendar.monthWidth+calendarMonthGap)
	return x + max(calendar.monthWidth-float32(calendarColumnCount)*calendar.cell, 0)/2
}

// DayBounds returns the geometry of the day at index of month, or an empty
// rect outside the day view.
func (calendar Calendar) DayBounds(month, index int) gfx.Rect {
	if calendar.view != CalendarViewDay || month < 0 || month >= calendar.months || index < 0 || calendar.cell <= 0 {
		return gfx.Rect{}
	}
	column := index % calendarColumnCount
	x := calendar.dayGridX(month)
	return calendar.place(x+float32(column)*calendar.cell, x+float32(column+1)*calendar.cell,
		calendar.gridY+float32(index/calendarColumnCount)*calendar.rowPitch, calendar.cell)
}

// widestChoice is the width a cell of the month or year view has when the
// calendar has room: two days and a quarter, or the longest label with a
// button's padding, whichever is wider.
func (calendar Calendar) widestChoice() float32 {
	width := calendar.cell * 9 / 4
	if calendar.canvas != nil {
		for _, choice := range calendar.options.Choices {
			width = max(width, calendar.canvas.TextWidthWeight(choice.Label, calendar.choiceSize, gfx.WeightRegular)+2*calendar.theme.Metrics.PadControlX)
		}
	}
	return width
}

// choiceGridX is the left edge of the grid of the month or year view before
// mirroring: centered in the width of the calendar.
func (calendar Calendar) choiceGridX() float32 {
	grid := float32(calendar.columns)*calendar.choiceWidth + float32(calendar.columns-1)*calendarChoiceGap
	return calendar.contentX + max(calendar.monthWidth-grid, 0)/2
}

// ChoiceBounds returns the geometry of the choice at index, or an empty rect
// outside the month and year views.
func (calendar Calendar) ChoiceBounds(index int) gfx.Rect {
	if calendar.view == CalendarViewDay || index < 0 || index >= len(calendar.options.Choices) || calendar.cell <= 0 {
		return gfx.Rect{}
	}
	column, row := index%calendar.columns, index/calendar.columns
	x := calendar.choiceGridX() + float32(column)*(calendar.choiceWidth+calendarChoiceGap)
	return calendar.place(x, x+calendar.choiceWidth, calendar.gridY+float32(row)*calendar.rowPitch, calendar.cell)
}

// Paint emits the navigation, the caption, and the grid the view shows.
func (calendar Calendar) Paint() {
	if calendar.canvas == nil || calendar.cell <= 0 || calendar.bounds.Width <= 0 || calendar.bounds.Height <= 0 {
		return
	}
	calendar.paintHeader()
	if calendar.view != CalendarViewDay {
		calendar.paintChoices()
		return
	}
	for month := range calendar.months {
		calendar.paintMonth(month)
	}
}

// paintHeader lays the navigation at the two ends of what the calendar shows
// and the caption between them.
func (calendar Calendar) paintHeader() {
	// The navigation sits at the two ends of what the calendar shows: a button
	// at each end of the day grid, or of the grid of months or years.
	left := calendar.choiceGridX()
	right := left + float32(calendar.columns)*calendar.choiceWidth + float32(calendar.columns-1)*calendarChoiceGap - calendar.cell
	parts := [2]calendarCaptionPart{
		{Text: calendar.options.MonthTitle, ID: calendar.options.MonthID, Active: calendar.view == CalendarViewMonth},
		{Text: calendar.options.YearTitle, ID: calendar.options.YearID, Active: calendar.view == CalendarViewYear},
	}
	count := 2
	if calendar.view == CalendarViewDay {
		// Under several months the arrows sit at the ends of the whole header.
		left = calendar.dayGridX(0)
		right = calendar.dayGridX(calendar.months-1) + float32(calendarColumnCount-1)*calendar.cell
		if len(calendar.options.Months) > 1 {
			// Several months are their own captions, each over its grid: the
			// month and, when the caller gives one, its year on the same line,
			// as one centered pair.
			for month := range calendar.months {
				caption := calendar.mirror(gfx.Rect{
					X: calendar.contentX + float32(month)*(calendar.monthWidth+calendarMonthGap),
					Y: calendar.captionY, Width: calendar.monthWidth, Height: calendar.cell,
				})
				calendar.paintMonthCaption(caption, calendar.options.Months[month])
			}
			count = 0
		} else {
			if parts[0].Text == "" && len(calendar.options.Months) > 0 {
				parts[0].Text = calendar.options.Months[0].Title
			}
			if parts[1].Text == "" {
				count = 1
			}
		}
	}
	height := calendar.cell
	cell := gfx.Rect{X: left, Y: calendar.captionY, Width: calendar.cell, Height: height}
	previousIcon, nextIcon := &calendarPreviousIcon, &chevronRightIcon
	if calendar.options.Direction.IsRTL() {
		// The arrows point the way the months run: right to left.
		previousIcon, nextIcon = nextIcon, previousIcon
	}
	previousLabel := calendar.options.PreviousLabel
	if previousLabel == "" {
		previousLabel = "Previous month"
	}
	nextLabel := calendar.options.NextLabel
	if nextLabel == "" {
		nextLabel = "Next month"
	}
	calendar.paintNavigation(calendar.mirror(cell), calendar.options.PreviousID, previousLabel, previousIcon, calendar.options.PreviousDisabled)
	cell.X = right
	calendar.paintNavigation(calendar.mirror(cell), calendar.options.NextID, nextLabel, nextIcon, calendar.options.NextDisabled)
	if count == 0 {
		return
	}

	// Between the buttons, the caption parts take the width of their text
	// and are centered in the space from the end of the previous button to the
	// start of the next; too wide for it, they share it.
	gap := calendarChoiceGap
	captionLeft := left + calendar.cell + gap
	available := right - captionLeft - gap
	if available <= 0 {
		return
	}
	var widths [2]float32
	total := float32(0)
	for index, part := range parts[:count] {
		widths[index] = max(calendar.canvas.TextWidthWeight(part.Text, calendar.fontSize, gfx.WeightMedium), 0)
		if !part.ID.IsZero() {
			widths[index] += 2 * calendar.theme.Metrics.PadControlX
		}
		total += widths[index]
	}
	overflow := total + float32(count-1)*gap - available
	x := captionLeft + max(available-total-float32(count-1)*gap, 0)/2
	for index, part := range parts[:count] {
		width := widths[index]
		if overflow > 0 && total > 0 {
			width = max(width-overflow*width/total, 0)
		}
		calendar.paintCaptionPart(calendar.mirror(gfx.Rect{X: x, Y: calendar.captionY, Width: width, Height: height}), part)
		x += width + gap
	}
	if calendar.view == CalendarViewDay {
		// The caption is announced when the caller pages to another month.
		announced := parts[0].Text
		if count == 2 && len(calendar.options.Months) > 0 && calendar.options.Months[0].Title != "" {
			announced = calendar.options.Months[0].Title
		}
		calendar.canvas.ContainerWithOptions(gfx.Rect{
			X: captionLeft, Y: calendar.captionY, Width: available, Height: height,
		}, gfx.RoleStatus, announced, gfx.HitOptions{Live: gfx.LivePolite})
	}
}

// paintMonthCaption draws one month's caption over its grid: the name, and
// the year after it on the same line when the caller gave one, the pair
// centered as a whole and kept inside the month's own width.
func (calendar Calendar) paintMonthCaption(bounds gfx.Rect, month CalendarMonth) {
	titleStyle := gfx.TextStyle{Size: calendar.fontSize, Weight: gfx.WeightMedium, Color: calendar.theme.Foreground}
	if month.Year == "" {
		calendar.canvas.LabelCenter(month.Title, bounds, titleStyle)
		return
	}
	yearStyle := gfx.TextStyle{Size: calendar.fontSize, Weight: gfx.WeightRegular, Color: calendar.theme.MutedForeground}
	title := max(calendar.canvas.TextWidthWeight(month.Title, calendar.fontSize, titleStyle.Weight), 0)
	year := max(calendar.canvas.TextWidthWeight(month.Year, calendar.fontSize, yearStyle.Weight), 0)
	// A month too narrow for both keeps the name and leaves the year out,
	// rather than drawing the two over each other.
	if title+calendarChoiceGap+year > bounds.Width {
		calendar.canvas.LabelCenter(month.Title, bounds, titleStyle)
		return
	}
	x := bounds.X + (bounds.Width-(title+calendarChoiceGap+year))/2
	calendar.canvas.LabelCenter(month.Title, gfx.Rect{X: x, Y: bounds.Y, Width: title, Height: bounds.Height}, titleStyle)
	calendar.canvas.LabelCenter(month.Year, gfx.Rect{
		X: x + title + calendarChoiceGap, Y: bounds.Y, Width: year, Height: bounds.Height,
	}, yearStyle)
}

// calendarCaptionPart is one text of the caption: plain, or a button that
// opens its view when it has an identity.
type calendarCaptionPart struct {
	Text   string
	ID     gfx.ID
	Active bool
}

func (calendar Calendar) paintCaptionPart(bounds gfx.Rect, part calendarCaptionPart) {
	style := gfx.TextStyle{Size: calendar.fontSize, Weight: gfx.WeightMedium, Color: calendar.theme.Foreground}
	if part.ID.IsZero() {
		calendar.canvas.LabelCenter(part.Text, bounds, style)
		return
	}
	background := calendar.theme.Background
	background.Alpha = 0
	switch {
	case part.Active:
		background, style.Color = calendar.theme.Primary, calendar.theme.PrimaryForeground
	case calendar.canvas.Pressed() == part.ID || calendar.canvas.Hovered() == part.ID:
		background = calendar.theme.Muted
	}
	if calendar.canvas.FocusVisible() == part.ID {
		calendar.paintFocus(bounds)
	}
	calendar.canvas.Rounded(bounds, calendar.radius(), background)
	calendar.canvas.LabelCenter(part.Text, bounds, style)
	calendar.canvas.HitWithOptions(part.ID, bounds, part.Text, gfx.HitOptions{
		Role: gfx.RoleButton, Expanded: part.Active, Expandable: true,
	})
}

func (calendar Calendar) paintNavigation(bounds gfx.Rect, id gfx.ID, label string, icon *gfx.Icon, disabled bool) {
	enabled := !id.IsZero() && !disabled
	background := calendar.theme.Background
	background.Alpha = 0
	if enabled && (calendar.canvas.Pressed() == id || calendar.canvas.Hovered() == id) {
		background = calendar.theme.Muted
	}
	if enabled && calendar.canvas.FocusVisible() == id {
		calendar.paintFocus(bounds)
	}
	calendar.canvas.Rounded(bounds, calendar.radius(), background)
	foreground := calendar.theme.Foreground
	if disabled {
		foreground.Alpha *= 0.50
	}
	paintChevron(calendar.canvas, icon, bounds, foreground)
	if !id.IsZero() {
		calendar.canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{
			Role: gfx.RoleButton, Disabled: disabled,
		})
	}
}

func (calendar Calendar) paintMonth(month int) {
	if month >= len(calendar.options.Months) {
		return
	}
	snapshot := calendar.options.Months[month]
	width := float32(calendarColumnCount) * calendar.cell
	grid := calendar.mirror(gfx.Rect{
		X: calendar.dayGridX(month), Y: calendar.weekdaysY,
		Width: width, Height: calendar.cell + calendarWeekGap + float32(calendar.rows)*calendar.rowPitch,
	})
	calendar.canvas.Container(grid, gfx.RoleGrid, snapshot.Title)
	for column := range calendarColumnCount {
		calendar.canvas.LabelCenter(calendar.options.Weekdays[column], calendar.mirror(gfx.Rect{
			X: calendar.dayGridX(month) + float32(column)*calendar.cell, Y: calendar.weekdaysY, Width: calendar.cell, Height: calendar.cell,
		}), gfx.TextStyle{
			Size: calendar.theme.Metrics.FontSizeS, Weight: gfx.WeightRegular,
			Color: calendar.theme.MutedForeground,
		})
	}
	for index := range snapshot.Days {
		calendar.paintDay(calendar.DayBounds(month, index), snapshot.Days[index])
	}
}

// paintDay shows one state at a time: the selection and the ends of a range
// on the primary surface, the middle of a range as a band under the text,
// today and the pointer on the muted surface, and outside and disabled days
// recessed.
func (calendar Calendar) paintDay(bounds gfx.Rect, day CalendarDay) {
	selected := day.Selected || day.RangeStart || day.RangeMiddle || day.RangeEnd
	enabled := !day.ID.IsZero() && !day.Disabled
	if enabled && calendar.canvas.FocusVisible() == day.ID {
		calendar.paintFocus(bounds)
	}

	// A range end reaches into the range: toward the right, or the left in
	// right-to-left text.
	if day.RangeStart != day.RangeEnd {
		half := gfx.Rect{Y: bounds.Y, Width: bounds.Width / 2, Height: bounds.Height}
		if (day.RangeStart && !calendar.options.Direction.IsRTL()) || (day.RangeEnd && calendar.options.Direction.IsRTL()) {
			half.X = bounds.X + bounds.Width/2
		} else {
			half.X = bounds.X
		}
		calendar.canvas.Fill(half, calendar.theme.Muted)
	}

	background := calendar.theme.Background
	background.Alpha = 0
	foreground := calendar.theme.Foreground
	cellRadius := calendar.radius()
	switch {
	case day.RangeStart || day.RangeEnd:
		background, foreground = calendar.theme.Primary, calendar.theme.PrimaryForeground
	case day.RangeMiddle:
		// Square corners, so the band joins the ends of its range.
		background, cellRadius = calendar.theme.Muted, 0
	case day.Selected:
		background, foreground = calendar.theme.Primary, calendar.theme.PrimaryForeground
	case day.Today:
		background = calendar.theme.Muted
	case enabled && (calendar.canvas.Pressed() == day.ID || calendar.canvas.Hovered() == day.ID):
		// A ghost icon button: bg-muted under the pointer.
		background = calendar.theme.Muted
	}
	if day.Outside {
		foreground = calendar.theme.MutedForeground
	}
	if day.Disabled {
		foreground = calendar.theme.MutedForeground
		foreground.Alpha *= 0.50
		background.Alpha *= 0.50
	}
	calendar.canvas.Rounded(bounds, cellRadius, background)
	calendar.canvas.LabelCenter(day.Label, bounds, gfx.TextStyle{
		Size: calendar.fontSize, Weight: gfx.WeightRegular, Color: foreground,
	})

	if day.ID.IsZero() {
		return
	}
	accessibilityLabel := day.AccessibilityLabel
	if accessibilityLabel == "" {
		accessibilityLabel = day.Label
	}
	calendar.canvas.HitWithOptions(day.ID, bounds, accessibilityLabel, gfx.HitOptions{
		Role: gfx.RoleGridCell, Value: day.Value, Hint: day.Hint,
		Disabled: day.Disabled, Selected: selected,
		SkipTab: day.ID != calendar.tabStop,
	})
}

// paintChoices lays the months or the years out as a centered grid of cells.
func (calendar Calendar) paintChoices() {
	grid := calendar.mirror(gfx.Rect{
		X: calendar.choiceGridX(), Y: calendar.gridY,
		Width:  float32(calendar.columns)*calendar.choiceWidth + float32(calendar.columns-1)*calendarChoiceGap,
		Height: float32(calendar.rows) * calendar.rowPitch,
	})
	calendar.canvas.Container(grid, gfx.RoleGrid, calendar.options.ChoicesLabel)
	for index, choice := range calendar.options.Choices {
		calendar.paintChoice(calendar.ChoiceBounds(index), choice, calendar.choiceSize)
	}
}

func (calendar Calendar) paintChoice(bounds gfx.Rect, choice CalendarChoice, fontSize float32) {
	enabled := !choice.ID.IsZero() && !choice.Disabled
	if enabled && calendar.canvas.FocusVisible() == choice.ID {
		calendar.paintFocus(bounds)
	}
	background := calendar.theme.Background
	background.Alpha = 0
	foreground := calendar.theme.Foreground
	switch {
	case choice.Active:
		background, foreground = calendar.theme.Primary, calendar.theme.PrimaryForeground
	case enabled && (calendar.canvas.Pressed() == choice.ID || calendar.canvas.Hovered() == choice.ID):
		background = calendar.theme.Muted
	case choice.Disabled:
		foreground = calendar.theme.MutedForeground
		foreground.Alpha *= 0.50
		background.Alpha *= 0.50
	}
	calendar.canvas.Rounded(bounds, calendar.radius(), background)
	calendar.canvas.LabelCenter(choice.Label, bounds, gfx.TextStyle{Size: fontSize, Weight: gfx.WeightRegular, Color: foreground})
	if choice.ID.IsZero() {
		return
	}
	calendar.canvas.HitWithOptions(choice.ID, bounds, choice.Label, gfx.HitOptions{
		Role: gfx.RoleGridCell, Disabled: choice.Disabled, Selected: choice.Active,
		SkipTab: choice.ID != calendar.tabStop,
	})
}

func (calendar Calendar) paintFocus(bounds gfx.Rect) {
	ring := calendar.theme.Ring
	ring.Alpha *= 0.50
	focus := calendar.theme.Metrics.FocusRing()
	calendar.canvas.Rounded(gfx.Rect{
		X: bounds.X - focus, Y: bounds.Y - focus,
		Width: bounds.Width + 2*focus, Height: bounds.Height + 2*focus,
	}, calendar.radius()+focus, ring)
}

func (calendar Calendar) radius() float32 {
	radius := calendar.theme.Metrics.RadiusControl
	if radius > calendar.cell/2 {
		return calendar.cell / 2
	}
	return max(radius, 0)
}

// calendarCell is the edge of one cell and the size of its label at a size: a
// day is as tall as a control of that size, so the sizes read like the rest of
// the page.
func calendarCell(metrics gfx.Metrics, size style.Size) (cell, fontSize float32) {
	cell, fontSize = metrics.ControlHeight, metrics.FontSizeM
	switch size {
	case style.SizeXSmall:
		cell, fontSize = metrics.ControlHeight-8, metrics.FontSizeS
	case style.SizeSmall:
		cell = metrics.ControlHeight - 4
	case style.SizeLarge:
		cell = metrics.ControlHeight + 4
	}
	return max(cell, 20), fontSize
}

// calendarPreviousIcon is Lucide's chevron-left, the previous-month arrow; the
// next-month one is the chevron-right the tree uses. Like every other mark they
// are paths, not the "‹" and "›" of a font.
var calendarPreviousIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{gfx.MoveTo(15, 18), gfx.LineTo(9, 12), gfx.LineTo(15, 6)}}

// CalendarCommandKind is the intent of a navigation key, in the vocabulary of
// react-day-picker's keyboard model.
type CalendarCommandKind uint8

const (
	CalendarCommandNone CalendarCommandKind = iota
	// CalendarCommandMoveDays moves focus by Amount days (-1 or 1).
	CalendarCommandMoveDays
	// CalendarCommandMoveWeeks moves focus by Amount weeks (-1 or 1).
	CalendarCommandMoveWeeks
	// CalendarCommandMoveMonths moves focus by Amount months (-1 or 1), PageUp
	// and PageDown.
	CalendarCommandMoveMonths
	// CalendarCommandMoveYears moves focus by Amount years (-1 or 1),
	// Shift+PageUp and Shift+PageDown.
	CalendarCommandMoveYears
	// CalendarCommandWeekStart and CalendarCommandWeekEnd move focus to the
	// first and last day of the focused week, Home and End.
	CalendarCommandWeekStart
	CalendarCommandWeekEnd
)

// CalendarCommand is a request for the date the caller owns. The component has
// no date model, so it never applies one: the caller moves its focused date,
// changes the visible month if that leaves it, and replaces CalendarOptions.
type CalendarCommand struct {
	Kind   CalendarCommandKind
	Amount int
}

// CalendarCommandForKey maps the keys of a focused day to the move they ask
// for: the arrows move by day and week, PageUp and PageDown by month (by year
// with Shift), Home and End to the edges of the week. Left and Right follow
// the reading direction only if the caller flips them for right-to-left text.
func CalendarCommandForKey(key gfx.Key, modifiers gfx.Modifiers) (CalendarCommand, bool) {
	switch key {
	case gfx.KeyLeft:
		return CalendarCommand{Kind: CalendarCommandMoveDays, Amount: -1}, true
	case gfx.KeyRight:
		return CalendarCommand{Kind: CalendarCommandMoveDays, Amount: 1}, true
	case gfx.KeyUp:
		return CalendarCommand{Kind: CalendarCommandMoveWeeks, Amount: -1}, true
	case gfx.KeyDown:
		return CalendarCommand{Kind: CalendarCommandMoveWeeks, Amount: 1}, true
	case gfx.KeyPageUp, gfx.KeyPageDown:
		amount := -1
		if key == gfx.KeyPageDown {
			amount = 1
		}
		if modifiers&gfx.ModifierShift != 0 {
			return CalendarCommand{Kind: CalendarCommandMoveYears, Amount: amount}, true
		}
		return CalendarCommand{Kind: CalendarCommandMoveMonths, Amount: amount}, true
	case gfx.KeyHome:
		return CalendarCommand{Kind: CalendarCommandWeekStart}, true
	case gfx.KeyEnd:
		return CalendarCommand{Kind: CalendarCommandWeekEnd}, true
	default:
		return CalendarCommand{}, false
	}
}

// CalendarFocusForKey moves the focused day through the visible months. Left
// and Right follow the days in reading order, from one month into the next
// when several are shown; Up and Down stay in the day's own month, a week at a
// time; Home and End go to the start and end of its week. Each month's days
// fill whole weeks, so the rows line up. A day at an edge stays where it is.
// Disabled and zero days are skipped, and with no day focused the first
// enabled one is focused. PageUp/PageDown and Shift+PageUp/PageDown change the
// month and stay the caller's job, so this reports false for them.
func CalendarFocusForKey(key gfx.Key, direction Direction, months []CalendarMonth, focused gfx.ID) (gfx.ID, bool) {
	switch key {
	case gfx.KeyLeft, gfx.KeyRight, gfx.KeyUp, gfx.KeyDown, gfx.KeyHome, gfx.KeyEnd:
	default:
		return focused, false
	}
	// monthOf returns the month holding cell index of all the days in a row,
	// and the index of the cell in that month.
	monthOf := func(index int) (int, int) {
		for month := range months {
			if index < len(months[month].Days) {
				return month, index
			}
			index -= len(months[month].Days)
		}
		return -1, index
	}
	enabled := func(month, index int) bool {
		if month < 0 || month >= len(months) || index < 0 || index >= len(months[month].Days) {
			return false
		}
		return !months[month].Days[index].Disabled && !months[month].Days[index].ID.IsZero()
	}
	count := 0
	for month := range months {
		count += len(months[month].Days)
	}
	index := -1
	for at := range count {
		month, inMonth := monthOf(at)
		if month >= 0 && months[month].Days[inMonth].ID == focused && enabled(month, inMonth) {
			index = at
			break
		}
	}
	if index < 0 {
		for at := range count {
			month, inMonth := monthOf(at)
			if enabled(month, inMonth) {
				return months[month].Days[inMonth].ID, true
			}
		}
		return focused, false
	}
	month, inMonth := monthOf(index)
	switch key {
	case gfx.KeyLeft, gfx.KeyRight:
		step := 1
		if (key == gfx.KeyLeft) != direction.IsRTL() {
			step = -1
		}
		for at := index + step; at >= 0 && at < count; at += step {
			month, inMonth := monthOf(at)
			if enabled(month, inMonth) {
				return months[month].Days[inMonth].ID, true
			}
		}
	case gfx.KeyUp, gfx.KeyDown:
		// Within the month: the week under or over the day.
		last := len(months[month].Days) - 1
		step := calendarColumnCount
		if key == gfx.KeyUp {
			step = -calendarColumnCount
		}
		for at := inMonth + step; at >= 0 && at <= last; at += step {
			if enabled(month, at) {
				return months[month].Days[at].ID, true
			}
		}
	case gfx.KeyHome, gfx.KeyEnd:
		start := inMonth - inMonth%calendarColumnCount
		end := min(start+calendarColumnCount-1, len(months[month].Days)-1)
		from, to, step := start, end, 1
		if key == gfx.KeyEnd {
			from, to, step = end, start, -1
		}
		for at := from; ; at += step {
			if enabled(month, at) {
				return months[month].Days[at].ID, true
			}
			if at == to {
				break
			}
		}
	}
	return focused, true
}

// CalendarChoiceFocusForKey moves the focused choice through the month view,
// three to a row, or the year view, five to a row. Left and Right move by one
// choice (reversed in RTL), Up and Down by a row, Home and End to the first
// and last choice of the row; a choice at an edge stays where it is. Disabled
// and zero choices are skipped, and with no choice focused the first enabled
// one is focused.
func CalendarChoiceFocusForKey(key gfx.Key, direction Direction, view CalendarView, choices []CalendarChoice, focused gfx.ID) (gfx.ID, bool) {
	columns := calendarMonthColumns
	switch view {
	case CalendarViewMonth:
	case CalendarViewYear:
		columns = calendarYearColumns
	default:
		return focused, false
	}
	switch key {
	case gfx.KeyLeft, gfx.KeyRight, gfx.KeyUp, gfx.KeyDown, gfx.KeyHome, gfx.KeyEnd:
	default:
		return focused, false
	}
	enabled := func(index int) bool {
		return index >= 0 && index < len(choices) && !choices[index].Disabled && !choices[index].ID.IsZero()
	}
	index := -1
	for at := range choices {
		if choices[at].ID == focused && enabled(at) {
			index = at
			break
		}
	}
	if index < 0 {
		for at := range choices {
			if enabled(at) {
				return choices[at].ID, true
			}
		}
		return focused, false
	}
	last := len(choices) - 1
	switch key {
	case gfx.KeyLeft, gfx.KeyRight:
		step := 1
		if (key == gfx.KeyLeft) != direction.IsRTL() {
			step = -1
		}
		for at := index + step; at >= 0 && at <= last; at += step {
			if enabled(at) {
				return choices[at].ID, true
			}
		}
	case gfx.KeyUp, gfx.KeyDown:
		step := columns
		if key == gfx.KeyUp {
			step = -columns
		}
		for at := index + step; at >= 0 && at <= last; at += step {
			if enabled(at) {
				return choices[at].ID, true
			}
		}
	case gfx.KeyHome, gfx.KeyEnd:
		start := index - index%columns
		end := min(start+columns-1, last)
		from, to, step := start, end, 1
		if key == gfx.KeyEnd {
			from, to, step = end, start, -1
		}
		for at := from; ; at += step {
			if enabled(at) {
				return choices[at].ID, true
			}
			if at == to {
				break
			}
		}
	}
	return focused, true
}
