package calendar_test

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/calendar"
)

var (
	testWeekdays = [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}
	testPrevious = gfx.Item(91)
	testNext     = gfx.Item(92)
	testDays     = [...]components.CalendarDay{
		{ID: gfx.Item(101), Label: "29", AccessibilityLabel: "September 29", Outside: true},
		{ID: gfx.Item(102), Label: "30", AccessibilityLabel: "September 30", Disabled: true},
		{ID: gfx.Item(103), Label: "1", AccessibilityLabel: "October 1", Today: true},
		{ID: gfx.Item(104), Label: "2", AccessibilityLabel: "October 2", Selected: true},
		{ID: gfx.Item(105), Label: "3", AccessibilityLabel: "October 3"},
	}
)

func testOptions() calendar.Options {
	return calendar.Options{
		Months:     []calendar.Month{{Title: "October 2026", Days: testDays[:]}},
		Weekdays:   testWeekdays,
		PreviousID: testPrevious, NextID: testNext,
		PreviousLabel: "Previous month", NextLabel: "Next month",
	}
}

type model struct {
	view    calendar.State
	page    *ui.Page
	canvas  *gfx.Canvas
	target  gfx.ID
	keys    int
	scrolls int
}

func (m *model) wire() {
	m.view.Options = testOptions()
	m.view.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		m.target = event.Target
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	m.view.Key = func(event gfx.KeyEvent) gfx.EventResult {
		m.keys++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
	m.view.Scroll = func(event gfx.ScrollEvent) gfx.EventResult {
		m.scrolls++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
}

func (m *model) viewPage() {
	calendar.View("State", &m.view).Size(300, 260)
}

func (m *model) open(t testing.TB) {
	t.Helper()
	theme := gfx.LightTheme()
	m.page = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)
	draw(m.page, m.canvas, m.viewPage)
}

func draw(page *ui.Page, canvas *gfx.Canvas, view func()) {
	canvas.Reset()
	canvas.BeginFrame()
	page.Draw(canvas, gfx.Rect{Width: 360, Height: 320}, view)
	canvas.EndFrame()
}

func drawClick(page *ui.Page, canvas *gfx.Canvas, view func(), id gfx.ID) {
	canvas.BeginEventPass(id, gfx.ClickInfo{})
	draw(page, canvas, view)
	canvas.EndEventPass()
}

// hitLabelled returns the front-most hit with the label and a non-zero identity.
func hitLabelled(canvas *gfx.Canvas, label string) (gfx.Hit, bool) {
	hits := canvas.Hits()
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i].Label == label && !hits[i].ID.IsZero() {
			return hits[i], true
		}
	}
	return gfx.Hit{}, false
}

func hit(t *testing.T, canvas *gfx.Canvas, label string) gfx.Hit {
	t.Helper()
	got, ok := hitLabelled(canvas, label)
	if !ok {
		t.Fatalf("no hit labelled %q was painted", label)
	}
	return got
}

// The page declares the view, the component paints the caller's month snapshot
// with the caller's own identities, and the wrapper's callbacks take pointer,
// key and wheel input aimed at the control.
func TestViewPaintsCallerIdentitiesAndRoutesInput(t *testing.T) {
	m := new(model)
	m.wire()
	m.open(t)

	control := hit(t, m.canvas, "State")
	if control.Role != gfx.RoleGroup {
		t.Fatalf("control role = %v, want a group", control.Role)
	}
	if previous := hit(t, m.canvas, "Previous month"); previous.ID != testPrevious {
		t.Fatalf("previous hit = %v, want the caller's %v", previous.ID, testPrevious)
	}
	day := hit(t, m.canvas, "October 2")
	if day.ID != testDays[3].ID || day.Role != gfx.RoleGridCell || !day.Selected {
		t.Fatalf("day hit = %+v, want the caller's selected grid cell", day)
	}

	if result := m.page.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: control.ID,
		X: control.Bounds.X + 4, Y: control.Bounds.Y + 4,
	}); !result.Handled || !result.Repaint || m.target != control.ID {
		t.Fatalf("pointer Target = %v (result %+v), want %v", m.target, result, control.ID)
	}
	// A key the grid leaves to the page, as Escape, reaches the callback.
	if result := m.page.Key(gfx.KeyEvent{Key: gfx.KeyEscape, Target: control.ID}); !result.Handled || m.keys != 1 || m.target != control.ID {
		t.Fatalf("key Target = %v (result %+v after %d calls)", m.target, result, m.keys)
	}
	if result := m.page.Wheel(gfx.ScrollEvent{Target: control.ID, DeltaY: 1}); !result.Handled || m.scrolls != 1 || m.target != control.ID {
		t.Fatalf("wheel Target = %v (result %+v after %d calls)", m.target, result, m.scrolls)
	}
}

// A click on a day or navigation control is read with Clicked after View, and a
// different identity is not reported.
func TestViewReportsClicksForCallerIdentities(t *testing.T) {
	m := new(model)
	m.wire()
	m.open(t)

	drawClick(m.page, m.canvas, m.viewPage, testNext)
	if !m.view.Clicked(testNext) {
		t.Fatal("Clicked did not report the clicked next control")
	}
	if m.view.Clicked(testPrevious) || m.view.Clicked(testDays[3].ID) {
		t.Fatal("Clicked reported an identity that was not clicked")
	}
	// An ordinary paint is not an event pass and reports no click.
	draw(m.page, m.canvas, m.viewPage)
	if m.view.Clicked(testNext) {
		t.Fatal("Clicked reported a click in an ordinary paint")
	}
}

// A zero day identity stays unpainted, so it is not focusable or clickable,
// while the other days keep their caller identities.
func TestViewLeavesZeroIdentitiesUnpainted(t *testing.T) {
	options := testOptions()
	days := []calendar.Day{testDays[0], testDays[1]}
	days[0].ID = gfx.ID{}
	options.Months[0].Days = days
	var view calendar.State
	view.Options = options
	viewPage := func() { calendar.View("State", &view).Size(300, 260) }
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: viewPage, Theme: &theme})
	canvas := new(gfx.Canvas)
	draw(page, canvas, viewPage)

	if _, ok := hitLabelled(canvas, "September 29"); ok {
		t.Fatal("a day with the zero identity was painted")
	}
	disabled := hit(t, canvas, "September 30")
	if disabled.ID != testDays[1].ID || !disabled.Disabled || disabled.Focusable {
		t.Fatalf("disabled day hit = %+v, want inert with its caller identity", disabled)
	}
}

// The size the State was given is the size of the grid: its cells grow from
// Small through the standard size to Large.
func TestViewScalesTheGridWithItsSize(t *testing.T) {
	cell := func(size func(*calendar.State) *calendar.State) float32 {
		var view calendar.State
		view.Options = testOptions()
		size(&view)
		viewPage := func() { calendar.View("State", &view).Size(300, 260) }
		theme := gfx.LightTheme()
		page := ui.NewPage(ui.PageConfig{View: viewPage, Theme: &theme})
		canvas := new(gfx.Canvas)
		draw(page, canvas, viewPage)
		return hit(t, canvas, "October 2").Bounds.Width
	}
	small, medium, large := cell((*calendar.State).Small), cell(func(view *calendar.State) *calendar.State { return view }), cell((*calendar.State).Large)
	if !(small < medium && medium < large) {
		t.Fatalf("cell widths small %v, medium %v, large %v, want them to grow", small, medium, large)
	}
}

// View gives the control the height of its grid, so a page sets only the
// width, and one more week of days makes it taller.
func TestViewIsAsTallAsItsGrid(t *testing.T) {
	height := func(weeks int) float32 {
		var view calendar.State
		view.Options = testOptions()
		days := make([]calendar.Day, weeks*7)
		for index := range days {
			days[index] = calendar.Day{ID: gfx.Item(index + 1), Label: "day"}
		}
		view.Options.Months[0].Days = days
		viewPage := func() { calendar.View("State", &view).Width(300) }
		theme := gfx.LightTheme()
		page := ui.NewPage(ui.PageConfig{View: viewPage, Theme: &theme})
		canvas := new(gfx.Canvas)
		draw(page, canvas, viewPage)
		return hit(t, canvas, "State").Bounds.Height
	}
	if four, six := height(4), height(6); six <= four {
		t.Fatalf("four weeks are %v tall and six weeks %v, want six to be taller", four, six)
	}
}

// The month view paints the caller's choices and caption toggles under their
// identities, and a click on one of them is read with Clicked.
func TestViewPaintsTheMonthViewAndReportsItsClicks(t *testing.T) {
	var view calendar.State
	view.Options = calendar.Options{
		View: calendar.ViewMonth, MonthTitle: "October", YearTitle: "2026",
		MonthID: gfx.Item(81), YearID: gfx.Item(82),
		Choices: []calendar.Choice{
			{ID: gfx.Item(71), Label: "Jan"}, {ID: gfx.Item(72), Label: "Feb", Active: true}, {ID: gfx.Item(73), Label: "Mar"},
		},
		ChoicesLabel: "Months", PreviousID: testPrevious, NextID: testNext,
		PreviousLabel: "Previous", NextLabel: "Next",
	}
	viewPage := func() { calendar.View("State", &view).Size(300, 260) }
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: viewPage, Theme: &theme})
	canvas := new(gfx.Canvas)
	draw(page, canvas, viewPage)

	if year := hit(t, canvas, "2026"); year.ID != gfx.Item(82) || year.Role != gfx.RoleButton {
		t.Fatalf("year toggle = %+v, want the caller's button", year)
	}
	if february := hit(t, canvas, "Feb"); february.ID != gfx.Item(72) || !february.Selected {
		t.Fatalf("active month = %+v, want the caller's selected choice", february)
	}
	drawClick(page, canvas, viewPage, gfx.Item(72))
	if !view.Clicked(gfx.Item(72)) || view.Clicked(gfx.Item(71)) {
		t.Fatal("Clicked did not report the clicked choice alone")
	}
}

// The grid handles its own keys, as a WAI-ARIA date picker does: an arrow
// moves the focused day and sets the focus on it, Enter chooses the focused
// day, and Enter presses a navigation button. A disabled day is never the
// cell a key acts on, and the keys of the grid never reach the page's Key.
func TestViewMovesTheFocusedDayAndChoosesItWithTheKeyboard(t *testing.T) {
	m := new(model)
	m.wire()
	m.open(t)
	key := func(key gfx.Key, target gfx.ID) gfx.EventResult {
		return m.page.Key(gfx.KeyEvent{Key: key, Target: target})
	}

	// With the control focused and no day, an arrow enters the grid at its
	// first day.
	control := hit(t, m.canvas, "State")
	if result := key(gfx.KeyDown, control.ID); !result.Handled || result.Focus != testDays[0].ID || !result.FocusVisible {
		t.Fatalf("arrow without a focused day = %+v, want the first day focused", result)
	}
	if result := key(gfx.KeyRight, testDays[0].ID); result.Focus != testDays[2].ID {
		t.Fatalf("Right = %+v, want it to skip the disabled day to October 1", result)
	}
	if result := key(gfx.KeyLeft, testDays[0].ID); !result.Handled || result.Focus != testDays[0].ID {
		t.Fatalf("Left at the first day = %+v, want to stay on it", result)
	}
	if result := key(gfx.KeyUp, testDays[3].ID); !result.Handled || result.Focus != testDays[3].ID {
		t.Fatalf("Up off the first week = %+v, want to stay", result)
	}
	if result := key(gfx.KeyHome, testDays[3].ID); result.Focus != testDays[0].ID {
		t.Fatalf("Home = %+v, want the start of the week", result)
	}
	if result := key(gfx.KeyEnd, testDays[3].ID); result.Focus != testDays[4].ID {
		t.Fatalf("End = %+v, want the end of the week", result)
	}
	if result := key(gfx.KeyEnter, testDays[4].ID); !result.Handled || result.Activate != testDays[4].ID {
		t.Fatalf("Enter on a focused day = %+v, want a click on that day", result)
	}
	if result := key(gfx.KeySpace, testNext); !result.Handled || result.Activate != testNext {
		t.Fatalf("Space on the focused next button = %+v, want a click on it", result)
	}
	if result := key(gfx.KeyEnter, testPrevious); !result.Handled || result.Activate != testPrevious {
		t.Fatalf("Enter on the focused previous button = %+v, want a click on it", result)
	}
	// A key the page's control does not own is not its: a control elsewhere.
	if result := m.page.Key(gfx.KeyEvent{Key: gfx.KeyRight, Target: gfx.Item(999)}); result.Handled {
		t.Fatalf("Right on an identity outside the calendar = %+v, want it left to the page", result)
	}
	// A key with a modifier is a shortcut, which the grid leaves to the page.
	before := m.keys
	if result := m.page.Key(gfx.KeyEvent{Key: gfx.KeyRight, Modifiers: gfx.ModifierControl, Target: testDays[3].ID}); !result.Focus.IsZero() {
		t.Fatalf("Ctrl+Right = %+v, want it left to the page, which handles it", result)
	}
	if m.keys != before+1 {
		t.Fatalf("the page's Key was called %d times, once for Ctrl+Right and never for a key of the grid", m.keys)
	}
	// A click on the day Enter activates is what the page reads.
	drawClick(m.page, m.canvas, m.viewPage, testDays[4].ID)
	if !m.view.Clicked(testDays[4].ID) {
		t.Fatal("the click Enter asked for was not reported")
	}
}

// PageUp and PageDown change the month or the year, which the page shows: they
// reach Navigate with their intent, and without one they are left alone.
func TestViewReportsMonthAndYearPagingToNavigate(t *testing.T) {
	m := new(model)
	m.view.Options = testOptions()
	m.open(t)
	var commands []calendar.Command
	m.view.Navigate = func(command calendar.Command) gfx.EventResult {
		commands = append(commands, command)
		return gfx.EventResult{Handled: true}
	}
	key := func(key gfx.Key, modifiers gfx.Modifiers) gfx.EventResult {
		return m.page.Key(gfx.KeyEvent{Key: key, Modifiers: modifiers, Target: testDays[3].ID})
	}
	if result := key(gfx.KeyPageDown, 0); !result.Handled || !result.Repaint {
		t.Fatalf("PageDown = %+v, want it handled with a repaint", result)
	}
	key(gfx.KeyPageUp, gfx.ModifierShift)
	if len(commands) != 2 || commands[0] != (calendar.Command{Kind: calendar.CommandMoveMonths, Amount: 1}) ||
		commands[1] != (calendar.Command{Kind: calendar.CommandMoveYears, Amount: -1}) {
		t.Fatalf("Navigate got %+v, want next month then the year before", commands)
	}

	// A Navigate that leaves the key alone, as one for a view it does not
	// page, hands it on; so does no Navigate at all.
	m.view.Navigate = func(calendar.Command) gfx.EventResult { return gfx.EventResult{} }
	if result := key(gfx.KeyPageDown, 0); result.Handled {
		t.Fatalf("PageDown Navigate did not take = %+v, want it left to the page", result)
	}
	m.view.Navigate = nil
	if result := key(gfx.KeyPageDown, 0); result.Handled {
		t.Fatalf("PageDown without Navigate = %+v, want it left to the page", result)
	}
}

// The month and year views are grids too: an arrow moves the focused month.
func TestViewMovesTheFocusedChoiceInTheMonthView(t *testing.T) {
	var view calendar.State
	view.Options = calendar.Options{
		View: calendar.ViewMonth, MonthTitle: "October", YearTitle: "2026",
		Choices: []calendar.Choice{
			{ID: gfx.Item(71), Label: "Jan"}, {ID: gfx.Item(72), Label: "Feb"}, {ID: gfx.Item(73), Label: "Mar"},
			{ID: gfx.Item(74), Label: "Apr"}, {ID: gfx.Item(75), Label: "May"}, {ID: gfx.Item(76), Label: "Jun"},
		},
	}
	viewPage := func() { calendar.View("State", &view).Size(300, 260) }
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: viewPage, Theme: &theme})
	canvas := new(gfx.Canvas)
	draw(page, canvas, viewPage)
	key := func(key gfx.Key, target gfx.ID) gfx.EventResult {
		return page.Key(gfx.KeyEvent{Key: key, Target: target})
	}
	if result := key(gfx.KeyRight, gfx.Item(72)); result.Focus != gfx.Item(73) {
		t.Fatalf("Right in the month view = %+v, want March", result)
	}
	if result := key(gfx.KeyDown, gfx.Item(72)); result.Focus != gfx.Item(75) {
		t.Fatalf("Down in the month view = %+v, want May", result)
	}
	if result := key(gfx.KeyEnter, gfx.Item(72)); result.Activate != gfx.Item(72) {
		t.Fatalf("Enter on a focused month = %+v, want a click on it", result)
	}
	// The grid keeps one Tab stop: February once it is the focused choice.
	draw(page, canvas, viewPage)
	stops := 0
	for _, hit := range canvas.Hits() {
		if hit.Role == gfx.RoleGridCell && hit.Focusable && !hit.SkipTab {
			stops++
		}
	}
	if stops != 1 {
		t.Fatalf("the month view has %d Tab stops, want one", stops)
	}
}

// A warm repaint allocates nothing: the wrapper keeps its handlers and draw
// function, and the component keeps its own caches.
func TestWarmPaintAllocatesNothing(t *testing.T) {
	m := new(model)
	m.wire()
	m.open(t)
	if allocations := testing.AllocsPerRun(100, func() { draw(m.page, m.canvas, m.viewPage) }); allocations != 0 {
		t.Fatalf("warm paint allocated %v times, want 0", allocations)
	}
}

func BenchmarkViewPaint(b *testing.B) {
	m := new(model)
	m.wire()
	m.open(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		draw(m.page, m.canvas, m.viewPage)
	}
}
