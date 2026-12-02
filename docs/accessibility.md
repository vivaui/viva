# Accessibility

Viva keeps a semantic tree apart from the scene (`internal/semantic`) and hands
each platform a flat list of `platform.AccessibilityNode`s in paint order, in
`Frame.Accessibility`, whenever it changes. The adapters turn it into what the
system's assistive technology reads, and turn what the technology asks for back
into `platform.AccessibilityRequest`s, which `app` carries out through the same
paths a key or a click takes (`app/accessibility.go`).

## What a node carries

Role, bounds, name (`Label`), `Value`, `Hint`, `Description`, the states
(`Focused`, `Disabled`, `Checked`, `Mixed`, `Selected`, `Expanded`,
`ReadOnly`, `Secure`), `Focusable`, `Expandable`, a heading `Level`, `PosInSet`
and `SetSize`, a `Live` setting, a numeric `Range` for sliders and labelled
progress bars, `MultiSelectable` for a list whose items can be chosen several at
once, the `Sort` of a column header (`gfx.SortNone`, `SortAscending`,
`SortDescending`), and, for the focused text field, its `Selection` in code
points.
Components set the extras through `gfx.HitOptions` (and
`Canvas.ContainerWithOptions` for regions).

What a node can do follows from its role and state (`AccessibilityNode.Patterns`),
so every platform offers the same set. A node with no `ID` is a region
(heading, status, list); it names nothing to act on. Containment is geometric
(`platform.AccessibilityContainer`): the list, grid, menu or menu bar whose
bounds hold the node.

A progress bar declares only a read-only range: it is not focusable and offers no
press, increment or set-number request. `ui.Progress(c, fraction).Label("Uploading")`
exposes one; a `Progress` with no `Label` declares no node at all, so it keeps
taking no pointer or focus from the row that holds it.

## Requests

| Request | Press | Focus | Increment / Decrement | SetNumber | SetText | SetSelection |
|---|---|---|---|---|---|---|
| Carried out as | focus, then a completed click (`Clicked`) | focus | Up / Down on the focused slider | Home / End / Up / Down | a native text event over the whole text | a native selection event |

A field with no native editor, a read-only or secure field, and a disabled
control refuse. While a modal holds the focus trap, a node outside it is left
out of the tree and a request that still names it (queued or held from before
the modal opened) is refused. Each repaint a request causes is presented in
order.

## Platforms

| | macOS | Windows | Linux | Web |
|---|---|---|---|---|
| API | NSAccessibilityElement | UI Automation providers | AT-SPI on the accessibility bus | ARIA on a hidden DOM mirror |
| Actions | press, increment, decrement, focus, set value, set selected text range | Invoke, Toggle, Value, RangeValue, SelectionItem, Selection, ExpandCollapse, Text | Action, Value, Text, EditableText, Component.GrabFocus | the browser's own |
| Events | focus change, live-region announcement | focus, property changes, text changed / selection changed, live region changed, structure | state-changed, property-change, children-changed, text-changed, caret-moved, announcement | the browser's own |

A progress bar maps to `NSAccessibilityProgressIndicatorRole` on macOS, UIA's
`ProgressBar` control type (50012) on Windows, `ROLE_PROGRESS_BAR` on AT-SPI and
`role="progressbar"` on Web; its 0–100 range is exposed as a read-only
`RangeValue`.

### Tables

`ui.Table` declares its body as a list (`RoleListBox`, named by the element's
`Label`) and each row as an option whose `Selected` is whether it is chosen, so a
table reads as a native list view's details mode does. The list is
`MultiSelectable` when the table has a `TableState.Selection`. A sortable
column's header is a `RoleColumnHeader` that presses like a button and carries
the sort:

| | macOS | Windows | Linux | Web |
|---|---|---|---|---|
| Column header | `AXButton`, subrole `AXSortButton` (as an `NSTableView` header) | `HeaderItem` (50035), Invoke | `ROLE_COLUMN_HEADER`, action `click` | `role="columnheader"` |
| Sort direction | `AXSortDirection` ascending, descending or unknown | `AriaProperties` `sort=ascending`/`descending`/`none`; `ItemStatus` `ascending`/`descending` while sorted | object attribute `sort` (`ascending`/`descending`/`none`); `AttributesChanged` when it changes | `aria-sort`, left off while unsorted |
| Several items chosen | not exposed: AppKit has no such attribute | `Selection.CanSelectMultiple` | state `MULTISELECTABLE`; `state-changed` when it changes | `aria-multiselectable` |
| Item chosen | `AXSelected` | `SelectionItem.IsSelected` | state `SELECTED` | `aria-selected` |

Cost when nobody is listening:

- Windows builds no element until a client first asks (`WM_GETOBJECT`), keeping
  only the newest slice header; once a client exists it raises events only while
  `UiaClientsAreListening`.
- Linux asks the session bus once, at the first window, whether accessibility is
  on. If the desktop has the service but it is off, one idle D-Bus connection
  waits for it to be switched on (no thread, no timer); if the service is absent
  nothing is kept. `VIVA_ACCESSIBILITY=0` skips the question.
- macOS elements are rebuilt when the tree changes, as before.

## Limits

- The tree is flat in paint order. A client sees containers (lists, grids, menus)
  as parents on Linux; Windows and macOS list every node under the window.
- Text ranges are in code points. For a terminal that publishes its selected
  text and visible row bounds, Windows `GetBoundingRectangles` returns one
  screen rectangle per visible selected row. `GetVisibleRanges` returns the
  selected excerpt if any of its rows are visible, and an empty array if all
  its rows are offscreen. Partially visible excerpts have no per-character
  bounds or offsets for just the visible part. Other fields and AT-SPI
  character extents report the field's rectangle. `RangeFromPoint` reports the
  caret. A line is a hard line
  (up to `\n`); text navigation does not expose soft-wrapped rows.
- AT-SPI sentences are lines. `Selection` pattern support is for lists only. A
  client reads which items are chosen and whether several can be, but selecting
  an item, `AddToSelection` included, presses it, which chooses it alone as a
  plain click does; adding to or taking out of a choice of several is the
  keyboard's (Shift and Primary with the arrows, Control+Space, Primary+A).
- No `Table`/`Grid` patterns, no `Drag`, no `Transform`; no Windows UIA on
  arm64 (the callbacks need a floating-point thunk that exists for amd64 only).
- The `viva dev` reload worker does not carry requests from assistive technology.

## Testing

A test reads the tree with `Driver.Accessibility` (`headless.Session.Access`,
`AccessByRole`, `AccessByName`) and makes requests with `Driver.PerformAccess`
(`Session.PerformAccess`), which takes an `app.AccessRequest`: `AccessPress`,
`AccessFocus`, `AccessIncrement`, `AccessDecrement`, `AccessSetNumber`,
`AccessSetText` or `AccessSetSelection`. It calls the handler a window's
platform adapter calls, so modal, disabled, read-only and role refusals are
the ones a screen reader meets. `Session.LocateNode` finds a node by the
headless selector (`button:Save`, `id:home/save`, a name) without hit testing,
so a covered node, or one a modal hides, is still named and its refusal
observed:

```go
save, _ := session.LocateNode("button:Save")
handled, err := session.PerformAccess(app.AccessRequest{Node: save.ID, Action: app.AccessPress})
```

The line protocol has the same requests as `access press|focus|increment|decrement SEL`,
`access set SEL VALUE` (a number on a slider, text on a field) and
`access select SEL START END`, answered `ok handled` or `ok refused`.

## Verification

- Pure logic (roles, states, patterns, text units, the AT-SPI object model and
  signals, the host's off cost) runs under `go test` on every host.
- Windows 11 (software rendering): an external `System.Windows.Automation` client read the
  tree, called Invoke, Toggle, RangeValue.SetValue, Value.SetValue, ExpandCollapse
  and the Text pattern (document range, selection, `Move` by word, `Select`), and
  received focus, property, text-changed and text-selection-changed events.
  Live-region delivery was not observed by a client (the managed client has no
  such event).
- Linux KDE/X11 VM: `libatspi` (PyGObject `Atspi`) listed the application, walked
  its tree with roles, interfaces, states and screen extents, called
  `DoAction`, `Value.set_current_value`, `EditableText.set_text_contents`,
  `Text.set_selection`, `Component.grab_focus`, and received state, property,
  text, caret and announcement events. Switching accessibility on after the
  application started was picked up. Orca itself was not run.
- macOS: the Objective-C compiles and the staging of UTF-16 selections is tested;
  VoiceOver was not run, and no window was opened.
