---
title: Windows and the status area
summary: Window styles, a custom title bar, several windows, asking before a window closes, and an icon in the menu bar or tray.
order: 3
group: guides
---

## One window or several

`app.RunCanvas` opens a single window and returns when it closes. For anything with more than one window, or a window that can hide while the application keeps running, use `app.RunApplication`. Its start callback runs once on the native event-loop thread and opens the first window with `desktop.OpenWindow(application, config, ui.PageConfig{View: ...})`, which makes the page and its canvas; a page reaches its application with `desktop.Application()` to open more; later windows are opened from that callback or from another window's callbacks, which run on the same thread.

Every window has its own canvas, paint callback, focus, input state and close handling. The loop ends when the last window closes, or when something calls `Application.Quit`, which closes every window whatever their close handlers say.

## Window styles

`Config.WindowMode` picks the chrome:

| Mode | Window |
| --- | --- |
| `WindowTitled` | The standard titled window. This is the default. |
| `WindowFrameless` | No chrome at all, traffic lights included. |
| `WindowCustomTitlebar` | Content runs full height behind a transparent title bar. The window moves from the regions you declare with `MovesWindow` (or `Canvas.MoveRegion`), and from nowhere else. |
| `WindowPanel` | A transient popup with no chrome, above other windows, meant to open beside a status icon. |
| `WindowNotification` | A desktop popup that accepts pointer input without taking keyboard focus, meant for the outcome of background work. On Wayland the compositor decides its placement, stacking and focus. |

With a custom title bar the window buttons are the system's on macOS and are drawn by Viva on Windows and Linux. Either way they cover part of the strip, so ask `ui.TitlebarInsets()` how much and keep your own content clear of it. `Config.TitlebarHeight` sets the strip's height (where Viva puts its buttons and the traffic lights); the window moves from the row you mark `MovesWindow`, controls inside it keep their own clicks, and a menu or dialog open over it is dismissed by a click there, with the window moving once the pointer drags. `Config.WindowControls` styles the buttons Viva draws so they follow your theme.

To hide the controls and border without going fullscreen, set `Config.WindowChrome` on a `WindowCustomTitlebar` window. For example, return `app.WindowChrome{HideControls: !showBar, HideBorder: true}` and request a repaint when `showBar` changes. Hidden buttons take no clicks or titlebar space. The resize edges and your move regions still work. The page decides whether to draw its own bar and how to bring it back. Return `app.WindowChrome{}` to restore the defaults.

## Fullscreen

Call `window.SetFullscreen(true)` to enter native fullscreen and
`window.SetFullscreen(false)` to leave. The call is safe from any goroutine;
a nil error means the request was accepted, not that a native animation has
finished. A host without fullscreen support returns an error wrapping
`app.ErrUnsupported`.

`Config.OnFullscreen func(bool)` runs on the window thread for application
requests and system transitions (including macOS's green button and fullscreen
shortcut). `window.Fullscreen()` is already updated when the callback runs.
The callback precedes the transition's resize/frame notifications, and Viva
repaints automatically afterward. Use the callback to switch application
layout; applications still decide which content to display. Repeated requests
for the same state do not produce another transition callback.

Windows uses the whole monitor, not the taskbar's work area, and saves the
previous placement and maximized state. macOS uses AppKit fullscreen Spaces
and native animations. Linux uses `_NET_WM_STATE_FULLSCREEN` on X11 and GTK's
native fullscreen API on GTK/Wayland. The window manager owns Linux placement
restoration. macOS status-area panels are not fullscreen windows. The browser
host does not implement this capability.

Viva hides its caption buttons and disables titlebar move/resize behavior in
fullscreen. Native macOS fullscreen chrome remains managed by AppKit.
Normal window placement is not reported through `OnFrameChange` while
fullscreen, so persisting normal bounds does not accidentally save a monitor
rectangle. `Frame()` still describes the current content bounds.

For tests, `Driver.SetFullscreen(bool) error` uses the same callbacks and
repaints immediately. `Driver.SetFullscreenMonitor(gfx.Rect) error` defines
full monitor bounds in logical pixels (default `(0,0,1920,1080)`); negative
origins represent monitors left of the primary display. Changing the monitor
or resizing while fullscreen does not replace the placement restored on exit.
`Driver.Fullscreen()` reports the simulated state. Driver operations, unlike
`Window` methods, run on the caller's thread and are not concurrent.

The headless application's `Window.SetFullscreen` queues work for the driver's
next pump, without a worker or polling. Its command protocol also provides
`fullscreen on|off` and `fullscreenmonitor x y width height`.

### Fullscreen across every monitor

`window.Monitors()` lists the displays in device pixels of the virtual screen
(`app.Monitor`: position, size, `Scale`, `Primary`). The primary display is first
and sits at the origin; one left of or above it has a negative `X` or `Y`.
`window.SetFullscreenAllMonitors(true)` makes the window fullscreen over the box
around all of them, as a remote desktop that shows several displays as one
picture needs. A fullscreen window changes between one monitor and all of them
with `SetFullscreenAllMonitors(true)` and `SetFullscreen(true)` without leaving
fullscreen or repeating `OnFullscreen`; `SetFullscreenAllMonitors(false)` leaves it
like `SetFullscreen(false)`. A host that cannot span returns an error wrapping
`app.ErrUnsupported` and leaves the window as it was: a Wayland compositor places
windows itself, and macOS clips a window to one display while System Settings'
"Displays have separate Spaces" is on.

For tests, `Driver.SetMonitors([]app.Monitor)` defines the displays and
`Driver.SetFullscreenAllMonitors(bool)` covers them; the headless command
protocol provides `monitors x y w h [x y w h ...]` and `fullscreen all`.

## Changing the content size

Call `window.SetSize(width, height)` to ask the window manager for a new content
size in logical pixels. The call is asynchronous and safe from any goroutine;
`Config.OnResize` reports the size that was actually granted, which may be
clamped to the window minimum, the screen's work area or the platform's limit
(width and height must be 1 through 65535). A maximized, minimized or fullscreen
window ignores the request. `ContentWindow` from `OpenContentWindow` forwards the
same call, and the headless application applies it on the driver's next pump.
Hosts without the capability return an error wrapping `app.ErrUnsupported`.

## A complete example

The program below opens a custom-title-bar window with a Settings button that opens a second window, and refuses to close while a note is unsaved. The strip along the top is an ordinary `ui.Row` padded by `ui.TitlebarInsets()`, so the title never runs under the window buttons, and the confirmation is a `ui.Modal` declared only while a close is pending:

<!-- example: windows/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type notes struct {
	unsaved        bool
	confirmClosing bool
	allowClose     func()
}

func (state *notes) page() {
	// The bar is as tall as the title bar and leaves room for the window buttons
	// on whichever side the platform puts them.
	leading, trailing := ui.TitlebarInsets()
	ui.Column().Fill().Children(func() {
		ui.Row().Height(28).PadRight(trailing).PadLeft(leading).Items(ui.Center).MovesWindow().Children(func() {
			ui.Text("Notes").Muted()
		})
		ui.Column().Grow(1).Pad(24).Items(ui.Start).Children(func() {
			if ui.Button("Settings").Outline().Clicked() {
				// Windows are opened from the start callback or from another
				// window's callbacks, which run on the native event-loop thread.
				_, _ = desktop.OpenWindow(desktop.Application(), app.Config{Title: "Settings", Width: 420, Height: 320},
					ui.PageConfig{View: func() { ui.Text("Settings").FontSize(20).Bold() }})
			}
		})
		ui.Modal(&state.confirmClosing, "Discard changes?", ui.ModalSpec{
			Description: "The note has not been saved.", Width: 400, NoClose: true,
		}, nil, func() {
			if ui.Button("Keep editing").Outline().Clicked() {
				state.confirmClosing = false
			}
			if ui.Button("Discard").Danger().Clicked() {
				state.confirmClosing = false
				state.unsaved = false
				state.allowClose()
			}
		})
	})
}

func main() {
	theme := gfx.LightTheme()
	state := &notes{unsaved: true}

	err := app.RunApplication(func(application *app.Application) error {
		_, err := desktop.OpenWindow(application, app.Config{
			Title: "Notes", Width: 720, Height: 480,
			// Content runs full height under a transparent title bar; the window
			// moves from the row marked MovesWindow. Keep your own content clear of
			// the window buttons.
			WindowMode: app.WindowCustomTitlebar,
			// The close button asks. Call allow now, later, or never to keep the window.
			OnCloseRequest: func(allow func()) {
				if !state.unsaved {
					allow()
					return
				}
				state.confirmClosing, state.allowClose = true, allow
			},
		}, ui.PageConfig{View: state.page, Theme: &theme})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

`OnCloseRequest` receives an `allow` function instead of returning an answer, so the decision can wait for the user. Call `allow` now, later or never; never calling it keeps the window open. Here the window shows a confirmation dialog, and the Discard button calls `allow`.

## Hiding a window

`Window.Hide` and `Window.Show` keep the window and its state while taking it off screen, and `Window.Hidden` and `Window.Closed` report where it is. A hidden window still receives `Invalidator` wake-ups, so an application that lives in the status area can keep its icon up to date from a window nobody can see. `Window.Close` is idempotent and safe to call from any goroutine.

## Where windows are on the screen

`Config.Origin` asks where a window's content area opens, and `Window.Frame` says where it is, both in screen coordinates: logical pixels from the primary display's top-left corner, y down. `gfx.PointerEvent` carries `ScreenX` and `ScreenY` as well, and a held press keeps reporting them when the pointer leaves the window, so a drag that ends over another of your windows finds it by comparing its pointer with their frames. Windows and macOS put the content area at the origin; an X11 window manager puts the frame there, so the content area sits below its title bar. On displays of different scale the coordinates of windows on different displays are only approximately comparable.

`Config.OnFrameChange` runs on the window thread when that rectangle moves or changes size on screen, with the rectangle `Frame` would return at that moment; `OnResize` still runs first on a size change, for layout. An application saves the rectangle there (debouncing a live drag) and passes it back as `Config.Origin`, `Config.Width` and `Config.Height` when it opens its next window.

`Config.OnMinimize` runs when the window manager minimizes or restores the window, whoever asked for it, and `Window.Minimized` reports the state it last reported. `Window.Hide` is the application's own request and is not reported there. A minimized window still exists and still receives wakes, so an application that streams a picture stops asking for one instead of closing anything. Occlusion by another window is not reported: the platforms cannot all tell.

## An icon in the status area

`Application.AddStatusItem` puts an icon in the menu bar on macOS, the notification area on Windows and the StatusNotifier tray on Linux. Give it a square RGBA icon, a tooltip and either an `OnClick` handler or a `Menu`:

<!-- example: windows/tray.go -->
```go
package main

import "github.com/vivaui/viva/app"

// addTray keeps an icon in the menu bar, notification area or tray. The icon is
// square RGBA; a template icon has only alpha and is tinted to suit the bar.
func addTray(application *app.Application, window *app.Window, icon app.StatusIcon) (*app.StatusItem, error) {
	return application.AddStatusItem(app.StatusItemConfig{
		Tooltip: "Notes",
		Icon:    icon,
		Menu: func() []app.MenuItem {
			// Built each time the menu is about to open, so it shows current state.
			return []app.MenuItem{
				{Title: "Show Notes", OnSelect: window.Show},
				{Title: "Hide Notes", OnSelect: window.Hide, Disabled: window.Hidden()},
				{Separator: true},
				{Title: "Quit", OnSelect: application.Quit},
			}
		},
	})
}
```

When a `Menu` is set, a press opens the system's own native menu, built by calling your function each time it is about to open, so it always shows current state. Without one, `OnClick` receives a `StatusClick` with the button, and an `Anchor` you can assign to `Config.Anchor` to open a `WindowPanel` beside the icon. A panel closes itself when it loses focus; `StatusClick.PanelDismissed` tells your handler that the very press that arrived is the one that closed it, so a click that toggles a panel does not reopen it.

`StatusItem.SetIcon`, `SetTooltip` and `Remove` change or remove the icon later.

## Watermarks

`Config.Watermark` draws repeated text over the whole window, including embedded native views, without taking input. An empty `Text` turns it off. Native support is reported by `app.Supports(app.CapabilityWindowWatermark)`; hosts without it ignore the setting, so the example sets the watermark only when the capability is present.

Run `go run ./examples/guides/watermark` to try the complete example.

<!-- example: watermark/main.go -->
```go
// A native watermark stays above embedded views without receiving input.
package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"log"
)

func main() {
	config := app.Config{Title: "Native watermark", Width: 800, Height: 500}
	if app.Supports(app.CapabilityWindowWatermark) {
		config.Watermark = app.Watermark{Text: "DRAFT", Angle: -25, FontWeight: gfx.WeightLight, Insets: gfx.All(24)}
	}
	if err := desktop.Run(config, ui.PageConfig{View: func() {
		ui.Column().Fill().Pad(24).Children(func() { ui.Button("The watermark does not intercept input") })
	}}); err != nil {
		log.Fatal(err)
	}
}
```

## What differs between platforms

The same call can only say what the platform can say. A status icon reports its rectangle on macOS and Windows but only the click point on Linux. A panel is dismissed by losing key status, by deactivation or by `FocusOut` respectively. A new icon in a full macOS menu bar can be hidden by the system, notably next to the notch, and Windows 11 shows a new icon in the overflow flyout until the user promotes it. `docs/conformance.md` in the repository lists these, and what must be checked by hand on each platform.
