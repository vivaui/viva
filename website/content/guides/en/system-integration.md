---
title: System integration
summary: Clipboard, file dialogs, notifications, secrets and the rest of the operating system, and how failures are reported.
order: 11
group: guides
---

The `app` package exposes a small, synchronous set of system integrations. An operation either completes with the semantics it declares or returns an error. An adapter never reports a success it did not achieve.

| Capability | Functions |
| --- | --- |
| Clipboard text | `app.ClipboardText`, `app.SetClipboardText`, `app.SetSensitiveClipboardText` |
| File dialogs | `app.OpenFiles`, `app.OpenDirectory`, `app.OpenDirectories`, `app.SaveFile` |
| Open a URL | `app.OpenURL` |
| Open a local document in its default application (never a program) | `app.OpenPath` |
| Open a local file, such as an HTML page, in the default browser whatever opens its type | `app.OpenPathInBrowser` |
| Notifications and sounds | `app.SendNotification`, `app.PlaySystemSound` |
| Cursor | `app.SetCursor` |
| Preferred languages | `app.PreferredLanguages` |
| System appearance | `app.SystemAppearance`, `app.WatchSystemAppearance` |
| Look of what the system draws | `app.SetNativeAppearance` |
| Reduced motion | `app.ReduceMotion` |
| Secrets | `app.StoreSecret`, `app.LoadSecret`, `app.DeleteSecret` |
| Status-area icons and panels | `Application.AddStatusItem`, `app.WindowPanel` |
| Fixed-pitch fonts | `app.MonospaceFamilies` |
| Dock badge | `Application.SetDockBadge` |
| Window attention | `Window.RequestAttention` |
| The icon the file manager shows for a file or folder | `app.FileIcon` |

## What each platform uses

Each function maps to the platform's own API: `NSPasteboard`, `NSOpenPanel` and `NSWorkspace` on macOS; the Win32 clipboard, `IFileOpenDialog` and `ShellExecuteW` on Windows; X11 selections on Linux, with the desktop portal's file chooser and the notification service over D-Bus (`zenity`, `kdialog` and `notify-send` when a desktop has neither), and `xdg-open` or `gio` for URLs. The default browser is the application LaunchServices opens `https` links in on macOS, the `http` protocol's registered command on Windows, and on Linux the desktop entry `xdg-settings` names. Secrets go to the Keychain, Credential Manager or Secret Service.

The full table, including the cases where a platform cannot do something, is the repository's `docs/system-integrations.md`.

## Errors

Callers compare with `errors.Is`, never with strings:

| Error | Meaning |
| --- | --- |
| `ErrUnsupported` | This platform or desktop environment cannot provide the capability. |
| `ErrCanceled` | The user dismissed a file dialog. |
| `ErrPermissionDenied` | The user or the system denied it. |
| `ErrAsyncRequired` | The browser only offers a Promise. The synchronous API will not wait for it. |
| `ErrUserGestureRequired` | A browser rejected the call outside a direct user gesture. |

## A web page among the controls

A page of the system's web engine can sit beside Viva's own controls. The application opens it with `app.WebHost` once the window is ready and gives it the room of an element with `Box.NativeView`: the page fills that element wherever the layout puts it, inside the clips and on the layer the element is painted on, so it scrolls with a scroll area and stands on a dialog's layer inside a dialog. The page can be served by the application itself under its own scheme, from memory, and it talks to Viva with `viva.postMessage` and `viva.onmessage`. The page's popovers, popups and dialogs go on a higher layer than the page, so the menu below stands over it and takes the pointer where it covers it. While a popover is open, a press on the page only closes the popover: the page does not receive that press.

<!-- example: webview/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// A page of the system's web engine sits among Viva's own controls. The application opens it when
// the window is ready and gives it the room of an element with Box.NativeView: the page fills the
// element where the layout puts it. The menu is a popover: it stands over the page and takes the
// pointer where it covers it.

// The page is served by the application itself, from memory, under its own scheme: no server, no files.
const page = `<!doctype html><meta charset=utf-8>
<body style="font:16px system-ui;margin:24px">
<h2><img src="logo.svg" width=28 height=28 style="vertical-align:middle"> A page in a Viva window</h2>
<p><input placeholder="type here"> <button onclick="viva.postMessage('hello from the page')">Tell Viva</button></p>
<p id=says>Viva has not said anything yet.</p>
<script>viva.onmessage = e => says.textContent = 'Viva says: ' + e.data</script>`

type model struct {
	web      app.WebHost
	view     *app.WebView
	menuOpen bool
	status   string
}

// open opens the page once the window can host one.
func (m *model) open() {
	view, err := m.web.Open(app.WebViewConfig{
		URL: "viva-app://page/index.html",
		Scheme: &app.WebScheme{Name: "viva-app", Serve: func(path string) (string, []byte, bool) {
			switch path {
			case "index.html":
				return "text/html; charset=utf-8", []byte(page), true
			case "logo.svg":
				return "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><circle cx="14" cy="14" r="13" fill="#2563eb"/></svg>`), true
			}
			return "", nil, false
		}},
		OnMessage: func(text string) { m.status = "page: " + text }, // a paint follows
	})
	if err != nil {
		m.status = err.Error() // no engine installed, or a platform without pages
		return
	}
	m.view = view
}

func (m *model) page() {
	ui.Column().Fill().Pad(8).Gap(8).Children(func() {
		ui.Row().Gap(8).Items(ui.Center).Children(func() {
			// The page answers for its own history and title, and this paint asks it: Back and
			// Forward are greyed out where the page has nowhere to go, and the label follows it.
			title, canGoBack, canGoForward := "", false, false
			if m.view != nil {
				title, canGoBack, canGoForward = m.view.Title(), m.view.CanGoBack(), m.view.CanGoForward()
			}
			if ui.Button("Back").Outline().Disabled(!canGoBack).Clicked() && m.view != nil {
				m.view.Back()
			}
			if ui.Button("Forward").Outline().Disabled(!canGoForward).Clicked() && m.view != nil {
				m.view.Forward()
			}
			if ui.Button("Reload").Outline().Clicked() && m.view != nil {
				m.view.Reload()
			}
			ui.Text(title).Muted()
			menu := ui.Button("Menu").Outline()
			if menu.Clicked() {
				m.menuOpen = !m.menuOpen
			}
			ui.Text(m.status).Muted()
			ui.Popover(menu, &m.menuOpen, ui.PopoverSpec{Width: 220, Align: ui.Start}, func() {
				if ui.Button("Say hello to the page").Ghost().Clicked() && m.view != nil {
					m.view.PostMessage("hello from Viva")
					m.menuOpen = false
				}
			})
		})
		content := ui.Slot().Grow(1)
		if m.view != nil {
			content.NativeView(m.view.ID())
		}
	})
}

func main() {
	m := &model{}
	m.web.OnReady = m.open
	config := app.Config{Title: "Web view", Width: 760, Height: 520, Web: &m.web}
	if err := desktop.Run(config, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

## Status item previews

`StatusItem.SetHoverPreview` lets an application supply a small window while Viva
owns paired pointer events, anchoring and delayed close. Handle the error passed
to `StatusPreview.Opened` to release prepared content if the window cannot open.
Call `RefreshMenu` when application state changes; Linux hosts may cache menus.

Windows supports hover on visible taskbar icons, macOS on status bar buttons.
Linux's StatusNotifier protocol does not provide paired hover events, so keep a
click or menu fallback. X11 uses the activation point supplied by the host. Its
coordinate units are not specified: a host sending logical coordinates on a
scaled desktop may misplace the panel. Do not infer a coordinate scale or a
keyboard activation from the pointer's proximity. Wayland placement belongs to
the compositor. See [conformance boundaries](https://github.com/vivaui/viva/blob/main/docs/conformance.md#status-previews)
for what still needs verification on physical desktops.

Run `go run ./examples/guides/status-preview` to try the complete example.

<!-- example: status-preview/main.go -->
```go
package main

import (
	"fmt"
	"log"
	"runtime"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// AppKit must start on the process's main thread.
func init() { runtime.LockOSThread() }

func main() {
	if err := app.RunApplication(run); err != nil {
		log.Fatal(err)
	}
}

func run(application *app.Application) error {
	var main, preview *app.Window
	var tray *app.StatusItem
	var wake, previewWake app.Invalidator
	unread := 1
	show := func() {
		if preview != nil {
			preview.Close()
		}
		main.Show()
	}
	build := func() app.StatusPreview {
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Column().Fill().Pad(12).Gap(8).Children(func() {
				ui.Text(fmt.Sprintf("%d unread messages", unread))
				if ui.Button("Open application").Clicked() {
					ui.Canvas().AfterPaint(show)
				}
			})
		}})
		config := desktop.Configure(page, app.Config{
			Title: "Unread messages", Width: 240, Height: 96, Invalidator: &previewWake,
			OnClosed: func() { preview = nil },
		})
		return app.StatusPreview{Config: config, Opened: func(window *app.Window, err error) {
			if err != nil {
				page.Close()
				log.Printf("open status preview: %v", err)
				return
			}
			preview = window
		}}
	}
	var err error
	main, err = desktop.OpenWindow(application, app.Config{Title: "Status preview", Width: 400, Height: 180, Invalidator: &wake}, ui.PageConfig{
		View: func() {
			ui.Column().Fill().Pad(24).Gap(12).Children(func() {
				ui.Text(fmt.Sprintf("%d unread messages", unread))
				if ui.Button("Add a message").Clicked() {
					unread++
					previewWake.Invalidate()
					if tray != nil {
						// Linux hosts cache their menu. Notify them when its text changes.
						tray.RefreshMenu()
					}
				}
			})
		},
	})
	if err != nil {
		return err
	}
	tray, err = application.AddStatusItem(app.StatusItemConfig{
		Tooltip: "Status preview", Icon: app.StatusIcon{Size: 1, RGBA: []byte{70, 130, 210, 255}, Template: true},
		OnClick: func(click app.StatusClick) {
			if click.PanelDismissed {
				return
			}
			// Click remains available on hosts without paired hover events.
			spec := build()
			spec.Config.WindowMode, spec.Config.Anchor = app.WindowPanel, click.Anchor
			window, err := application.OpenWindow(spec.Config, nil)
			spec.Opened(window, err)
		},
		Menu: func() []app.MenuItem {
			return []app.MenuItem{
				{Title: fmt.Sprintf("%d unread messages", unread), ID: "unread", OnSelect: show},
				{Title: "Quit", OnSelect: application.Quit},
			}
		},
	})
	if err != nil {
		log.Printf("status area unavailable; main window remains usable: %v", err)
		return nil
	}
	tray.SetHoverPreview(build)
	return nil
}
```

## Notifications that respond to a click

`Application.ShowNotification` posts a notification and returns a `NotificationHandle`. `OnActivate` runs when the user clicks it, `OnError` reports delivery failures, and `Close` withdraws it. Check `app.Supports(app.CapabilityNotificationActivation)` first: where the platform cannot report clicks, the notification is not interactive, and the example shows a message instead of controls. On macOS the application must be packaged and allowed to show notifications.

Run `go run ./examples/guides/notifications` to try the complete example.

<!-- example: notifications/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func main() {
	err := app.RunApplication(func(application *app.Application) error {
		var window *app.Window
		var latest *app.NotificationHandle
		var err error
		window, err = desktop.OpenWindow(application, app.Config{Title: "System notifications", Width: 600, Height: 300}, ui.PageConfig{View: func() {
			ui.Column().Fill().Pad(24).Gap(12).Children(func() {
				if !app.Supports(app.CapabilityNotificationActivation) {
					ui.Text("Interactive notifications are not supported on this target.")
					return
				}
				ui.Text("On macOS, run the packaged application and allow system notifications.")
				if ui.Button("Show notification").Clicked() {
					latest.Close()
					latest, err = application.ShowNotification(app.Notification{Title: "Viva", Body: "Click to restore the application window."}, app.NotificationEvents{
						OnActivate: func() { window.Show() },
						OnError:    func(err error) { log.Printf("notification delivery: %v", err) },
					})
					if err != nil {
						log.Printf("request notification: %v", err)
					}
				}
				if ui.Button("Withdraw notification").Clicked() {
					latest.Close()
					latest = nil
				}
			})
		}})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## Boundaries worth knowing

- `app.StartElevated` starts another copy of the program with administrator rights after the system's consent prompt (Windows' User Account Control; `Supports(CapabilityElevatedLaunch)`). It never raises the running process: the elevated copy is a separate process that an ordinary-rights process cannot type into, which is the boundary a terminal for administrators needs. Two copies of one program must not write the same files, so decide what the elevated copy may read and write before offering it. Its arguments are a request from a process of lower rights, since any process of the user's can start the program the same way; validate them as such. `app.Elevated` tells a copy that it already has the rights.
- Linux file dialogs and notifications use the desktop's portal and notification service over D-Bus, and start an installed desktop utility only on a desktop without them; URL dispatch always does. Viva does not bundle GTK or Qt.
- In the browser, the clipboard and file pickers return `ErrAsyncRequired` by design. Returning early would lie about success, and waiting would deadlock the WebAssembly event loop.
- To follow the system's light or dark look, read `app.SystemAppearance` while painting and call `app.WatchSystemAppearance` once with a function that requests a redraw. It is called on the event-loop thread, only when the look really changed. Linux listens to the desktop portal's signal while something watches, falls back to the XSETTINGS manager, `GTK_THEME` and the GTK and KDE configuration files, and answers `AppearanceUnknown` when none gives a preference; a headless `Driver` answers `AppearanceUnknown` until `SetSystemAppearance` says otherwise.
- If the user can pick light or dark regardless of the system, call `app.SetNativeAppearance` with that pick so macOS's own window buttons, menus, file dialogs and native text editing match the window; `AppearanceUnknown` hands them back to the system, and `SystemAppearance` keeps reporting the system's look meanwhile.
- The Dock badge is macOS's own: a label in the red badge at the corner of the application's Dock tile, which the system draws and sizes. Windows and Linux have no Dock tile and do nothing with it; an empty label removes the badge.
- `Window.RequestAttention` is for something that waits on the user, such as a confirmation in a background window. It asks the desktop for its own highlight — a Dock bounce, a taskbar flash, an urgency hint — and does nothing while the window is active. The system decides how long the highlight lasts; a closed or unsupported window reports an error.
- Linux clipboard reads have a three-second deadline and add no idle worker or polling loop.
