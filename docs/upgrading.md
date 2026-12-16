# Upgrading an application

How to move an application to a newer Viva, and what each release changed in a
way that needs a call-site edit.

## Why this page exists

A Go module picks a version, not a range. An application that has not been
updated for a while jumps straight to the newest tag, so the incompatible change
it meets may be several releases back. Reading only the newest release notes is
not enough: the `apidiff` sentence in one release's notes compares that release
with its own predecessor, not with whatever the application is on.

## Incompatible changes

Newest first. This guide covers the incompatible changes documented here from
v0.2.2 through v0.6.0 and in v0.6.8, v0.6.9, v0.6.12, v0.7.0 and v0.7.1, including package moves as well
as removed members and changed signatures. Read every entry newer than the
application's current version, together with the corresponding [release
notes](releases/). For a target between or newer than those, also check its
intervening release notes; this page is not a promise that other releases only
add API. Releases before v0.2.2 are not covered: the release-note archive begins
there.

### v0.7.1 - button variants and sizes use the gpui vocabulary

`Default` is now the neutral base button and `Primary` the emphasized action;
`Danger`, `Warning`, `Success` and `Info` carry the semantic colors, and
`Outline` and `Text` are modifiers that combine with any variant instead of
variants of their own.

| Before | After |
| --- | --- |
| `components.ButtonDestructive`, `Button.Destructive(label)` | `ButtonDanger`, `Button.Danger(label)` |
| `components.ButtonDestructiveOutline`, `Button.DestructiveOutline(label)` | `Button.Outline().Danger(label)` or `Button.Danger(label).Outline()` |
| `ButtonOutline`, `Button.Outline(label)` | `Button.Outline().Default(label)` |
| `ui.ButtonDestructive`, `ui.Button("x").Destructive()` | `ui.ButtonDanger`, `ui.Button("x").Danger()` |
| `ui.Button("x").DestructiveOutline()` | `ui.Button("x").DangerOutline()` |
| `ui.Button("x").Variant(ui.ButtonOutline)` | `ui.Button("x").Outline()` |
| `base.Box.Destructive()` | `base.Box.Danger()` |
| `base.Box.DestructiveOutline()` | `base.Box.DangerOutline()` |
| `buttongroup` `Destructive()` / `DestructiveOutline()` | `Danger()` / `DangerOutline()` |

`components.Button.Outline()` is now a modifier on the button value
(`components.Button{}.Outline().Danger("Delete")`) rather than a paint method,
and `ui/buttongroup`'s `Outline()` applies the modifier to the last declared
action whatever its variant.

The middle size is a step on a scale rather than a default: `style.SizeDefault`
is `style.SizeMedium`, and `components.ButtonSizeDefault` (and the other
`…SizeDefault` constants in `components` and `ui`) become `…SizeMedium`. The
phase argument of `components.ButtonContent.Phase` and
`components.ButtonLoadingPainter` changes from `uint8` to `float32`.

The default theme's primary is neutral (near-black in light, near-white in
dark); `gfx.LightThemeBlue` and `gfx.DarkThemeBlue` keep the former Vega blue,
and `gfx.Theme.Info` joins the theme colors with a `Primary` fallback.

### v0.7.1 - a calendar takes months and choices

`components.CalendarOptions.Days` is removed. A day view takes
`Months []CalendarMonth`, each with its `Title`, optional `Year` and `Days`;
the month and year views take `Choices []CalendarChoice`.

```go
// Before
opts := calendar.Options{MonthTitle: title, Weekdays: weekdays, Days: days}
// After
opts := calendar.Options{
	Months:   []calendar.Month{{Title: title, Days: days}},
	Weekdays: weekdays,
}
```

`Calendar.DayBounds` now takes a month and a day index, and
`CalendarFocusForKey` walks `[]CalendarMonth` instead of `[]CalendarDay`.
`ui/calendar` exposes the same types as `calendar.Month` and `calendar.Choice`.

### v0.7.1 - `SingleInstance` hands over a `Launch`

`singleinstance.SingleInstance` and `SingleInstanceWithOptions` pass a
`Launch` to the handler instead of a bare `[]string`:

```go
// Before
singleinstance.SingleInstance(id, os.Args, func(args []string) { open(args) })
// After
singleinstance.SingleInstance(id, os.Args, func(launch singleinstance.Launch) {
	open(launch.Args)
})
```

`Launch.Elevated` reports whether the requesting process runs with an elevated
administrator token, so the handler can refuse a handoff from a lower-privileged
process.

### v0.7.0 - a page declares without `ui.C`

Element functions no longer take the page's `C` first: a page is declared
through a context the window thread holds while it declares, so `ui.Text(c,
"x")` becomes `ui.Text("x")`, and a component of an application's own drops
the parameter the same way. What was a method on `c` is a function of `ui`,
and calling one outside a declaration or paint panics with the call site:

| Before | After |
| --- | --- |
| `c.Theme()` | `ui.PageTheme()` |
| `c.Canvas()` | `ui.Canvas()` |
| `c.Key(k)`, `c.KeyInt(n)`, `c.Part(name)` | `ui.Key(k)`, `ui.KeyInt(n)`, `ui.Part(name)` |
| `c.After(fn)` | `ui.After(fn)` |
| `c.Bounds()` | `ui.PageBounds()` |
| `c.TitlebarInsets()`, `c.SizeClass()`, `c.AtLeast(bp)` | `ui.TitlebarInsets()`, `ui.SizeClass()`, `ui.AtLeast(bp)` |
| `ListRow.C` | nothing: declare the row with `ui.*` directly |
| `MenuItems.ContentPage(h, func(c ui.C, r ui.Rect))` | `MenuItems.ContentPage(h, func(r ui.Rect))` |

`ui.Key` and `ui.Canvas` are now those functions, so the types they used to
alias are written `gfx.Key` and `*gfx.Canvas`. Work that runs later, in a
goroutine or a posted function, reads the canvas or theme into a variable
first: the context is gone by the time it runs.

```go
// Before
func (m *model) page(c ui.C) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, "Hosts").Color(c.Theme().Muted)
	})
}

// After
func (m *model) page() {
	ui.Column().Gap(8).Children(func() {
		ui.Text("Hosts").Color(ui.PageTheme().Muted)
	})
}
```

### v0.7.0 - windows are hosted by `ui/desktop`

Package `ui` no longer imports `app`, so a page, a component and a test of
either link none of the platform runtime. Hosting a page in a window moved to
`ui/desktop`: `ui.Run`, `ui.Configure`, `ui.OpenWindow`, `ui.OpenFiles`,
`ui.OpenFileOptions`, `ui.FileFilter` and `ui.ErrOpenCanceled` become the
same names in `desktop`, and `ui.Application(c)` becomes
`desktop.Application()`. The clipboard a control writes (formerly
`base.ClipboardText`, `base.SetClipboardText` and `base.SetPrimarySelection`)
and the window-thread check now come from the page's host, `ui.Host`, which
`desktop` sets.

### v0.7.0 - work reaches the window thread through `Application.Delivery`

`Application.Post`, `ContentWindow.Post` and `Invalidator.Post` are gone.
`Application.Delivery()` returns the one path work takes to the thread that
owns the windows: `Delivery.Post(fn)` queues fn to run there and reports
whether it was accepted, and `Delivery.PostLatest` keeps only the newest of a
stream of updates. A
`Delivery` refuses work once its application has ended, so a goroutine that
outlives the window posts nothing.

```go
// Before
application.Post(func() { m.status = status })

// After
application.Delivery().Post(func() { m.status = status })
```

### v0.7.0 - `ui.Memo` follows what it read

`ui.Memo(c, value, fn)` declared its part again when `value` changed. `ui.Memo(fn)`
now declares again when a tracked `Var` or `Derived` that fn read changes, and
`ui.MemoOn(value, fn)` is the old form for a part that also reads plain
values, compared with `==`. A list's rows are `ui.Each(items, key, row)`, which
in a scroll area lays out only the rows that changed and those near the view;
`Scroll().Lazy()` declares only those rows.

```go
// Before
ui.Memo(c, m.revision, func() { m.table(c) })

// After
ui.MemoOn(m.revision, func() { m.table() })
```

### v0.7.0 - smaller default progress bar

`ui.ProgressHeight` is 4 instead of 6: a progress bar is thinner by default,
in step with the value text it can now show beside it.

### v0.6.12 - a `ui.Table`'s checkboxes are its multiple selection

`TableSpec.Checked` and `TableState.CheckedChanged` are gone. A table chooses
several rows with `TableState.Selection`, a `*ui.Selection` of row indexes, as a
`ListState.Selection` does: Shift and Primary with a click or the arrow keys,
and Primary+A. `TableSpec.Checkboxes` shows that Selection as a leading column
of checkboxes, so a ticked row and a chosen one are the same; `Changed` reports
ticks as well as clicks and keys.

```go
// Before
ui.Table(&m.table, ui.TableSpec{Source: &m.rows, Columns: cols, Checked: &m.ticked})
if m.table.CheckedChanged() { ... }

// After
m.table.Selection = &m.ticked
ui.Table(&m.table, ui.TableSpec{Source: &m.rows, Columns: cols, Checkboxes: true})
if m.table.Changed() { ... }
```

A click on a row of such a table now chooses that row alone, as it does in a
list of several; it used to leave the ticks alone.

### v0.6.12 - a sorted `ui.Table` header unsorts on its third click

`TableState.SortBy` on the column already sorted descending now leaves no column
sorted (ascending, descending, unsorted), where it used to go back to ascending.
An application that orders its rows after `HeaderClicked` puts them back in their
own order when `Sort` reports `ok == false`.

### v0.6.9 - `app.StartFileDrag` no longer reports the effect

`StartFileDrag` returns only an error: the effect the target took is the
platform's own and is not reported, because the Windows drag blocks until the
drop while macOS and Linux return once the drag is running. Code that read the
effect must stop reading it.

### v0.6.9 - `desktop.Configure` routes files dragged from the system

`desktop.Configure` now sets the window's `OnFileDrop`: it gives the files to the
`FileDropState` area (`Box.DropFiles`) under them, then to the `OnFileDrop` you
passed when no area is there. An application that sets its own `OnFileDrop` and
declares no area sees the same events as before. `ui.Host` has an `OnFileDrop`
field for a host that calls `Page.Attach` itself.

### v0.6.9 - a `ui.Table` column carries its own title and sort flag

`TableSpec.Headers` and `TableSpec.Sortable` are removed; each `TableColumn` has a
`Title` and a `Sortable` instead, so adding, dropping or reordering a column is one
edit rather than three slices that must stay the same length.

- `Columns: cols, Headers: []string{"Name", "Age"}, Sortable: []bool{true, false}`
  becomes `Columns: []ui.TableColumn{{Title: "Name", Width: 160, Sortable: true},
  {Title: "Age"}}`.
- A table none of whose columns has a `Title` has no header row.
- A table given `Headers` and no `Columns` shared its width between the columns.
  Write one `TableColumn{Title: ...}` per column, with no `Width`: a table none of
  whose columns has a width shares its own width equally, and leaves the slice you
  declared as you wrote it.
- `components.Table` is unchanged: it still takes `Header(headings)` separately and
  ignores `Title` and `Sortable`.

### v0.6.9 - identity options and required specs

The `...ID` and `...With` twins of a control are removed; each control has one
function.

- `ui.TextFieldID`, `ui.TextAreaID`, `ui.RadioID`, `ui.SelectID` and
  `ui.ColorPickerID` are removed. The identity goes at the end of the plain
  function as an option, which is optional and costs no allocation:
  `ui.TextFieldID(id, &m.query, "Search", "")` becomes
  `ui.TextField(&m.query, "Search", "", ui.WithID(id))`, and the others
  move `id` the same way. A `*string` given to `ui.TextArea` can now be named too.
- `ui.PopoverWith` is now `ui.Popover`, and `ui.ModalWith` is now `ui.Modal`; both
  take their spec before the body, as `ui.Drawer` does. The old plain forms gain a
  spec: `ui.Modal(&open, title, body, footer)` becomes
  `ui.Modal(&open, title, ui.ModalSpec{}, body, footer)`, and
  `ui.Popover(anchor, &open, body)` becomes
  `ui.Popover(anchor, &open, ui.PopoverSpec{Align: ui.Start}, body)`. The plain
  popover lined up with the anchor's start; a zero `PopoverSpec` centers it, so
  write `Align: ui.Start` to keep the old look.

### v0.6.8 - `desktop.Run` takes a `PageConfig`, and four more signatures

A program that follows the guides on `main` before v0.6.8 does not compile
against v0.6.7: the guides describe the signatures below. Moving to v0.6.8 makes
them match.

- `desktop.Run(config, m.page)` becomes `desktop.Run(config, ui.PageConfig{View: m.page})`.
  `Theme`, `Styles` and the rest of the page's settings now go in the same
  `PageConfig`, so a one-window program no longer needs `NewPage`, `Configure`
  and `RunCanvas`.
- `app.TitlebarInsets()` is removed: the insets differ per window and per moment
  (none in full screen or under a system titlebar). Read them in the page with
  `ui.TitlebarInsets()`, or from `Canvas.TitlebarInsets` in a custom painter.
- `ui.AlertDialog(spec)` becomes `ui.AlertDialog(&open, spec)` and returns
  `true` on the paint where the confirming action was chosen, as `ui.Modal`
  opens on a `*bool`. `PopoverWith(anchor, spec, &open, onClose)` becomes
  `PopoverWith(anchor, &open, spec, onClose)`. The same changes apply to the
  `base` package.
- `ui.TextFieldID` is now generic over `*Field` and `*string`. Calls compile as
  before; only code that takes the function as a value, such as
  `f := ui.TextFieldID`, must name a type argument.

### v0.6.0 - package moves and Page-only authoring

There are two package moves **and** an authoring-model change. Updating imports
alone does not migrate an application that uses `flex.Frame` or `flex.View`.

#### `flex` becomes `ui`

The module no longer contains `github.com/vivaui/viva/flex`. Import
`github.com/vivaui/viva/ui` for page declarations, layout, fields, controls and
their state. Names such as `flex.Box`, `flex.Field`, `flex.Look`,
`flex.ScrollState`, `flex.TableState`, `flex.DialogSpec` and the alignment
constants `Start`, `Center`, `End` and `Between` now use the `ui` qualifier.

```go
import "github.com/vivaui/viva/ui"

var scroll ui.ScrollState
var table ui.TableState
```

Do not globally replace every old `ui.` reference with `gfx.` after replacing
`flex.` with `ui.`: the old packages now have different destinations. Classify
the original references first, and then edit imports and call sites together.

#### Low-level `ui` becomes `gfx`

Import `github.com/vivaui/viva/gfx` for the former low-level `ui` APIs. These
moved names keep their spelling; representative mappings are:

| In v0.5.1 and earlier | In v0.6.0 | Purpose |
| --- | --- | --- |
| `ui.Canvas`, `ui.Bitmap`, `ui.NativeView` | `gfx.Canvas`, `gfx.Bitmap`, `gfx.NativeView` | Drawing and embedded surfaces |
| `ui.Icon`, `ui.IconLayer` | `gfx.Icon`, `gfx.IconLayer` | Icons |
| `ui.Tree`, `ui.ID`, `ui.Scope` | `gfx.Tree`, `gfx.ID`, `gfx.Scope` | Interaction identities |
| `ui.Hit`, `ui.HitOptions`, `ui.EventResult` | `gfx.Hit`, `gfx.HitOptions`, `gfx.EventResult` | Hit regions and event results |
| `ui.KeyEvent`, `ui.PointerEvent`, `ui.ScrollEvent`, `ui.FileDropEvent` | `gfx.KeyEvent`, `gfx.PointerEvent`, `gfx.ScrollEvent`, `gfx.FileDropEvent` | Input events |
| `ui.KeyEnter`, `ui.ModifierShift`, `ui.Role` | `gfx.KeyEnter`, `gfx.ModifierShift`, `gfx.Role` | Input and accessibility vocabulary |
| `ui.PathCommand`, `ui.CapRound` | `gfx.PathCommand`, `gfx.CapRound` | Paths and strokes |
| `ui.TextStyle`, `ui.MonoFace`, `ui.WeightMedium` | `gfx.TextStyle`, `gfx.MonoFace`, `gfx.WeightMedium` | Text rendering |
| `ui.Metrics`, `ui.RGB24` | `gfx.Metrics`, `gfx.RGB24` | Theme metrics and colors |

This table is not a complete identifier count: the number used by a particular
application is not the size of the package API. The complete destination API is
in the version-pinned [v0.6.0 `gfx` package documentation](https://pkg.go.dev/github.com/vivaui/viva@v0.6.0/gfx).
Compare it with the [v0.5.1 `ui` package](https://pkg.go.dev/github.com/vivaui/viva@v0.5.1/ui)
when resolving an old name, rather than guessing from whether it sounds graphical.

For page-level use, `ui` still exposes `Color`, `Rect`, `Size`, `Point` and
`Theme` as aliases of the corresponding `gfx` types, plus `LightTheme`,
`DarkTheme`, `RGB` and `RGBA`. This is the complete shared vocabulary in
[v0.6.0 `ui`](https://pkg.go.dev/github.com/vivaui/viva@v0.6.0/ui).
**The old `ui.ID` type is not retained**; type annotations and composite
literals use `gfx.ID`. The new `ui.ID()` is a page helper function returning
`gfx.ID`, not a type alias. A page can use `ui.Rect`, but an application doing
custom drawing or input handling also needs `gfx`.

#### `Frame` / `View` become `Page` / `C`

The old `flex.Frame` and `flex.View` authoring API is no longer public. The
package reorganization briefly named these `ui.Frame` and `ui.View`; neither
is exported in v0.6.0. Declare an application or component with `func()`
and use functions such as `ui.Row()` and `ui.Text(value)` instead of frame
methods.

For an embedded region, the change looks like this:

```go
// v0.5.1 and earlier
var view flex.View
view.Draw(canvas, theme, bounds, func(frame *flex.Frame) {
    frame.Column().Fill().Children(func() {
        frame.Text("Hello")
    })
})
```

```go
// v0.6.0: canvas is *gfx.Canvas; bounds is ui.Rect or gfx.Rect.
page := ui.NewPage(ui.PageConfig{Theme: &theme})
page.Draw(canvas, bounds, func() {
    ui.Column().Fill().Children(func() {
        ui.Text("Hello")
    })
})
```

Keep the `Page` in application state, not in a per-paint local: it owns the
page's identities, focus and retained state. For a whole window, use
`desktop.Run(config, ui.PageConfig{View: declaration})` or `desktop.Configure(page, config)` to wire the window.
`PageConfig.View` is a declaration function, not the removed `View` type.

An embedded host forwards input through `Page.Key`, `Page.Pointer`,
`Page.Wheel` and `Page.TextInput`. Page drag and drop uses
`Box.DragSource` / `Box.DropTarget`; custom-painted parts use the corresponding
`DrawContext` methods. Do not replace old View-only drag wiring with `ui.Drag`,
`DragState.Pointer` or `DragState.Key`: these are not public in v0.6.0. The
`Frame` / `View` aliases in Viva's `_test.go` files are test-only, not a
compatibility API available to applications.

See the [v0.6.0 migration notes](releases/0.6.0.md#迁移--migration) for custom
controls, layout and host routing. When jumping from an older version, also
apply the v0.4.0 and v0.3.0 changes below.

A host that drives `package base` directly, through `base.NewPage` and a
`base.View`/`base.Frame` (the `ui.View` and `ui.Frame` aliases are the same
type), must call `ui.InstallPainters()` once. The `ui.*` constructors install
each control kind as a page declares it, which is what lets an application link
only the controls it uses; a control declared from `package base` without that
installation now stops the page with a diagnostic naming the control, instead
of laying it out or painting it as nothing.

#### Custom renderers: block elements become cell glyphs

The former `ui.ReplaceBlockElements` function and `ui.Canvas.BlockRectangles`
method are removed, not simply moved under the same names. Custom renderers
use `gfx.ReplaceCellGlyphs` and `gfx.Canvas.CellGlyphGeometry` instead. The
latter accepts and returns `gfx.CellGlyphShapes`, containing both `Rectangles`
and `Triangles`; render both, not just rectangles. The geometry now covers box
drawing, braille and geometric shapes as well as block elements.

Preserve the original text for copying and accessibility. Only the font-rendering
copy uses `ReplaceCellGlyphs`, after emitting the cell geometry, so a cell glyph
is not drawn twice. Applications using Viva's normal painter already get this
handling; they do not need to add a separate rendering pass.

### v0.4.0 - `flex.Box.HoverBackground` is removed

`Box.HoverBackground(ui.Color)` became `Box.Hover(Look)`: a hover state is a
whole look, not only a background.

```go
// before
row.HoverBackground(theme.Hover)

// after
row.Hover(flex.Look{}.Background(theme.Hover))
```

`Look` also carries `Border`, `Color`, `Ring`, `Shadow` and `Opacity`, so a hover
state can change more than the fill. `Box.Pressed` and `Box.Focus` take the same
type, which is how a control now says what it looks like while the pointer, or
the keyboard, is on it.

These are the names at v0.4.0. When targeting v0.6.0, the final spelling is
`row.Hover(ui.Look{}.Background(theme.Hover))` after the package migration above.

### v0.3.0 - `components` removes public members

`CodeEditor` is rebuilt on a character grid instead of the `Textarea` base. The
`CodeEditor.Layout` field and the `TextareaSnapshot` embedded in
`CodeEditorSnapshot` are gone, and the promotion it provided for
`DisplayValue`, `HideEditorText`, `InsetTop`, `InsetBottom`, `InsetRight`,
`Invalid`, `Layout`, `NativeEditing` and `NoWrap` no longer reaches
`CodeEditorSnapshot`.

To migrate:

- movement, pointer placement and scrolling are methods on `CodeEditor`:
  `Move`, `OffsetAt`, `Reveal`, `ScrollBy`, `Scroll`, `ScrollY` and
  `SetScrollY`;
- the display and geometry options that lived on the embedded field are written
  directly on `CodeEditorSnapshot`;
- `NoWrap` becomes `Wrap`, with the opposite sense.

## Checking an upgrade

For an application that only consumes the module, pin the intended target
instead of silently changing it while following this guide:

```sh
go get github.com/vivaui/viva@v0.6.0
go build ./...
go vet ./...
go test ./...
```

Use your chosen version in place of v0.6.0. For this target, remove all `flex`
imports, resolve low-level names against `gfx`, and migrate Frame/View call
sites to Page before treating a missing member as an unrelated error. If the
application uses a local `replace` directive, check that checkout too: the
selected dependency may not be the tag named by `go get`.

A successful build is not proof that the UI behaves correctly. Read the release
notes for the versions you skipped and exercise drawing, focus, text input,
scrolling, overlays and drag and drop on the paths the application uses. Notes
also list behaviour changes that do not fail a compile, such as which events a
hidden window still gets.

The gate a change to Viva itself has to pass is in
[CONTRIBUTING.md](../CONTRIBUTING.md).

## Where the releases are

[`releases/`](releases/) holds one file per release in the order they shipped,
from v0.2.2 on. Each is bilingual and supplies the matching GitHub Release body
at publication. Documentation corrections on `main` do not rewrite an existing
tag or automatically update its published release body; use this guide on
`main` for subsequent corrections to an older release's migration instructions.
