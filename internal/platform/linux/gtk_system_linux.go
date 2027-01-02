package linux

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// The desktop services that go through the display server, on GTK: the clipboard, the primary
// selection and the cursor. GTK has to be called from the thread that runs its loop, so a call from
// another goroutine is posted to it and waited for.

// gtkClipboards are the entry points of the clipboard, bound with the first use.
type gtkClipboards struct {
	atomIntern func(name *byte, onlyIfExists int32) uintptr
	get        func(selection uintptr) uintptr
	waitText   func(clipboard uintptr) uintptr
	setText    func(clipboard uintptr, text *byte, length int32)
	hasImage   func(clipboard uintptr) int32
	waitImage  func(clipboard uintptr) uintptr
	setImage   func(clipboard, pixbuf uintptr)
	clear      func(clipboard uintptr)
	saveBuffer func(pixbuf uintptr, buffer *uintptr, size *uint64, kind *byte, keys, values uintptr, err *uintptr) int32
	waitURIs   func(clipboard uintptr) uintptr
	strfreev   func(list uintptr)
	// The rich pair: set_with_data owns the clipboard until another copy and
	// answers the requested target from the get callback.
	setWithData  func(clipboard, targets uintptr, count uint32, get, clear, data uintptr) int32
	selectionSet func(data, kind uintptr, format int32, bytes *byte, length int32)
	selectionGet func(data uintptr) uintptr
	// Reading a target GTK has no call of its own for, such as text/html.
	waitContents    func(clipboard, target uintptr) uintptr
	selectionData   func(data uintptr) uintptr
	selectionLength func(data uintptr) int32
	selectionFree   func(data uintptr)

	clipboard, primary uintptr
	display            uintptr
	ok                 bool
}

var clipboards gtkClipboards

func (a *gtkApplication) clipboardAPI() (*gtkClipboards, error) {
	c := &clipboards
	g := a.g
	if !c.ok {
		for _, name := range []struct {
			function any
			symbol   string
		}{
			{&c.atomIntern, "gdk_atom_intern"}, {&c.get, "gtk_clipboard_get"}, {&c.waitText, "gtk_clipboard_wait_for_text"},
			{&c.setText, "gtk_clipboard_set_text"}, {&c.hasImage, "gtk_clipboard_wait_is_image_available"},
			{&c.waitImage, "gtk_clipboard_wait_for_image"}, {&c.setImage, "gtk_clipboard_set_image"}, {&c.clear, "gtk_clipboard_clear"},
		} {
			if !g.lookup(name.function, name.symbol) {
				return nil, fmt.Errorf("linux: the installed GTK lacks %s", name.symbol)
			}
		}
		// Copied files are optional too: an older GTK without them still has the rest.
		if !g.lookup(&c.waitURIs, "gtk_clipboard_wait_for_uris") || !g.lookup(&c.strfreev, "g_strfreev") {
			c.waitURIs, c.strfreev = nil, nil
		}
		// Images need gdk-pixbuf, which GTK links but this program has not opened. Without it text
		// still works.
		if library, err := purego.Dlopen("libgdk_pixbuf-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			g.libraries = append(g.libraries, library)
			if !g.lookup(&c.saveBuffer, "gdk_pixbuf_save_to_bufferv") {
				c.saveBuffer = nil
			}
		}
		// The rich pair is optional as the file list is: an older GTK without
		// gtk_clipboard_set_with_data still has plain text.
		if !g.lookup(&c.setWithData, "gtk_clipboard_set_with_data") ||
			!g.lookup(&c.selectionSet, "gtk_selection_data_set") ||
			!g.lookup(&c.selectionGet, "gtk_selection_data_get_target") {
			c.setWithData, c.selectionSet, c.selectionGet = nil, nil, nil
		}
		if !g.lookup(&c.waitContents, "gtk_clipboard_wait_for_contents") ||
			!g.lookup(&c.selectionData, "gtk_selection_data_get_data") ||
			!g.lookup(&c.selectionLength, "gtk_selection_data_get_length") ||
			!g.lookup(&c.selectionFree, "gtk_selection_data_free") {
			c.waitContents, c.selectionData, c.selectionLength, c.selectionFree = nil, nil, nil, nil
		}
		c.ok = true
	}

	if g == nil {
		return c, nil
	}
	display := g.gdkDisplayDefault()
	if display == 0 {
		c.clipboard, c.primary, c.display = 0, 0, 0
		return c, nil
	}
	if c.display != display || c.clipboard == 0 || c.primary == 0 {
		selection := func(name string) uintptr {
			text := cString(name)
			return c.get(c.atomIntern(&text[0], 0))
		}
		c.clipboard, c.primary = selection("CLIPBOARD"), selection("PRIMARY")
		c.display = display
	}
	return c, nil
}

// onMain runs function on the loop's thread and waits for it. On that thread it just runs.
func (a *gtkApplication) onMain(function func()) error {
	if a.mainThread == syscall.Gettid() {
		function()
		return nil
	}
	done := make(chan struct{})
	a.enqueue(func() {
		function()
		close(done)
	})
	select {
	case <-done:
		return nil
	case <-time.After(10 * time.Second):
		return fmt.Errorf("linux: the window thread did not answer")
	}
}

// installHooks makes the desktop services the shell's.
func (a *gtkApplication) installHooks() {
	hooks := &desktopHooks{
		onClipboardChange: onGTKClipboardChange,
		clipboardText: func() (value string, err error) {
			err = a.onMain(func() { value, err = a.readText(false) })
			return
		},
		setClipboardText: func(value string) (err error) {
			if e := a.onMain(func() { err = a.writeText(false, value) }); e != nil {
				return e
			}
			return
		},
		clipboardHTML: func() (html string, err error) {
			if e := a.onMain(func() { html, err = a.readHTML() }); e != nil {
				return "", e
			}
			return
		},
		setClipboardHTML: func(html, alt string) (err error) {
			if e := a.onMain(func() { err = a.writeHTML(html, alt) }); e != nil {
				return e
			}
			return
		},
		primaryText: func() (value string, err error) {
			err = a.onMain(func() { value, err = a.readText(true) })
			return
		},
		setPrimaryText: func(value string) (err error) {
			if e := a.onMain(func() { err = a.writeText(true, value) }); e != nil {
				return e
			}
			return
		},
		hasClipboardImage: func() (has bool) {
			_ = a.onMain(func() { has = a.imageAvailable() })
			return
		},
		clipboardImagePNG: func() (png []byte, err error) {
			if e := a.onMain(func() { png, err = a.readImage() }); e != nil {
				return nil, e
			}
			return
		},
		clipboardFiles: func() (paths []string, err error) {
			if e := a.onMain(func() { paths, err = a.readFiles() }); e != nil {
				return nil, e
			}
			return
		},
		setClipboardFiles: func(paths []string) (err error) {
			if e := a.onMain(func() { err = a.writeFiles(paths) }); e != nil {
				return e
			}
			return
		},
		setClipboardImage: func(png []byte) (err error) {
			if e := a.onMain(func() { err = a.writeImage(png) }); e != nil {
				return e
			}
			return
		},
		setCursorShape: func(shape uint8) (err error) {
			if e := a.onMain(func() { err = a.setCursor(shape) }); e != nil {
				return e
			}
			return
		},
		setCursorImage: func(image *gfx.CursorImage) (err error) {
			if e := a.onMain(func() { err = a.setCursorImage(image) }); e != nil {
				return e
			}
			return
		},
	}
	// The sensitive write needs gtk_clipboard_set_with_data; without it the
	// hook stays nil so SupportsSensitiveClipboard and the write agree.
	if c, err := a.clipboardAPI(); err == nil && c.setWithData != nil {
		hooks.setSensitiveClipboardText = func(value string) (clearFn func() (bool, error), err error) {
			var generation uintptr
			if e := a.onMain(func() { generation, err = a.writeSensitiveText(value) }); e != nil {
				return nil, e
			}
			if err != nil {
				return nil, err
			}
			return func() (cleared bool, clearErr error) {
				if e := a.onMain(func() { cleared, clearErr = a.clearSensitiveText(generation) }); e != nil {
					return false, e
				}
				return cleared, clearErr
			}, nil
		}
	}
	shellHooks.Store(hooks)
}

func (a *gtkApplication) removeHooks() { shellHooks.Store(nil) }

func (a *gtkApplication) readText(primary bool) (string, error) {
	c, err := a.clipboardAPI()
	if err != nil {
		return "", err
	}
	board := c.clipboard
	if primary {
		board = c.primary
	}
	text := c.waitText(board)
	if text == 0 {
		return "", nil
	}
	defer a.g.gFree(text)
	return goString(text), nil
}

func (a *gtkApplication) readHTML() (string, error) {
	c, err := a.clipboardAPI()
	if err != nil {
		return "", err
	}
	if c.waitContents == nil {
		return "", ErrUnsupported
	}
	name := cString("text/html")
	contents := c.waitContents(c.clipboard, c.atomIntern(&name[0], 0))
	if contents == 0 {
		return "", nil
	}
	defer c.selectionFree(contents)
	data, length := c.selectionData(contents), int(c.selectionLength(contents))
	if data == 0 || length <= 0 {
		return "", nil
	}
	if length > maxClipboardBytes {
		return "", fmt.Errorf("linux: clipboard html exceeds 64 MiB")
	}
	return platform.ClipboardHTMLText(unsafe.Slice((*byte)(unsafePointer(data)), length)), nil
}

func (a *gtkApplication) writeText(primary bool, value string) error {
	c, err := a.clipboardAPI()
	if err != nil {
		return err
	}
	board := c.clipboard
	if primary {
		board = c.primary
	} else {
		a.dropClipboardBytes()
	}
	if value == "" {
		c.clear(board)
		return nil
	}
	data := cString(value)
	c.setText(board, &data[0], int32(len(data)-1))
	return nil
}

func (a *gtkApplication) dropClipboardBytes() {
	for _, value := range a.clipboardBytes {
		clear(value)
	}
	a.clipboardBytes = nil
	a.clipboardGeneration++
}

// gtkTargetEntry is C's GtkTargetEntry: the target's name, its flags and the
// info the get callback matches on, laid out for the call that takes an array.
type gtkTargetEntry struct {
	target uintptr
	flags  uint32
	info   uint32
}

// clipboardCallbacks returns the get and clear callbacks the clipboard is given,
// making them the first time: purego never releases a callback, so each copy
// replaces what the callbacks answer (clipboardBytes) instead of making a pair
// that would retain its bytes for the life of the process.
func (a *gtkApplication) clipboardCallbacks(c *gtkClipboards) (getCb, clearCb uintptr) {
	if a.clipboardGet != 0 {
		return a.clipboardGet, a.clipboardClear
	}
	a.clipboardGet = purego.NewCallback(func(_ uintptr, selection uintptr, _ uint32, generation uintptr) {
		if generation != a.clipboardGeneration {
			return
		}
		kind := c.selectionGet(selection)
		value, ok := a.clipboardBytes[kind]
		if !ok {
			return
		}
		c.selectionSet(selection, kind, 8, unsafe.SliceData(value), int32(len(value)))
	})
	a.clipboardClear = purego.NewCallback(func(_ uintptr, userData uintptr) {
		// A clear from an older copy arrives after the bytes of the new one are in
		// place; only the current copy's clear may drop them.
		if userData == a.clipboardGeneration {
			for _, value := range a.clipboardBytes {
				clear(value)
			}
			a.clipboardBytes = nil
		}
	})
	return a.clipboardGet, a.clipboardClear
}

func (a *gtkApplication) writeSensitiveText(value string) (uintptr, error) {
	c, err := a.clipboardAPI()
	if err != nil {
		return 0, err
	}
	if c.setWithData == nil {
		return 0, ErrUnsupported
	}
	utf8Name := cString("UTF8_STRING")
	mimeName := cString("text/plain;charset=utf-8")
	textName := cString("TEXT")
	stringName := cString("STRING")
	hintName := cString("x-kde-passwordManagerHint")
	targets := [5]gtkTargetEntry{
		{target: uintptr(unsafe.Pointer(&utf8Name[0]))},
		{target: uintptr(unsafe.Pointer(&mimeName[0]))},
		{target: uintptr(unsafe.Pointer(&textName[0]))},
		{target: uintptr(unsafe.Pointer(&stringName[0]))},
		{target: uintptr(unsafe.Pointer(&hintName[0]))},
	}
	utf8Atom := c.atomIntern(&utf8Name[0], 0)
	mimeAtom := c.atomIntern(&mimeName[0], 0)
	textAtom := c.atomIntern(&textName[0], 0)
	stringAtom := c.atomIntern(&stringName[0], 0)
	hintAtom := c.atomIntern(&hintName[0], 0)
	a.dropClipboardBytes()
	plainBytes := []byte(value)
	a.clipboardBytes = map[uintptr][]byte{
		utf8Atom:   plainBytes,
		mimeAtom:   plainBytes,
		textAtom:   plainBytes,
		stringAtom: latin1Clipboard(value),
		hintAtom:   []byte("secret"),
	}
	generation := a.clipboardGeneration
	get, clearFn := a.clipboardCallbacks(c)
	if c.setWithData(c.clipboard, uintptr(unsafe.Pointer(&targets[0])), uint32(len(targets)), get, clearFn, generation) == 0 {
		a.dropClipboardBytes()
		return 0, fmt.Errorf("linux: gtk_clipboard_set_with_data failed")
	}
	runtime.KeepAlive(utf8Name)
	runtime.KeepAlive(mimeName)
	runtime.KeepAlive(textName)
	runtime.KeepAlive(stringName)
	runtime.KeepAlive(hintName)
	return generation, nil
}

func (a *gtkApplication) clearSensitiveText(generation uintptr) (bool, error) {
	if generation == 0 || a.clipboardGeneration != generation || a.clipboardBytes == nil {
		return false, nil
	}
	c, err := a.clipboardAPI()
	if err != nil {
		return false, err
	}
	a.dropClipboardBytes()
	c.clear(c.clipboard)
	return true, nil
}

// writeHTML makes the clipboard hold html as text/html with alt as its plain
// text. GTK owns it through gtk_clipboard_set_with_data, whose get callback
// answers the target the requestor asked for by the atom of its name.
func (a *gtkApplication) writeHTML(html, alt string) error {
	c, err := a.clipboardAPI()
	if err != nil {
		return err
	}
	if c.setWithData == nil {
		return ErrUnsupported
	}
	htmlName := cString("text/html")
	textName := cString("UTF8_STRING")
	targets := [2]gtkTargetEntry{
		{target: uintptr(unsafe.Pointer(&htmlName[0]))},
		{target: uintptr(unsafe.Pointer(&textName[0]))},
	}
	htmlAtom := c.atomIntern(&htmlName[0], 0)
	textAtom := c.atomIntern(&textName[0], 0)
	// The get callback answers the pair by atom; replacing it drops the pair the
	// previous copy left without making another callback.
	a.dropClipboardBytes()
	a.clipboardBytes = map[uintptr][]byte{htmlAtom: []byte(html), textAtom: []byte(alt)}
	get, clear := a.clipboardCallbacks(c)
	if c.setWithData(c.clipboard, uintptr(unsafe.Pointer(&targets[0])), 2, get, clear, a.clipboardGeneration) == 0 {
		return fmt.Errorf("linux: gtk_clipboard_set_with_data failed")
	}
	// gtk_clipboard_set_with_data reads the entries in the call; the callbacks keep
	// the pair for as long as GTK may ask for them.
	runtime.KeepAlive(htmlName)
	runtime.KeepAlive(textName)
	return nil
}

// writeImage makes the clipboard hold png as the image/png target, the one an
// image viewer answers and Viva itself reads. GTK owns it through
// gtk_clipboard_set_with_data, whose get callback passes the owner's own bytes
// on, so the copy keeps its exact bytes and their transparency; the picture
// lives as long as the clipboard does, as it does on X11.
func (a *gtkApplication) writeImage(png []byte) error {
	c, err := a.clipboardAPI()
	if err != nil {
		return err
	}
	if c.setWithData == nil {
		return ErrUnsupported
	}
	pngName := cString("image/png")
	targets := [1]gtkTargetEntry{
		{target: uintptr(unsafe.Pointer(&pngName[0]))},
	}
	pngAtom := c.atomIntern(&pngName[0], 0)
	// The get callback answers the picture by atom; replacing it drops the one the
	// previous copy left without making another callback.
	a.dropClipboardBytes()
	a.clipboardBytes = map[uintptr][]byte{pngAtom: append([]byte(nil), png...)}
	get, clear := a.clipboardCallbacks(c)
	if c.setWithData(c.clipboard, uintptr(unsafe.Pointer(&targets[0])), 1, get, clear, a.clipboardGeneration) == 0 {
		return fmt.Errorf("linux: gtk_clipboard_set_with_data failed")
	}
	// gtk_clipboard_set_with_data reads the entry in the call; the callbacks keep
	// the picture for as long as GTK may ask for it.
	runtime.KeepAlive(pngName)
	return nil
}

// readFiles returns the paths of the file URIs the clipboard holds. GTK asks the owner for
// text/uri-list and hands over a NULL-terminated array of strings.
func (a *gtkApplication) readFiles() ([]string, error) {
	c, err := a.clipboardAPI()
	if err != nil {
		return nil, err
	}
	if c.waitURIs == nil {
		return nil, platform.ErrNoClipboardFiles
	}
	list := c.waitURIs(c.clipboard)
	if list == 0 {
		return nil, platform.ErrNoClipboardFiles
	}
	defer c.strfreev(list)
	var text strings.Builder
	for offset := uintptr(0); ; offset += unsafe.Sizeof(uintptr(0)) {
		item := *(*uintptr)(unsafePointer(list + offset))
		if item == 0 || text.Len() > maxClipboardFileListBytes {
			break
		}
		text.WriteString(goString(item))
		text.WriteByte('\n')
	}
	paths := platform.FilesFromURIList([]byte(text.String()))
	if len(paths) == 0 {
		return nil, platform.ErrNoClipboardFiles
	}
	return paths, nil
}

// writeFiles offers both formats read by Linux file managers, with the file
// names for text-only readers. GTK copies the target names during registration
// and asks for the clipboard bytes on demand.
func (a *gtkApplication) writeFiles(paths []string) error {
	c, err := a.clipboardAPI()
	if err != nil {
		return err
	}
	if c.setWithData == nil {
		return ErrUnsupported
	}
	uriName := cString("text/uri-list")
	gnomeName := cString("x-special/gnome-copied-files")
	utf8Name := cString("UTF8_STRING")
	textName := cString("text/plain;charset=utf-8")
	uriAtom := c.atomIntern(&uriName[0], 0)
	gnomeAtom := c.atomIntern(&gnomeName[0], 0)
	utf8Atom := c.atomIntern(&utf8Name[0], 0)
	textAtom := c.atomIntern(&textName[0], 0)
	targets := [4]gtkTargetEntry{
		{target: uintptr(unsafe.Pointer(&uriName[0]))},
		{target: uintptr(unsafe.Pointer(&gnomeName[0]))},
		{target: uintptr(unsafe.Pointer(&utf8Name[0]))},
		{target: uintptr(unsafe.Pointer(&textName[0]))},
	}
	get, release := a.clipboardCallbacks(c)
	// GTK can clear the previous owner during registration. Leave its bytes
	// available until GTK accepts the replacement.
	generation := a.clipboardGeneration + 1
	ok := c.setWithData(c.clipboard, uintptr(unsafe.Pointer(&targets[0])), uint32(len(targets)), get, release, generation)
	runtime.KeepAlive(uriName)
	runtime.KeepAlive(gnomeName)
	runtime.KeepAlive(utf8Name)
	runtime.KeepAlive(textName)
	if ok == 0 {
		return fmt.Errorf("linux: gtk_clipboard_set_with_data failed for files")
	}
	a.dropClipboardBytes()
	text := []byte(clipboardFileNames(paths))
	a.clipboardBytes = map[uintptr][]byte{
		uriAtom:   platform.FileURIList(paths),
		gnomeAtom: platform.GnomeCopiedFiles(paths),
		utf8Atom:  text,
		textAtom:  text,
	}
	return nil
}

func (a *gtkApplication) imageAvailable() bool {
	c, err := a.clipboardAPI()
	return err == nil && c.hasImage(c.clipboard) != 0
}

// readImage returns the clipboard's image as PNG. GTK hands over a pixbuf, whatever form the owner
// offered, and it is encoded again.
func (a *gtkApplication) readImage() ([]byte, error) {
	c, err := a.clipboardAPI()
	if err != nil {
		return nil, err
	}
	if c.saveBuffer == nil {
		return nil, platform.ErrNoClipboardImage
	}
	if c.hasImage(c.clipboard) == 0 {
		return nil, platform.ErrNoClipboardImage
	}
	pixbuf := c.waitImage(c.clipboard)
	if pixbuf == 0 {
		return nil, platform.ErrNoClipboardImage
	}
	defer a.g.objectUnref(pixbuf)
	var buffer uintptr
	var size uint64
	var failure uintptr
	kind := cString("png")
	if c.saveBuffer(pixbuf, &buffer, &size, &kind[0], 0, 0, &failure) == 0 || buffer == 0 {
		return nil, fmt.Errorf("linux: encode the clipboard image failed")
	}
	defer a.g.gFree(buffer)
	if size > platform.MaxClipboardImageBytes {
		return nil, platform.ErrClipboardImageTooLarge
	}
	return append([]byte(nil), unsafe.Slice((*byte)(unsafePointer(buffer)), size)...), nil
}

// cursorNames are in GDK's cursor-name terms the theme names of the cursors (cursor_linux.go).
func (a *gtkApplication) setCursor(shape uint8) error {
	if !validCursorShape(shape) {
		return fmt.Errorf("linux: invalid cursor %d", shape)
	}
	window := a.active
	if window == nil || window.closed {
		return fmt.Errorf("linux: cursor requires a running window")
	}
	window.setCursor(shape)
	return nil
}

// gdkCursorName is the name GDK looks a cursor up by: the theme name of a shape, and "none", the
// blank cursor GDK defines, for the hidden one.
func gdkCursorName(shape uint8) string {
	if shape == cursorHidden {
		return "none"
	}
	return cursorNames[shape]
}

func (w *gtkWindow) setCursor(shape uint8) {
	if w.cursorShape == shape+1 {
		return
	}
	w.cursorShape = shape + 1
	w.cursorImage = nil
	g := w.g
	if w.cursors[shape] == 0 {
		name := cString(gdkCursorName(shape))
		w.cursors[shape] = g.gdkCursorFromName(g.gdkDisplayDefault(), &name[0])
	}
	w.showCursor(w.cursors[shape])
	if w.wl != nil {
		w.wl.setCursor(shape)
	}
}

// showCursor makes cursor the pointer over every piece of the window.
func (w *gtkWindow) showCursor(cursor uintptr) {
	g := w.g
	if window := g.widgetGetWindow(w.area); window != 0 {
		g.gdkWindowSetCursor(window, cursor)
	}
	for _, p := range w.pieces {
		if p.window != 0 {
			g.gdkWindowSetCursor(p.window, cursor)
		}
	}
	for _, p := range w.inputPieces {
		if window := g.widgetGetWindow(p.widget); window != 0 {
			g.gdkWindowSetCursor(window, cursor)
		}
	}
}

// cairoARGB32 is CAIRO_FORMAT_ARGB32: premultiplied, a 32-bit word a pixel.
const cairoARGB32 = 0

// setCursorImage makes the picture the pointer through GDK, sized in widget units from the
// picture's own scale. The compositor-drawn Wayland subsurface has a pointer of its own that GDK
// does not reach, so there the picture is refused and the pointer keeps its shape.
func (w *gtkWindow) setCursorImage(image *gfx.CursorImage) error {
	if w.wl != nil {
		return unsupported("an application cursor is not available on the Wayland subsurface")
	}
	if w.cursorImage == image && w.imageCursor != 0 {
		return nil
	}
	g := w.g
	if g.gdkCursorFromSurface == nil || g.cairoSurfaceForData == nil {
		return unsupported("this GTK has no cursor from a surface")
	}
	width, height, hotX, hotY, pixels := platform.CursorPixels(image, image.Scale(), true)
	perUnit := float64(image.Scale()) / float64(w.ratio)
	surface := g.cairoSurfaceForData(&pixels[0], cairoARGB32, int32(width), int32(height), int32(width*4))
	if surface == 0 {
		return fmt.Errorf("linux: make the cursor surface")
	}
	g.cairoDeviceScale(surface, perUnit, perUnit)
	cursor := g.gdkCursorFromSurface(g.gdkDisplayDefault(), surface, float64(hotX)/perUnit, float64(hotY)/perUnit)
	g.cairoSurfaceDestroy(surface)
	if cursor == 0 {
		return fmt.Errorf("linux: make the cursor from its surface")
	}
	w.showCursor(cursor)
	if w.imageCursor != 0 {
		g.objectUnref(w.imageCursor)
	}
	w.imageCursor, w.cursorImage, w.imagePixels = cursor, image, pixels
	w.cursorShape = 0 // the next shape is applied, whichever it is
	return nil
}

func (a *gtkApplication) setCursorImage(image *gfx.CursorImage) error {
	window := a.active
	if window == nil || window.closed {
		return fmt.Errorf("linux: cursor requires a running window")
	}
	return window.setCursorImage(image)
}
