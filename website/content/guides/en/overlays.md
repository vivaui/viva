---
title: Dialogs, menus and popups
summary: Layers, focus scopes and dismissal, with a dropdown menu that closes on an outside press and a modal dialog.
order: 9
group: guides
---

Overlays are painted last, on a higher layer, and they change where input can go. In `ui` an overlay is declared in the page, in the place where it is open, and takes no room there. Viva gives every overlay three pieces.

- **A layer.** A popover and a dialog are painted over the page, and hits declared on them win over hits beneath.
- **A focus scope.** A dialog traps Tab inside itself while it is open, so nothing behind it can take keyboard focus; a popover keeps Tab among its own controls first. Both give the focus back to where it was as they close.
- **A dismiss identity.** The identity that reports a click when the user presses Escape or presses outside the overlay. A page (`ui.Popover`, `ui.Modal`) makes it and closes the overlay for you.

As everywhere in Viva, whether an overlay is open is your state. You declare it, or you do not.

<!-- example: overlay/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	menuOpen   bool
	dialogOpen bool
	status     string
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		actions := ui.Button("Actions").Outline()
		if actions.Clicked() {
			m.menuOpen = !m.menuOpen
		}
		ui.Text(m.status).Muted()

		// A popover hangs off its anchor while menuOpen is true. A press outside it
		// or Escape closes it, and the press goes on to what is under the pointer;
		// the focus goes back to the anchor.
		ui.Popover(actions, &m.menuOpen, ui.PopoverSpec{Width: 180, Align: ui.Start}, func() {
			if ui.Button("New file").Ghost().Clicked() {
				m.menuOpen, m.status = false, "Created"
			}
			if ui.Button("Delete…").Ghost().Color(ui.PageTheme().Danger).Clicked() {
				m.menuOpen, m.dialogOpen = false, true
			}
		})

		// A modal dims the page and keeps the keyboard while dialogOpen is true:
		// Escape, a press on the dim and the close button set it to false.
		ui.Modal(&m.dialogOpen, "Delete file?", ui.ModalSpec{Description: "This cannot be undone.", Width: 400}, nil, func() {
			if ui.Button("Cancel").Outline().Clicked() {
				m.dialogOpen = false
			}
			if ui.Button("Delete").Danger().Clicked() {
				m.dialogOpen, m.status = false, "Deleted"
			}
		})
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Overlays", Width: 640, Height: 360}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

## Popovers

`ui.Popover(anchor, &open, spec, body)` shows the panel `body` declares, hanging off `anchor`, while `open` is true, with shadcn's popover look. `spec` is a `ui.PopoverSpec`, whose zero value is the plain panel, for the side, the alignment, the width, the padding of its content and the margin it keeps from the window's edges (8 unless set) and `Instant` to open without the entrance motion, as a list appearing under the cursor as the user types. It opens below the anchor and flips above it when there is no room. Keep the trigger's `Box` (`actions := ui.Button(...)`) to anchor to it.

For a divider that spans the panel, set `NoPadding: true` on `ui.PopoverSpec` or `components.PopoverOptions`. This removes the inset up to the border. By default, `Padding: 0` uses the theme's `PadSurface`.

A press outside the panel or Escape sets `open` to false. The press then goes on to what is under the pointer, as a web popover's does, so one click on another button both closes the menu and presses that button. A press on the anchor only closes the panel, so a trigger that toggles `open` does not open it again in the same click. The focus goes back to where it was when the panel opened. `Popover` reports the paint that closed it; a panel that must stay open sets `open` back to true there.

It fades in sliding a few pixels away from its anchor and fades out the same way, with the theme's motion (none when `Theme.Transition` is zero); what is leaving is only a picture and takes no press. A popover shows in its window: one that must reach beyond the window's edges is a [window of its own](/en/docs/windows/).

The example's test checks all of it: a press at the far corner closes the menu, Escape closes it, and choosing Delete… closes it and opens the dialog.

## Popups (component authors)

`f.Popup()` is the piece popovers, selects and menus are built from for a component's own paint path: it takes no room in its container, is as big as its content, is kept inside the window and is painted over everything, and does nothing else. Place it with `BelowBox`, `AboveBox` or `BesideBox` for an element of the page, or with `At(x, y)`, `Below(rect, ...)` and `Above(rect, ...)` for a point or rectangle; it uses the side you ask for and flips to the other when there is no room. `Box.Rect()` is zero until the frame ends, which is why the `Box` variants exist. A context menu is a popup placed `At` the pointer, opened from `OnPointer` on a `PointerButtonSecondary` down; closing it is yours, with a window-sized `Hit` under it and `canvas.SetEscapeTarget`. Application pages use `ui.Popover`, `ui.Menu`, `ui.ContextMenu`, `ui.Select` and `ui.Combobox` instead.

## Dialogs

`ui.Modal(&open, title, spec, body, footer)` dims the window, paints a centered surface with the title and a close button, and keeps the keyboard while `open` is true. The title is required: it is the dialog's name for assistive technology. `body` declares the content and `footer` the buttons, which sit against the right edge in the order given; either may be nil, and the surface is as tall as the body needs. Escape, a press on the dim and the close button set `open` to false. The first control in the body takes the focus as the dialog opens (`ModalSpec.InitialFocus` names another), and the focus goes back to the control that opened it as it closes. `spec` is a `ui.ModalSpec`, whose zero value is the plain dialog, for a description, a size or no close button.

`ui.Dialog(ui.DialogSpec{...})` is the application-named form of the same dialog: `Scope` is the focus scope, `DismissID` the identity the dim and Escape report, `CloseID` the corner button's, and `InitialFocusID` the control that takes the focus. `dialog.Header(fn)` declares controls in the title row, `Body` the content and `Footer` the buttons; `Dismissed()` is true in the paint that delivers one of those clicks.

Set `ui.DialogSpec.CloseLabel` to give the × button a localized name for screen readers. The default is “Close dialog”. The icon stays the same.

## Selects and the rest

`ui.Select(&m.size, sizes, nil)` is a drop-down list: a `ui.SelectState` and a scope of its own in your model, and the list opens under the trigger, or above it when there is no room, painted over everything. `.DisabledOptions(flags)` takes a caller-owned `[]bool` indexed like the options: a true entry is dimmed, takes no click or focus and is skipped by type-ahead; `.XSmall()` makes a shorter trigger. Inside a dialog it opens above the dialog. Tooltips and other non-modal panels are popups that declare no dismiss identity, so they neither trap focus nor swallow outside presses. Combobox, command palette, menubar and navigation menu follow the same layer, scope and dismiss conventions; the [component catalog](/en/ui/dialog/) has a runnable example of each, and the [API reference](/en/api/components/) has every option.

## Entrance and exit

A dialog, a sheet, a drawer and the menus, popovers, tooltips and toasts of the component recipes fade and move in when you start painting them and out when you stop, as the shadcn classes `animate-in` and `animate-out` do. You keep nothing for it: stop declaring the dialog and the canvas draws its last frame out over the next 100 ms, without hit regions, a focus trap or an Escape target, so it never takes a press or the keyboard from what is under it. Painting it again while it leaves turns it around from where it is. It needs a stable identity (the dialog's `DismissID`, a menu's `DismissID` or `Scope`), a menu, select or combobox needs its `End()` call, and a theme whose `Transition` has no duration, reduced motion, or a runtime without a frame clock shows the final state at once.
