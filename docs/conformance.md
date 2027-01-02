# Platform conformance

Viva keeps one public API over three native backends. `cmd/viva-conformance` is how
we find out that they still mean the same thing: it runs the same lifecycle
scenarios through the public `app` package on each platform, and prints PASS,
FAIL or SKIP for each.

```sh
tools/conformance/run.sh mac        # this Mac
tools/conformance/run.sh linux      # default Linux desktop
tools/conformance/run.sh kylin      # Kylin UKUI/X11 desktop
tools/conformance/run.sh uos        # UOS DDE/X11 desktop
tools/conformance/run.sh all
VIVA_CONFORMANCE=1 go test ./cmd/viva-conformance   # on the machine you are on
```

Configure the Linux desktops in `tools/testenv/local.sh`, as described in the
[test environment guide](../tools/testenv/README.md). The program opens real
windows, so it needs a desktop session. Windows
conformance runs by hand on a real Windows machine:
cross-compile `cmd/viva-conformance`, copy the binary there, and run it in the
desktop session.

## What it checks

| Scenario | Why it matters |
| --- | --- |
| A window paints, closes from another goroutine, and closing twice is harmless | `Window.Close` is documented thread-safe and idempotent |
| An idle window does no work | the runtime's idle contract: no paint, no wake without a request |
| Watching the system appearance costs an idle window nothing | on Linux a watcher opens one session-bus connection that the event loop polls; it must add no goroutine, no wake and no report of a change nobody made |
| `Invalidate` from another goroutine wakes the window once | every background update goes through it |
| A flood of `Invalidate` calls costs about one wake per display frame, not one per call | a producer faster than the display (a terminal under a flood of output) must not set the paint rate; calls within a frame of the last paint merge into one wake at the next frame |
| A hidden window stays open and still receives wakes | an application that hides to the status area updates its icon from a window nobody can see |
| A hidden window runs `OnWake` but paints nothing until it is shown again | a window nobody can see (hidden, minimized, on another space or desktop, as far as the platform reports it) must not lay out, rasterize and present frames; the frame it missed is painted when it shows again. A window that another window merely covers keeps painting: a screen share, remote desktop or recorder still captures it |
| A panel opens, paints and closes from another goroutine | `WindowPanel` is a window kind of its own on each backend |
| A notification paints without pointer input and returns to idle | a notification may open while the pointer stays on another window |
| A status item can be added, changed and removed (SKIP where the desktop has no status area) | `AddStatusItem` and its setters on three different APIs |
| A status preview opens without activation and closes after leaving both surfaces. A host without paired pointer events keeps normal activation and menu behavior. | `TestStatusPreviewCrossesGapAndClosesOnce`, `TestStatusPreviewWithoutHoverControlLeavesIconUsable` |
| `Quit` ends the loop though windows refuse to close, even as the last-used window closes | the loop must end whatever the windows say |

It was written after the status-icon work, and each check is something a real
platform got wrong first. The last scenario fails on the Linux backend as it was
before `Quit` posted to every window, and passes now.

## What it cannot check

These need input or eyes, so they are checked by hand on each platform, with a
screenshot, when the code behind them changes:

- a click on the status icon reaches `OnClick` exactly once, per button (Windows
  reports one click as two messages, and only a real click shows it), or opens
  the system's menu when the item has a `Menu`, which closes on a click elsewhere
  and shows what the application listed when it opened, not what it listed the
  time before (KDE keeps what it was told about an id);
- a menu entry keeps its identity while the application changes its title or
  state, adds another entry above it or removes one: the click runs the handler
  of the entry the panel shows (Linux: the panel keeps the layout it read, so a
  reused id would run another entry's handler). An entry's ID must be unique
  among the entries of its menu; the same ID in another submenu is another
  entry, and an entry without an ID is known by its title.
- a panel closes when it loses focus, and the click that did it does not reopen it;
- the window manager's close button reaches `OnCloseRequest`;
- a hidden window is repainted when shown again (a compositor drops its contents);
- a custom-titlebar window with a drawn frame on Linux: shadow, round corners, a resize from the margin, maximize and restore (drawn automatically on a compositing desktop; `VIVA_LINUX_FRAME` still forces or disables it);
- a custom-titlebar window (`cmd/titlebar-demo`): minimize, maximize and restore,
  close (reaches `OnCloseRequest`), a drag of the strip, a double click on the
  strip, a drag of each edge and corner, and a click on a window button that does
  not reach `OnClick`; on Windows the system caption must not be drawn and a
  maximized window must stop at the taskbar;
- where a panel and a new window are placed on a multi-monitor or scaled screen (Linux: not
  verified with more than one monitor or a real HiDPI display);
- an operating-system input method's candidate window: the browser gate and the
  Go tests synthesize composition events, but the candidate window is the
  system's own UI. Type through a real IME on macOS, Windows and Linux with the
  Input example focused, and verify the candidate window sits at the caret and
  that commit, cancel and selection update the Go editor exactly once;
- real Safari through `safaridriver` after one-time `sudo safaridriver --enable`:
  `node tools/webcheck/safari.mjs --dir build/webcheck`. Playwright's WebKit is
  not Safari's browser shell;
- text, which each platform draws with its own engine and is not expected to match.

## Known differences

Not failures; the API reports what the platform can say.

| | macOS | Windows | Linux/X11 |
| --- | --- | --- | --- |
| Status icon position | the item's rectangle | the item's rectangle (an overflowed icon reports its place in the flyout) | the click point only |
| Panel dismissal | resign key | deactivation | `FocusOut`, from a dialog-type window (KWin gives no focus to utility or popup windows) |
| New icon with a full bar | hidden by the system, notably next to the notch | shown in the overflow flyout until promoted | up to the host |
| Corner radius of a panel | the layer's | the system's on Windows 11 (`DWMWA_WINDOW_CORNER_PREFERENCE`, set in the code, not yet checked on screen), square on Windows 10 | square |
| Shadow and round corners of a custom-titlebar window | the system's | the system's | drawn by Viva where the desktop composites ("Window frame on Linux"). GNOME/Mutter does not advertise synchronized resize, so on a drag the inset margin can lag at the dragged edge there; otherwise flat and square |

### Status previews

`examples/guides/status-preview` uses `SetHoverPreview`, handles an opening error,
keeps click activation as a fallback, and calls `RefreshMenu` after its state
changes. Optional host methods are discovered structurally; applications do not
need to name a separate hover or menu control interface.

- Windows clears the native tooltip with `NIF_TIP` and an empty `szTip` while a
  preview is enabled, and restores the latest text when disabled. Visible taskbar
  icons support paired Shell events; the Explorer overflow area keeps click and
  menu activation. The tooltip transition and overflow still need real-taskbar
  checks; native message tests alone do not prove what Explorer draws.
- macOS reports entry and exit through the status button's `NSTrackingArea`.
- Linux StatusNotifier has no paired hover events. The host owns its tooltip;
  applications can open a panel from activation or a menu. X11 uses the host's
  activation point unchanged, including zero and negative coordinates. The
  protocol gives no scale or input-source flag, so pointer proximity must not
  be used to guess device pixels or rewrite keyboard activation. A host sending
  logical coordinates on a scaled X11 desktop may place the panel incorrectly.
  Kylin/UKUI, UOS, mixed-DPI physical monitors, and native Wayland need desktop
  verification; single-screen Xvfb does not validate those hosts. On native
  Wayland the compositor controls top-level placement.

`BenchmarkStatusPreview` measures registration, duplicate entry, open/close and
menu refresh with an in-memory host. These numbers include app bookkeeping, not
native window creation or compositor latency.

## Not done, and why

What the Windows and Linux backends do not have yet, recorded so that nobody
mistakes an absence for an oversight. Items marked *measured* were tried or sized.

| Gap | Platform | Reason |
| --- | --- | --- |
| Smooth scrolling (`Precise`) | Linux | It needs XInput2 valuators, and a window that selects XI2 events stops receiving the core pointer events, so the whole pointer path would move. The test machine's Xvnc has no scroll valuator, so the code could not be verified; none was added. |
| Text Services Framework | Windows | IMM32 is used (candidate placement, reconversion, clause styling). TSF means implementing `ITextStoreACP`; not done. |
| Toast notifications | Windows | They need a Start-menu shortcut carrying an AppUserModelID, and NSIS cannot write that property without a plugin. A balloon is shown instead. The process AppUserModelID is set only when the application sets `Config.Class`, so a pinned shortcut and its window group together. |
| Notification click callbacks | all | `Notification` has none on any platform; adding it to one would make the three differ. |
| Full-screen mode | Windows, Linux | `WindowActions` has no full-screen member. The Linux side already treats `_NET_WM_STATE_FULLSCREEN` like maximize (no margin); the API wants `ToggleFullscreen` and `Fullscreen`. |
| A native application menu | Windows, Linux | macOS installs an application menu bar with `Application.SetMenuBar`; Windows and Linux build the menu in the window with `components.Menubar`, as the platform's own menu bar is not part of the contract there. |
| Colour management, HDR, wide gamut | all | Every backend writes sRGB-ish values; nothing converts. Not measured. |
| Arm64 UI Automation | Windows | The floating-point thunk exists for amd64 only. |
| AppImage | Linux | `viva package --format appimage` writes a SquashFS 4.0 image in Go and prepends a type 2 runtime the caller passes with `--appimage-runtime FILE` (the runtime is not bundled; AppImage/type2-runtime publishes one per architecture). Checked on Ubuntu 22.04 x86_64: `unsquashfs -ll -o OFFSET` listed the image, the runtime's own `--appimage-extract` unpacked it, and a fixture AppImage ran through the FUSE runtime and with `APPIMAGE_EXTRACT_AND_RUN=1`, passing arguments and setting `APPIMAGE` and `APPDIR`. The Motty window started from an AppImage, desktop integration (appimaged/AppImageLauncher), and arm64 execution are not yet run; AppImages do not self-update. |
| A flat accessibility tree | Windows, macOS | Every node hangs from the window; Linux derives parents from geometry. |
| XIM input | Linux | Composition goes through IBus (IBus and Fcitx5's IBus frontend) or Fcitx 4's own protocol; XIM-only applications cannot compose. |
| Text in arbitrary quads | Canvas2D (approximate) | `Canvas.LabelQuad` warps a line into a general quad with per-corner tints on macOS Metal, CPU (`internal/raster`/`internal/softscene`), Windows D3D11, Linux Vulkan, and WebGL2. Canvas2D approximates it with horizontal strips and a corner-to-corner tint gradient. `Canvas.FillQuad` is two triangles and draws on every backend. |
| Tabular numerals (`tnum`) | Web | Desktop shapers (CoreText, DirectWrite, Pango) and `gfx.ReferenceTextEngine` apply OpenType `tnum` when `gfx.TextStyle.TabularNums` (or `Box.TabularNums`) is set. Web uses the font's default numeral style for drawing, measurement, and editing geometry. |
| Bitmap images in arbitrary quads | all | `Canvas.DrawBitmapQuad` resamples source pixels into an axis-aligned image before platform rendering, so every backend preserves the quad without requiring native image warping. Output is bounded to 16,384 pixels per side and 16 million pixels total. |

## Test environments

Windows is a physical Windows 11 machine with a real GPU; Linux is KDE Plasma on
X11 with software Vulkan. macOS is arm64; Intel Macs, their GPUs, IME and text
rasterization are not part of that matrix. The Linux machine's software renderer
is evidence for behavior, not for GPU performance.

The default Linux build selects XCB on X11 and GTK 3 on native Wayland.
The text-input workflow checks both paths and Wayland Vulkan presentation.
The forced GTK 3 shell is vetted and
tested with `-tags vivagtk`: its contracts and the GTK input-method path run under
X11 in CI, and its Wayland-only paths — the subsurface, the seat and the input
regions — run in the text-input workflow against a nested weston compositor.

## Selecting a desktop renderer

Set the renderer on each window's `app.Config`. Its page, controls and drawing
commands work unchanged with either backend.

```go
config := app.Config{Title: "Viewer", Renderer: app.RendererCPU}
```

| Selection | Behavior |
| --- | --- |
| `app.RendererAuto` (default) | Use the platform's existing choice and allow its software fallback. |
| `app.RendererGPU` | Require a hardware device. A software Vulkan device or WARP cannot satisfy this request. |
| `app.RendererCPU` | Use the CPU rasterizer on Linux and macOS, or Direct3D WARP on Windows. |

Explicit choices override the software and Vulkan environment switches below.
They also apply to desktop headless screenshots. Linux headless Auto retains
its existing support for software Vulkan. The policy covers Viva's scene,
independently of the desktop compositor, native child views or video decoding.

Use `errors.Is(err, app.ErrNoGraphics)` to detect unavailable hardware.
An explicit GPU request also fails on CPU-only GTK drawing areas. On Wayland
surface creation can report failure through the application loop after mapping.
On Windows repeated device loss stops a hardware-only window at the point
where Auto would try WARP.

## Machines without a GPU

Windows falls back to WARP, Direct3D's software device. Set
`VIVA_SOFTWARE_RENDERING=1` to exercise WARP for windows, device recovery and offscreen
rendering even on a machine with a hardware driver.

Linux prefers hardware Vulkan. If only software Vulkan (such as Mesa's lavapipe) is
available, a new window can select the CPU rasterizer (`internal/raster`) before creating
a Vulkan logical device. `VIVA_LINUX_RENDERER=vulkan` allows software Vulkan.
`VIVA_SOFTWARE_RENDERING=1` takes precedence and forces CPU rendering.
Local X11 connections can send large updates through MIT-SHM 1.2. If the extension,
file descriptor or shared transfer fails, the same frame goes through ordinary XCB
PutImage. Remote connections use PutImage directly.

CPU rendering on macOS and Linux reuses pixels for vertical text scrolling when the
visible layers, clips and background match. A cursor, selection or overlay can require
repainting instead. The display always receives the moved region as well as newly
exposed rows. Run `BenchmarkCPUScrollRows` in `internal/platform/linux` to measure
composition with the native text engine at 100%, 150% and 200% scale.

On Linux, the CPU path blends text with the same per-channel LCD antialiasing as the
GPU when the desktop asks for it and the window is opaque, and in grayscale otherwise; on
a compositing desktop it also draws the transparent frame margin (shadow and round
corners) of a custom-titlebar window. If the CPU renderer cannot start either,
`OpenWindow` fails with an error that wraps `app.ErrNoGraphics` and names what to install.
macOS draws with Metal when the machine has a device. A Mac without one (an Intel virtual
machine is the common case) draws its window with the same CPU scene: `internal/softscene`
shared with the Linux path, labels rasterized by CoreText, the canvas presented in a plain
layer, and the native text editor composited in its layer. `VIVA_SOFTWARE_RENDERING=1`
asks for it on a Mac that does have Metal. A server with no display at all (most cloud
machines) cannot open a window on any platform: give it a virtual display (Xvfb or Xvnc on
Linux) or use the headless build (`-tags vivahead`), which renders offscreen.
The headless renderer needs no graphics driver of its own: with no Vulkan driver on Linux,
or no Metal device on macOS, it draws on the CPU (`internal/raster`), within a few levels
of the GPU pipelines per channel (checked against lavapipe on Linux), with the same LCD
text antialiasing when the desktop asks for it and the target is opaque. On macOS the CPU
headless renderer also draws the native text editor, as the window does.
`VIVA_SOFTWARE_RENDERING=1` asks for the CPU renderer in headless builds on Linux and
macOS, so the CPU pipelines can be exercised on a machine that has a device.
The Linux test machine is a virtual display plus lavapipe. The case of no Vulkan
loader at all is covered by a unit test and by the CPU renderer's live X11 test run
with the loader hidden, not by a machine that physically lacks the library.

## Visual parity

The conformance run above checks that the platforms *behave* alike; `tools/visualparity`
checks that they *look* alike. The rule: sizes, spacing, colors,
shapes and the layout of everything that does not depend on a font are the same on macOS,
Windows and Linux. **Text is not**: Viva lays a line out, draws it, and places its caret,
selection and clicks from the one line the platform's own engine shaped (CoreText,
DirectWrite, Pango, the browser; `gfx.TextEngine`), as a native application does. A string
is therefore as wide as the glyphs that are drawn, nothing is squeezed, and the widths of
auto-sized buttons, tabs and tooltips differ between platforms by the difference between
their fonts. A layout that must not move with the font declares its sizes (`ui`).

The reference metrics (`internal/textmetrics`: the advance widths of a reference font plus
rules for CJK, emoji and the rest) remain as the measurer of unit tests and of
`tools/visualparity`'s layout golden (`headless.Options.ReferenceText`), so that golden and
`internal/goldens` do not depend on the machine that wrote them. A headless screenshot
measures with the platform's engine, as a window does.

```sh
tools/visualparity/run_all.sh                    # both, results in /tmp/parity-{mac,linux}
tools/visualparity/run_all.sh linux              # one of them
go run -tags vivahead ./tools/visualparity run -out /tmp/parity-mac      # macOS by hand (vivahead for the renderer)
go run ./tools/visualparity compare -out /tmp/parity-diff /tmp/parity-mac /tmp/parity-linux
go test -tags vivahead ./tools/visualparity       # the guards below, on this machine
tools/testenv/go-test.sh linux ./tools/visualparity     # and on the Linux machine
```

`run` renders a fixed catalogue with the platform's own offscreen renderer (the one
`headless.Session.Image` uses; no window is opened): a form (buttons in every variant
and size, switches, checkboxes, fields, a segmented control, a closed select, a slider
and a progress bar), an open select, a sorted table with a selected row, two tab strips,
a dialog over a scrim, a scrolled and clipped list, cards with borders of 0.5 to 3
pixels, corner radii of 0 to 16 and circles, text specimens (sizes 11 to 24, the four weights,
Latin, CJK, emoji, mixed, mono in both faces, wrapped paragraphs at three widths, and for the
complex scripts Arabic, Persian, Hebrew, Thai, Hindi, Bengali, Tamil, Telugu, Korean, Khmer and Myanmar, mixed direction
lines and wrapped paragraphs of the complex scripts) and a
baseline probe; each in the light and the dark theme, at 1x, 1.5x and 2x. For each it writes a PNG and a JSON of the canvas's layout
facts: every text with its bounds, style and the width layout gave it (the reference
metrics, for the golden), every rectangle, triangle and hit region. The facts are read from the canvas, so they do not depend on rasterization.

`compare` reports, for two platforms:

| Report | What it says |
| --- | --- |
| Text measurement | the platform engines' natural width ratio of the same string over sizes 11 to 24 and four weights, by script; the fonts' line boxes; the fixed-pitch cells; the fonts fontconfig resolves on Linux (diagnostic: layout does not use any of it) |
| Layout facts | every text, rectangle, triangle and hit that moved by more than 0.5 px, grouped by kind and axis; items that exist on one side only are structure changes (a different line break, for one). Expected: none |
| Pixels outside text | text bounds masked: differing-pixel ratio, mean and maximum difference, and each differing pixel classified as noise (up to 2 levels off an edge), flat (a fill of another color), aa (an edge pixel that differs by up to 96 levels: anti-aliasing) or shape (an edge pixel that differs by more: the edge is somewhere else); diff PNGs |
| Glyph placement | from the baseline probe, in pixels from the top of the line box: baseline row, cap height, x-height and relative ink mass of the same text on both |

### Tolerances and guards

`go test ./tools/visualparity` (with `-tags vivahead` on macOS) runs on each platform:

- the layout of every scene (light theme), texts included, measured with the reference
  metrics, equals the committed golden `tools/visualparity/testdata/layout.json` within
  **0.5 px**: it fails when Viva's own layout, the reference metrics or a platform's
  rounding changes. A deliberate change regenerates it on
  any platform (the golden does not depend on the machine):
  `go test ./tools/visualparity -run LayoutIsTheSame -update`;
- the dark theme moves nothing;
- the ink of a line drawn at 11 to 20 px in four weights (Latin, and digits before CJK) starts
  within 0.2 em of where the platform's text engine puts it, and ends inside the advance box
  of its last glyph: how far short of the engine's width the ink stops is that glyph's side
  bearing, which the font decides (Noto Sans's `1` carries a quarter em), but the ink may not
  stop before the glyph begins. Layout and drawing use the same shaped line, so a font that
  does not scale with the size, a semibold emboldened from regular, or a draw path that shapes
  differently from the measuring one leaves the band;
- each platform draws its specimens through the label rasterizer and as a platform
  application does, in one native call, and the label's edge energy per ink and its share of
  solid pixels stay at the native drawing's (`internal/textsharp`, the sharpness and
  fidelity tests of each platform package; macOS needs `-tags vivahead`).

Pixel results are reported, not asserted, except the Windows edge test
(`TestRoundedEdgesAreFeatheredOverOneDevicePixel`): on a GPU-less machine the images come
from software rasterizers, which are not evidence for a GPU's rounding.

### Known differences, by design

- Glyph shapes, stroke weight, hinting and the width of every string: each platform draws and
  measures with its own font (SF, Segoe UI, and Noto Sans or whatever the desktop names for
  sans), so a label that is as wide as its text is as wide as that platform's text.
  Layouts built from declared sizes do not move.
- The columns of a terminal depend on the font: a cell is the advance and line box of the
  face's own font as the platform measures them (`gfx.MonoCellEngine`), so a terminal has
  the columns and rows the same font gives a native terminal, and they differ between
  platforms and fonts. A canvas with no such engine (the reference engine, the browser)
  uses the reference cell, 0.6 em by 1.18 em.
- The font of a script nobody asked for: CJK comes from PingFang (macOS), the font linked
  to Segoe UI (Microsoft YaHei UI on the Windows test machine) or Noto Sans CJK (Linux).
- Emoji: Apple Color Emoji, Noto Color Emoji and (through DirectWrite) Segoe UI Emoji are
  colored.
- Fixed-pitch faces: SF Mono, Consolas and Noto Sans Mono advance 0.62, 0.55 and 0.60 of the
  size, and a terminal's cell is that advance, made whole in device pixels. Non-ASCII runs of a
  grid keep their own advances.
- Windows draws text with DirectWrite at fractional advances, so a word can be
  off its layout width by the difference of the fonts; CJK widths vary with the size
  (a 13 px Chinese string is 1.24 to 1.32 times macOS's natural width).
- Linux has one display scale per window, found from the user's settings (see "Display scale on
  Linux"), not per monitor: X11 has no per-monitor scale, so a window moved between monitors
  of different density changes only when the scale came from RandR.
- The parity numbers above were measured with software rasterizers (lavapipe on
  Linux, WARP on Windows). Their per-pixel rounding (the scrim over white is 127
  there and 128 on Metal) is not that of a GPU.

## Display scale on Windows

The window's scale is the monitor's dpi over 96 (`GetDpiForWindow`, and `WM_DPICHANGED` when it
moves). `VIVA_SCALE` overrides it for Viva alone, snapped to quarters and kept between 1 and 8, as on
Linux: it draws a window at 125% or 150% on a display at 100%, which is how fractional scaling
was measured. The renderer puts every label texture and image on a whole device pixel.

## Fullscreen windows

`Window.SetFullscreen` requests native fullscreen; `Config.OnFullscreen` publishes
the transition before resize/frame callbacks, and `Window.Fullscreen` is already
updated inside that callback. Driver and headless-host tests cover ordering,
idempotence, normal-placement restoration, full monitor bounds, caption-button
removal, inert move regions, reentrant requests, and concurrent window state reads.
Those tests do not establish native window-manager behavior.

`Window.SetFullscreenAllMonitors` and `Window.Monitors` are covered the same way by
simulated displays; no real multi-monitor span is established by those tests.

Native acceptance still requires these runs on real desktops:

- Windows: enter from normal and maximized placement, cover the monitor rather
  than the taskbar work area, leave and restore the prior placement/show state;
  try edge resizing, titlebar dragging/double-clicking, minimize/restore, monitor
  removal, and a DPI change while fullscreen.
- macOS: use both the application API and native green-button/system shortcuts;
  verify Spaces animation, callback-before-resize ordering, rapid opposite
  requests, failed transitions, and normal-placement restoration.
- Linux X11 and GTK/Wayland: verify window-manager-initiated changes, full monitor
  coverage, caption/frame/input removal, display changes, and restoration of
  maximized and normal placement. Behavior depends on the compositor/WM.

The existing hidden AppKit fixture tests compile the callback bridge; they do
not exercise real fullscreen transitions. No native fullscreen visual or
physical keyboard behavior is claimed from the headless tests.

## Window frame on Linux

A `WindowCustomTitlebar` window has no frame from the window manager, so on X11 it has
no shadow and square corners. On a desktop that composites (a `_NET_WM_CM_S0` owner)
and with a GPU, Viva makes the window 24 logical pixels larger on every side, draws the
content in the middle with 10-pixel round corners and a soft shadow in the margin, and
tells the window manager with `_GTK_FRAME_EXTENTS` that the margin is not the window:
`Frame`, `OnFrameChange`, `OnResize` and pointer positions are the content's. The
margin takes input only 8 pixels out (a press there resizes), and it is dropped while
the window is maximized or fullscreen. The window has a 32-bit visual and its swapchain
composites with premultiplied alpha.

`VIVA_LINUX_FRAME` chooses: unset is automatic, `on` also draws it on a software device,
`force` skips the check for a compositor (tests), `off` never draws it. Software
devices are left out of the automatic choice because Mesa 22.3's software presentation
puts a 24-bit image into a 32-bit window, which the X server refuses, and the window is
then invisible; Mesa 25.0.7 presents it correctly.

Verified on the Linux test machine (KWin on X11, compositing with OpenGL, lavapipe from
Mesa 25.0.7 selected with `VIVA_LINUX_FRAME=on` and `VK_ICD_FILENAMES`): the window, its
shadow and corners on screen, a click on a control, a drag of the margin that resizes,
maximize and restore. Not verified: a real GPU, GNOME/Mutter, a HiDPI display.

During an interactive resize the window answers `_NET_WM_SYNC_REQUEST` after drawing the
new size (KWin sends one for each step; seen answered), and `_NET_WM_PING`. A lost Vulkan
device or surface is made again and the frame drawn again (tested with failures injected
at the Vulkan call; a real driver reset has not been caused).

## Display scale on Linux

Layout, window sizes, pointer and screen positions are in logical pixels on every
platform, and the window and the renderer work in device pixels: a window of
`Config.Width` x `Config.Height` is `round(size * scale)` device pixels, the swapchain
has that extent, canvas and label clips are rounded to device pixels (a clip edge to the
nearest one, as on macOS and Windows), and text is rasterized at its logical size times the
scale. `platform.Size` given to `OnResize`, pointer, scroll and drop coordinates, `ScreenX/Y`,
`Window.Frame` and `Config.Origin` are logical (device pixels over the scale); the input
method's caret rectangle and a panel's placement, which the host reports in pixels, are device.

The scale is the first of these that says anything (`internal/platform/linux/display_scale.go`):

1. `VIVA_SCALE`, then `QT_SCALE_FACTOR`, then `QT_SCREEN_SCALE_FACTORS` (the entry for the
   window's monitor, else the first without a name, else the first), then `GDK_SCALE`;
2. the XSETTINGS manager: `Xft/DPI` over 96 (144 is 1.5), else `Gdk/WindowScalingFactor`
   (GNOME keeps `Xft/DPI` at 96 and scales by the factor; a manager that says 96 ends the search);
3. `Xft.dpi` in the X resource database (`xrdb`);
4. RandR 1.5 (else the core screen): the monitor under the window's center, only when its
   physical size is plausible (at least 100 x 60 mm, 40 to 800 dpi, the same across and down);
5. 1.

It is snapped to quarters (1.25, 1.5, 1.75, 2 ...), never below 1 and at most 8. It is read when
the window opens, again when the XSETTINGS manager rewrites its property (the window listens to
that one window; nothing polls), when the window gains focus (picks up `xrdb` changes and a manager
that started later) and, only if the scale came from RandR and there is more than one monitor, when the
window moves. A change keeps the window's logical size (the window manager has the last word:
a maximized window keeps its device size). Cursors come from the user's theme through
`libxcb-cursor` when it is installed, which sizes them from `Xcursor.size` or `Xft.dpi`; they are
not scaled by `VIVA_SCALE` or the other environment variables alone.

Measured (`tools/visualparity`, Linux against macOS and Windows, `fixed` mode, text masked,
same machines as above; 15 scenes, light and dark):

| Scale | Linux vs macOS: edge pixels differing (aa) / shape / max level | Linux vs Windows: aa / shape |
| --- | --- | --- |
| 1x | 8,134 / 0 / 2 | 261 / 0 |
| 1.5x | 11,793 / 0 / 2 | 7,463 / 0 |
| 2x | 10,912 / 0 / 2 | 422 / 0 |

(macOS against Windows: 8,122, 15,180 and 10,801 at 1x, 1.5x and 2x.) The `flat` class in the
totals is the scrim over white (127 against 128) in the dialog scene. Layout facts agree to 0.00 px
at every scale. On the Linux machine a real window with `VIVA_SCALE=2`, `GDK_SCALE=2` and
`QT_SCALE_FACTOR=1.5` showed a 160 x 40 logical button as 320 x 80 and 240 x 60 screen pixels with
the same layout; a pointer press at 2x landed on the control it was over; changing `Xft.dpi` in
`xrdb` while the window was open resized it to 2x when it next gained focus.
