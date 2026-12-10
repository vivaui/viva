//go:build !android

package linux

import (
	"testing"
)

func TestCursorPixelSize(t *testing.T) {
	cases := []struct {
		name          string
		env, resource int
		dpi           float64
		dimension     int
		scale         float32
		want          int
	}{
		{name: "environment wins", env: 48, resource: 24, dpi: 192, dimension: 1080, scale: 2, want: 48},
		{name: "Xcursor.size", resource: 32, dpi: 192, dimension: 1080, scale: 2, want: 32},
		{name: "Xft.dpi at 16 points", dpi: 192, dimension: 1080, scale: 2, want: 42},
		{name: "Xft.dpi ordinary", dpi: 96, dimension: 1080, scale: 1, want: 21},
		{name: "screen dimension", dimension: 1080, scale: 1, want: 22},
		{name: "window scale", scale: 2, want: 32},
		{name: "clamped to 512", env: 9999, want: 512},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cursorPixelSize(tc.env, tc.resource, tc.dpi, tc.dimension, tc.scale); got != tc.want {
				t.Fatalf("cursorPixelSize(%d, %d, %v, %d, %v) = %d, want %d",
					tc.env, tc.resource, tc.dpi, tc.dimension, tc.scale, got, tc.want)
			}
		})
	}
}

func TestCursorImageUnpremultipliesAndClampsHotspot(t *testing.T) {
	pixels := []uint32{
		0x80402010, // premultiplied; alpha 0x80
		0xff00ff00, // opaque green
		0x00000000, // transparent
		0xffffffff, // opaque white
	}
	picture := &xcursorImage{width: 2, height: 2, xhot: 5, yhot: 1, pixels: &pixels[0]}
	image, err := cursorImage(picture, 2)
	if err != nil {
		t.Fatalf("cursorImage: %v", err)
	}
	if width, height := image.Size(); width != 2 || height != 2 {
		t.Fatalf("size = %dx%d, want 2x2", width, height)
	}
	if scale := image.Scale(); scale != 2 {
		t.Fatalf("scale = %v, want 2", scale)
	}
	if x, y := image.Hotspot(); x != 1 || y != 1 {
		t.Fatalf("hotspot = %d,%d, want 1,1", x, y)
	}
	want := []byte{
		32, 64, 128, 128,
		0, 255, 0, 255,
		0, 0, 0, 0,
		255, 255, 255, 255,
	}
	if got := image.Pixels(); string(got) != string(want) {
		t.Fatalf("pixels = %v, want %v", got, want)
	}
}

// A window without libxcb-cursor still draws the shape from the desktop's theme
// through libXcursor, at the theme's own size, instead of the tiny fixed glyph.
func TestSetCursorShapeUsesThemePictureWithoutXCBCursor(t *testing.T) {
	var applied uint32
	nextID := uint32(40)
	api := &xcbAPI{
		library:    1,
		generateID: func(uintptr) uint32 { nextID++; return nextID },
		createPixmap: func(uintptr, uint8, uint32, uint32, uint16, uint16) xcbVoidCookie {
			return xcbVoidCookie{Sequence: 1}
		},
		createGC: func(uintptr, uint32, uint32, uint32, *uint32) xcbVoidCookie { return xcbVoidCookie{Sequence: 1} },
		putImage: func(uintptr, uint8, uint32, uint32, uint16, uint16, int16, int16, uint8, uint8, uint32, *byte) xcbVoidCookie {
			return xcbVoidCookie{Sequence: 1}
		},
		freeGC:     func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		freePixmap: func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		freeCursor: func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		changeWindow: func(_ uintptr, _ uint32, mask uint32, values *uint32) xcbVoidCookie {
			if mask != xcbCWCursor {
				t.Fatalf("window mask = %#x", mask)
			}
			applied = *values
			return xcbVoidCookie{Sequence: 1}
		},
		requestCheck:       func(uintptr, xcbVoidCookie) *xcbGenericError { return nil },
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
		openFont: func(uintptr, uint32, uint16, *byte) xcbVoidCookie {
			t.Fatal("the fallback must not reach the cursor font while a theme picture is available")
			return xcbVoidCookie{}
		},
		createGlyphCursor: func(uintptr, uint32, uint32, uint32, uint16, uint16, uint16, uint16, uint16, uint16, uint16, uint16) xcbVoidCookie {
			t.Fatal("the fallback must not reach the cursor font while a theme picture is available")
			return xcbVoidCookie{}
		},
	}
	render := &xcbRender{
		argb32: 1,
		createPicture: func(uintptr, uint32, uint32, uint32, uint32, *uint32) xcbVoidCookie {
			return xcbVoidCookie{Sequence: 1}
		},
		freePicture: func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		createCursor: func(uintptr, uint32, uint32, uint16, uint16) xcbVoidCookie {
			return xcbVoidCookie{Sequence: 1}
		},
	}
	pixels := []uint32{0xff000000}
	win := &window{
		api: api, connection: 1, id: 2, cursor: 9, screen: &xcbScreen{Root: 3},
		render: render, renderTried: true,
		cursorsTried: true, // no libxcb-cursor
		xcursorTried: true,
		xcursor: &xcursorLibrary{
			load: func(_ *byte, _ *byte, size int32) *xcursorImage {
				if size <= 0 {
					t.Fatalf("asked libXcursor for size %d", size)
				}
				return &xcursorImage{width: 1, height: 1, pixels: &pixels[0]}
			},
			destroy: func(*xcursorImage) {},
		},
	}
	t.Setenv("XCURSOR_SIZE", "48")
	activeWindow.Store(win)
	t.Cleanup(func() { activeWindow.Store(nil) })

	if err := SetCursorShape(0); err != nil {
		t.Fatalf("SetCursorShape: %v", err)
	}
	if applied == 0 || win.cursor != applied {
		t.Fatalf("applied %d, retained %d: the theme picture must become the pointer", applied, win.cursor)
	}
}
