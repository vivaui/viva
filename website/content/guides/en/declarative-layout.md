---
title: Declarative layout
summary: Describe a page with rows, columns, padding and growth instead of coordinates; package ui lays it out.
order: 7
group: guides
---

Slicing rectangles by hand (see Drawing and layout) is the lowest level of Viva, and it is right for a custom control. For a page of ordinary parts (a header, a form, a list row, a footer) it is a lot of arithmetic, and the arithmetic goes wrong when a label gets longer. The `ui` package lays a page out the way CSS flexbox does, from a description.

```go
func (m *model) page() {
	ui.Column().Pad(24).Gap(12).Children(func() {
		ui.Text("Title").FontSize(18).Bold()
		ui.Row().Gap(8).Justify(ui.End).Children(func() {
			ui.Button("Cancel").Outline()
			if ui.Button("Save").Clicked() {
				model.save()
			}
		})
	})
}
```

## The model

- `Row` lays children out left to right, `Column` top to bottom, `Stack` over one another.
- A child is as big as its content, or as `Width`, `Height` or `Size` say. `FillWidth`, `FillHeight` and `Fill` take all the room across a container, or share what is left along it.
- `Grow(n)` shares the free room along the container between the children that grow, in proportion. `Spacer()` is an empty child that grows.
- `Pad` and `Margin` take one number; `PadX` and `PadY` take two; `PadTop`, `PadRight`, `PadBottom` and `PadLeft`, and their `Margin` forms, take one side; `PadSides` and `MarginSides` take all four in the order top, right, bottom, left. A later call sets the sides it names. `Gap` is the space between children.
- Across a container children stretch by default; `Items(ui.Center)` centers them, `Self` does it for one child. Along it, `Justify(ui.Center)`, `ui.End` and `ui.Between` place what is left. `Center()` does both.
- `Basis(px)` is what an element starts from before free room is shared, and `WidthPercent` and `HeightPercent` take a share of the container. `MinWidth`, `MaxWidth`, `MinHeight` and `MaxHeight` bound a size; room a capped element cannot take goes to the others, as in CSS, so `Grow(1).MaxWidth(470)` beside a `Spacer()` keeps what follows against the far edge.
- `Items(ui.Baseline)` lines a Row's children up on their first line of text, so a large heading, a small caption and a button sit on one baseline. A `Text` shrinks and clips before a fixed-size sibling does.
- `Background`, `Radius`, `Border`, `Shadow` and `Clip` style a container. On a control such as an `Input`, `Select` or `Button`, `Radius` and `FontSize` give that control its own corner radius and text size, and a `Height` on a `Button` is how tall the button is painted.
- `Paragraph(text, maxLines)` is text that wraps to the width it gets, so a longer label makes the row taller and pushes what follows down. `LineHeight` sets its leading. A paragraph its container does not stretch asks for the width of its widest line, so a word no line is wide enough for, such as a long URL or path, runs out over the edges of what holds it; `OverflowWrap(ui.OverflowWrapAnywhere)` makes it ask for the room it is given instead and break that word between whole characters (never inside an emoji sequence or a letter with its marks) where it does not fit. While the text fits, nothing changes.
- `Grid(minCell)` fits as many equal columns as the width allows and wraps onto new rows.
- `Flow()` is a Row that wraps: children of their own widths go left to right and start a new line when the next one does not fit, as CSS's `flex-wrap` does. Each line shares its room as a Row does, so `Grow` and `Justify` apply to every line alone, and `Items` lines the children up within their line. `Gap` is the space between children and between lines, unless `LineGap` sets the latter. Tags, chips and toolbars that wrap are Flows.
- `Scroll(offset)` is a clipped column taller than itself. You own the offset (the wheel arrives in `Config.OnScroll`); after `End`, `Content()` is how tall the children are, so the offset can be clamped.

Controls are the ones in `components`, with the same look: `Button` (with `Outline`, `Ghost`, `Secondary`, `Destructive`, `Small` and the other variants), `Checkbox`, `Switch`, `Icon`, `Divider`. `Clicked()` is read where the control is declared: it is true in the one paint that delivers the click. A Checkbox or Switch in a fixed slot can be made to target that slot with `.HitExact()`. Any element can be made a pointer target with `Hit(id, label)`; what it looks like under the pointer, pressed and focused is declared with `Hover`, `Pressed` and `Focus` (below).

## Pages

The page API is the same layout with the bookkeeping of a page done for you. Every element is a function of `ui`; containers take their children in a function, and controls take the value they change. Nothing is named by you, and a page imports `ui` alone: colors, geometry and the theme are re-exported there (`ui.RGB`, `ui.Rect`, `ui.Theme`), and package `gfx` underneath holds the canvas, input events and keys:

```go
func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		ui.TextField(&m.name, "Name", "Your name")
		ui.Switch(&m.sync, "Sync over SSH")
		ui.Choice(&m.theme, themes, nil)
		if ui.Button("Save").Clicked() {
			m.save()
		}
	})
}

desktop.Run(app.Config{Title: "Settings", Width: 480, Height: 320}, ui.PageConfig{View: m.page})
```

`ui.Choice` and `ui.Tabs` are one tab stop each: Left and Right (Up and Down for vertical tabs) move to the next enabled option, wrapping, and choose it; Home and End go to the first and last.

A click flips `m.sync` in the paint that delivers it, the first time the control is asked (`Clicked`, `Changed`) or else when the page ends, so reading `m.sync` before that sees the value from before the click and a `Disabled` written after the control still holds. `Choice`, `Tabs` and `Select` take a value of any comparable type and write it as they are declared: disable them with an `if`, not a `Disabled` after them. `Tabs` and `Select` also honor a chained `Disabled` for input, `Choice` does not; the `if` is the reliable form. `TextField` needs no `Config.TextInput`: the page's `Config` gives the platform the editor of each field it declared, and passes any other focused field to the provider the configuration already had. `Popover` and `Modal` open while a `*bool` is true and set it to false when dismissed (see [Dialogs, menus and popups](/en/docs/overlays/)). `Box.NativeView` gives a page of the system's web engine the room of an element.

An element is named by where it is: its kind and its number among the elements of that kind in its container. Three things refine that:

- A control bound to a value is named by that value's address, and the name follows the value when it moves: a field shown above a password field does not take the password's focus, and filtering a list keeps each checkbox's focus on its row. A copy (`v := m.items[k]; ui.Checkbox(&v, ...)`) works too: it keeps the name of its place, so write the copy back after the call. A control inside `ui.Key` or named with `ui.Part` keeps that name whatever it is bound to, so copies that trade addresses between paints, as copies into one scratch slice do when rows move, do not trade the controls' focus.
- Inside `ui.Key(item.ID)` or `ui.KeyInt(id)`, elements are numbered within that row, so a row's buttons follow it when rows come, go or move. Keys are reused two paints after their row is gone. A loop whose rows hold a `Button` keys its rows; `viva vet` reports one that does not. `Text`, `Icon`, `Spacer` and the other leaves have no identity and take no name: give the Key or Part to the row around them (a dev build stops on a leaf given one, and `viva vet` reports it).
- While the user holds a button (presses it, or it has the focus), a paint in which another button took its place does not deliver the press, and the focus is given up.



### Text fields and custom controls

`ui.TextArea(&m.notes, label, placeholder)` is a field of several rows. A control of your own (a terminal, an editor, a canvas the user draws on) is `ui.Control(label, &m.handlers)`: an empty, focusable element you paint with `Draw`, whose `Handlers` receive its keys, presses, wheel and, for `gfx.RoleTextField` or `gfx.RoleTerminal`, the platform's typing and input methods through `Text`; no identity is declared and the window dispatches nothing. A control with several interactive parts (the stars of a rating, the nodes of a graph) declares them as it draws, with `Handlers.Parts().At(i)` as their identities: a key, a press or the wheel on a part reaches the same `Handlers` with the part as the event's `Target`, and a printable key typed while the control has the focus reaches `Key` with its `Text`.

### Focus groups and control bases

`.FocusGroup(ui.FocusHorizontal)` on a row or column makes the controls inside one Tab stop with the arrow keys between them, as a toolbar's are; `.FocusOrder` gives a custom grid the row and column order it needs. The controls without their look are `ui.ButtonBase`, `CheckboxBase`, `SwitchBase`, `ToggleBase`, `RadioBase`, `TabBase`, `SliderBase`, `SelectBase` and `TextFieldBase`: bound and keyed like their dressed forms, for a design of your own.

### Field focus and tooltips

`ui.TextField(...).AutoFocus()` takes the focus as the field appears (once: the user's choice stays), and `.Submitted()` is true in the paint that delivers Enter in it; `.Secure()` makes it a password field. `.Tooltip("Delete")` gives a control the tip shown while the pointer rests on it, which is also its description.

### Menus, search fields and context menus

`ui.Menu(anchor, &m.menu, func(menu *ui.MenuItems) { ... })` is shadcn's dropdown menu of actions: `menu.Item("Rename").Clicked()` reads one as a button is read, the arrows move between items, typing a letter goes to the item it begins, and choosing one closes the menu. `menu.Sub("Move to", func(to *ui.MenuItems) { ... })` is an item with a submenu beside it, which opens as the pointer rests on the item, on a click, or on Right, Enter or Space with its first item focused; Left goes back, Escape closes every menu, and choosing in it closes them all. `menu.Item("Model").Description("What answers")` adds a second line under an item, `menu.Item("Rename").ID()` is the row's identity for anchoring a part or context menu, `menu.WidthRange(140, 320)` bounds the menu's width, `menu.Above()` opens it over the anchor, for a trigger along the bottom of a panel, and `menu.Beside()` to its right, for a row of a list or popup whose menu should leave the rows under it in sight. `ui.Combobox(&m.zone, zones, Zone.String, "Time zone")` takes Select's arguments and a label, and filters the choices as the user types into it, with the platform's input methods. `.Clearable()` gives it a button that clears the choice, `.Empty("No zone matches")` is what its list says when nothing matches, and `.Creatable("")` offers what was typed as a new choice ("Create dev"), which `.Created()` reports for the application to add. A multi-select with removable chips is the opt-in `ui/multiselect` package: `picker := multiselect.New(&m.tags)`, then `picker.View(multiselect.Spec{Label: "Tags", Options: tagOptions, Removes: tagRemoves}).FillWidth()`; importing it is what links it, so applications that do not use it pay nothing. Hierarchical paths use the opt-in `ui/hierarchypicker` package the same way: `state := hierarchypicker.NewState(paths)`, `picker := hierarchypicker.New(state)`, then `picker.View(hierarchypicker.Spec{Label: "Group", OptionIDs: groupOptions}).FillWidth()`; `state.Value` is the full chosen path. A Button takes an icon before its label with `.Icon(plus)`, or alone with `.IconOnly()`. `ui.ContextMenu(row, func(menu *ui.MenuItems) { ... })` opens the same items at the pointer on a secondary press of `row`, or under it on Shift+F10; items take an `.Icon`, the keycaps of a shortcut with `.Keys(ui.Primary, "c")` (shown only: the shortcut is a `Shortcut` where its action is), and `.Checked` or `.Chosen` to be a checkbox or a radio item. A search field is a TextField with `.Icon(search)` before its text and `.Action(cross, "Clear")`, a small button at its end that `.ActionClicked()` reads.

### Drawers

`ui.Drawer(&m.open, "Host", ui.DrawerSpec{Side: ui.DrawerLeft, Size: 320}, body, footer)` slides a panel in from an edge, as shadcn's Sheet: with an empty title the body has the whole panel, and `NonModal` leaves the keyboard on the page behind it; `Swipe` adds a handle at its inner edge, and a drag on it moves the panel toward its edge, closing it when dragged past half its size or thrown, sliding it back otherwise. `Inset` keeps the drawer and its dismiss target out of a strip the page does not own, such as a title bar.

### Trees

`ui.Tree(&m.tree, n, label, content)` is a List of the visible rows of the application's tree, with `TreeState.Node` describing each (its depth, whether it is a branch and open); the arrows move, open and close, and the tree reports `Toggled()` and `Chosen()` for the application to act on. Typing the start of a row's name moves to it. With `TreeState.CanDrop` set, rows can be dragged onto one another (before, into or after a row, as `CanDrop` allows), and `Dropped()` reports the drop; move the rows in `c.After`, since the paint reporting it is still declaring them. `state.RowID(i)` is the identity of visible row i (`DisclosureID(i)` its chevron's, and `ListState` has `RowID` too), for giving a row the focus or finding its hit.

### Drag and drop

Any other box can drag and drop with a `ui.DragState` kept in the model: `ui.Row().Hit(ui.ID(), "Group").DragSource(&m.drag)` makes a box a source, and `.DropTarget(&m.drag, m.accepts, m.drops)` makes one a target. The page follows the press, the short distance that makes it a drag, and the target under the pointer; `m.drag.Dragging()`, `Source()`, `Target()` and `At()` paint the gesture, `accept(source, target)` decides, `drop(source, target)` runs on release, and Escape lets go. A press that does not move is still a click. Inside a `ui.Control`'s `Draw`, a card of a custom grid is declared as a part with `d.Canvas.Hit(part, r)` and becomes a source and target of the same state with `d.DragSource(&m.drag, part, r)` and `d.DropTarget(&m.drag, part, r, accept, drop)`, so one control carries many draggable parts with stable identities; a target part needs no Hit. Keep the callbacks in the model and declare the boxes every paint, not in a `Memo`.

### Toasts

Toasts are a `ui.Toaster` kept in the model: `m.toaster.Show("Saved", "", ui.ToastSuccess)` puts one up, and `ui.Toasts(&m.toaster)`, declared once and last, paints them and takes each down after five seconds, asking for one frame when the next is due and none while nothing is up. `ShowAction(title, description, kind, "Undo")` gives one a button, whose press `m.toaster.Acted()` reports after `Toasts` and which takes the toast down; a `ui.ToastLoading` toast spins and stays until `m.toaster.Done(id, "Uploaded", "", ui.ToastSuccess)` replaces it; `Toaster.Position` puts the stack in another corner or centered (`ui.ToastTopCenter`).

### Shortcuts

A keyboard shortcut is declared where it acts, as a click is read: `if ui.Shortcut(ui.Primary, "s") { m.save() }` is the page's (Primary is Command on macOS, Control elsewhere), and `list.Shortcut(0, "delete")` on a container or control acts only while the focus is in it, the innermost of nested ones winning. A chord without Primary, Ctrl or Alt is left to a field or terminal being typed in, and while a Popover, Modal, Menu, or Select or Combobox list is open the page's own shortcuts wait.

### Lists

`ui.List(&state, n, row)` declares only the rows on screen of a list of `n`, each as tall as its content, and scrolls it; `row` gets a `ui.ListRow` whose `Element` is the row's container to style and whose `C` declares what is in it, and `ListState.Key` names rows by an item's ID. A click chooses a row and the arrows, Home, End and Page Up and Down move between them, with the choice in `state.Selected()` and `state.Changed()` reporting that the user made one; Enter or a double click is `state.Submitted()`; `ListState.Label` makes typing the start of a row's text move to it. Set `ListState.Selection` to a `ui.Selection` to let the user choose several (Primary-click adds or removes a row, Shift extends, Primary+A chooses all). `ScrollTo`, `ScrollIntoView`, `ScrollToEnd`, `Visible` and `AtEnd` move and read the scroll position, and `box.ClickModifiers()` and `box.DoubleClicked()` say how a click on any element came. A row's `Element` is a Row, so an icon, a name and a size lie side by side. `ListState.Header` marks rows that head a section: the heading of the section at the top stays there while its rows scroll under it, until the next one pushes it away (give it a background; headings are not chosen, focused or typed to, and the keys pass over them). `ListState.Reorder` lets the user drag rows to another place, the chosen ones when the row dragged is one of them, and calls it with the rows and the row they go before; the list shows where they would go and scrolls near its edges, and Escape lets go. `ListState.RowWidth` makes the rows at least that wide: where they are wider than the list it scrolls sideways too (the horizontal wheel, or the wheel with Shift), and where they are not they grow to its width, as the columns of a table do; a header above the list follows the rows with `box.ScrollWith(&state)` on its content: give it the rows' width, and put it in a container of the header's height that clips.

### Element state and memoization

`ui.State[T]("open")` is an element's own small state (whether its menu is open), found by its name in its container and kept while the container is declared. `ui.Memo(fn)` (named by a `Key` before it, or by its place) copies the part `fn` declares from the last paint while no tracked value (`Var`) it read has changed, declaring it again when one does, or when it is hovered, focused, animated or resized. `ui.MemoOn(*row, fn)` also compares a plain value. A list's rows are `ui.Each`'s, which gives each row such a part by itself; see Cost below.

A settings struct can have its form written for it. Tag the fields and run `viva form` (from `//go:generate go tool viva form`): it writes `viva_form.go` with `func (v *Settings) Form() ui.Box`, plain page code with no reflection:

```go
type Settings struct {
	Name   string         `form:"Name" placeholder:"Your name"`
	Sync   bool             `form:"Sync over SSH"`            // a Switch; "Sync,checkbox" for a Checkbox
	Theme  Theme            `form:"Theme" choices:"themes,Theme.String"`
	Size   string           `form:"Size,select" choices:"sizes"`
	Volume ui.SliderState `form:"Volume"`
}
```

`choices` names a package-level slice and, for options that are not strings, the function that names one. A field with no `form` tag gets nothing; a tag on a type it has no control for is an error that says which types it knows.

The fleet page of `examples/guides/page` (a choice, a scroll area with eight rows each holding a checkbox, a progress bar and a button) declares, lays out and paints in 9.8 µs on an Apple M2 Pro, and allocates nothing once warm.

How a long list is written decides what a change to one of its rows costs. A plain loop declares, lays out and paints every row: at 10,000 rows of a label and a button, about 6 ms on an Apple M2 Pro. `ui.Each` straight in a `ui.Scroll()` declares the row that changed and the rows near the view, and keeps the room of the others without laying them out: about 0.3 ms. In `ui.Scroll().Lazy()` it does not declare the far rows at all: about 0.2 ms. A loop of `ui.Memo` parts copies the rows that did not change but still runs the loop and keeps an element for every row, about 2.7 ms, so a long list is an `Each`. Moving the pointer over any of them costs about 15 µs, whatever the list's length, and none of them allocates (`go test ./ui -run '^$' -bench 'Scale'`).

<!-- example: page/main.go -->
```go
// Fleet check written as a page: a filter, a list of hosts with checkboxes, a
// progress bar and a button, written without naming a control.
//
// Each checkbox writes into the host it shows, and is named by that host's field,
// so filtering the list moves no focus or click from one host to another.
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type host struct {
	name    string
	addr    string
	item    string
	handled bool
}

type model struct {
	hosts  []host
	filter string
	scans  int
}

var filters = []string{"All", "Open", "Handled"}

func newModel() *model {
	return &model{filter: "All", hosts: []host{
		{name: "edge-01", addr: "10.0.4.11", item: "Disable password auth"},
		{name: "edge-02", addr: "10.0.4.12", item: "Rotate host key"},
		{name: "build-01", addr: "10.0.8.3", item: "Pin to ed25519"},
		{name: "build-02", addr: "10.0.8.4", item: "Restrict agent forwarding", handled: true},
		{name: "db-primary", addr: "10.0.9.2", item: "Close port 22 to the world"},
		{name: "db-replica", addr: "10.0.9.3", item: "Enable key-only login", handled: true},
		{name: "jump-01", addr: "10.0.1.5", item: "Set a login grace time"},
		{name: "nas-01", addr: "10.0.12.7", item: "Upgrade OpenSSH"},
	}}
}

func (m *model) matches(h *host) bool {
	switch m.filter {
	case "Open":
		return !h.handled
	case "Handled":
		return h.handled
	}
	return true
}

func (m *model) handled() int {
	n := 0
	for i := range m.hosts {
		if m.hosts[i].handled {
			n++
		}
	}
	return n
}

func (m *model) page() {
	ui.Column().Fill().Pad(22).Gap(14).Children(func() {
		ui.Text("Fleet check").FontSize(26).Bold()
		ui.Text("SSH posture across the hosts this workstation reaches.").FontSize(13).Muted()
		ui.Choice(&m.filter, filters, nil)

		// The list takes the room left over, so the footer stays on screen.
		ui.Scroll().Grow(1).Gap(8).Children(func() {
			for i := range m.hosts {
				if h := &m.hosts[i]; m.matches(h) {
					m.row(h)
				}
			}
		})

		handled, total := m.handled(), len(m.hosts)
		ui.Progress(float32(handled) / float32(max(total, 1))).FillWidth()
		ui.Row().FillWidth().Gap(10).Items(ui.Center).Children(func() {
			ui.Textf("%d of %d handled", handled, total).FontSize(12).Muted().Mono()
			ui.Spacer()
			ui.Textf("scanned %dx", m.scans).FontSize(12).Muted().Mono()
			if ui.Button("Scan again").Clicked() {
				m.scans++
			}
		})
	})
}

// row is one host: a component of the page's own, written as Viva's elements are.
func (m *model) row(h *host) {
	theme := ui.PageTheme()
	ui.Row().FillWidth().Pad(12).Gap(12).Radius(10).Items(ui.Center).Background(theme.Card).Children(func() {
		if h.handled {
			ui.Text("ok").FontSize(11).Color(theme.Success)
		} else {
			ui.Text("open").FontSize(11).Color(theme.Danger)
		}
		ui.Column().Grow(1).Gap(2).Children(func() {
			ui.Row().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(h.name).FontSize(14).Bold()
				ui.Text(h.addr).FontSize(12).Muted().Mono()
			})
			item := ui.Text(h.item).FontSize(12)
			if h.handled {
				item.Muted()
			}
		})
		// The checkbox writes into the host; the bar above derives itself from the
		// hosts on the next paint.
		ui.Checkbox(&h.handled, "").Label(h.name)
	})
}

func main() {
	if err := desktop.Run(app.Config{Title: "Viva fleet", Width: 460, Height: 560}, ui.PageConfig{View: newModel().page}); err != nil {
		log.Fatal(err)
	}
}
```

`ui.Scroll()` keeps its offset by the area's own name; `.ScrollState()` on it (or on the area a `ui.List` or `ui.Tree` returns) has `Offset`, `Content` and `Viewport` as of the last layout, and moves it by program with `ScrollTo` and `ScrollToEnd`, for instance to bring the selected row into view. Ask for it in each paint rather than keeping the pointer: an area a paint does not declare forgets its offset. `Following()` says whether the area is attached to its end now, and `Prepend(delta)` keeps the rows a reader is looking at in place when content above them is added or removed; a List's `RowOffset(row)` gives the row's top for anchoring. `ScrollState.Key` applies the arrow, page and Home/End keys to the area when the page gives it the keyboard, and `BarGeometry(bounds, barSize)` computes the tracks and thumb for an application that paints its own scrollbar.

`.Sideways()` makes the area scroll left and right as well: its children keep the width they ask for, the widest sets how wide the content is, and they are all laid out as wide as that, or as the area where it is wider, so a row of tabs keeps its tabs' widths and a highlighted row runs the whole width. A `Paragraph` does not wrap there. As with its height, the area's width is the one it is given (a `Row` needs `Grow`), not its content's. The horizontal wheel, or the wheel with Shift held, moves it, and the state has `OffsetX`, `ContentWidth`, `ViewportWidth`, `MaxX` and `ScrollToX`. `.Scrollbars()` draws thin bars over the edges the content overflows; the pointer drags them, and a press beside a thumb brings it there. `.ScrollbarValues(vertical, horizontal)` gives the bars the values assistive technology reads.

```go
ui.Scroll().Grow(1).Sideways().Scrollbars().Children(func() {
	for _, line := range m.lines {
		ui.Text(line).Mono()
	}
})
```

A custom layout is `ui.CustomLayout(&m.masonry)`: the container's in-flow children are measured and placed by a `ui.Layout` kept in the model. `MeasureWidth` and `MeasureHeight` say how wide and tall the content wants to be; `PlaceWidth` and `PlaceHeight` give every child its extent and origin. The page keeps identities, focus, hits, clipping and absolute children; the layout owns the children's sizes and positions. `PlaceHeight` may also move a child horizontally once heights are known—a masonry chooses its columns there; the page moves the child's subtree with it and places its popups again from the new anchor. Wrap it in `Scroll`, `List` or `Tree` for scrolling and virtualization, and do not declare it inside a `Memo`.

`ui.PageBounds()` and `ui.Canvas()` give the page's rectangle and canvas, for measuring text or components and reading pointer and focus state; declare and paint through the page. `ui.Part("word")` gives the next element a name of yours, which a test or the headless driver can use. An application window is one page: `desktop.Run` or `Configure` wires its input, and a pane is a keyed container in that page, not a second `Page`. `ui.Dialog(ui.DialogSpec{...})` declares a dialog with targets the application names itself when `Modal`'s generated ones do not fit. Application code does not reach the engine underneath the page; component authors have their own guide.

The fleet page of `examples/guides/page` (a choice, a scroll area with eight rows each holding a checkbox, a progress bar and a button) declares, lays out and paints in 9.8 µs on an Apple M2 Pro, and allocates nothing once warm; a list of a thousand keyed rows costs 0.75 ms. With each row in a `Memo` a list of two hundred rows costs 87 µs instead of 271 µs, and 37 µs with the whole list in one; the copies keep the last paint's commands, about 0.5 MB for those two hundred rows (`go test ./ui -bench 'Fleet$|Rows1000|Rows200'`).

## States and effects

An element that has an identity looks different while the pointer is over it, while it is held down and while the keyboard has it. Each state is a `Look`: a value that lists only what changes, built with the same words as the element (`Background`, `Border`, `Color`, `Ring`, `Shadow`, `Opacity`).

```go
ui.Row().Pad(8).Radius(8).Hit(ui.ID(), "Open").Transition().
	Hover(ui.Look{}.Background(theme.Hover)).
	Pressed(ui.Look{}.Background(theme.Muted)).
	Focus(ui.Look{}.Ring(3, theme.Ring))
```

`Focus` applies when the focus is meant to be seen (after a key, not after a click); a `Hit` is focusable unless `HitWith` says `SkipFocus`. The looks combine field by field in the order Focus, Hover, Pressed, so a focused row that is hovered shows the ring of one and the fill of the other. `Transition()` fades between them over the theme's motion (`TransitionWith` takes another); while nothing changes it schedules no frames. `StateFrom(row)` makes an element follow the state of another, so what is inside a row can change with the row: `ui.Icon(edit).Opacity(0).StateFrom(row).Hover(ui.Look{}.Opacity(1))` is an icon that appears when its row is hovered. The row's state takes in what the row holds, as CSS's `:hover` and `:focus-within` do, so the icon stays while the pointer is on a button in the row or the keyboard is on it; `row.StateWithin()` gives the same state to code that declares more or less. A row with no action of its own takes the pointer with `HitWith(ui.ID(), "", gfx.HitOptions{Presentational: true})`, which adds no tab stop.

Four effects have no state of their own. `Ring(width, color)` draws a line around the outside of the element without taking room, as a focus ring does. `Opacity(v)` fades the element and everything in it, controls included; it stays laid out and clickable at 0, and an `Image` is not faded. `Gradient(angle, from, to)` and `GradientStops(angle, stops...)` fill the element, corners included, with a linear gradient, over its `Background` and under its `Border`; the angle is in degrees clockwise from up, as in CSS, and `ui.ToRight`, `ui.ToBottomRight` and the others name the common ones.

## Fields and overlays

`ui.FormField(&m.proxyField, "Proxy").FillWidth().Children(func() { ... })` is a form row: the title, and the one control its children declare, in the control slot `components.BeginField` uses and at the same rhythm. Keep the `ui.FormFieldState` in the model beside the value; the field neither binds the value nor labels the control. In a fixed row it fills the row's height; on its own it is as tall as `BeginField` reserves (a title, the control, a description and an error). A Select's or Combobox's list may leave the field's bounds.

`ui.Overlay(ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: r})` is an application overlay: a floating page region painted after the page on a band below Viva's menus and dialogs, with no dismissal, backdrop or focus trap. `ui.LayerPaneChrome` is for chrome over the workspace; `ui.LayerDrag` is for a drag ghost or drop indicator. Its children are page elements, with hits and Tab on the band. Its empty surface lets presses through unless you declare a `Canvas.Block` over it (Block stops presses only; route the wheel yourself). Two overlapping overlays on one band can interleave their shapes and text, so use different bands or keep them apart.

```go
ui.Overlay(ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: sidebar}).Children(func() {
	ui.Slot().Fill().Draw(func(d *ui.DrawContext) { d.Canvas.Block(d.Rect) })
	ui.Column().Fill().Children(func() { /* rows */ })
})
```

## Tables

`ui.Table` is a virtualized table: it reads only the visible rows from a `ui.TableSource` (or a `ui.TableRows`, a `[][]string`), keeps a fixed header while its body scrolls, and reports what the user did. The data and its order stay in the application: the table paints the sort arrow, and the application sorts the source after `HeaderClicked`.

<!-- example: table/main.go -->
```go
// A table of servers: a fixed header, sortable columns, one selected row and a
// body that scrolls under the header when the window is short.
package main

import (
	"log"
	"sort"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	table   ui.TableState
	servers ui.TableRows // in the order they were added
	rows    ui.TableRows // in the order the table shows them
}

func newModel() *model {
	m := &model{servers: ui.TableRows{
		{"web-01", "Running", "eu-west"},
		{"web-02", "Running", "us-east"},
		{"db-primary", "Degraded", "eu-west"},
		{"cache", "Stopped", "us-east"},
	}}
	m.sortRows()
	return m
}

// page declares the table. A header click sorts the rows by that column, up, then
// down, then back in their own order; a row click and the arrow keys select a row, and the table keeps the selection and the scroll
// position itself.
func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		ui.Text("Servers").FontSize(20).Bold()
		table := ui.Table(&m.table, ui.TableSpec{
			Source:  &m.rows,
			Striped: true,
			Columns: []ui.TableColumn{
				{Title: "Name", Width: 200, Sortable: true},
				{Title: "State", Width: 120, Sortable: true},
				{Title: "Region", Sortable: true},
			},
		})
		if column, ok := table.HeaderClicked(); ok {
			m.table.SortBy(column)
			m.sortRows()
		}
		if row := m.table.Selected(); row >= 0 {
			ui.Text("Selected: " + m.rows[row][0]).Muted()
		}
	})
}

// sortRows orders the rows by the column the table reports as sorted, or in their
// own order when none is. The table paints the arrow; the application owns the
// data and its order.
func (m *model) sortRows() {
	m.rows = append(m.rows[:0], m.servers...)
	column, descending, ok := m.table.Sort()
	if !ok {
		return
	}
	sort.SliceStable(m.rows, func(i, j int) bool {
		less := m.rows[i][column] < m.rows[j][column]
		if descending {
			return !less
		}
		return less
	})
}

func main() {
	if err := desktop.Run(app.Config{Title: "Servers", Width: 720, Height: 480}, ui.PageConfig{View: newModel().page}); err != nil {
		log.Fatal(err)
	}
}
```

<!-- example: layout/main.go -->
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
	saved bool
	notes bool
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		ui.Text("Deploy settings").FontSize(18).Bold()
		ui.Text("Where the build goes when it passes.").Muted()
		ui.Divider()
		ui.Row().Items(ui.Center).Gap(8).Children(func() {
			ui.Text("Notify the team")
			ui.Spacer()
			ui.Switch(&m.notes, "Notify the team")
		})
		ui.Spacer()
		ui.Row().Gap(8).Justify(ui.End).Children(func() {
			ui.Button("Cancel").Outline()
			if ui.Button("Save").Clicked() {
				m.saved = true
			}
		})
	})
}

func newConfig(m *model) app.Config {
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.page, Theme: &theme})
	return desktop.Configure(page, app.Config{Title: "Layout", Width: 420, Height: 220})
}

func main() {
	var canvas gfx.Canvas
	if err := app.RunCanvas(newConfig(&model{}), &canvas); err != nil {
		log.Fatal(err)
	}
}
```
