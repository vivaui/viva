<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="website/src/assets/viva-lockup-dark.svg">
    <img src="website/src/assets/viva-lockup.svg" alt="Viva" width="240">
  </picture>
</h1>

<p align="center"><b>Native desktop apps in Go. No WebView. No browser. No runtime to ship.</b></p>

<p align="center">English | <a href="README.zh-CN.md">简体中文</a></p>

<p align="center">
  <a href="https://vivaui.dev/en/">Website</a> ·
  <a href="https://vivaui.dev/en/docs/">Guides</a> ·
  <a href="https://github.com/vivaui/viva/releases">Releases</a> ·
  <a href="https://docs.qq.com/doc/DVXZWdWFscGxjaWVP">Community</a> ·
  <a href="https://atomgit.com/t8y2/viva">AtomGit</a>
</p>

Viva draws your interface straight through the operating system's own window and
GPU APIs — Metal on macOS, Direct3D 11 on Windows, Vulkan on Linux — and falls
back to its own CPU rasterizer on a machine with no graphics device. What you
ship is one Go program: a hello-world is about **6 MiB** on every desktop, with
nothing bundled beside it.

<p align="center">
  <img src="docs/images/architecture.webp" alt="Viva architecture: a Go application declares its UI; the Viva framework (gfx, native window, headless and WebAssembly hosts, accessibility tree) draws directly through macOS, Windows and Linux system APIs, with a built-in CPU rasterizer when there is no GPU." width="900">
</p>

## Why Viva

- **Small and quiet.** A stripped `hello` is 5.7 MiB on macOS, 6.2 MiB on Windows
  and 7.2 MiB on Linux (amd64). Rendering is event-driven: an idle window runs no frame
  loop, no timers and no polling.
- **Truly native.** Cocoa, Win32, Wayland and X11 windows, native menus, tray icons,
  the system's own secret store, and input methods that compose at the caret —
  Chinese, Japanese and Korean included.
- **Accessible from day one.** One semantic tree is mirrored into
  NSAccessibility, Windows UI Automation and Linux AT-SPI, so screen readers work
  without extra code.
- **116 components, all Go.** Forms, tables, trees, menus, dialogs, charts,
  calendars, text views — typed, themeable and owned by your source tree. No
  reflection, no `map[string]any`, no style parser at runtime. Each has a page of
  live examples at [vivaui.dev](https://vivaui.dev/en/).
- **Test the UI like any other Go code.** `go test` drives the real painter,
  router and focus rules with no window and no display server: click a control by
  name, assert on what is on screen.
- **Hot reload that keeps your state.** `viva dev` rebuilds on save and the
  window updates in place.
- **Ship it.** `viva package` writes the platform's own bundle or installer, and
  the opt-in `update` package delivers Ed25519-signed updates.
- **The same code in the browser.** The WebAssembly target (WebGL2, with a
  Canvas2D fallback) shares components, input, text and accessibility with the
  desktop.

## Hello, Viva

```go
type model struct{ clicks int }

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		if ui.Button(fmt.Sprintf("Clicked %d times", m.clicks)).Clicked() {
			m.clicks++
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Hello", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

The page is plain Go that reads your model; a click changes it, and the repaint
shows it. The complete, tested example is
[`examples/guides/hello`](examples/guides/hello).

## Get started

```sh
brew install vivaui/tap/viva        # macOS, Linux
scoop bucket add vivaui https://github.com/vivaui/homebrew-tap && scoop install viva   # Windows

viva doctor                         # is this machine ready?
viva init hello && cd hello
viva dev .                          # save a file, the window updates
```

You do not need Go first: `viva` downloads and verifies the official toolchain
when there is none. `viva init` writes a runnable project — a window, a headless
test that drives it, `viva.toml`, and an `AGENTS.md` that teaches coding
assistants the programming model. `viva build` produces the release program and
`viva package` the installer. Prebuilt archives are on every
[release](https://github.com/vivaui/viva/releases); the current one is `v0.7.1`.

Requirements: Go 1.26+ (fetched when missing). macOS needs the Xcode
command-line tools. Linux needs Pango and Cairo, plus GTK 3 for native Wayland
or XCB for X11. Viva selects the backend at startup and uses Vulkan when
available. Windows needs nothing extra. Viva loads system libraries at runtime.

## Built for real desktop work

| | |
| --- | --- |
| **Windows** | Multiple windows, frameless and custom titlebars, fullscreen, Mica and Acrylic, file drop |
| **System** | Native menu bar, tray icon and popup panel, Dock badge, system proxy, sleep prevention, audio output, secret storage |
| **Web content** | An opt-in system web view (WKWebView, WebView2, WebKitGTK) beside Viva's own drawing, loaded only when a page opens |
| **Operations** | Structured `diagnostics` that write nothing until you install a handler, and signed in-app updates |

## Learn more

- [vivaui.dev](https://vivaui.dev/en/) — guides, API reference and a live preview of every component, in English and Chinese
- `go run ./cmd/showcase` — the component gallery, running natively from this checkout
- [docs/](docs/README.md) — accessibility, web deployment, benchmarks and platform conformance

Viva targets macOS, Windows and Linux desktops, plus the browser through
WebAssembly. Mobile is not a goal, and desktop performance is never traded for it.

## Contributing

Bug reports, platform findings and documentation fixes are welcome — see
[CONTRIBUTING.md](CONTRIBUTING.md). Security problems go through
[SECURITY.md](SECURITY.md), never a public issue.

<a href="https://github.com/vivaui/viva/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=vivaui/viva&max=300&columns=15" alt="Contributors" />
</a>

<a href="https://linux.do"><img src="https://img.shields.io/badge/LINUX%20DO-Community-blue" alt="LINUX DO" /></a>

## License

Apache License 2.0. See [LICENSE](LICENSE) and
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
