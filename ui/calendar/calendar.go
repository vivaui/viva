// Package calendar is the opt-in page control for the grids of package
// components: the days of one or more months, the months of a year, or a page
// of years. It wraps components.BeginCalendar in a ui.Control, so a page
// declares a calendar without calling the component itself:
//
//	cal := &calendar.State{Options: calendar.Options{
//	    Months: m.months, Weekdays: weekdays,
//	    MonthTitle: "October", YearTitle: "2026", MonthID: chooseMonth, YearID: chooseYear,
//	    PreviousID: previous, NextID: next,
//	    PreviousLabel: "Previous month", NextLabel: "Next month",
//	}}
//
// In the page's view:
//
//	calendar.View("Calendar", cal).FillWidth().MaxWidth(360)
//
// and once the page's Draw has returned:
//
//	if cal.Clicked(previous) {
//	    m.month--
//	} else if cal.Clicked(next) {
//	    m.month++
//	}
//
// The caller owns the months, the caption, the day identities and the
// navigation identities; the wrapper adds no date model and derives no dates.
// It paints through the component with exactly the identities the caller
// supplied, so a day, a caption toggle or a navigation click is read with
// Clicked, as for any canvas component: once the page has painted.
//
// The keys of the grid are the control's own: the arrows, Home and End move
// the focused cell and Enter and Space choose it or press the focused button.
// PageUp and PageDown reach Navigate, because the months they ask for are the
// page's to change. Every other key, the pointer and the wheel reach the
// optional callbacks.
//
// View gives the control the height of the grid its Options describe, so a
// page only sets its width; a Height after View replaces it. The State's
// Size, Small, Large and XSmall scale the cells and their labels.
//
// It is a separate package so an application that does not import it pays
// nothing for it. Keep a State in the model, beside the data it presents:
// its handlers and draw function are made once, so a warm paint allocates
// nothing. Do not copy a State after it has been declared.
package calendar

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

// Options is the caller-owned snapshot of what the view paints. It is
// components.CalendarOptions, named here so a page that declares a calendar
// reads through this package alone.
type Options = components.CalendarOptions

// Day is one caller-owned cell of a month's grid.
type Day = components.CalendarDay

// Month is one month of the day view: its name and its days.
type Month = components.CalendarMonth

// Choice is one month of the month view or one year of a page of the year
// view.
type Choice = components.CalendarChoice

// The views a calendar can show; Options.View is one of them.
const (
	ViewDay   = components.CalendarViewDay
	ViewMonth = components.CalendarViewMonth
	ViewYear  = components.CalendarViewYear
)

// Command is a request to change the month or the year the calendar shows,
// as PageUp, PageDown and Shift with them ask for one. Its Kind is
// CommandMoveMonths or CommandMoveYears and its Amount is -1 or 1.
type Command = components.CalendarCommand

const (
	CommandMoveMonths = components.CalendarCommandMoveMonths
	CommandMoveYears  = components.CalendarCommandMoveYears
)

// Direction is components.Direction, named here so a page that declares a
// calendar reads through this package alone.
type Direction = components.Direction

// Size is the size of a calendar's cells, in the sizes of the page's other
// controls; the zero value is the standard size.
type Size = style.Size

const (
	SizeMedium Size = style.SizeMedium
	SizeXSmall Size = style.SizeXSmall
	SizeSmall  Size = style.SizeSmall
	SizeLarge  Size = style.SizeLarge
)

// State is one calendar's snapshot and page control. Fill Options from the
// caller's typed data every paint; the callbacks stay as they are and are read
// when an event arrives.
type State struct {
	// Options is the complete application-owned snapshot painted next.
	// The wrapper does not modify it.
	Options components.CalendarOptions

	// Direction sets the reading direction of the grids. The zero value is
	// left to right; RTL starts the weeks, the choices and the navigation at
	// the right edge. Set it once; it stays while Options are refilled.
	Direction Direction

	// Navigate receives PageUp and PageDown, and Shift with them for a year:
	// they ask for another month or year, which is the page's to show. Return
	// Handled for a page it changed; a key it leaves unhandled goes on to Key.
	Navigate func(command Command) gfx.EventResult

	// Pointer receives every pointer event aimed at the control itself.
	Pointer func(gfx.PointerEvent) gfx.EventResult
	// Key receives the keys pressed while the control has the focus, except
	// the ones the grid handles itself.
	Key func(gfx.KeyEvent) gfx.EventResult
	// Scroll receives the wheel over the control. A nil callback leaves it to
	// the page.
	Scroll func(gfx.ScrollEvent) gfx.EventResult

	// size is what Size selected; Options are replaced every paint, so it
	// lives here.
	size     style.Size
	handlers ui.Handlers
	drawFn   func(*ui.DrawContext)
	prepared bool
	clicked  gfx.ID
	hadClick bool
}

// View declares the calendar. label names the control for assistive
// technology. Its height is the height of the grid its Options describe.
func View(label string, calendar *State) ui.Box {
	if calendar == nil {
		panic("calendar: View needs its State")
	}
	calendar.prepare()
	height := components.BeginCalendar(nil, *ui.PageTheme(), gfx.Rect{}, calendar.snapshot()).Bounds().Height
	return ui.Control(label, &calendar.handlers).Draw(calendar.drawFn).Height(height)
}

// Size scales the cells and their labels, as the size of a button scales it.
func (c *State) Size(size Size) *State {
	c.size = size
	return c
}

// Small selects the small cells.
func (c *State) Small() *State { return c.Size(SizeSmall) }

// Large selects the large cells.
func (c *State) Large() *State { return c.Size(SizeLarge) }

// XSmall selects the extra-small cells.
func (c *State) XSmall() *State { return c.Size(SizeXSmall) }

// snapshot is Options as the component paints them: with the size and the
// direction the State was given.
func (c *State) snapshot() components.CalendarOptions {
	options := c.Options
	options.Size, options.Direction = c.size, c.Direction
	return options
}

// Clicked reports whether the paint just made was an event pass delivering a
// click on id, one of the caller's own day or navigation identities. It is
// false in ordinary paints. The control learns the click in its draw, which
// runs after the page has laid its elements out, so ask it once the page has
// painted, after its Draw returned, or at the next paint; a read in the
// declaration right after View is one paint too early.
func (c *State) Clicked(id gfx.ID) bool {
	return c.hadClick && !id.IsZero() && c.clicked == id
}

func (c *State) prepare() {
	if c.prepared {
		return
	}
	c.prepared = true
	c.handlers.Pointer = c.pointer
	c.handlers.Key = c.key
	c.handlers.Scroll = c.scroll
	// The caller names the days and the buttons; the control claims them, so
	// their keys, pointer events and wheel reach it.
	c.handlers.Claims = c.owns
	c.drawFn = c.draw
}

func (c *State) pointer(event gfx.PointerEvent) gfx.EventResult {
	if c.Pointer == nil {
		return gfx.EventResult{}
	}
	return c.Pointer(event)
}

func (c *State) key(event gfx.KeyEvent) gfx.EventResult {
	if result, ok := c.gridKey(event); ok {
		return result
	}
	if c.Key == nil {
		return gfx.EventResult{}
	}
	return c.Key(event)
}

// gridKey is the keyboard model of the grid, the WAI-ARIA date picker keys:
// Enter and Space choose the focused cell or press the focused button, the
// arrows, Home and End move the focused cell, and PageUp and PageDown reach
// Navigate. The cell moved to receives the focus, so the next key names it.
func (c *State) gridKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release {
		return gfx.EventResult{}, false
	}
	target := event.Target
	if (event.Key == gfx.KeyEnter || event.Key == gfx.KeySpace) && c.owns(target) {
		return gfx.EventResult{Handled: true, Repaint: true, Activate: target}, true
	}
	if event.Modifiers&^gfx.ModifierShift != 0 {
		return gfx.EventResult{}, false
	}
	command, ok := components.CalendarCommandForKey(event.Key, event.Modifiers)
	if !ok {
		return gfx.EventResult{}, false
	}
	if command.Kind == components.CalendarCommandMoveMonths || command.Kind == components.CalendarCommandMoveYears {
		if c.Navigate == nil {
			return gfx.EventResult{}, false
		}
		result := c.Navigate(command)
		if !result.Handled {
			return gfx.EventResult{}, false
		}
		result.Repaint = true
		return result, true
	}
	options := c.snapshot()
	switch options.View {
	case components.CalendarViewMonth, components.CalendarViewYear:
		next, moved := components.CalendarChoiceFocusForKey(event.Key, c.Direction, options.View, options.Choices, target)
		if !moved {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true, Focus: next, FocusVisible: true}, true
	default:
		next, moved := components.CalendarFocusForKey(event.Key, c.Direction, options.Months, target)
		if !moved {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true, Focus: next, FocusVisible: true}, true
	}
}

// owns reports whether id is a cell or a button of the calendar that takes a
// click.
func (c *State) owns(id gfx.ID) bool {
	if id.IsZero() {
		return false
	}
	switch id {
	case c.Options.PreviousID:
		return !c.Options.PreviousDisabled
	case c.Options.NextID:
		return !c.Options.NextDisabled
	case c.Options.MonthID, c.Options.YearID:
		return true
	}
	for _, month := range c.Options.Months {
		for _, day := range month.Days {
			if day.ID == id {
				return !day.Disabled
			}
		}
	}
	for _, choice := range c.Options.Choices {
		if choice.ID == id {
			return !choice.Disabled
		}
	}
	return false
}

func (c *State) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if c.Scroll == nil {
		return gfx.EventResult{}
	}
	return c.Scroll(event)
}

func (c *State) draw(d *ui.DrawContext) {
	c.clicked, c.hadClick = d.Canvas.ClickTarget()
	components.BeginCalendar(d.Canvas, *d.Theme, d.Rect, c.snapshot()).Paint()
}
