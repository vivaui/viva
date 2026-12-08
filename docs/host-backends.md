# External host backends

An external platform adapter installs `host.Backend` using `host.Use` before
running an application. The backend receives the same painter frames and input
contracts as Viva's built-in platforms. Controls, layout and application code
keep using the normal Viva packages (`app`, `gfx`, `ui`, `components`); platform
implementation belongs to the external adapter.

Build with `-tags viva_host` to exclude Viva's built-in desktop, browser,
authentication, audio, media and desktop file-watcher implementations (pure-Go
Linux `inotify` remains available on Linux-compatible targets unless overridden
through `host/filewatch`). The host must supply a text engine, window/event
handling and a renderer. Ordinary applications that do not import package
`host` or its opt-in subpackages link none of them.

## Packages

- `github.com/vivaui/viva/host`: installs the backend via `host.Use`, exposes
  `host.Backend`, `host.HostedBackend`, `host.Services`, `host.Offscreen`,
  `host.OffscreenBackend`, optional `Window*` / `Application*` /
  `LocatedFileRef` capability interfaces, shared editing/clipboard/preedit
  helpers, and generated type/constant/error aliases of `internal/platform`
  (kept in sync by `go generate ./host` and verified by
  `host.TestGeneratedUpToDate`).
- `github.com/vivaui/viva/host/scene`: generated aliases of `internal/scene`.
- `github.com/vivaui/viva/host/render`: generated aliases of `internal/render`.
- `github.com/vivaui/viva/host/input`: generated aliases of `internal/input`.
- `github.com/vivaui/viva/host/raster`: optional pure-Go CPU offscreen scene
  renderer (`raster.New(config, rasterize)`), kept separate so hosts that do not
  need CPU offscreen rasterization do not link `internal/raster`.
- `github.com/vivaui/viva/host/media`: optional native video engine factory
  (`media.UseFactory`) for `ui/video.Open`, `OpenURL` and `OpenData`.
  Installing a non-nil factory also enables shared GPU textures
  (`gfx.NativeTexture`) in the frame builder.
- `github.com/vivaui/viva/host/filewatch`: optional external directory watcher
  hook (`filewatch.UseOpener`) for `app.WatchDirectory` and `app.WatchTree`.

Frames are borrowed: consume them before invoking another framework callback.

## Services and opt-in subsystem hooks

`Backend.Services` supplies optional platform operations. Once a backend is
installed, absent services report `app.ErrUnsupported` or the documented empty
result; they never fall through to a built-in desktop or browser implementation.
An active headless `app.Driver` still intercepts test services as it does on
the built-in platforms. Shared text editing, clipboard and settings helpers
(`host.TextEditingCommand`, `host.TextHistoryCommand`,
`host.TextClipboardAction`, `host.TextClipboardEvent`, `host.AppearanceChanged`)
preserve the framework's normal behavior.

- `Services.SetAutostart` and `AutostartEnabled` own login-start changes and
  queries for a selected backend. `app.SetAutostart` and `app.AutostartEnabled`
  validate entries and IDs before dispatching. Missing callbacks return
  `app.ErrUnsupported`; no desktop login files or registry entries are accessed
  in a `viva_host` build.
- `Services.DrawsWindowControls` returns true when Viva should paint and handle
  minimize, maximize and close buttons in a custom titlebar. A missing callback
  returns false. `Services.TitlebarInsets` supplies the leading and trailing
  reserved widths in logical pixels for `app.TitlebarInsets`; a missing callback
  returns zero for both. A backend that enables Viva's buttons normally reserves
  `3 * app.WindowControlWidth` at the trailing end.
- `Services.NativeTextures` reports whether the host's renderer draws shared GPU
  textures (`gfx.NativeTexture`) carried in `Frame.TextLabels`. Hosts that only
  need native textures for `ui/video` get this enabled automatically when
  installing a factory through `host/media.UseFactory`.
- `Services.RequestNotificationPermission`, `Services.OpenFilesAsync` and
  `Services.SaveFileAsync` let non-blocking or sandboxed hosts supply
  asynchronous notification prompts and file pickers (`host.FileRef`, optional
  `host.LocatedFileRef`, and `host.FileSink`) without blocking the UI thread.
  When absent, `OpenFilesAsync` and `SaveFileAsync` fall back to `OpenFiles` and
  `SaveFile`, and `RequestNotificationPermission` reports
  `app.NotificationPermissionGranted`.
- `app/proxy.UseResolver` and `app/proxy.UseTransport` register external proxy
  lookup and ordered failover wrappers (see [system integrations](system-integrations.md)).
- `audio.UseOutput` and `audio.UseInput` register external PCM output and
  capture device openers (`audio.OutputDevice`, `audio.InputDevice`) for
  `audio.Open` and `audio.OpenInput`.
- `app/systemauth.Use` registers an external `systemauth.Provider` (including
  `systemauth.VerificationBiometric`) for `systemauth.Method` and
  `systemauth.Verify`.
- `app/singleinstance.UseClaimer` registers an external `singleinstance.Claimer`
  for `singleinstance.SingleInstance` on platforms whose OS lifecycle manages
  single-instance launch delivery instead of Unix sockets or named pipes.
- `host/media.UseFactory` and `host/filewatch.UseOpener` wire native video
  decoding and directory watching without pulling those packages into ordinary
  applications.

## Optional capability interfaces

In addition to required methods on `host.Window`, `host.Application`,
`host.WebView` and `gfx.TextEngine`, external hosts may implement any subset of
the following optional interfaces:

- **Window** (`host`): `WindowSizer`, `WindowMover`, `WindowIconSetter`,
  `WindowFullscreen`, `WindowMonitors`, `WindowTitle`, `WindowAlwaysOnTop`,
  `WindowDecoration`, `WindowWatermark`, `WindowShortcutCapturer`,
  `WindowAttention`.
- **Application** (`host`): `ApplicationMenuBar`, `ApplicationDragPreview`,
  `ApplicationOpenURL`, `ApplicationOpenFile`, `ApplicationQuitRequest`,
  `ApplicationReopen`.
- **WebView** (`host`): `WebDevTools` (open pages via `Config.Web`).
- **TextEngine** (`gfx`): `gfx.StyledTextEngine`, `gfx.FontRegistrar`,
  `gfx.FontThickener`, `gfx.FontFamilyAware`, `gfx.MonoWeightAware`.

## Offscreen rendering (`host/raster`)

`host.OffscreenBackend` is an optional capability for headless snapshots. An
adapter can implement `OffscreenBackend.NewOffscreen` by returning
`raster.New(config, rasterize)`. This pure-Go helper renders the scene without a
native window or GPU. Width and height are positive logical pixel counts; scale
is from 1 to 64, with each device dimension rounded up and limited to 16384
pixels. It draws shapes, bitmap labels, text labels, the active editor's text,
and layered holes for native views.

The optional `raster.LabelRasterizer` callback receives a `host.TextLabel`, the
scale and the required device width and height. Return tightly packed,
premultiplied BGRA pixels, top row first, or an error. The returned buffer
belongs to the renderer; do not reuse it. Bitmap labels bypass the callback and
are copied or downsampled as needed. A nil callback omits text. Secure editor
text is masked with one `•` per rune before the callback; hidden native overlays
are omitted. `Set` consumes borrowed frames and respects
`TextInputUpdate.Changed` and the nil-versus-empty `NativeViews` update
semantics.

`Image` returns a fresh premultiplied `image.RGBA`. A clear color with alpha at
least 1 forces opaque output, including native-view holes; otherwise the canvas
alpha is preserved. `Close` releases buffers and subsequent `Set` or `Image`
calls fail. Use each target from one goroutine at a time.

## Event loop ownership

Install the backend during process startup. Do not replace it while an
application is running. Dispatch input, painting and service callbacks on the
host's serial event loop, and signal `OnClosed` exactly once for each window.

A host that implements `host.HostedBackend` and returns true from
`ExternallyDriven` owns the event loop: `app.RunCanvas` and `app.RunApplication`
register the application and return. Resource cleanup must follow the window's
lifecycle; a `defer` immediately after `RunCanvas` no longer means "after the
window closes."

## Targeted contract checks

```sh
go generate ./host
CGO_ENABLED=0 go test -tags viva_host ./app ./app/proxy ./app/singleinstance ./app/systemauth ./audio ./host/... ./headless/... ./internal/filewatch ./internal/framebuild ./internal/media ./ui/video
go test ./app ./app/systemauth ./audio ./host/... ./internal/raster ./internal/framebuild ./ui/video
CGO_ENABLED=0 go build -tags viva_host ./app/... ./audio/... ./host/... ./headless/... ./internal/media/... ./internal/filewatch/... ./ui/video/...
```

These tests cover generated contract freshness, production painter frames,
offscreen rasterization, optional capability interfaces, subsystem hooks and
service ownership. Actual GPU, input-method, window, audio, media and service
behavior must also be checked in each adapter's host environment. A public
contract does not imply every adapter implements all optional capabilities.
