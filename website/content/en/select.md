---
title: Select
description: A native menu whose value and open state belong to the application.
---

A select picks one value from a short list. The trigger keeps the current value visible; the menu opens over the page. Both the value and the open state are the caller's, so a page can restore a selection or close the menu when it moves on.

To draw your own trigger and options, use [`ui.SelectBase`](../../docs/custom-components/#customize-other-controls).

## Choose a value

Pass a pointer to the caller's string and the list to choose from. The label stays above the trigger and the placeholder shows while nothing is chosen.

```go
var renderer string
ui.Select(&renderer, []string{"Metal", "Direct3D", "Vulkan"}, nil).
    Label("Renderer").Placeholder("Select a backend")
```

When a fixed width matters, cap the control; otherwise it fills the row it is placed in.

```go
ui.Select(&renderer, []string{"Metal", "Direct3D", "Vulkan"}, nil).
    Label("Renderer").FillWidth().MaxWidth(280)
```

## Validation

`Invalid` marks a required value that is still missing. Mark the control, not the caption, so the trigger itself carries the state.

```go
ui.Select(&m.backend, backends, nil).
    Label("Renderer").Placeholder("Select a backend").
    Invalid(m.backend == "")
```

## Disabled

A disabled select keeps its label and current value visible but cannot open. `Small` fits a settings row that already has a tighter rhythm.

```go
ui.Select(&m.unavailable, backends, nil).
    Label("Unavailable").Placeholder("Backend unavailable").
    Disabled(true).Small()
```
