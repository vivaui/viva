package componentdemo

import (
	"strconv"
	"sync"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/calendar"
)

var calendarComponent = Component{
	ID: "calendar", Title: "Calendar", Category: "Data Display",
	Summary: "应用持有月份快照和选择状态的日历：单月、多月，以及月份和年份视图。",
	paint:   (*State).paintCalendar, initialize: (*State).initializeCalendar,
	Examples: []Example{
		{ID: "month", Title: "单日选择", Description: "月导航、今天和所选日期；点月份或年份，切到月份或年份视图再选。", Snippet: `previous, next := tree.ID(page, "previous"), tree.ID(page, "next")
month, year := tree.ID(page, "month"), tree.ID(page, "year")
components.BeginCalendar(canvas, theme, bounds, components.CalendarOptions{
    Months: []components.CalendarMonth{{Title: monthTitle, Days: days}},
    Weekdays: weekdays,
    MonthTitle: "October", YearTitle: "2026", MonthID: month, YearID: year,
    PreviousID: previous, NextID: next,
    PreviousLabel: "Previous month", NextLabel: "Next month",
}).Paint()
if canvas.Clicked(previous) {
    value = -1
} else if canvas.Clicked(next) {
    value = 1
}`, PageSnippet: `previous, next := m.previous, m.next
month, year := m.chooseMonth, m.chooseYear
cal := &calendar.State{Options: calendar.Options{
    Months:     []calendar.Month{{Title: "October 2026", Days: m.october}},
    Weekdays:   [7]string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"},
    MonthTitle: "October", YearTitle: "2026", MonthID: month, YearID: year,
    PreviousID: previous, NextID: next,
    PreviousLabel: "Previous month", NextLabel: "Next month",
}}
calendar.View("Calendar", cal).FillWidth().MaxWidth(360)
// Once the page's Draw has returned, the arrows and the toggles are read
// with cal.Clicked(previous), cal.Clicked(next), cal.Clicked(month) and
// cal.Clicked(year).`, PageSnippetZh: `previous, next := m.previous, m.next
month, year := m.chooseMonth, m.chooseYear
cal := &calendar.State{Options: calendar.Options{
    Months:     []calendar.Month{{Title: "2026 年 10 月", Days: m.october}},
    Weekdays:   [7]string{"一", "二", "三", "四", "五", "六", "日"},
    MonthTitle: "10 月", YearTitle: "2026", MonthID: month, YearID: year,
    PreviousID: previous, NextID: next,
    PreviousLabel: "上个月", NextLabel: "下个月",
}}
calendar.View("日历", cal).FillWidth().MaxWidth(360)
// 页面的 Draw 返回后，用 cal.Clicked(previous)、cal.Clicked(next)、
// cal.Clicked(month) 和 cal.Clicked(year) 读两个箭头和两个切换按钮。`},
		{ID: "views", Title: "月份与年份视图", Description: "每页二十个年份，再点月份看一年十二个月；选中后回到那个月的日期。", Snippet: `components.CalendarOptions{
    View: components.CalendarViewYear, MonthTitle: "October", YearTitle: "2026",
    Choices: []components.CalendarChoice{{ID: firstYear, Label: "2016"}, {ID: secondYear, Label: "2017"}},
    ChoicesLabel: "Years", PreviousID: earlierYears, NextID: laterYears,
}`, PageSnippet: `cal := &m.cal
cal.Options.View = calendar.ViewYear
cal.Options.Choices = m.years // twenty calendar.Choice values, one page
cal.Options.ChoicesLabel = "Years"
cal.Options.PreviousID, cal.Options.NextID = m.earlierYears, m.laterYears
calendar.View("Calendar", cal).FillWidth().MaxWidth(360)
// ViewMonth shows the twelve months of the year the same way; a choice the
// page reads with cal.Clicked(choice.ID) returns to calendar.ViewDay.`, PageSnippetZh: `cal := &m.cal
cal.Options.View = calendar.ViewYear
cal.Options.Choices = m.years // 一页二十个 calendar.Choice
cal.Options.ChoicesLabel = "年份"
cal.Options.PreviousID, cal.Options.NextID = m.earlierYears, m.laterYears
calendar.View("日历", cal).FillWidth().MaxWidth(360)
// ViewMonth 用同样的方式显示一年的十二个月；页面用 cal.Clicked(choice.ID)
// 读到的选项让页面回到 calendar.ViewDay。`},
		{ID: "range", Title: "日期范围", Description: "依次点两天：起点和终点是实心圆，中间的日子连成一条带。", Snippet: `previous, next := tree.ID(page, "previous"), tree.ID(page, "next")
days[22].RangeStart = true
days[23].RangeMiddle = true
days[24].RangeEnd = true
components.BeginCalendar(canvas, theme, bounds, components.CalendarOptions{
    Months: []components.CalendarMonth{{Title: monthTitle, Days: days}},
    Weekdays: weekdays,
    PreviousID: previous, NextID: next,
}).Paint()`, PageSnippet: `cal := &m.cal
for index := range m.october {
    if cal.Clicked(m.october[index].ID) {
        m.pick(m.octoberDates[index]) // a finished range starts over; an open one closes
    }
}
// The page marks the pair it keeps on the days it hands the calendar:
//   day.RangeStart, day.RangeMiddle, day.RangeEnd`, PageSnippetZh: `cal := &m.cal
for index := range m.october {
    if cal.Clicked(m.october[index].ID) {
        m.pick(m.octoberDates[index]) // 选完的范围重新开始，未选完的在此收尾
    }
}
// 页面在交给日历的日期上标出自己保存的区间：
//   day.RangeStart, day.RangeMiddle, day.RangeEnd`},
		{ID: "disabled", Title: "禁用日期", Description: "周末和每月 22 至 26 日不可选：不响应指针，方向键也会跳过。", Snippet: `for index := range days {
    days[index].Disabled = blocked(days[index].Value)
}
components.BeginCalendar(canvas, theme, bounds, components.CalendarOptions{
    Months: []components.CalendarMonth{{Title: monthTitle, Days: days}}, Weekdays: weekdays,
}).Paint()`, PageSnippet: `for index := range m.october {
    m.october[index].Disabled = m.blocked(m.octoberDates[index])
}
// A disabled day is dimmed and inert: no hover, no click, and the arrow keys
// step over it.`, PageSnippetZh: `for index := range m.october {
    m.october[index].Disabled = m.blocked(m.octoberDates[index])
}
// 禁用的日期变暗且不响应：没有悬停和点击，方向键也会跨过它。`},
		{ID: "multiple", Title: "多月", Description: "并排显示两个月，共用一组导航；选择可以跨月。", Snippet: `components.BeginCalendar(canvas, theme, bounds, components.CalendarOptions{
    Months: []components.CalendarMonth{{Title: "October", Year: "2026", Days: october}, {Title: "November", Year: "2026", Days: november}},
    Weekdays: weekdays,
    PreviousID: previous, NextID: next,
}).Paint()`, PageSnippet: `cal := &m.cal
cal.Options.Months = []calendar.Month{
    {Title: "October", Year: "2026", Days: m.october},
    {Title: "November", Year: "2026", Days: m.november},
}
calendar.View("Calendar", cal).FillWidth().MaxWidth(640)`, PageSnippetZh: `cal := &m.cal
cal.Options.Months = []calendar.Month{
    {Title: "10 月", Year: "2026", Days: m.october},
    {Title: "11 月", Year: "2026", Days: m.november},
}
calendar.View("日历", cal).FillWidth().MaxWidth(640)`},
		{ID: "sizes", Title: "尺寸", Description: "小、默认、大三档：单元格和数字一起缩放。", Snippet: `components.BeginCalendar(canvas, theme, bounds, components.CalendarOptions{
    Months: []components.CalendarMonth{{Title: monthTitle, Days: days}}, Weekdays: weekdays,
    Size: style.SizeLarge,
}).Paint()`, PageSnippet: `cal := &m.cal
cal.Small() // Large and XSmall scale the cells the same way
calendar.View("Calendar", cal).FillWidth().MaxWidth(360)`, PageSnippetZh: `cal := &m.cal
cal.Small() // Large 和 XSmall 按同样的方式缩放单元格
calendar.View("日历", cal).FillWidth().MaxWidth(360)`},
		{ID: "overview", Title: "总览", Description: "单日、范围、禁用日期与多月，在同一个窗口切换。", Height: 400},
	},
}

var (
	calendarUI          = tree.Feature("calendar")
	calendarPrevious    = tree.ID(calendarUI, "previous")
	calendarNext        = tree.ID(calendarUI, "next")
	calendarChooseMonth = tree.ID(calendarUI, "choose-month")
	calendarChooseYear  = tree.ID(calendarUI, "choose-year")
	// calendarDay's item i is the i-th cell of the shown months, one grid
	// after another.
	calendarDay = tree.Sub(calendarUI, tree.Name("day"))
	// calendarMonthChoice's item i is month i of the month view.
	calendarMonthChoice = tree.Sub(calendarUI, tree.Name("month-choice"))
	// calendarYearChoice's item i is year i of the year view's page.
	calendarYearChoice = tree.Sub(calendarUI, tree.Name("year-choice"))
	// calendarSize's item i is a size of the size example.
	calendarSize = tree.Sub(calendarUI, tree.Name("size"))
	// calendarMode's item i is a mode of the overview.
	calendarMode = tree.Sub(calendarUI, tree.Name("mode"))
)

// calendarNames is the demo's localized text, Chinese first.
var calendarNames = struct {
	weekdays [2][7]string
	months   [2][12]string
	sizes    [3][2]string
	modes    [4][2]string
}{
	weekdays: [2][7]string{
		{"一", "二", "三", "四", "五", "六", "日"},
		{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"},
	},
	months: [2][12]string{
		{"1 月", "2 月", "3 月", "4 月", "5 月", "6 月", "7 月", "8 月", "9 月", "10 月", "11 月", "12 月"},
		{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	},
	sizes: [3][2]string{{"小", "Small"}, {"默认", "Default"}, {"大", "Large"}},
	modes: [4][2]string{{"单日", "Single"}, {"范围", "Range"}, {"禁用", "Disabled"}, {"多月", "Multiple"}},
}

// The demo's calendars read one date table, filling months as they are shown:
// two pages of twenty years from ten years before the year the demo opens in,
// which is the range the month navigation and the year view stop at. The
// months start on Monday.
const (
	calendarYearsPerPage = 20
	calendarYearPages    = 2
	calendarYears        = calendarYearPages * calendarYearsPerPage
	calendarCells        = 42 // six weeks of seven days
)

var (
	calendarDates     = newCalendarDates(time.Now())
	calendarDayLabels = newCalendarDayLabels()
)

// calendarDateTable is every month of the demo's years with the cells of its
// grid: the day number of each, the day of the month it shows, and its
// complete date in both languages.
type calendarDateTable struct {
	year   int // the first of the years
	start  int // the month the demo opened on, counted from year
	years  [calendarYears]string
	months [calendarYears * 12]struct {
		once sync.Once
		grid *calendarDateMonth
	}
}

// calendarDateMonth is one month of the grid.
type calendarDateMonth struct {
	title   [2]string
	weeks   int
	outside uint64               // the cells that show a day of the month before or after
	days    [calendarCells]int32 // the day number of each cell
	dates   [calendarCells]int8  // the day of the month each cell shows
	labels  [2][calendarCells]string
}

func newCalendarDates(now time.Time) *calendarDateTable {
	table := &calendarDateTable{year: now.Year() - 10, start: 10*12 + int(now.Month()) - 1}
	for index := range table.years {
		table.years[index] = strconv.Itoa(table.year + index)
	}
	return table
}

// grid shares immutable month data across the gallery's examples and windows.
// A cold start only needs the year labels and the navigation limits.
func (table *calendarDateTable) grid(at int) *calendarDateMonth {
	m := &table.months[at]
	m.once.Do(func() {
		grid := newCalendarDateMonth(table.year+at/12, at%12+1)
		m.grid = &grid
	})
	return m.grid
}

// calendarDayNumber is the day of the civil date, counted from the Unix epoch,
// which is a Thursday.
func calendarDayNumber(date time.Time) int32 {
	return int32(date.Unix() / 86400)
}

// newCalendarDayLabels has the label of day 1 to 31 of a month.
func newCalendarDayLabels() [32]string {
	var labels [32]string
	for day := range labels {
		labels[day] = strconv.Itoa(day)
	}
	return labels
}

// calendarBlocked reports whether the blocked calendar cannot choose the day:
// its weekends, and the 22nd to the 26th of every month.
func calendarBlocked(day int32, date int8) bool {
	return (day+3)%7 >= 5 || 22 <= date && date <= 26
}

// calendarToday is today on the clock, as the table numbers days.
func calendarToday() int32 {
	now := time.Now()
	return calendarDayNumber(time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC))
}

// calendarFreeDay is the first day from day on that the blocked calendar
// leaves choosable.
func calendarFreeDay(day int32) int32 {
	for calendarBlocked(day, calendarDateOf(day)) {
		day++
	}
	return day
}

// calendarDateOf is the day of the month of a day number.
func calendarDateOf(day int32) int8 {
	return int8(time.Unix(int64(day)*86400+12*3600, 0).UTC().Day())
}

// newCalendarDateMonth is the grid of one month: whole weeks from Monday, the
// days of the months before and after filling the first and the last week.
func newCalendarDateMonth(year, month int) calendarDateMonth {
	table := calendarDateMonth{}
	first := time.Date(year, time.Month(month), 1, 12, 0, 0, 0, time.UTC)
	offset := (int(first.Weekday()) + 6) % 7
	length := time.Date(year, time.Month(month)+1, 0, 12, 0, 0, 0, time.UTC).Day()
	table.weeks = (offset + length + 6) / 7
	start := first.AddDate(0, 0, -offset)
	for cell := range table.weeks * 7 {
		date := start.AddDate(0, 0, cell)
		table.days[cell] = calendarDayNumber(date)
		table.dates[cell] = int8(date.Day())
		if date.Month() != first.Month() {
			table.outside |= 1 << cell
		}
		table.labels[0][cell] = strconv.Itoa(date.Year()) + "年" + strconv.Itoa(int(date.Month())) + "月" + strconv.Itoa(date.Day()) + "日"
		table.labels[1][cell] = calendarNames.months[1][int(date.Month())-1] + " " + strconv.Itoa(date.Day()) + ", " + strconv.Itoa(date.Year())
	}
	table.title[0] = strconv.Itoa(year) + " 年 " + strconv.Itoa(month) + " 月"
	table.title[1] = calendarNames.months[1][month-1] + " " + strconv.Itoa(year)
	return table
}

// month is the table's month at offset from the one the demo opened on,
// kept inside the table.
func (table *calendarDateTable) month(offset int32) int {
	return min(max(table.start+int(offset), 0), len(table.months)-1)
}

// The demo keeps its calendar in the state's values:
//
//	0  the months before (negative) or after the month the demo opened on
//	1  the chosen day, or the first day of a range; 0 before a choice
//	2  the last day of the range; 0 while the range is open
//	3  the view: 0 the days, 1 the months of a year, 2 a page of years
//	4  the year pages after the one holding the shown year
//	5  the mode of the overview
//	6  the size of the size example

// calendarDemo is the memory a calendar example keeps beside its values: its
// page control and the cells of the months it shows, reused from paint to
// paint so a warm paint allocates nothing.
type calendarDemo struct {
	view    calendar.State
	count   int // the months it shows side by side
	days    []components.CalendarDay
	numbers []int32 // the day number of each of those cells
	months  []calendar.Month
	lengths []int
	choices []calendar.Choice
}

func (state *State) initializeCalendar() {
	state.calendarDemo()
	// The calendars open on this month with the day after tomorrow chosen, so
	// that today and the chosen day both show; the range covers the three days
	// before today, and the views example opens on its page of years.
	today := calendarToday()
	switch state.exampleID {
	case "range":
		state.values[1], state.values[2] = today-3, today-1
	case "views":
		state.values[1], state.values[3] = calendarFreeDay(today+2), 2
	default:
		state.values[1] = calendarFreeDay(today + 2)
	}
}

func (state *State) calendarDemo() *calendarDemo {
	if demo := state.models().calendar; demo != nil {
		return demo
	}
	demo := &calendarDemo{}
	// PageUp and PageDown turn the month in the day view, by a year with
	// Shift; the month and year views are chosen in, not paged.
	demo.view.Navigate = func(command calendar.Command) gfx.EventResult {
		if state.values[3] != 0 {
			return gfx.EventResult{}
		}
		months := int32(command.Amount)
		if command.Kind == calendar.CommandMoveYears {
			months *= 12
		}
		state.calendarTurn(months, demo.count)
		return gfx.EventResult{Handled: true}
	}
	state.models().calendar = demo
	return demo
}

// yearPage is the page of years holding year, turned by offset pages, and
// kept inside the table.
func (table *calendarDateTable) yearPage(year, offset int) int {
	return min(max(year/calendarYearsPerPage+int(offset), 0), calendarYearPages-1)
}

// calendarTurn moves the shown months by offset months, as far as the table
// holds count of them.
func (state *State) calendarTurn(offset int32, count int) {
	table := calendarDates
	low, high := -int32(table.start), int32(len(table.months)-count-table.start)
	state.values[0] = min(max(state.values[0]+offset, low), high)
}

// calendarShow declares the calendar the state describes: count months side by
// side, the ends of a range instead of one chosen day when asRange is set, and
// days that cannot be chosen when blocked is set. It returns the view, whose
// clicks readCalendar answers after it.
func (state *State) calendarShow(demo *calendarDemo, count int, asRange, blocked bool) *calendar.State {
	table, language := calendarDates, 0
	if state.english {
		language = 1
	}
	demo.count = count
	shown := table.month(state.values[0])
	year, month := shown/12, shown%12
	options := &demo.view.Options
	*options = calendar.Options{
		Weekdays:   calendarNames.weekdays[language],
		PreviousID: calendarPrevious, NextID: calendarNext,
		PreviousLabel: state.Text("上个月", "Previous month"), NextLabel: state.Text("下个月", "Next month"),
	}
	switch state.values[3] {
	case 1: // the months of the shown year
		options.View, options.ChoicesLabel = calendar.ViewMonth, state.Text("月份", "Months")
		choices := demo.choices[:0]
		for index := range 12 {
			choices = append(choices, calendar.Choice{ID: calendarMonthChoice.At(index), Label: calendarNames.months[language][index], Active: index == month})
		}
		demo.choices, options.Choices = choices, choices
		// A year on show has no page to turn.
		options.PreviousDisabled, options.NextDisabled = true, true
		options.PreviousLabel, options.NextLabel = state.Text("上一年", "Previous year"), state.Text("下一年", "Next year")
	case 2: // a page of years
		page := table.yearPage(year, int(state.values[4]))
		options.View, options.ChoicesLabel = calendar.ViewYear, state.Text("年份", "Years")
		choices := demo.choices[:0]
		for index := range calendarYearsPerPage {
			at := page*calendarYearsPerPage + index
			choices = append(choices, calendar.Choice{ID: calendarYearChoice.At(index), Label: table.years[at], Active: at == year})
		}
		demo.choices, options.Choices = choices, choices
		options.PreviousDisabled, options.NextDisabled = page == 0, page == calendarYearPages-1
		options.PreviousLabel, options.NextLabel = state.Text("更早的年份", "Earlier years"), state.Text("更晚的年份", "Later years")
	default: // the days
		first, last := -int32(table.start), int32(len(table.months)-count-table.start)
		options.PreviousDisabled, options.NextDisabled = state.values[0] == first, state.values[0] == last
		state.calendarDays(demo, shown, count, language, asRange, blocked)
		options.Months = demo.months
	}
	if count == 1 {
		options.MonthTitle, options.YearTitle = calendarNames.months[language][month], table.years[year]
		options.MonthID, options.YearID = calendarChooseMonth, calendarChooseYear
	}
	if state.exampleID == "sizes" {
		switch state.values[6] {
		case 1:
			demo.view.Small()
		case 2:
			demo.view.Large()
		}
	}
	return &demo.view
}

// calendarDays fills the demo's cells with the count months from shown and
// marks today, the choice and the days that cannot be chosen.
func (state *State) calendarDays(demo *calendarDemo, shown, count, language int, asRange, blocked bool) {
	table, today := calendarDates, calendarToday()
	days, numbers, lengths := demo.days[:0], demo.numbers[:0], demo.lengths[:0]
	for offset := range count {
		cells := table.grid(min(shown+offset, len(table.months)-1))
		lengths = append(lengths, len(days))
		for cell := range cells.weeks * 7 {
			day := cells.days[cell]
			days = append(days, components.CalendarDay{
				ID: calendarDay.At(len(days)), Label: calendarDayLabels[cells.dates[cell]],
				AccessibilityLabel: cells.labels[language][cell],
				Outside:            cells.outside>>cell&1 != 0, Today: day == today,
				Disabled: blocked && calendarBlocked(day, cells.dates[cell]),
			})
			numbers = append(numbers, day)
		}
	}
	lengths = append(lengths, len(days))
	start, end := state.values[1], state.values[2]
	for index, number := range numbers {
		day := &days[index]
		if day.Disabled {
			continue
		}
		switch {
		case !asRange || end == 0 || start == end:
			day.Selected = number == start
		case number == start:
			day.RangeStart = true
		case number == end:
			day.RangeEnd = true
		case start < number && number < end:
			day.RangeMiddle = true
		}
	}
	months := demo.months[:0]
	for offset := range count {
		at := min(shown+offset, len(table.months)-1)
		cells := table.grid(at)
		month := calendar.Month{Title: cells.title[language], Days: days[lengths[offset]:lengths[offset+1]]}
		if count > 1 {
			// Side by side, each month names its year on the line below.
			month.Title, month.Year = calendarNames.months[language][at%12], table.years[at/12]
		}
		months = append(months, month)
	}
	demo.days, demo.numbers, demo.lengths, demo.months = days, numbers, lengths, months
}

// calendarPick answers a click on a day: the one chosen day, or the ends of a
// range, where a finished range starts over and an open one closes.
func (state *State) calendarPick(day int32, asRange bool) {
	start, end := state.values[1], state.values[2]
	switch {
	case !asRange || start == 0 || end != 0:
		state.values[1], state.values[2] = day, 0
	case day < start:
		state.values[1], state.values[2] = day, start
	default:
		state.values[2] = day
	}
}

// readCalendar answers the clicks of the calendar the last paint declared,
// with asRange saying whether a click on a day chooses it or the ends of a
// range. It runs once the page has painted.
func (state *State) readCalendar(demo *calendarDemo, asRange bool) {
	table, view := calendarDates, &demo.view
	shown := table.month(state.values[0])
	year, month := shown/12, shown%12
	switch state.values[3] {
	case 1: // a month is chosen, with its year
		for index := range 12 {
			if view.Clicked(calendarMonthChoice.At(index)) {
				state.values[0] = int32(year*12 + index - table.start)
				state.values[3], state.values[4] = 0, 0
			}
		}
		if view.Clicked(calendarChooseMonth) {
			state.values[3] = 0
		}
		if view.Clicked(calendarChooseYear) {
			state.values[3], state.values[4] = 2, int32(table.yearPage(year, 0))
		}
	case 2: // a year is chosen, with its month kept; the arrows turn the page
		page := table.yearPage(year, int(state.values[4]))
		for index := range calendarYearsPerPage {
			if view.Clicked(calendarYearChoice.At(index)) {
				state.values[0] = int32((page*calendarYearsPerPage+index)*12 + month - table.start)
				state.values[3], state.values[4] = 0, 0
			}
		}
		if view.Clicked(calendarPrevious) {
			state.values[4]--
		}
		if view.Clicked(calendarNext) {
			state.values[4]++
		}
		if view.Clicked(calendarChooseYear) {
			state.values[3] = 0
		}
		if view.Clicked(calendarChooseMonth) {
			state.values[3] = 1
		}
	default:
		for index, day := range demo.days {
			if !day.Disabled && view.Clicked(day.ID) {
				state.calendarPick(demo.numbers[index], asRange)
			}
		}
		if view.Clicked(calendarPrevious) {
			state.calendarTurn(-1, demo.count)
		}
		if view.Clicked(calendarNext) {
			state.calendarTurn(1, demo.count)
		}
		if view.Clicked(calendarChooseMonth) {
			state.values[3] = 1
		}
		if view.Clicked(calendarChooseYear) {
			state.values[3], state.values[4] = 2, int32(table.yearPage(year, 0))
		}
	}
	// The page shown is the one of the shown year, turned by whole pages.
	page := int32(table.yearPage(year, 0))
	state.values[4] = min(max(state.values[4], -page), calendarYearPages-1-page)
}

// calendarSwitch is the row of small buttons that chooses one of the names,
// as the overview of a component with several modes has.
func (state *State) calendarSwitch(scope gfx.Scope, names [][2]string, chosen int32, value *int32) {
	ui.Flow().Gap(6).Children(func() {
		for index, label := range names {
			name := state.Text(label[0], label[1])
			button := ui.Button(name).Small().Hit(scope.At(index), name)
			if int32(index) == chosen {
				button = button.Secondary()
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				*value = int32(index)
			}
		}
	})
}

func (state *State) paintCalendar(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := state.calendarDemo()
	count, maxWidth, asRange, blocked := 1, float32(360), false, false
	switch state.exampleID {
	case "range":
		asRange = true
	case "disabled":
		blocked = true
	case "multiple":
		count, maxWidth = 2, 640
	case "sizes":
		maxWidth = 420
	case "overview":
		maxWidth = 640
		switch state.values[5] {
		case 1:
			asRange = true
		case 2:
			blocked = true
		case 3:
			count = 2
		}
	}
	state.drawPage(canvas, theme, size, maxWidth, "", func() {
		switch state.exampleID {
		case "sizes":
			state.calendarSwitch(calendarSize, calendarNames.sizes[:], state.values[6], &state.values[6])
		case "overview":
			state.calendarSwitch(calendarMode, calendarNames.modes[:], state.values[5], &state.values[5])
		}
		calendar.View(state.Text("日历", "Calendar"), state.calendarShow(demo, count, asRange, blocked)).FillWidth()
	})
	// A canvas control reports its clicks from its draw, which runs once the
	// page has laid its elements out: they are read after the page has painted.
	state.readCalendar(demo, asRange)
}
