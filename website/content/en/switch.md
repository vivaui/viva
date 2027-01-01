---
title: Switch
description: A controlled setting with a bounded transition.
---

A switch changes a setting that takes effect immediately; the caller owns the value and the transition runs on the frame clock. Use a switch for "on from now on", and a checkbox for "include this in what I am about to submit".

To draw your own track and thumb, use [`ui.SwitchBase`](../../docs/custom-components/#customize-other-controls).

## Controlled

The value is a plain bool the page keeps. Clicking flips it; nothing else does.

```go
ui.Switch(&m.notifications, "Desktop notifications")
```

## Sizes

`Small` is for dense toolbars and settings lists that already have tight rows. Leaving the size out keeps the default.

```go
ui.Row().Gap(12).Children(func() {
    ui.Switch(&m.normal, "Default size")
    ui.Switch(&m.compact, "Compact size").Small()
})
```

## Enabled and disabled

A disabled switch keeps its on/off state visible so the setting still reads, but it cannot change.

```go
notifications, off, on := false, false, true
ui.Switch(&notifications, "Desktop notifications")
ui.Switch(&off, "Disabled · Off").Disabled(true)
ui.Switch(&on, "Disabled · On").Disabled(true)
```

## Shapes, text and icons

The default thumb is round. `SwitchType` gives a rounded square or a line, `SwitchText` writes inside the track, and `SwitchIcons` puts a mark on the thumb.

```go
ui.Switch(&m.round, "Round").SwitchType(ui.SwitchTypeRound)
ui.Switch(&m.line, "Line").SwitchType(ui.SwitchTypeLine)
ui.Switch(&m.checked, "Icons").SwitchIcons(checkIcon, crossIcon)
```
