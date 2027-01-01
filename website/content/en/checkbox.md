---
title: Checkbox
description: A caller-owned choice that can stand alone or in a group.
---

A checkbox is an explicit, revisitable choice. The caller keeps the value; the control only draws it and reports clicks. Use it when the choice is independent of its neighbours, and a radio group when exactly one option must win.

To draw your own checkbox, use [`ui.CheckboxBase`](../../docs/custom-components/#customize-other-controls).

## Single

One checkbox is enough for a consent or a preference that applies on its own.

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.terms, "").Hit(ui.ID(), "Accept terms of use")
    ui.Text("Accept terms of use").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```

## Multiple

Independent choices live in separate values, not in a group. Each row reads and writes its own bit.

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.lineNumbers, "").Hit(ui.ID(), "Show line numbers")
    ui.Text("Show line numbers").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.formatOnSave, "").Hit(ui.ID(), "Format on save")
    ui.Text("Format on save").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```

## Validation and disabled

`Invalid` marks a required box that is still unchecked; the message belongs next to the control. `Disabled` keeps the value visible and stops changes, whether the box is checked or not.

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.required, "").Hit(ui.ID(), "Required: accept terms of use").
        Invalid(!m.required)
    ui.Text("Required: accept terms of use").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.disabledOff, "").Hit(ui.ID(), "Disabled · Unchecked").Disabled(true)
    ui.Text("Disabled · Unchecked").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```
