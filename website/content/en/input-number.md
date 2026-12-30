---
title: Input Number
description: Numeric input with step buttons and arrow keys, with a range and decimals.
---

Use the minus and plus buttons inside the right edge of the field or the Up and Down keys to change the value by one step. PageUp and PageDown move by ten steps. The page owns the value and the control clamps and formats it.

## Ranged

`Min` and `Max` bound the value. Typing commits on Enter or blur, and a number outside the range is clamped back.

```go
m.port = inputnumber.New().Min(1).Max(65535)
m.port.View("Port", &m.portValue).Width(200)
```

## Decimals and read-only

`Step(0.1)` sets the precision and the step together. `ReadOnly` shows the number without accepting edits.

```go
m.opacity = inputnumber.New().Step(0.1).Min(0).Max(1)
m.total = inputnumber.New().ReadOnly()
m.opacity.View("Opacity", &m.opacityValue).Width(200)
m.total.View("Total", &m.totalValue).Width(200)
```
