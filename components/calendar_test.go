package components

import (
	"math"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

var calendarTestWeekdays = [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}

// calendarTestDays holds the first week and the start of a second one.
var calendarTestDays = [...]CalendarDay{
	{ID: gfx.Item(101), Label: "29", AccessibilityLabel: "September 29", Outside: true},
	{ID: gfx.Item(102), Label: "30", AccessibilityLabel: "September 30", Outside: true, Disabled: true},
	{ID: gfx.Item(103), Label: "1", AccessibilityLabel: "October 1", Today: true},
	{ID: gfx.Item(104), Label: "2", AccessibilityLabel: "October 2", Selected: true},
	{ID: gfx.Item(105), Label: "3", AccessibilityLabel: "October 3", RangeStart: true},
	{ID: gfx.Item(106), Label: "4", AccessibilityLabel: "October 4", RangeMiddle: true},
	{ID: gfx.Item(107), Label: "5", AccessibilityLabel: "October 5", RangeEnd: true},
	{ID: gfx.Item(108), Label: "6", AccessibilityLabel: "October 6", Value: "2026-10-06", Hint: "Available"},
}

func calendarTestOptions() CalendarOptions {
	return CalendarOptions{
		MonthTitle: "October 2026", Weekdays: calendarTestWeekdays,
		Months:        []CalendarMonth{{Title: "October 2026", Days: calendarTestDays[:]}},
		PreviousID:    gfx.Item(91),
		NextID:        gfx.Item(92),
		PreviousLabel: "Previous month", NextLabel: "Next month",
		PreviousDisabled: true,
	}
}

// calendarWeeks is count days, two whole weeks when count is 14, whose
// identities start at first.
func calendarWeeks(count, first int) []CalendarDay {
	days := make([]CalendarDay, count)
	for index := range days {
		days[index] = CalendarDay{ID: gfx.Item(first + index), Label: "day"}
	}
	return days
}

func calendarTestChoices(count, first int) []CalendarChoice {
	choices := make([]CalendarChoice, count)
	for index := range choices {
		choices[index] = CalendarChoice{ID: gfx.Item(first + index), Label: "choice", Active: index == 4}
	}
	return choices
}

// calendarHit returns the control painted with the identity, or by its label.
// cellX is the left edge of column of the grid a calendar shows, and gridEnd
// is where that grid ends.
func (calendar Calendar) cellX(column int) float32 {
	if calendar.view != CalendarViewDay {
		return calendar.ChoiceBounds(column).X
	}
	return calendar.DayBounds(0, column).X
}

func (calendar Calendar) gridEnd() float32 {
	if calendar.view != CalendarViewDay {
		last := calendar.ChoiceBounds(calendar.columns - 1)
		return last.X + last.Width
	}
	last := calendar.DayBounds(0, calendarColumnCount-1)
	return last.X + last.Width
}

func calendarHit(hits []gfx.Hit, id gfx.ID, label string) (gfx.Hit, bool) {
	for _, hit := range hits {
		if hit.Container || hit.Block || hit.ID.IsZero() {
			continue
		}
		if hit.ID == id || (label != "" && hit.Label == label) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

// calendarSurface reports whether a rectangle of color fills exactly bounds.
func calendarSurface(canvas *gfx.Canvas, bounds gfx.Rect, color gfx.Color) bool {
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Bounds == bounds {
			return rectangle.Color == color
		}
	}
	return false
}

func calendarText(canvas *gfx.Canvas, value string) (gfx.Text, bool) {
	for _, text := range canvas.Texts() {
		if text.Value == value {
			return text, true
		}
	}
	return gfx.Text{}, false
}

// calendarDayTabStops are the days of the grid that Tab reaches.
func calendarDayTabStops(canvas *gfx.Canvas) []gfx.ID {
	var stops []gfx.ID
	for _, hit := range nonBlockHits(canvas.Hits()) {
		if hit.Role == gfx.RoleGridCell && hit.Focusable && !hit.SkipTab {
			stops = append(stops, hit.ID)
		}
	}
	return stops
}

// The calendar paints the caller's snapshot as a seven-column grid: every day
// is a grid cell under the caller's identity and state, a week runs left to
// right, the next week starts under the first, and a missing height is derived
// for exactly that grid.
func TestCalendarPaintsCallerSnapshotAsASevenColumnGrid(t *testing.T) {
	theme := gfx.LightTheme()
	var canvas gfx.Canvas
	calendar := BeginCalendar(&canvas, theme, gfx.Rect{X: 10, Y: 20, Width: 240}, calendarTestOptions())
	calendar.Paint()

	bounds := calendar.Bounds()
	if bounds.X != 10 || bounds.Y != 20 || bounds.Width != 240 || bounds.Height <= 0 {
		t.Fatalf("calendar bounds = %+v, want the caller's rect with a derived height", bounds)
	}
	hits := canvas.Hits()
	for index, day := range calendarTestDays {
		hit, ok := calendarHit(hits, day.ID, "")
		if !ok || hit.Role != gfx.RoleGridCell || hit.Bounds != calendar.DayBounds(0, index) {
			t.Fatalf("day %d = %+v (found %v), want a grid cell at its bounds %+v", index, hit, ok, calendar.DayBounds(0, index))
		}
		if hit.Disabled != day.Disabled || hit.Selected != (day.Selected || day.RangeStart || day.RangeMiddle || day.RangeEnd) {
			t.Fatalf("day %d state = disabled %v selected %v, want the caller's", index, hit.Disabled, hit.Selected)
		}
		if hit.Focusable == day.Disabled {
			t.Fatalf("day %d focusable = %v with disabled %v", index, hit.Focusable, day.Disabled)
		}
	}
	if hit, _ := calendarHit(hits, gfx.ID{}, "October 6"); hit.Value != "2026-10-06" || hit.Hint != "Available" || hit.Label != "October 6" {
		t.Fatalf("day value semantics = %+v", hit)
	}
	if hit, ok := calendarHit(hits, gfx.Item(91), ""); !ok || hit.Role != gfx.RoleButton || !hit.Disabled || hit.Focusable {
		t.Fatalf("previous = %+v (found %v), want an inert button", hit, ok)
	}
	if hit, ok := calendarHit(hits, gfx.Item(92), ""); !ok || hit.Role != gfx.RoleButton || hit.Disabled || !hit.Focusable {
		t.Fatalf("next = %+v (found %v), want an enabled button", hit, ok)
	}

	first, seventh, eighth := calendar.DayBounds(0, 0), calendar.DayBounds(0, 6), calendar.DayBounds(0, 7)
	if first.Width <= 0 || first.Width != first.Height {
		t.Fatalf("day cell = %+v, want a square with an edge", first)
	}
	if seventh.Y != first.Y || seventh.X <= first.X || eighth.X != first.X || eighth.Y <= first.Y {
		t.Fatalf("cells first %+v seventh %+v eighth %+v are not a row and the row below", first, seventh, eighth)
	}
	for index := range calendarTestDays {
		cell := calendar.DayBounds(0, index)
		if cell.X < bounds.X || cell.Y < bounds.Y || cell.X+cell.Width > bounds.X+bounds.Width || cell.Y+cell.Height > bounds.Y+bounds.Height {
			t.Fatalf("cell %d at %+v leaves the calendar %+v", index, cell, bounds)
		}
	}
	for _, label := range append(calendarTestWeekdays[:], "October 2026") {
		if _, ok := calendarText(&canvas, label); !ok {
			t.Fatalf("%q was not painted", label)
		}
	}
	// A grid has one Tab stop; the arrows walk its days. The selected day is
	// the stop while nothing is focused.
	if stops := calendarDayTabStops(&canvas); len(stops) != 1 || stops[0] != gfx.Item(104) {
		t.Fatalf("tab stops = %v, want the selected day alone", stops)
	}
}

// A day shows one state at a time: the caller's selection and the ends of a
// range on the primary surface, the middle of a range as a band under the
// text, today and the pointer on the muted surface, and outside and disabled
// days recessed.
func TestCalendarPaintsSingleRangeTodayOutsideAndDisabledStates(t *testing.T) {
	theme := gfx.LightTheme()
	var canvas gfx.Canvas
	calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 240}, calendarTestOptions())
	calendar.Paint()

	day := func(index int) (gfx.Rect, gfx.Text) {
		text, ok := calendarText(&canvas, calendarTestDays[index].Label)
		if !ok {
			t.Fatalf("day %d was not painted", index)
		}
		return calendar.DayBounds(0, index), text
	}
	recessed := theme.MutedForeground
	recessed.Alpha *= 0.50

	_, outsideText := day(0)
	if outsideText.Style.Color != theme.MutedForeground {
		t.Fatalf("outside text = %+v, want the muted foreground", outsideText.Style.Color)
	}
	_, disabledText := day(1)
	if disabledText.Style.Color != recessed {
		t.Fatalf("disabled text = %+v, want %+v", disabledText.Style.Color, recessed)
	}
	today, todayText := day(2)
	if todayText.Style.Color != theme.Foreground || !calendarSurface(&canvas, today, theme.Muted) {
		t.Fatalf("today = text %+v, want the foreground on the muted surface", todayText.Style.Color)
	}
	selected, selectedText := day(3)
	if selectedText.Style.Color != theme.PrimaryForeground || !calendarSurface(&canvas, selected, theme.Primary) {
		t.Fatalf("selected = text %+v, want the primary surface", selectedText.Style.Color)
	}
	start, startText := day(4)
	end, endText := day(6)
	half := func(cell gfx.Rect, fromLeft bool) gfx.Rect {
		if fromLeft {
			return gfx.Rect{X: cell.X, Y: cell.Y, Width: cell.Width / 2, Height: cell.Height}
		}
		return gfx.Rect{X: cell.X + cell.Width/2, Y: cell.Y, Width: cell.Width / 2, Height: cell.Height}
	}
	if startText.Style.Color != theme.PrimaryForeground || !calendarSurface(&canvas, start, theme.Primary) || !calendarSurface(&canvas, half(start, false), theme.Muted) {
		t.Fatalf("range start = text %+v, want the primary surface reaching into the range", startText.Style.Color)
	}
	if endText.Style.Color != theme.PrimaryForeground || !calendarSurface(&canvas, end, theme.Primary) || !calendarSurface(&canvas, half(end, true), theme.Muted) {
		t.Fatalf("range end = text %+v, want the primary surface reached by the range", endText.Style.Color)
	}
	middle, middleText := day(5)
	if middleText.Style.Color != theme.Foreground || !calendarSurface(&canvas, middle, theme.Muted) {
		t.Fatalf("range middle = text %+v, want the foreground on a band", middleText.Style.Color)
	}
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Bounds == middle && rectangle.Radius != 0 {
			t.Fatalf("range middle is rounded %+v, want a band that joins its ends", rectangle)
		}
	}
}

func TestCalendarFocusedDayUsesRingAndPreservesTypedSemantics(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	canvas.SetInteraction(gfx.ID{}, gfx.ID{}, gfx.Item(106), true)
	calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 240}, calendarTestOptions())
	calendar.Paint()

	focusedBounds := calendar.DayBounds(0, 5)
	wantRingBounds := expand(focusedBounds, theme.Metrics.FocusRing())
	foundRing := false
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Bounds == wantRingBounds {
			wantColor := theme.Ring
			wantColor.Alpha *= 0.50
			if rectangle.Color != wantColor {
				t.Fatalf("focus ring color = %+v, want %+v", rectangle.Color, wantColor)
			}
			foundRing = true
			break
		}
	}
	if !foundRing {
		t.Fatalf("focused day ring with bounds %+v not found", wantRingBounds)
	}
	focusedHit, ok := calendarHit(canvas.Hits(), gfx.Item(106), "")
	if !ok || focusedHit.Role != gfx.RoleGridCell || !focusedHit.Selected || !focusedHit.Focusable {
		t.Fatalf("focused range day semantics = %+v (found %v)", focusedHit, ok)
	}
	if stops := calendarDayTabStops(&canvas); len(stops) != 1 || stops[0] != gfx.Item(106) {
		t.Fatalf("tab stops = %v, want the focused day alone", stops)
	}
}

// A calendar sits on whatever surface holds it. Painting the page background
// itself would make a darker rectangle inside a popover or card in dark mode.
func TestCalendarPaintsNoSurfaceOfItsOwn(t *testing.T) {
	for _, theme := range []gfx.Theme{gfx.LightTheme(), gfx.DarkTheme()} {
		var canvas gfx.Canvas
		calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 240}, calendarTestOptions())
		calendar.Paint()
		for _, rectangle := range canvas.Rectangles() {
			if rectangle.Bounds == calendar.Bounds() && rectangle.Color.Alpha != 0 {
				t.Fatalf("calendar filled its own bounds with %+v", rectangle.Color)
			}
		}
	}
}

// Several months share one navigation: every month keeps its own grid and
// caption, the grids sit side by side without overlap inside the calendar, and
// the whole calendar has the one Tab stop a roving grid has.
func TestCalendarShowsMonthsSideBySideUnderOneNavigation(t *testing.T) {
	theme := gfx.LightTheme()
	options := calendarTestOptions()
	options.PreviousDisabled = false
	options.Months = []CalendarMonth{
		{Title: "October", Year: "2026", Days: calendarWeeks(14, 201)},
		{Title: "November", Year: "2026", Days: calendarWeeks(14, 301)},
	}
	var canvas gfx.Canvas
	calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 520}, options)
	calendar.Paint()

	hits := canvas.Hits()
	for month, snapshot := range options.Months {
		for index, day := range snapshot.Days {
			if hit, ok := calendarHit(hits, day.ID, ""); !ok || hit.Bounds != calendar.DayBounds(month, index) {
				t.Fatalf("month %d day %d = %+v (found %v), want a cell at %+v", month, index, hit, ok, calendar.DayBounds(month, index))
			}
		}
		if _, ok := calendarText(&canvas, snapshot.Title); !ok {
			t.Fatalf("month %d caption %q was not painted", month, snapshot.Title)
		}
		// A month with a year draws the pair on one line, within its own
		// grid's width.
		if snapshot.Year == "" {
			continue
		}
		title, okTitle := calendarText(&canvas, snapshot.Title)
		// Both months may name the same year: the one right of this month's
		// name is its own.
		year, ok := gfx.Text{}, false
		for _, text := range canvas.Texts() {
			if text.Value == snapshot.Year && okTitle && text.Bounds.X >= title.Bounds.X+title.Bounds.Width && (!ok || text.Bounds.X < year.Bounds.X) {
				year, ok = text, true
			}
		}
		if !ok || !okTitle {
			t.Fatalf("month %d caption %q and year %q were not both painted", month, snapshot.Title, snapshot.Year)
		}
		if year.Bounds.Y != title.Bounds.Y || year.Bounds.X < title.Bounds.X+title.Bounds.Width {
			t.Fatalf("month %d: the year at %+v is not after the name at %+v on its line", month, year.Bounds, title.Bounds)
		}
		grid := calendar.DayBounds(month, 0)
		if year.Bounds.X+year.Bounds.Width > grid.X+float32(calendarColumnCount)*grid.Width+0.01 {
			t.Fatalf("month %d: the caption ends at %v, past its grid's %v", month, year.Bounds.X+year.Bounds.Width, grid.X+float32(calendarColumnCount)*grid.Width)
		}
	}
	for _, id := range []gfx.ID{options.PreviousID, options.NextID} {
		painted := 0
		for _, hit := range hits {
			if hit.ID == id && !hit.Container {
				painted++
			}
		}
		if painted != 1 {
			t.Fatalf("navigation %v painted %d times, want once for both months", id, painted)
		}
	}
	lastOfFirst, firstOfSecond := calendar.DayBounds(0, 13), calendar.DayBounds(1, 0)
	if firstOfSecond.X < lastOfFirst.X+lastOfFirst.Width || calendar.DayBounds(1, 0).Y != calendar.DayBounds(0, 0).Y {
		t.Fatalf("second month starts at %+v, want it beside the first month, whose first row starts at %+v", firstOfSecond, calendar.DayBounds(0, 0))
	}
	bounds := calendar.Bounds()
	for month := range options.Months {
		for index := range options.Months[month].Days {
			cell := calendar.DayBounds(month, index)
			if cell.X < bounds.X || cell.X+cell.Width > bounds.X+bounds.Width {
				t.Fatalf("cell %+v leaves the calendar %+v", cell, bounds)
			}
		}
	}
	if stops := calendarDayTabStops(&canvas); len(stops) != 1 {
		t.Fatalf("tab stops = %v, want one for both months", stops)
	}
}

// The caption is a month toggle and a year toggle when the caller gives them
// identities: each is an expandable button, and the one whose view is on show
// has the active surface. Without an identity a caption is plain text.
func TestCalendarCaptionTogglesOpenTheMonthAndYearViews(t *testing.T) {
	theme := gfx.LightTheme()
	options := calendarTestOptions()
	options.MonthTitle, options.YearTitle = "October", "2026"
	options.MonthID, options.YearID = gfx.Item(81), gfx.Item(82)
	for _, test := range []struct {
		name   string
		view   CalendarView
		active string
	}{
		{"day", CalendarViewDay, ""},
		{"month", CalendarViewMonth, "October"},
		{"year", CalendarViewYear, "2026"},
	} {
		options.View = test.view
		var canvas gfx.Canvas
		BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options).Paint()
		for _, title := range []string{"October", "2026"} {
			hit, ok := calendarHit(canvas.Hits(), gfx.ID{}, title)
			if !ok || hit.Role != gfx.RoleButton || !hit.Focusable || !hit.Expandable {
				t.Fatalf("%s view: toggle %q = %+v (found %v), want an expandable button", test.name, title, hit, ok)
			}
			if active := title == test.active; hit.Expanded != active || calendarSurface(&canvas, hit.Bounds, theme.Primary) != active {
				t.Fatalf("%s view: toggle %q expanded %v, want the active surface %v", test.name, title, hit.Expanded, active)
			}
		}
		month, _ := calendarHit(canvas.Hits(), gfx.ID{}, "October")
		year, _ := calendarHit(canvas.Hits(), gfx.ID{}, "2026")
		previous, _ := calendarHit(canvas.Hits(), options.PreviousID, "")
		next, _ := calendarHit(canvas.Hits(), options.NextID, "")
		if !(previous.Bounds.X+previous.Bounds.Width <= month.Bounds.X && month.Bounds.X+month.Bounds.Width < year.Bounds.X && year.Bounds.X+year.Bounds.Width <= next.Bounds.X) {
			t.Fatalf("%s view: caption toggles %+v %+v do not sit between the navigation %+v %+v", test.name, month.Bounds, year.Bounds, previous.Bounds, next.Bounds)
		}
	}

	// A caption without identities is text: nothing in it takes the pointer.
	options.View = CalendarViewDay
	options.MonthTitle, options.YearTitle = "October 2026", ""
	options.MonthID, options.YearID = gfx.ID{}, gfx.ID{}
	var canvas gfx.Canvas
	BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options).Paint()
	for _, hit := range canvas.Hits() {
		if !hit.Container && hit.Label == "October 2026" {
			t.Fatalf("a caption without identities is a control: %+v", hit)
		}
	}
	if _, ok := calendarText(&canvas, "October 2026"); !ok {
		t.Fatal("the caption text was not painted")
	}
	// An empty MonthTitle takes the name of the month it captions.
	options.MonthTitle = ""
	canvas.Reset()
	BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options).Paint()
	if _, ok := calendarText(&canvas, "October 2026"); !ok {
		t.Fatal("the month's own title was not used as the caption")
	}
}

// The navigation hugs the two ends of what the calendar shows, and the caption
// is centered in the space between the buttons: no hole on one side and none
// on the other, in either view.
func TestCalendarCentersTheCaptionBetweenTheNavigation(t *testing.T) {
	theme := gfx.LightTheme()
	day := calendarTestOptions()
	day.MonthTitle, day.YearTitle = "October", "2026"
	day.MonthID, day.YearID = gfx.Item(81), gfx.Item(82)
	month := calendarTestOptions()
	month.View, month.MonthTitle, month.YearTitle = CalendarViewMonth, "October", "2026"
	month.MonthID, month.YearID = gfx.Item(81), gfx.Item(82)
	month.Choices, month.ChoicesLabel = calendarTestChoices(12, 401), "Months"
	year := calendarTestOptions()
	year.View, year.MonthTitle, year.YearTitle = CalendarViewYear, "October", "2026"
	year.MonthID, year.YearID = gfx.Item(81), gfx.Item(82)
	year.Choices, year.ChoicesLabel = calendarTestChoices(20, 401), "Years"
	for _, test := range []struct {
		name    string
		options CalendarOptions
		width   float32
	}{
		{"day", day, 288},
		{"day-wide", day, 520},
		{"month", month, 288},
		{"month-wide", month, 640},
		{"year", year, 288},
		{"year-wide", year, 640},
	} {
		var canvas gfx.Canvas
		calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: test.width}, test.options)
		calendar.Paint()
		previous, ok := calendarHit(canvas.Hits(), test.options.PreviousID, "")
		if !ok {
			t.Fatalf("%s: no previous button", test.name)
		}
		next, ok := calendarHit(canvas.Hits(), test.options.NextID, "")
		if !ok {
			t.Fatalf("%s: no next button", test.name)
		}
		// The buttons sit at the ends of what the calendar shows: the first
		// cell on the left, the last cell's right edge on the right.
		if previous.Bounds.X != calendar.cellX(0) {
			t.Fatalf("%s: previous at %v, want the first cell at %v", test.name, previous.Bounds, calendar.cellX(0))
		}
		if end := calendar.gridEnd(); math.Abs(float64(next.Bounds.X+next.Bounds.Width-end)) > 0.5 {
			t.Fatalf("%s: next ends at %v, want the grid's end %v", test.name, next.Bounds.X+next.Bounds.Width, end)
		}
		// The caption is centered between them.
		block := gfx.Rect{}
		for _, title := range []string{"October", "2026"} {
			hit, ok := calendarHit(canvas.Hits(), gfx.ID{}, title)
			if !ok {
				t.Fatalf("%s: no caption part %q", test.name, title)
			}
			if block.Width == 0 {
				block = hit.Bounds
			} else {
				block.Width = hit.Bounds.X + hit.Bounds.Width - block.X
			}
		}
		left := block.X - (previous.Bounds.X + previous.Bounds.Width)
		right := next.Bounds.X - (block.X + block.Width)
		if left-right > 1 || right-left > 1 {
			t.Fatalf("%s: the caption from %v to %v leaves %v before it and %v after it, want it centered", test.name, block.X, block.X+block.Width, left, right)
		}
	}
}

// The month view lays its choices out three to a row and the year view five
// to a row: a centered grid of compact cells, each as wide as its label needs
// and no wider, that shrinks to share out a calendar too narrow for it. Each
// choice is a grid cell that carries its active state, and a disabled one
// takes no focus.
func TestCalendarMonthAndYearViewsLayOutTheirChoices(t *testing.T) {
	theme := gfx.LightTheme()
	for _, test := range []struct {
		name    string
		view    CalendarView
		choices int
		columns int
	}{
		{"month", CalendarViewMonth, 12, calendarMonthColumns},
		{"year", CalendarViewYear, 20, calendarYearColumns},
	} {
		options := calendarTestOptions()
		options.View, options.Choices, options.ChoicesLabel = test.view, calendarTestChoices(test.choices, 401), "Choices"
		options.Choices[1].Disabled = true
		var canvas gfx.Canvas
		calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options)
		calendar.Paint()

		var grid gfx.Hit
		for _, hit := range canvas.Hits() {
			if hit.Container && hit.Role == gfx.RoleGrid && hit.Label == "Choices" {
				grid = hit
			}
		}
		if grid.Label == "" {
			t.Fatalf("%s view: no grid named by ChoicesLabel", test.name)
		}
		for index, choice := range options.Choices {
			hit, ok := calendarHit(canvas.Hits(), choice.ID, "")
			if !ok || hit.Role != gfx.RoleGridCell || hit.Selected != choice.Active || hit.Disabled != choice.Disabled {
				t.Fatalf("%s view: choice %d = %+v (found %v), want its state on a grid cell", test.name, index, hit, ok)
			}
			if hit.Focusable == choice.Disabled {
				t.Fatalf("%s view: choice %d focusable = %v with disabled %v", test.name, index, hit.Focusable, choice.Disabled)
			}
			if active := choice.Active; calendarSurface(&canvas, hit.Bounds, theme.Primary) != active {
				t.Fatalf("%s view: choice %d shows the active surface %v, want %v", test.name, index, !active, active)
			}
			cell := calendar.ChoiceBounds(index)
			if cell.X < grid.Bounds.X || cell.X+cell.Width > grid.Bounds.X+grid.Bounds.Width || cell.Y+cell.Height > grid.Bounds.Y+grid.Bounds.Height {
				t.Fatalf("%s view: choice %d at %+v leaves its grid %+v", test.name, index, cell, grid.Bounds)
			}
		}
		row := calendar.ChoiceBounds(test.columns - 1)
		first := calendar.ChoiceBounds(0)
		below := calendar.ChoiceBounds(test.columns)
		if row.Y != first.Y || row.X <= first.X || below.X != first.X || below.Y <= first.Y {
			t.Fatalf("%s view: first %+v, last of its row %+v and the next row %+v are not a %d-column grid", test.name, first, row, below, test.columns)
		}
		// Every choice shows its label, at the size of its view.
		for _, choice := range options.Choices {
			label, painted := calendarText(&canvas, choice.Label)
			if !painted || label.Style.Size <= 0 {
				t.Fatalf("%s view: the label %q is %v (painted %v), want it drawn", test.name, choice.Label, label.Style, painted)
			}
		}
		// Narrow, the grid shares the calendar's width out; with room, the
		// cells stay compact and the whole grid sits centered.
		leftmost, rightmost := calendar.ChoiceBounds(0), calendar.ChoiceBounds(test.columns-1)
		if span := rightmost.X + rightmost.Width - leftmost.X; span > calendar.monthWidth+0.01 {
			t.Fatalf("%s view: the row spans %v, wider than the calendar's %v", test.name, span, calendar.monthWidth)
		}
		if before, after := leftmost.X-calendar.contentX, calendar.contentX+calendar.monthWidth-(rightmost.X+rightmost.Width); before-after > 0.01 || after-before > 0.01 {
			t.Fatalf("%s view: the grid from %v to %v is not centered in %v to %v", test.name, leftmost.X, rightmost.X+rightmost.Width, calendar.contentX, calendar.contentX+calendar.monthWidth)
		}
		var roomy gfx.Canvas
		wide := BeginCalendar(&roomy, theme, gfx.Rect{Width: 640}, options)
		if cell := wide.ChoiceBounds(test.columns - 1); cell.Width > wide.cell*9/4+2*theme.Metrics.PadControlX {
			t.Fatalf("%s view: with room a cell is %v wide, want no more than its label needs", test.name, cell.Width)
		}
		if leftmost, rightmost := wide.ChoiceBounds(0), wide.ChoiceBounds(test.columns-1); rightmost.X+rightmost.Width-leftmost.X >= wide.monthWidth-1 {
			t.Fatalf("%s view: with room the grid is %v wide, the whole calendar", test.name, rightmost.X+rightmost.Width-leftmost.X)
		}
	}
}

// A size scales the cells and keeps the grid inside the width it is given; a
// calendar narrower than its columns shrinks its cells to fit instead.
func TestCalendarSizesScaleTheCellsAndKeepTheGridInsideItsWidth(t *testing.T) {
	theme := gfx.LightTheme()
	previous := float32(0)
	for _, test := range []struct {
		name     string
		size     style.Size
		fontSize float32
	}{
		{"xsmall", style.SizeXSmall, theme.Metrics.FontSizeS},
		{"small", style.SizeSmall, theme.Metrics.FontSizeM},
		{"medium", style.SizeMedium, theme.Metrics.FontSizeM},
		{"large", style.SizeLarge, theme.Metrics.FontSizeM},
	} {
		options := calendarTestOptions()
		options.Size = test.size
		var canvas gfx.Canvas
		calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options)
		calendar.Paint()
		cell := calendar.DayBounds(0, 0)
		if cell.Width <= previous {
			t.Fatalf("%s cell %v, want it larger than the size before (%v)", test.name, cell.Width, previous)
		}
		previous = cell.Width
		if last := calendar.DayBounds(0, 6); last.X+last.Width > calendar.Bounds().X+calendar.Bounds().Width {
			t.Fatalf("%s: the week ends at %v, outside the calendar %+v", test.name, last.X+last.Width, calendar.Bounds())
		}
		if text, ok := calendarText(&canvas, "1"); !ok || text.Style.Size != test.fontSize {
			t.Fatalf("%s: day label = %+v (found %v), want font size %v", test.name, text.Style, ok, test.fontSize)
		}
	}
	var canvas gfx.Canvas
	narrow := BeginCalendar(&canvas, theme, gfx.Rect{Width: 150}, calendarTestOptions())
	narrow.Paint()
	bounds := narrow.Bounds()
	if cell, last := narrow.DayBounds(0, 0), narrow.DayBounds(0, 6); cell.Width <= 0 || last.X+last.Width > bounds.X+bounds.Width {
		t.Fatalf("a narrow calendar: first %+v last %+v leave %+v", cell, last, bounds)
	}
}

// A calendar narrower than its columns shares its width out among the cells:
// they tile their row exactly, with no sliver between and no overlap of
// neighbours, in either reading direction. A missing width is the natural one.
func TestCalendarTilesItsWidthExactlyAndDefaultsToItsNaturalWidth(t *testing.T) {
	theme := gfx.LightTheme()
	cell, _ := calendarCell(theme.Metrics, style.SizeMedium)
	for _, direction := range []Direction{LTR, RTL} {
		for _, width := range []float32{150, 199, 251, 320} {
			options := calendarTestOptions()
			options.Direction = direction
			calendar := BeginCalendar(nil, theme, gfx.Rect{Width: width}, options)
			// Cells that shrink to fit keep their row pitch: a week apart, not
			// a full-size week.
			first, below := calendar.DayBounds(0, 0), calendar.DayBounds(0, calendarColumnCount)
			if gap := below.Y - first.Y - first.Height; gap > calendarWeekGap+0.01 || gap < calendarWeekGap-0.01 {
				t.Fatalf("width %v: rows are %v apart with %v cells, want the week gap %v between them", width, below.Y-first.Y, first.Height, calendarWeekGap)
			}
			for column := range calendarColumnCount - 1 {
				cell, next := calendar.DayBounds(0, column), calendar.DayBounds(0, column+1)
				var left, right gfx.Rect
				if left, right = cell, next; direction.IsRTL() {
					left, right = next, cell
				}
				if left.X+left.Width != right.X {
					t.Fatalf("width %v %v: column %d ends at %v and the next starts at %v", width, direction, column, left.X+left.Width, right.X)
				}
			}
			month := calendarTestOptions()
			month.View, month.Choices, month.Direction = CalendarViewMonth, calendarTestChoices(12, 1), direction
			choices := BeginCalendar(nil, theme, gfx.Rect{Width: width}, month)
			for index := range 11 {
				if (index+1)%calendarMonthColumns == 0 {
					continue // the next choice starts the row below
				}
				choice, next := choices.ChoiceBounds(index), choices.ChoiceBounds(index+1)
				var left, right gfx.Rect
				if left, right = choice, next; direction.IsRTL() {
					left, right = next, choice
				}
				if left.X+left.Width > right.X {
					t.Fatalf("width %v %v: choice %d at %+v overlaps the next at %+v", width, direction, index, choice, next)
				}
			}
		}
	}
	options := calendarTestOptions()
	if width := BeginCalendar(nil, theme, gfx.Rect{}, options).Bounds().Width; width != 2*calendarPadding+calendarColumnCount*cell {
		t.Fatalf("a day view without a width is %v wide, want its %v cells and padding", width, calendarColumnCount)
	}
	year := calendarTestOptions()
	year.View, year.Choices = CalendarViewYear, calendarTestChoices(20, 1)
	if width := BeginCalendar(nil, theme, gfx.Rect{}, year).Bounds().Width; width != 2*calendarPadding+calendarYearColumns*(cell*9/4)+(calendarYearColumns-1)*calendarChoiceGap {
		t.Fatalf("a year view without a width is %v wide, want its cells, their gaps and padding", width)
	}
}

// The choices of the month and year views are a grid too: the keys move the
// focused choice by a column or a row and keep it inside the grid.
func TestCalendarChoiceFocusForKeyMovesThroughTheGrid(t *testing.T) {
	choices := calendarTestChoices(12, 1)
	choices[4].Disabled = true
	focus := func(key gfx.Key, direction Direction, focused gfx.ID) (gfx.ID, bool) {
		return CalendarChoiceFocusForKey(key, direction, CalendarViewMonth, choices, focused)
	}
	if id, ok := focus(gfx.KeyRight, LTR, gfx.Item(1)); !ok || id != gfx.Item(2) {
		t.Fatalf("Right = (%v, %v), want the next month", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, gfx.Item(3)); !ok || id != gfx.Item(6) {
		t.Fatalf("Down = (%v, %v), want the month under it", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, gfx.Item(12)); !ok || id != gfx.Item(12) {
		t.Fatalf("Down off the last row = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyRight, LTR, gfx.Item(12)); !ok || id != gfx.Item(12) {
		t.Fatalf("Right at the end = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, gfx.Item(2)); !ok || id != gfx.Item(8) {
		t.Fatalf("Down over a disabled month = (%v, %v), want the next enabled one", id, ok)
	}
	if id, ok := focus(gfx.KeyEnd, LTR, gfx.Item(1)); !ok || id != gfx.Item(3) {
		t.Fatalf("End = (%v, %v), want the end of the row", id, ok)
	}
	if id, ok := focus(gfx.KeyRight, RTL, gfx.Item(2)); !ok || id != gfx.Item(1) {
		t.Fatalf("Right in RTL = (%v, %v), want the month before it", id, ok)
	}
	if id, ok := focus(gfx.KeyLeft, LTR, gfx.ID{}); !ok || id != gfx.Item(1) {
		t.Fatalf("Left with nothing focused = (%v, %v), want the first month", id, ok)
	}
	if _, ok := CalendarChoiceFocusForKey(gfx.KeyRight, LTR, CalendarViewDay, choices, gfx.Item(1)); ok {
		t.Fatal("the day view has no choices to move through")
	}
	years := calendarTestChoices(20, 1)
	if id, ok := CalendarChoiceFocusForKey(gfx.KeyDown, LTR, CalendarViewYear, years, gfx.Item(2)); !ok || id != gfx.Item(7) {
		t.Fatalf("Down in the year view = (%v, %v), want the year a row below", id, ok)
	}
}

// In right-to-left text the calendar starts at the right edge: the first
// weekday and the previous button are on the right, and the navigation
// arrows point the way the months run.
func TestCalendarStartsAtTheRightEdgeInRTL(t *testing.T) {
	theme := gfx.LightTheme()
	options := calendarTestOptions()
	options.Direction = RTL
	var canvas gfx.Canvas
	calendar := BeginCalendar(&canvas, theme, gfx.Rect{Width: 280}, options)
	calendar.Paint()
	bounds := calendar.Bounds()
	first, last := calendar.DayBounds(0, 0), calendar.DayBounds(0, 6)
	if first.X <= last.X || first.X+first.Width > bounds.X+bounds.Width+0.01 {
		t.Fatalf("first day at %+v is not at the right of the last %+v", first, last)
	}
	previous, ok := calendarHit(canvas.Hits(), options.PreviousID, "")
	if !ok || previous.Bounds.X <= bounds.X+bounds.Width/2 {
		t.Fatalf("previous button at %+v (found %v), want it on the right", previous.Bounds, ok)
	}
	next, _ := calendarHit(canvas.Hits(), options.NextID, "")
	if next.Bounds.X >= bounds.X+bounds.Width/2 {
		t.Fatalf("next button at %+v, want it on the left", next.Bounds)
	}
	// The parts of a range are mirrored with the grid: in LTR its start
	// reaches to the right, in RTL to the left.
	startBand := func(canvas *gfx.Canvas, direction Direction) (start gfx.Rect, left, right bool) {
		calendar := BeginCalendar(canvas, theme, gfx.Rect{Width: 280}, calendarTestOptions())
		calendar.options.Direction = direction
		calendar.Paint()
		start = calendar.DayBounds(0, 4)
		for _, rectangle := range canvas.Rectangles() {
			band := rectangle.Bounds
			if band.Y != start.Y || band.Height != start.Height || band.Width != start.Width/2 || rectangle.Color != theme.Muted {
				continue
			}
			left = left || band.X == start.X
			right = right || band.X == start.X+start.Width/2
		}
		return start, left, right
	}
	var ltrCanvas, rtlCanvas gfx.Canvas
	_, ltrLeft, ltrRight := startBand(&ltrCanvas, LTR)
	rtlStart, rtlLeft, rtlRight := startBand(&rtlCanvas, RTL)
	if ltrLeft || !ltrRight || !rtlLeft || rtlRight {
		t.Fatalf("range start band LTR left %v right %v, RTL left %v right %v; want it to mirror", ltrLeft, ltrRight, rtlLeft, rtlRight)
	}
	if rtlStart.X >= bounds.X+bounds.Width/2 {
		t.Fatalf("the range start at %+v is not on the right half", rtlStart)
	}
}

func TestCalendarCommandForKeyMapsNavigationIntents(t *testing.T) {
	for _, test := range []struct {
		key       gfx.Key
		modifiers gfx.Modifiers
		want      CalendarCommand
		handled   bool
	}{
		{gfx.KeyLeft, 0, CalendarCommand{Kind: CalendarCommandMoveDays, Amount: -1}, true},
		{gfx.KeyRight, 0, CalendarCommand{Kind: CalendarCommandMoveDays, Amount: 1}, true},
		{gfx.KeyUp, 0, CalendarCommand{Kind: CalendarCommandMoveWeeks, Amount: -1}, true},
		{gfx.KeyDown, 0, CalendarCommand{Kind: CalendarCommandMoveWeeks, Amount: 1}, true},
		{gfx.KeyPageUp, 0, CalendarCommand{Kind: CalendarCommandMoveMonths, Amount: -1}, true},
		{gfx.KeyPageDown, 0, CalendarCommand{Kind: CalendarCommandMoveMonths, Amount: 1}, true},
		{gfx.KeyPageUp, gfx.ModifierShift, CalendarCommand{Kind: CalendarCommandMoveYears, Amount: -1}, true},
		{gfx.KeyPageDown, gfx.ModifierShift, CalendarCommand{Kind: CalendarCommandMoveYears, Amount: 1}, true},
		{gfx.KeyHome, 0, CalendarCommand{Kind: CalendarCommandWeekStart}, true},
		{gfx.KeyEnd, 0, CalendarCommand{Kind: CalendarCommandWeekEnd}, true},
		{gfx.KeyEnter, 0, CalendarCommand{}, false},
	} {
		got, handled := CalendarCommandForKey(test.key, test.modifiers)
		if got != test.want || handled != test.handled {
			t.Errorf("key %v modifiers %v = (%+v, %v), want (%+v, %v)", test.key, test.modifiers, got, handled, test.want, test.handled)
		}
	}
}

// The same snapshot paints the same calendar twice, whatever view it shows,
// and a warm paint of every view allocates nothing.
func TestCalendarRepeatedPaintIsStableAndAllocationFree(t *testing.T) {
	theme := gfx.DarkTheme()
	twoMonths := calendarTestOptions()
	twoMonths.PreviousDisabled = false
	twoMonths.Months = []CalendarMonth{{Title: "October 2026", Days: calendarWeeks(14, 201)}, {Title: "November 2026", Days: calendarWeeks(14, 301)}}
	month := calendarTestOptions()
	month.View, month.Choices, month.ChoicesLabel = CalendarViewMonth, calendarTestChoices(12, 401), "Choices"
	year := calendarTestOptions()
	year.View, year.Choices, year.ChoicesLabel = CalendarViewYear, calendarTestChoices(20, 401), "Choices"
	for _, test := range []struct {
		name    string
		options CalendarOptions
		width   float32
	}{
		{"day", calendarTestOptions(), 240},
		{"two-months", twoMonths, 520},
		{"month-view", month, 280},
		{"year-view", year, 280},
	} {
		options := test.options
		var canvas gfx.Canvas
		paint := func() {
			canvas.Reset()
			BeginCalendar(&canvas, theme, gfx.Rect{Width: test.width}, options).Paint()
		}
		paint()
		rectangles, texts, hits := slices.Clone(canvas.Rectangles()), slices.Clone(canvas.Texts()), slices.Clone(canvas.Hits())
		paint()
		if !slices.Equal(rectangles, canvas.Rectangles()) || !slices.Equal(texts, canvas.Texts()) || !slices.Equal(hits, canvas.Hits()) {
			t.Fatalf("%s: identical options produced different command streams", test.name)
		}
		if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
			t.Fatalf("%s: paint allocations = %v", test.name, allocations)
		}
	}
}

func BenchmarkCalendarPaint(b *testing.B) {
	theme := gfx.LightTheme()
	twoMonths := calendarTestOptions()
	twoMonths.PreviousDisabled = false
	twoMonths.Months = []CalendarMonth{{Title: "October 2026", Days: calendarWeeks(35, 201)}, {Title: "November 2026", Days: calendarWeeks(35, 301)}}
	month := calendarTestOptions()
	month.View, month.Choices, month.ChoicesLabel = CalendarViewMonth, calendarTestChoices(12, 401), "Choices"
	year := calendarTestOptions()
	year.View, year.Choices, year.ChoicesLabel = CalendarViewYear, calendarTestChoices(20, 401), "Choices"
	for _, test := range []struct {
		name    string
		options CalendarOptions
		width   float32
	}{
		{"day", calendarTestOptions(), 240},
		{"two-months", twoMonths, 520},
		{"month-view", month, 280},
		{"year-view", year, 280},
	} {
		b.Run(test.name, func(b *testing.B) {
			var canvas gfx.Canvas
			b.ReportAllocs()
			for b.Loop() {
				canvas.Reset()
				BeginCalendar(&canvas, theme, gfx.Rect{Width: test.width}, test.options).Paint()
			}
		})
	}
}

// Calendar focus movement skips disabled days, clamps at the edges of what is
// visible, reverses horizontal arrows in RTL, and walks from one month into
// the next.
func TestCalendarFocusForKeySkipsClampsAndCrossesMonths(t *testing.T) {
	month := calendarWeeks(14, 1)
	month[1].Disabled = true
	next := calendarWeeks(14, 101)
	months := []CalendarMonth{{Days: month}, {Days: next}}
	focus := func(key gfx.Key, direction Direction, months []CalendarMonth, focused gfx.ID) (gfx.ID, bool) {
		return CalendarFocusForKey(key, direction, months, focused)
	}
	if id, ok := focus(gfx.KeyRight, LTR, months, gfx.Item(1)); !ok || id != gfx.Item(3) {
		t.Fatalf("Right over disabled = (%v, %v), want the next enabled day", id, ok)
	}
	if id, ok := focus(gfx.KeyLeft, LTR, months, gfx.Item(1)); !ok || id != gfx.Item(1) {
		t.Fatalf("Left at the start = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyRight, RTL, months, gfx.Item(3)); !ok || id != gfx.Item(1) {
		t.Fatalf("Right in RTL = (%v, %v), want the previous enabled day", id, ok)
	}
	if id, ok := focus(gfx.KeyEnd, LTR, months, gfx.Item(1)); !ok || id != gfx.Item(7) {
		t.Fatalf("End = (%v, %v), want the week end", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, months, gfx.Item(7)); !ok || id != gfx.Item(14) {
		t.Fatalf("Down into the last week = (%v, %v)", id, ok)
	}
	if _, ok := focus(gfx.KeyPageDown, LTR, months, gfx.Item(1)); ok {
		t.Fatal("PageDown belongs to month navigation")
	}
	// Left and Right follow the days in reading order, from one month into
	// the next; Up and Down stay in the day's own month.
	if id, ok := focus(gfx.KeyRight, LTR, months, gfx.Item(14)); !ok || id != gfx.Item(101) {
		t.Fatalf("Right into the next month = (%v, %v), want its first day", id, ok)
	}
	if id, ok := focus(gfx.KeyLeft, LTR, months, gfx.Item(101)); !ok || id != gfx.Item(14) {
		t.Fatalf("Left back into the month before = (%v, %v), want its last day", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, months, gfx.Item(14)); !ok || id != gfx.Item(14) {
		t.Fatalf("Down off the last row of a month = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyDown, LTR, months, gfx.Item(101)); !ok || id != gfx.Item(108) {
		t.Fatalf("Down in the second month = (%v, %v), want the week under it", id, ok)
	}
	if id, ok := focus(gfx.KeyUp, LTR, months, gfx.Item(101)); !ok || id != gfx.Item(101) {
		t.Fatalf("Up off the first row of a month = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyUp, LTR, months, gfx.Item(108)); !ok || id != gfx.Item(101) {
		t.Fatalf("Up in the second month = (%v, %v), want the week over it", id, ok)
	}
	if id, ok := focus(gfx.KeyRight, LTR, months, gfx.Item(114)); !ok || id != gfx.Item(114) {
		t.Fatalf("Right at the end of the last month = (%v, %v), want to stay", id, ok)
	}
	if id, ok := focus(gfx.KeyLeft, LTR, months, gfx.ID{}); !ok || id != gfx.Item(1) {
		t.Fatalf("Left with nothing focused = (%v, %v), want the first enabled day", id, ok)
	}
}
