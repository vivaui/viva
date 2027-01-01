---
title: Custom components
summary: Build controls with your own appearance using Viva's keyboard, pointer and accessibility behavior.
order: 11
group: guides
---

## Choose how much to customize

- To change colors or control density across a page, set the [theme](../theming/) with `ui.PageConfig.Theme`.
- To adjust one built-in control, use its variant or options such as `Radius` and `FontSize`. To replace how a whole family of built-in controls draws on a page, use `ui.PageConfig.Styles`.
- To define your own appearance, use a `ui.*Base` control. You supply its surface, content and visual states. Viva supplies the control's interaction and accessibility semantics.

## Build a button on `ui.ButtonBase`

Pass the accessible name to `ui.ButtonBase` and add the visible label as a child. Give it a visible keyboard focus ring with `Focus`. A pointer click, Enter or Space goes through the same `Clicked()` check.

<!-- example: customcomponents/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	count int
}

func (m *model) page() {
	theme := ui.PageTheme()
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		button := ui.ButtonBase("Add one").
			Height(theme.Metrics.ControlHeight).PadX(14).Radius(gfx.RadiusFull).
			Background(theme.Card).Border(1, theme.Border).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Secondary)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Children(func() { ui.Text("Add one").Color(theme.CardForeground) })
		if button.Clicked() {
			m.count++
		}
		ui.Textf("Count: %d", m.count)
	})
}

func main() {
	m := &model{}
	window := app.Config{Title: "Custom button", Width: 320, Height: 180}
	if err := desktop.Run(window, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

Run `go run ./examples/guides/customcomponents` from the Viva checkout. Press Tab to focus **Add one**, then press Enter or Space to increment the counter.

## Customize other controls

- [`ui.CheckboxBase`](../../ui/checkbox/) and [`ui.SwitchBase`](../../ui/switch/) bind to a boolean. Draw the check mark or thumb from the control's state.
- [`ui.SliderBase`](../../ui/slider/) binds to a `SliderState`. Use `Fraction()` to position the thumb in your track.
- [`ui.SelectBase`](../../ui/select/) handles opening the list, moving through options with the keyboard and committing a selection. Use `Draw` on the select for the trigger. When `Popup()` returns an open list, use `Draw` on that box as well. `Part(i)` on the select gives you the bounds of option `i`.

When you need to define the input behavior as well as draw the surface, use [`ui.Control`](../declarative-layout/) with `ui.Handlers`.
