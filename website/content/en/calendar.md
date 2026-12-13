---
title: Calendar
description: "A calendar whose month snapshots and selection the application owns: one or more months, the months of a year, or a page of years."
---

A calendar lays the months the application gives it out in seven columns, side by side when there are several, or shows the twelve months of a year or twenty years to a page. The months, the selected days and the visible range all come from the caller, so navigation is a state change, not a request: the page replaces the snapshot in `calendar.Options` and the calendar only paints it. Its height is the grid it shows; the page gives it a width.

## Single day

`Months` are the months to show, each with its `Days` in weeks of seven. Each `Day` carries `Selected`, `Today`, `Outside` and `Disabled`; the page builds them and swaps them when the month changes. `MonthTitle` and `YearTitle` with IDs are the month and the year toggle; without IDs they are text.

```go
previous, next := tree.ID(page, "previous"), tree.ID(page, "next")
month, year := tree.ID(page, "month"), tree.ID(page, "year")
cal := &calendar.State{Options: calendar.Options{
    Months:     []calendar.Month{{Title: "October 2026", Days: october}},
    Weekdays:   [7]string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"},
    MonthTitle: "October", YearTitle: "2026", MonthID: month, YearID: year,
    PreviousID: previous, NextID: next,
    PreviousLabel: "Previous month", NextLabel: "Next month",
}}
calendar.View("Calendar", cal).FillWidth().MaxWidth(360)
```

The calendar learns a click in its draw, which runs after the declaration, so the page reads its clicks once its `Draw` has returned:

```go
switch {
case cal.Clicked(previous):
    m.month--
case cal.Clicked(next):
    m.month++
}
```

At the ends of the visible range, `PreviousDisabled` and `NextDisabled` stop the arrows.

## Month and year views

Pressing the month or the year in the caption has the page set `View` to `ViewMonth` or `ViewYear` and fill `Choices` with twelve months or twenty years; `Active` marks the current one. A chosen choice returns to the days with the other half of the date kept. In the year view the arrows turn whole pages of years.

```go
cal.Options.View = calendar.ViewYear
cal.Options.Choices = years // twenty calendar.Choice values
cal.Options.ChoicesLabel = "Years"
cal.Options.PreviousDisabled = m.yearPage == 0
cal.Options.NextDisabled = m.yearPage == m.lastYearPage
```

```go
for _, choice := range cal.Options.Choices {
    if cal.Clicked(choice.ID) {
        m.showYear(choice)
    }
}
```

## Date range

A range is marked with `RangeStart`, `RangeMiddle` and `RangeEnd`: solid ends joined by a band. The page keeps the two days and puts them in order when the second is clicked.

```go
for i := range october {
    day := octoberDates[i]
    october[i].RangeStart = day.Equal(m.start) && !day.Equal(m.end)
    october[i].RangeMiddle = m.start.Before(day) && day.Before(m.end)
    october[i].RangeEnd = day.Equal(m.end)
}
```

## Disabled dates

A `Disabled` day is dimmed and inert: no hover, no click, and Tab and the arrows step over it. The rule is the page's, such as weekends and a fixed span of dates.

```go
october[i].Disabled = date.Weekday() == time.Saturday || date.Weekday() == time.Sunday
```

## Multiple months

However many months `Months` holds, that many grids the calendar paints side by side under one pair of arrows. Each captions its grid with its own `Title`, with `Year` after it on the same line, the pair centered as a whole; without a `Year` the name stands alone. A month too narrow for both keeps the name rather than drawing the two over each other. Tab reaches one day of them all.

```go
cal.Options.Months = []calendar.Month{
    {Title: "October", Year: "2026", Days: october},
    {Title: "November", Year: "2026", Days: november},
}
calendar.View("Calendar", cal).FillWidth().MaxWidth(640)
```

## Sizes

`Small`, `Large` and `XSmall` scale the cells and their labels; unset, a day is as tall as a control of the standard size. Set it on the `State` once: replacing `Options` does not clear it.

```go
cal.Small()
calendar.View("Calendar", cal).FillWidth().MaxWidth(360)
```

## Keyboard

The calendar handles the keys of its grid itself: Tab reaches one day, the arrows move through the visible months, Home and End go to the ends of the week, and Enter and Space choose the focused day or press the focused button. PageUp and PageDown change the month, with Shift the year; which month to show is the page's, so they reach `Navigate`:

```go
cal.Navigate = func(command calendar.Command) gfx.EventResult {
    months := command.Amount
    if command.Kind == calendar.CommandMoveYears {
        months *= 12
    }
    m.month += months
    return gfx.EventResult{Handled: true}
}
```

## Reading direction

With `Direction` set to `components.RTL`, the weeks, the choices and the arrows start at the right edge, and Left and Right trade places.

```go
cal.Direction = components.RTL
```
