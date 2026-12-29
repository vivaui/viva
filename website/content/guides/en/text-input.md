---
title: Text input and forms
summary: How an application-owned text.Editor connects to the platform's text system, with a working form field.
order: 5
group: guides
---

Text is the one place where Viva and the operating system have to share a document: the platform's text service handles selection, the caret, dead keys and input-method composition, while your application needs to know what the text is. Viva splits the work so that the application always owns the text.

- **You own the text.** A `ui.TextField` edits a `string` of your model: what the user types is in it the next paint, and what you assign to it is what the field shows. The page keeps the field's `text.Editor` (selection, caret, input-method composition). When your code also reads or moves the caret or selection (a command line, a find bar), keep a `ui.Field` instead: it is that editor, read with `Text()` and changed with `SetText`, and `ui.TextField` takes it the same way.
- **The platform drives it.** When a text field has focus, Viva asks the window's `Config.TextInput` provider which editor belongs to that field, connects the platform's text service to it, and applies every native event to it. A page (`desktop.Run`, `ui.NewPage`) is that provider for the TextFields it declares.
- **Painting shows the result.** `ui.TextField` draws the field from the editor, with focus and caret already filled in.

<!-- example: textfield/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	name  string
	saved string
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		// m.name is the text: the field writes what is typed into it, and shows
		// what the program puts there. Typing, the caret, selection, the clipboard
		// and input methods need nothing more; the page keeps the field's editor.
		ui.TextField(&m.name, "Name", "Your name").Width(320)
		if ui.Button("Save").Clicked() {
			m.saved = m.name
		}
		if m.saved != "" {
			ui.Text("Saved " + m.saved).Muted()
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Form", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

## The provider

A page's `Config` answers `TextInput` for every TextField the last paint declared, by the identity it gave the field, and passes any other focused field (a terminal of yours, say) to the provider the `app.Config` already had. `TextInput` is called with an `app.TextInputContext` describing the focused hit: its ID, bounds and flags such as `Multiline`, `ReadOnly` and `Secure`. Return an `app.TextInput` whose `Editor` is yours, or `nil` to give a field no native editing. When `Editor` is set the runtime mirrors it to the platform and applies each native event to it, so there is no event handling to write. Leave `Editor` nil and set `OnEvent` instead if you need to filter or transform edits yourself.

The text geometry the field declared, its bounds, font size and color, fills in whatever `TextInput` leaves unset. That is what keeps the text from jumping when the field gains focus.

## Painting a field

A field the application already names, and whose editor it keeps, is `ui.TextField(&m.searchField, label, placeholder, ui.WithID(id))`, with `m.searchField.Bind(&m.search)` called once where the model is made (the `ui.Field` lives in the model, as for any field): the id is the field's identity in the page's Tree, so the window's own `TextInput` routing, an initial focus and a test address it, while the editor is the one the application reads and moves. `.NavigationKeys()` leaves Up, Down, PageUp and PageDown to the application instead of moving the caret, for a search box whose arrows move a list's selection. `.OnKey(fn)` gives the field a handler for the keys pressed while it has the keyboard, before the page routes them anywhere else: returning `Handled` claims one, and returning an empty `EventResult` leaves it to the page, so Enter can still submit. Keys that type text are never offered and always reach the field. `OnKey` implies `NavigationKeys`, since Up and Down have to reach the application for the field to claim them.

A TextArea also accepts `.OnKey(fn)`. Unhandled row keys still move the caret. Return inserts a newline unless you opt into `.EnterRouting(true)`. The input method keeps control during composition.

`ui.MaxLength(n)` caps a `TextField` or `TextArea` at n runes: what is typed, pasted or composed beyond it is cut off the end, and text already longer is left alone. `ui.ShowCount()` shows how many runes the field holds, and of how many when it is capped ("12/32"), at the end of a `TextField`; it takes the place of an `Action`. Both are options after the fixed arguments, as `ui.WithID` is: `ui.TextField(&m.title, "Title", "", ui.MaxLength(80), ui.ShowCount())`. A `*Field` kept in the model takes `Field.Restrict(accept, maxRunes)` instead, which also limits which runes it accepts.

`ui.SelectAllOnFocus()` selects the whole value of a `TextField` when the keyboard enters it: the press that puts the keyboard in it, a Tab, or an initial focus. The value is selected before the frame that shows the field, so a paste or typing replaces it; a press in the field after that places the caret as usual, and a drag, a Shift-click, a double click and input-method composition stay the field's own. The option is off by default, and a `TextArea` ignores it. A path field is its caller: `ui.TextField(&m.path, "Path", "", ui.SelectAllOnFocus())`.

A `TextField` or `TextArea` opens a menu of Cut, Copy, Paste and Select All on a secondary press, and the field takes the keyboard as it does. On macOS and Windows it is the system's own menu, shown by the window for any text field with an editor (also one the application paints itself); elsewhere the page draws one, and `PageConfig.CanvasMenus` asks for that everywhere. Cut and Copy act on the selection and are off for a `Secure` field, as with the keyboard; the commands run as the chords do, so a `TextField` folds a pasted text into one line and a `TextArea` keeps its lines. The words are English until the page names them, by pointer as it does its theme, so a change of language reaches the next menu: `ui.PageConfig{EditMenu: &ui.EditMenuLabels{Cut: "Couper", Copy: "Copier", Paste: "Coller", SelectAll: "Tout sélectionner"}}`. A field with a `ContextMenu` of its own takes `ui.WithoutEditMenu()`, and a field in a `Memo` has the system's menu only. A read-only field has no editor, so it has the page's menu only.

`ui.TextField(&m.name, label, placeholder)` takes the snapshot from the field, so there is nothing to build; `Changed` reports the first paint after the user edited it, not an assignment or `SetText` of yours; `.Secure()` makes it a password field. Components that paint your own field take an `InputSnapshot` instead, and it is one frame's view of the field: `Value`, `Placeholder`, `Invalid`, `Disabled`, `ReadOnly` and `Secure`, plus `Focused` and `PlatformEditing`. The page's field sets the last one for you. While the platform's editor is on screen it draws the text, the caret and the selection itself, and the static label must not paint underneath it. So `PlatformEditing` is true only while the field is focused and has text, and when focus leaves, the next frame paints the current text again as an ordinary label. The example tests exactly that: after the click on Save, the native editor is gone.

The snapshot's selection and composition offsets are UTF-8 byte offsets into the painted text. The platform's text events use rune indices. They are different things; do not pass one where the other is expected.

## What the editor provides

A `ui.Field` creates its editor on first use; `text.NewEditor(initial)` makes one by hand. `Insert`, `DeleteBackward`, `DeleteForward`, `MoveLeft` and `MoveRight` edit it, `Selection` and `SetSelection` read and set the selection by rune index, and `Composition` reports the marked range during input-method composition. `Restrict(accept, maxRunes)` limits what an editor takes, which is how a one-time code field accepts only digits, six at most. `SetOverwrite` switches to overwrite mode.

The editor also owns a bounded undo history. Command+Z and Command+Shift+Z on macOS, and Control+Z plus Control+Y or Control+Shift+Z on Windows and Linux, reach `Undo` and `Redo` after the application declines the shortcut. Adjacent typing and deletion coalesce; a paste, line break, selection replacement or completed input-method composition is one separate unit. `BreakUndoGroup` adds an application-defined boundary and `ClearHistory` discards retained history. An `Editor`-backed secure field clears history after every native edit, so an old password is not retained for undo. Terminals do not use this history: Control+Z still reaches the program running in the terminal.

## Text and background work

An `Editor` and its `ui.Field` are not safe for concurrent use, even for getters or two readers. Access them only on the window thread while attached to a window. `String()` caches its UTF-8 conversion, `CommittedString()` caches the text before IME composition, and `Field.Text()` can also initialize the editor. Their returned strings are immutable snapshots: later edits do not change a snapshot already passed to a worker.

For page-scoped work, give `ui.NewEffectKeyed` the text snapshot as its key instead of capturing a field or editor in the worker:

```go
type model struct {
	draft   ui.Field
	preview *ui.EffectState[string, string]
	result  string
}

func newModel() *model {
	return &model{
		preview: ui.NewEffectKeyed[string, string](func(ctx context.Context, snapshot string) (string, error) {
			return makePreview(ctx, snapshot)
		}),
	}
}

func (m *model) page() {
	ui.TextField(&m.draft, "Text", "Type here")
	ui.Effect(m.preview, m.draft.Text())
	if result, err, ok := m.preview.Take(); ok && err == nil {
		m.result = result
	}
	ui.Text(m.result)
}
```

Here `makePreview` is your context-aware background operation; import `context` and `github.com/vivaui/viva/ui`. The worker receives only a string, while the field and result remain on the window thread. Changing the text cancels the old run and discards its late result, even if it returns successfully after cancellation. Closing the page cancels its work too.

For work independent of a page key, capture the text before launching the worker, publish its result under synchronization, and consume it in `Config.OnWake` after `Invalidator.Invalidate`. `ContentWindow.Post` also delivers updates on its window thread; check its return value because it rejects updates after teardown or when its queue is full. See [Background work](programming-model#background-work). Invalidation requests delivery; it does not make direct background access to UI state safe. For an operation that restores a draft on failure, check the request's identity or revision on the window thread before restoring it, so a late failure cannot overwrite newer typing.

## Password fields

Call `.Secure()` on the `ui.TextField` (or set `Secure` on a `ui.Field`, or `InputSnapshot.Secure`). The component paints one bullet per character, never exposes the value to the accessibility tree, Cut and Copy are off for it in the edit menu and from the keyboard, and the runtime masks what the platform text service draws.

A `ui.TextArea` is a password field the same way: `.Secure()` on it, or `Secure` on its `ui.Field` (or `TextareaSnapshot.Secure`). It keeps its line breaks between the bullets, so its rows, its caret, a selection and a press land where they do for the text, and the offsets its `TextareaLayout` reports stay offsets into the value. A secret the size of a key costs one build of its bullets per edit, and a steady paint allocates nothing. Without a `Layout` such a box paints a run of bullets for each of its rows from the first, and no caret or selection.

A secret should not outlive its use in the field either. A `.Secure()` field bound to a string is wiped when the page no longer declares it, and when the program changes the string (setting it to `""` as a dialog closes): `Field.Wipe` overwrites with zeros what its editor held, the text, its undo and redo and an input method's composition, and leaves it empty, so neither memory nor an undo brings the secret back. A `ui.Field` the application keeps is its own to wipe with `Wipe` once the secret is done with; `text.Editor.Wipe` does the same for an editor of yours. The string the field wrote into your model is yours: Go strings cannot be overwritten, so keep the secret there only as long as you need it.

## Several lines and addons

`components.PaintInputGroup` takes the same kind of snapshot with `Multiline`, and four addon slots, `InlineStart`, `InlineEnd`, `BlockStart` and `BlockEnd`, for icons, text prefixes and buttons. `components.PaintTextarea` and the other fields build on the same pieces; each has a page in the [component catalog](/en/ui/input/) with runnable examples.

## Multiline text areas

A page writes one with the field it edits, as a single-line one: `ui.TextArea(&m.notes, "Notes", "").Height(120)`. Enter starts a new line, long lines wrap, and the rows scroll to follow the caret; the page moves the caret by rows (Up, Down, Home, End) and gives the platform the editor. What follows is what those do, for a field built from the component itself.

`components.PaintTextarea` wraps long lines at the width of the box by default (`NoWrap` turns that off). The platform editor knows one line, so a multiline field sets `HideEditorText` and the component paints the text, selection, composition underline and caret itself. For the caret behavior that wrapping needs, keep a `components.TextareaLayout` in the application next to its editor and pass it to every frame through `TextareaSnapshot.Layout`:

- It keeps the wrapped visual rows and the scroll position, so a steady paint allocates nothing; it scrolls to the caret when the caret moves, and `ScrollBy` answers the wheel.
- Arrows, Home, End and the page keys go from the application's key handler to `components.TextareaMovementForKey` and `layout.Move`, and the byte offset that comes back is given to the editor (`Editor.MoveTo(index, extend)`, with Shift extending the selection). Up and Down keep the column through a run of presses; Home and End go to the ends of the visual row.
- The runtime places the caret by visual row on a press or drag (the layout tells it where the rows are through the hit region), and the input method's candidate window follows the row the caret is on.
- `layout.ContentHeight` gives the height of a box that grows with its text (shadcn's `field-sizing-content`); the application decides where it stops.

Offsets stay UTF-8 byte offsets into the text the application holds. While an input method is composing, the arrow keys are its.

## What is verified where

Native editing is implemented on macOS, with real Chinese input-method composition, grapheme-aware editing and click, drag and select-all handling. Windows has a native editor with Microsoft Pinyin composition and its candidate window. On Linux an input method running under IBus, Fcitx5 with its IBus frontend, or Fcitx 4 composes in the field, and the engine's own panel draws the candidates. In the browser, the catalog's Input example is wired to the same editor and everything else is visual only. See [Platforms](/en/docs/platforms/).

The wrapping Textarea described above was exercised on macOS, through the headless driver; the matching Windows and Linux paths (no platform caret placement, the input-method window at the painted caret) are written but not yet run on real windows, and the browser still uses its own text box for it.
