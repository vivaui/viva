---
title: Button
description: A control that triggers one action, with variants, modifiers, sizes, icons and states.
---

The button is the primary action control. Pick a variant by the priority of the action, then add a modifier or a size when the surface needs it.

To give a button your own appearance, start with [`ui.ButtonBase`](../../docs/custom-components/).

## Variants

`Default` is the ordinary action in a form or a dialog footer. `Primary` marks the one action the screen exists for; keep it to one per view. `Secondary` is the quieter filled button beside a primary one. `Danger`, `Warning`, `Success` and `Info` carry meaning; reach for them when the outcome is the point. `Ghost` and `Link` stay for toolbars and navigation, `Text` for an inline action that reads as part of a sentence.

```go
ui.Button("Default").Clicked()
ui.Button("Primary").Primary().Clicked()
ui.Button("Danger").Danger().Clicked()
ui.Button("Ghost").Ghost().Clicked()
ui.Button("Link").Link().Clicked()
```

## Modifiers

`Outline` drops the fill and keeps the variant's color on a rim; `Text` drops the surface entirely. Both stack on any variant.

```go
ui.Button("Primary outline").Primary().Outline().Clicked()
ui.Button("Danger outline").Danger().Outline().Clicked()
ui.Button("Primary text").Primary().Text().Clicked()
```

## Sizes

Four sizes: `XSmall`, `Small`, `Medium` and `Large`. Leaving the size unset uses `Medium`, so a row of plain buttons lines up with fields and other controls.

```go
ui.Button("XSmall").XSmall().Clicked()
ui.Button("Small").Small().Clicked()
ui.Button("Medium").Clicked()
ui.Button("Large").Large().Clicked()
```

## Icons

An icon can lead a label, and `IconOnly` drops the label for a square button. Keep an accessible name on an icon-only button: it is what a screen reader announces.

```go
ui.Button("More").Icon(moreIcon).Clicked()
ui.Button("More").Icon(moreIcon).IconOnly().Clicked()
```

## Loading

`Loading` replaces the icon with a spinner and keeps the button's width and hit area, so the layout does not jump while the action runs.

```go
ui.Button("Installing…").Primary().Loading(true).Clicked()
```

## Disabled

A disabled button keeps its label and stays in the accessibility tree, is skipped by Tab and cannot activate. A disabled button still says what it would do.

```go
ui.Button("Primary").Primary().Disabled(true).Clicked()
```
