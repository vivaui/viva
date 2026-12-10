//go:build !android

package linux

import (
	"fmt"
	"os"
	"strconv"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
)

// When libxcb-cursor is not installed the pointer must still follow the desktop's
// cursor theme and size instead of shrinking to the cursor font's one fixed glyph.
// libXcursor is the library the desktop and the toolkits load the same theme with,
// and it is on ordinary X11 desktops (the GTK stack links it) where libxcb-cursor
// is not; Linux Mint is one. This loader asks it for a shape's picture and the
// window turns the picture into an X cursor through RENDER, the same path an
// application picture takes. libXcursor needs no Display for this: the picture is
// loaded from the theme files by name and pixel size.

// xcursorImage mirrors libXcursor's XcursorImage: a picture in the desktop's cursor
// theme, with its hotspot and its pixels in premultiplied ARGB (0xAARRGGBB).
type xcursorImage struct {
	version uint32
	size    uint32
	width   uint32
	height  uint32
	xhot    uint32
	yhot    uint32
	delay   uint32
	pixels  *uint32
}

// xcursorLibrary is libXcursor's picture loader, tried once per window.
type xcursorLibrary struct {
	library uintptr
	load    func(file, theme *byte, size int32) *xcursorImage
	destroy func(*xcursorImage)
}

// openXCursorLibrary returns nil when the library is not there.
func openXCursorLibrary() *xcursorLibrary {
	library, err := purego.Dlopen("libXcursor.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	cursors := &xcursorLibrary{library: library}
	purego.RegisterLibFunc(&cursors.load, library, "XcursorLibraryLoadImage")
	purego.RegisterLibFunc(&cursors.destroy, library, "XcursorImageDestroy")
	return cursors
}

func (cursors *xcursorLibrary) close() {
	if cursors != nil && cursors.library != 0 {
		purego.Dlclose(cursors.library)
		cursors.library = 0
	}
}

// cursorPixelSize is the size, in device pixels, the pointer should be drawn at:
// the same choice libXcursor makes for any Xlib program (XCURSOR_SIZE, then
// Xcursor.size, then Xft.dpi at 16 points, then the screen). The fixed 16 px glyph
// fallback is only reached on a machine that lacks every cursor library, where
// there is nothing better to ask.
func cursorPixelSize(envSize, resourceSize int, dpi float64, screenDimension int, displayScale float32) int {
	switch {
	case envSize > 0:
		return min(envSize, 512)
	case resourceSize > 0:
		return min(resourceSize, 512)
	case dpi > 0:
		return min(int(dpi*16/72), 512)
	case screenDimension > 0:
		return min(max(screenDimension/48, 1), 512)
	}
	return min(max(int(16*displayScale+0.5), 1), 512)
}

// cursorSizeForWidth is cursorPixelSize for a window: it reads the environment and
// this window's tracker, and falls back to the window's own device size.
func (win *window) cursorSizeForWidth() int {
	envSize := 0
	if value := os.Getenv("XCURSOR_SIZE"); value != "" {
		if size, err := strconv.Atoi(value); err == nil && size > 0 {
			envSize = size
		}
	}
	resourceSize, dpi := 0, 0.0
	if win.tracker != nil {
		resourceSize = win.tracker.cursorSize()
		dpi = resourceDPI(win.tracker.resource)
	}
	return cursorPixelSize(envSize, resourceSize, dpi, int(min(win.width, win.height)), win.displayScale())
}

// cursorImage turns libXcursor's premultiplied picture into the non-premultiplied
// image gfx.NewCursorImage takes, keeping the desktop's own pixels and hotspot.
func cursorImage(picture *xcursorImage, displayScale float32) (*gfx.CursorImage, error) {
	width, height := int(picture.width), int(picture.height)
	if width < 1 || height < 1 || width > gfx.MaxCursorImageSize || height > gfx.MaxCursorImageSize {
		return nil, fmt.Errorf("linux: cursor picture %dx%d is outside 1..%d", width, height, gfx.MaxCursorImageSize)
	}
	if picture.pixels == nil {
		return nil, fmt.Errorf("linux: cursor picture has no pixels")
	}
	source := unsafe.Slice(picture.pixels, width*height)
	bgra := make([]byte, width*height*4)
	for index, pixel := range source {
		alpha := uint32(pixel>>24) & 0xff
		blue := uint32(pixel) & 0xff
		green := uint32(pixel>>8) & 0xff
		red := uint32(pixel>>16) & 0xff
		if alpha != 0 && alpha != 0xff {
			// libXcursor keeps the color multiplied by alpha; the picture the
			// window draws is not.
			blue = min((blue*0xff+alpha/2)/alpha, 0xff)
			green = min((green*0xff+alpha/2)/alpha, 0xff)
			red = min((red*0xff+alpha/2)/alpha, 0xff)
		}
		offset := index * 4
		bgra[offset] = byte(blue)
		bgra[offset+1] = byte(green)
		bgra[offset+2] = byte(red)
		bgra[offset+3] = byte(alpha)
	}
	hotX := min(int(picture.xhot), width-1)
	hotY := min(int(picture.yhot), height-1)
	return gfx.NewCursorImage(width, height, hotX, hotY, displayScale, bgra)
}

// applyThemePicture applies the named shape from the desktop's cursor theme through
// libXcursor. A picture is already in the desktop's pixels, so it is handed to the
// window at its own size: displayScale keeps CursorPixels from resampling it.
// It reports false when the library, the shape or RENDER is not there, so the
// caller can fall back to the cursor font glyph.
func (win *window) applyThemePicture(shape uint8) bool {
	if int(shape) >= len(cursorNames) || win.screen == nil {
		return false
	}
	if !win.xcursorTried && win.api.library != 0 {
		win.xcursorTried = true
		win.xcursor = openXCursorLibrary()
	}
	if win.xcursor == nil {
		return false
	}
	name := append([]byte(cursorNames[shape]), 0)
	var theme *byte
	if value := os.Getenv("XCURSOR_THEME"); value != "" {
		themeName := append([]byte(value), 0)
		theme = &themeName[0]
	}
	picture := win.xcursor.load(&name[0], theme, int32(win.cursorSizeForWidth()))
	if picture == nil {
		return false
	}
	defer win.xcursor.destroy(picture)
	image, err := cursorImage(picture, win.displayScale())
	if err != nil {
		return false
	}
	return win.applyCursorImage(image) == nil
}
