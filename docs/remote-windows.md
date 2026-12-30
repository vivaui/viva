# Windows painted by another process

An application can show, inside a page of its own, a window that another process lays out and paints.
It is for a plugin with an interface of its own: a crash or a hang of the plugin leaves the
application running, with the plugin's last frame on screen.

- The **guest** (package `remote`) is an ordinary Viva application whose windows have no window of
  the system. One process may have several.
- The **host** (package `ui/remoteview`) shows a guest's window as an element of a page. It draws the
  guest's paint with its own renderer and fonts, and passes on what its native window receives.

Both ends run on macOS, Windows and Linux. A program that uses neither package links neither.

## Using it

The two talk over any ordered byte stream, one for each window. How the guest is started and how it
gets the connection is the application's own business.

```go
// The guest process.
guest := remote.NewGuest()
guest.Show(conn, func(application *app.Application, window *remote.Window) error {
	page := ui.NewPage(ui.PageConfig{View: func() { view(window.Region(), window.Size()) }})
	_, err := application.OpenWindow(desktop.Configure(page, app.Config{Title: "Plugin"}), nil)
	return err
})
err := guest.Run(func(*app.Application) error { return nil }) // until application.Quit
```

```go
// The host process.
view := remoteview.New(conn, "Plugin", remoteview.Options{Invalidate: invalidator.Invalidate, Post: post, Ended: ended})
// in the page:
view.SetWindow(windowSize)
view.Box().Fill()
// in the window's app.Config:
OnShortcut: func(event gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{Handled: view.Shortcut(event)} },
OnFileDrop: func(event gfx.FileDropEvent) gfx.EventResult { return gfx.EventResult{Handled: view.Drop(event)} },
OnAccess:   func(request app.AccessRequest) gfx.EventResult { return gfx.EventResult{Handled: view.Access(request)} },
```

**A guest paints in the coordinates of the whole host window** and lays its page out in `Region`,
the part the host gives it. That is what lets a menu or a dialog reach past the region. A page that
ignores the region is clipped to it.

A font the application registers itself must be registered in both processes: the guest measures with
it and the host draws with it.

## What crosses, and what does not

| | |
| --- | --- |
| Paint, pictures, regions with their roles, labels and pointer shapes | from the guest, a whole frame at a time; a picture once |
| Pointer, wheel, keys, input methods, dropped files, assistive technology | from the host |
| Size, scale, light or dark look, reduced motion | from the host. The look is the system's, or the application's own with `Options.Appearance` |
| Clipboard text, HTML, pictures and files; panels to open and save | the guest asks, the host answers |
| Opening a URL, a file or the file manager | the guest reaches the system itself |
| Native textures, web views, video surfaces | not shown |
| Dragging files out, a save panel with a checkbox, status items, the Dock badge | `app.ErrUnsupported` in the guest |

## Who waits for whom

- Neither side waits for a paint. A guest holds its next frame until the host has shown the last, so
  a hidden window paints nothing. What background goroutines post to it still runs, ten times a second.
- Each connection has its own writer. `Window.Send` queues a copy; success means the message was
  queued. The guest disconnects a slow host when a new message would exceed 64 waiting messages or
  two maximum-sized packets in total (including the write in progress). Closing the transport must
  interrupt blocked reads and writes.
- The host waits only for the answer to a shortcut, 20 ms at most: it has to know whether to run its
  own command. Past that the chord counts as the guest's, and the next ones are not waited for until
  the guest answers again.
- An application that opens a panel in the guest waits for it, as it does without a guest. The other
  windows of that process go on.
- Input the guest leaves unanswered for five seconds makes `View.Stalled` true. Ending the process is
  up to the application.

## Compatibility

The two processes are often built from different versions of Viva. Each names `remote.Protocol` in its
first message, and a mismatch ends the connection with a `remote.ProtocolError` on both sides.

Raise `Protocol` with a change that an older end would read wrongly:

- the layout of a frame or of an asset message (`gfx/paint_wire.go`);
- the meaning of a message, or a new one the other end must understand;
- the number of a constant that travels as its value. `TestValuesThatTravelKeepTheirNumbers` in
  `remote` fails when one moves.

Adding a field that may be missing to a JSON message needs no new number.

## Trust

The host checks what it receives: every length, number and index of a frame is bounded, and one that
breaks a bound ends the connection. This protects the host from a faulty guest. It does not make a
guest safe to run: it is a program with the user's rights, and its popups may cover the host's window.

## Cost

Measured on an Apple M4 with a page of 1000 rows (156 kB a frame): 0.04 ms to encode, 0.19 ms to
decode away from the window's thread, no allocation for a text that did not change.
