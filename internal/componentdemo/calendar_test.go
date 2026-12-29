package componentdemo

import (
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

// The calendar's grid handles its own keys in the demo as on a page: an arrow
// moves the focused day, PageDown turns the month through Navigate, and Shift
// with it turns the year.
func TestCalendarKeyboardMovesTheDayAndTurnsTheMonth(t *testing.T) {
	state := newTestState(t, "calendar", "month")
	var canvas gfx.Canvas
	paintFrame(&canvas, state, testSize, time.Second, true)
	findHit(t, &canvas, calendarDay.At(0))
	if result := state.Key(gfx.KeyEvent{Target: calendarDay.At(0), Key: gfx.KeyRight}); !result.Handled || !result.FocusVisible || result.Focus != calendarDay.At(1) {
		t.Fatalf("Right = %+v, want the next day focused", result)
	}
	if result := state.Key(gfx.KeyEvent{Target: calendarDay.At(0), Key: gfx.KeyPageDown}); !result.Handled || state.values[0] != 1 {
		t.Fatalf("PageDown = %+v with month %d, want the month after", result, state.values[0])
	}
	if result := state.Key(gfx.KeyEvent{Target: calendarDay.At(0), Key: gfx.KeyPageUp, Modifiers: gfx.ModifierShift}); !result.Handled || state.values[0] != 1-12 {
		t.Fatalf("Shift+PageUp = %+v with month %d, want the year before", result, state.values[0])
	}
	// The month and year views are chosen in, not paged: the key is left.
	click(&canvas, state, calendarChooseYear)
	if state.values[3] != 2 {
		t.Fatalf("the year toggle opened view %d, want the years", state.values[3])
	}
	if result := state.Key(gfx.KeyEvent{Target: calendarYearChoice.At(0), Key: gfx.KeyPageDown}); result.Handled || state.values[0] != 1-12 {
		t.Fatalf("PageDown in the year view = %+v with month %d, want it left alone", result, state.values[0])
	}
}

// The caption toggles open the year and the month views, the arrows of the
// year view turn its page, and a chosen year or month returns to the days
// with the other part of the date kept. A click is answered once the page has
// painted it, so each step paints before the next one looks.
func TestCalendarViewsChooseAYearAndAMonthAndTurnTheYearPage(t *testing.T) {
	state := newTestState(t, "calendar", "views")
	var canvas gfx.Canvas
	paint := func() { paintFrame(&canvas, state, testSize, time.Second, true) }
	choose := func(id gfx.ID) {
		click(&canvas, state, id)
		paint()
	}
	paint()
	table := calendarDates
	shown := table.month(state.values[0])
	year, month := shown/12, shown%12

	if state.values[3] != 2 || !hasText(&canvas, table.years[table.yearPage(year, 0)*calendarYearsPerPage]) {
		t.Fatalf("the views example opens on view %d, want its page of years", state.values[3])
	}
	choose(calendarNext)
	if state.values[4] != 1 {
		t.Fatalf("the next arrow turned to page %d, want the page after", state.values[4])
	}
	chosenYear := (year/calendarYearsPerPage+1)*calendarYearsPerPage + 3
	choose(calendarYearChoice.At(3))
	if state.values[3] != 0 || state.values[4] != 0 || state.values[0] != int32(chosenYear*12+month-table.start) {
		t.Fatalf("a chosen year gave view %d, page %d and month %d, want the days of that year with the month kept", state.values[3], state.values[4], state.values[0])
	}

	choose(calendarChooseMonth)
	if state.values[3] != 1 {
		t.Fatalf("the month toggle opened view %d, want the months", state.values[3])
	}
	if next := findHit(t, &canvas, calendarNext); !next.Disabled || !findHit(t, &canvas, calendarPrevious).Disabled {
		t.Fatal("a year on show has a page to turn")
	}
	chosenMonth := (month + 3) % 12
	choose(calendarMonthChoice.At(chosenMonth))
	if state.values[3] != 0 || state.values[0] != int32(chosenYear*12+chosenMonth-table.start) {
		t.Fatalf("a chosen month gave view %d and month %d, want the days of that month", state.values[3], state.values[0])
	}
	// The month toggle opens its view; pressed again, it closes it.
	choose(calendarChooseMonth)
	choose(calendarChooseMonth)
	if state.values[3] != 0 {
		t.Fatalf("the open month view stayed open: view %d", state.values[3])
	}
}

// A range is picked with two clicks: the first opens it on its day, the
// second closes it, whichever of the two days comes first, and a click on a
// finished range starts the next one.
func TestCalendarPicksARangeWithTwoClicks(t *testing.T) {
	state := newTestState(t, "calendar", "range")
	var canvas gfx.Canvas
	paintFrame(&canvas, state, testSize, time.Second, true)
	demo := state.calendarDemo()
	day := func(index int) int32 { return demo.numbers[index] }
	click(&canvas, state, calendarDay.At(10))
	if state.values[1] != day(10) || state.values[2] != 0 {
		t.Fatalf("the first click gave %d to %d, want an open range on the day", state.values[1], state.values[2])
	}
	click(&canvas, state, calendarDay.At(13))
	if state.values[1] != day(10) || state.values[2] != day(13) {
		t.Fatalf("the second click gave %d to %d, want the range closed on that day", state.values[1], state.values[2])
	}
	paintFrame(&canvas, state, testSize, time.Second, true)
	if hit := findHit(t, &canvas, calendarDay.At(12)); !hit.Selected {
		t.Fatalf("a day inside the range = %+v, want it marked as part of the selection", hit)
	}
	click(&canvas, state, calendarDay.At(13))
	click(&canvas, state, calendarDay.At(10))
	if state.values[1] != day(10) || state.values[2] != day(13) {
		t.Fatalf("a range picked backwards gave %d to %d, want its days in order", state.values[1], state.values[2])
	}
	click(&canvas, state, calendarDay.At(20))
	if state.values[1] != day(20) || state.values[2] != 0 {
		t.Fatalf("a third click gave %d to %d, want the range started over", state.values[1], state.values[2])
	}
}

// A day the calendar blocks cannot be chosen: a click on one changes nothing.
func TestCalendarDoesNotChooseABlockedDay(t *testing.T) {
	state := newTestState(t, "calendar", "disabled")
	var canvas gfx.Canvas
	paintFrame(&canvas, state, testSize, time.Second, true)
	chosen, blocked := state.values[1], 0
	for _, day := range state.calendarDemo().days {
		if !day.Disabled {
			continue
		}
		blocked++
		if hit := findHit(t, &canvas, day.ID); !hit.Disabled || hit.Focusable {
			t.Fatalf("a blocked day = %+v, want it inert", hit)
		}
		click(&canvas, state, day.ID)
	}
	if blocked == 0 || state.values[1] != chosen {
		t.Fatalf("%d blocked days, and the chosen day %d became %d", blocked, chosen, state.values[1])
	}
}

func TestMonthGridsAreLazyAndShared(t *testing.T) {
	table := newCalendarDates(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	for i := range table.months {
		if table.months[i].grid != nil {
			t.Fatal("precomputed an unopened month")
		}
	}
	for _, i := range []int{0, table.start, table.start + 24, len(table.months) - 1} {
		want := newCalendarDateMonth(table.year+i/12, i%12+1)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				got := table.grid(i)
				if *got != want || got != table.grid(i) {
					t.Errorf("month %d was not shared or had different cells", i)
				}
			})
		}
		wg.Wait()
	}
}
