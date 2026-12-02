# External host backends

An external platform adapter installs `host.Backend` using `host.Use` before
running an application. The backend receives the same painter frames and input
contracts as Viva's built-in platforms. Controls, layout and application code
keep using the normal Viva packages (`app`, `gfx`, `ui`, `components`); platform
implementation belongs to the external adapter.

Build with `-tags viva_host` to exclude Viva's built-in desktop, browser,
authentication and audio implementations. The host must supply a text engine,
window/event handling and a renderer. Ordinary applications that do not import
package `host` link none of it.

## Packages

- `github.com/vivaui/viva/host`: installs the backend via `host.Use`, exposes
  `host.Backend`, `host.HostedBackend`, `host.Services`, `host.Offscreen`,
  `host.OffscreenBackend`, shared editing/clipboard/preedit helpers, and
  generated type/constant/error aliases of `internal/platform` (kept in sync by
  `go generate ./host` and verified by `host.TestGeneratedUpToDate`).
- `github.com/vivaui/viva/host/scene`: generated aliases of `internal/scene`.
- `github.com/vivaui/viva/host/render`: generated aliases of `internal/render`.
- `github.com/vivaui/viva/host/input`: generated aliases of `internal/input`.
- `github.com/vivaui/viva/host/raster`: optional pure-Go CPU offscreen scene
  renderer (`raster.New(config, rasterize)`), kept separate so hosts that do not
  need CPU offscreen rasterization do not link `internal/raster`.

Frames are borrowed: consume them before invoking another framework callback.

## Services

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
- `app/proxy.UseResolver` and `app/proxy.UseTransport` register external proxy
  lookup and ordered failover wrappers (see [system integrations](system-integrations.md)).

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
CGO_ENABLED=0 go test -tags viva_host ./app ./app/proxy ./app/singleinstance ./host/... ./headless/...
go test ./app ./host/... ./internal/raster
CGO_ENABLED=0 go build -tags viva_host ./app/... ./host/... ./headless/... ./audio/...
```

These tests cover generated contract freshness, production painter frames,
offscreen rasterization and service ownership. Actual GPU, input-method, window
and service behavior must also be checked in each adapter's host environment. A
public contract does not imply every adapter implements all optional
capabilities.
