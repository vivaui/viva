# Window blur

`app.Config.WindowBlur` asks the platform to blur what lies behind a window.
The callback is read on the window thread after each paint; a positive radius
enables the blur, zero disables it. A window must composite over the desktop
(`app.Config.Transparent` or a `WindowTransparency` that currently returns true)
for the blur to be visible: an opaque window covers whatever the platform put
behind it.

The radius is honored in points where `app.CapabilityWindowBlurRadius` is
reported. Elsewhere a positive radius selects the platform's own blur:

| Platform | Native path | Radius |
| --- | --- | --- |
| macOS | The window server's background blur, applied by window number | 1–100 points |
| Windows | Blur behind on older builds, system Acrylic on Windows 11 22H2+ | Fixed by the system |
| Linux (X11) | `_KDE_NET_WM_BLUR_BEHIND_REGION` on the window | Fixed by the compositor |

`app.CapabilityWindowBlur` reports that the build has a blur path at all.

## macOS

The window server's blur is a private Core Graphics API. Viva resolves its
symbols at run time and leaves the window unblurred when they are absent, so a
system without the API still opens the window. The call is made only when the
radius changes, not on every frame.

## Windows

An explicit `WindowBackdrop` takes precedence over `WindowBlur`. On Windows 10
1809 through Windows 11 21H2, `WindowBlur` uses the legacy blur-behind accent
without a tint. Legacy Acrylic can lag when a window moves. Blur behind keeps
the blur enabled throughout a drag and leaves tinting to the application.
Explicit `BackdropAcrylic` requests still select Acrylic. From Windows 11 22H2,
both requests use the system Acrylic backdrop.

The [material policy](windows-materials.md) applies to both blur paths. High
contrast, disabled transparency and battery saver suppress blur.
`OnBackdropChange` reports API activation. Turning blur off preserves desktop
transparency on a composed transparent window.

## Linux

The X11 adapter sets `_KDE_NET_WM_BLUR_BEHIND_REGION` to the content rectangle
inside the drawn frame's margin. KWin reads that hint and blurs the region;
compositors without the hint (GNOME's Mutter, for example) ignore it and show
the window unblurred. There is no portable way to ask for a specific strength,
and no way to detect whether the compositor honored the hint. The property is
removed when the radius returns to zero. The GTK shell has no blur path.

## Cost

An application that leaves `WindowBlur` nil pays nothing. One that sets it pays
one callback per paint and a native call only when the radius changes. The
callback must not block or allocate.
