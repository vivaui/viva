package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/internal/platform"
)

// WindowIcon is the application's square picture, the source of every icon the
// desktop shows for a running window; see Config.Icon. Supply it as the artist
// drew it: a full-bleed square, which each platform shapes to its own convention
// (the macOS tile with its margin; the plain rounded tile elsewhere for large
// icons, and the mark alone on a transparent canvas where the desktop draws the
// icon small), or a picture whose corners are transparent, which is only scaled.
type WindowIcon struct {
	// Size is the width and height in pixels. 512 or more keeps it sharp where the
	// desktop shows it large.
	Size int
	// RGBA is Size*Size straight (not premultiplied) 8-bit pixels, top row first.
	RGBA []byte
	// ResourcePath optionally names a persistent, absolute .ico file on Windows.
	// With Config.Class set, it also supplies the taskbar group's and newly
	// pinned shortcut's icon. The caller owns this file and must keep it after
	// exit. Other platforms ignore it. Existing shortcuts are not edited.
	ResourcePath string
}

type windowIconControl interface {
	SetIcon(WindowIcon) error
}

// SetIcon replaces the running window's title-bar and task-switcher icon. On
// macOS it replaces the application's Dock icon, including in an .app bundle;
// on Windows, see ResourcePath for grouped/pinned taskbar icons; on Wayland the
// compositor may keep the desktop entry's icon. Installed launchers and signed
// application resources are not changed. Calls are safe
// from any goroutine. The pixels are copied before returning. An empty or
// invalid icon changes nothing; unsupported hosts return ErrUnsupported.
func (window *Window) SetIcon(icon WindowIcon) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	if err := icon.validate(); err != nil {
		return err
	}
	if icon.Size == 0 {
		return fmt.Errorf("app: window icon must not be empty")
	}
	control, ok := window.control.(windowIconControl)
	if !ok {
		return fmt.Errorf("%w: window icons", ErrUnsupported)
	}
	icon.RGBA = append([]byte(nil), icon.RGBA...)
	return control.SetIcon(icon)
}

type applicationIconHost interface {
	SetIcon(WindowIcon) error
}

// SetIcon replaces the icon the desktop shows for the application itself where
// that is not owned by a window: the macOS Dock tile, including for an .app
// bundle. Call it from the startup callback before opening the first window
// to replace the launcher's icon as early as possible. Other
// platforms return ErrUnsupported. Calls are safe from any goroutine on hosts
// that implement them; the pixels are copied before returning. An empty or
// invalid icon changes nothing.
func (application *Application) SetIcon(icon WindowIcon) error {
	if application == nil || application.host == nil {
		return fmt.Errorf("app: application is not running")
	}
	if err := icon.validate(); err != nil {
		return err
	}
	if icon.Size == 0 {
		return fmt.Errorf("app: application icon must not be empty")
	}
	host, ok := application.host.(applicationIconHost)
	if !ok {
		return fmt.Errorf("%w: application icons", ErrUnsupported)
	}
	icon.RGBA = append([]byte(nil), icon.RGBA...)
	return host.SetIcon(icon)
}

// StatusIcon is the picture as a status-area icon of size pixels, in the form
// the platform's status area expects. macOS tints its icons to the menu bar, so
// there it is the picture's mark alone, a template; Windows and Linux show an
// icon as it is, so there it is the mark alone on a transparent canvas: a
// status area draws the icon tiny, and a tile's background and the canvas
// margin a large icon carries would leave the mark smaller and boxed in beside
// the icons around it.
func (icon WindowIcon) StatusIcon(size int) StatusIcon {
	if runtime.GOOS == "darwin" {
		mark := icon.platform().Silhouette(size)
		return StatusIcon{Size: mark.Size, RGBA: mark.RGBA, Template: true}
	}
	mark := icon.platform().Cutout(size)
	return StatusIcon{Size: mark.Size, RGBA: mark.RGBA}
}

func (icon WindowIcon) validate() error {
	if runtime.GOOS == "windows" && icon.ResourcePath != "" &&
		(!filepath.IsAbs(icon.ResourcePath) || strings.ContainsRune(icon.ResourcePath, 0)) {
		return fmt.Errorf("app: icon resource must be an absolute path without NUL")
	}
	if icon.Size == 0 && len(icon.RGBA) == 0 {
		return nil
	}
	if !icon.platform().Valid() {
		return fmt.Errorf("app: window icon must be Size*Size*4 bytes with Size between 1 and 1024, got size %d and %d bytes", icon.Size, len(icon.RGBA))
	}
	return nil
}

func (icon WindowIcon) platform() platform.WindowIcon {
	return platform.WindowIcon{Size: icon.Size, RGBA: icon.RGBA, ResourcePath: icon.ResourcePath}
}
