---
title: Slider
description: Single-value and range sliders whose values the caller keeps.
---

A slider picks a number by position instead of typing it. The value — or, for a range, both thumbs — is the page's state; dragging, the arrow keys and clicking the track all report the change, and the page formats the labels.

To draw your own single-value slider, use [`ui.SliderBase`](../../docs/custom-components/#customize-other-controls).

## Volume

```go
volume := ui.SliderState{Value: 40}
ui.Slider(&volume).Range(0, 100).Step(10).Label("Volume")
```

## Price range

`ui.RangeSlider` takes two caller-named thumbs; each thumb gets its own ID, label and value text.

```go
price.Low, price.High = 20, 80
price.LowLabel, price.HighLabel = "Minimum price", "Maximum price"
price.LowID, price.HighID = lowerID, upperID
ui.RangeSlider(&price)
```

## Direction and disabled

`Vertical()` stacks the slider for a mixer-like control; `Disabled(true)` keeps the value and the thumb visible and removes interaction.

```go
ui.Slider(&volume).Vertical().Height(160)
ui.Slider(&fixed).Disabled(true)
```
