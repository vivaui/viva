package linux

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestClipboardWaitRetriesOnlyInterruptedPoll(test *testing.T) {
	selection := xcbSelectionNotifyEvent{ResponseType: xcbSelectionNotify, Requestor: 2, Selection: 3, Target: 4}
	property := xcbPropertyEvent{ResponseType: xcbPropertyNotify, Window: 2, Atom: 5}
	for _, wait := range []struct {
		name  string
		event unsafe.Pointer
		run   func(*xcbAPI) error
	}{
		{"selection", unsafe.Pointer(&selection), func(api *xcbAPI) error {
			event, err := waitForSelection(api, 1, 2, 3, 4, time.Second)
			if err == nil && event != unsafe.Pointer(&selection) {
				return errors.New("wait did not return the selection reply")
			}
			return err
		}},
		{"chunk", unsafe.Pointer(&property), func(api *xcbAPI) error {
			return waitForNewValue(api, 1, 2, 5, &pollFD{FD: 1, Events: xcbPollInput})
		}},
	} {
		for _, failure := range []struct {
			name  string
			errno int32
			retry bool
		}{
			{"interrupted", int32(syscall.EINTR), true},
			{"bad descriptor", int32(syscall.EBADF), false},
		} {
			test.Run(wait.name+"/"+failure.name, func(test *testing.T) {
				calls := 0
				api := &xcbAPI{
					fileDescriptor:     func(uintptr) int32 { return 1 },
					connectionHasError: func(uintptr) int32 { return 0 },
					errnoLocation:      func() *int32 { return &failure.errno },
					free:               func(unsafe.Pointer) {},
					pollForEvent: func(uintptr) unsafe.Pointer {
						if calls == 2 {
							return wait.event
						}
						return nil
					},
					poll: func(*pollFD, uintptr, int32) int32 {
						calls++
						if calls == 1 {
							return -1
						}
						return 1
					},
				}
				err := wait.run(api)
				if failure.retry && (err != nil || calls != 2) {
					test.Fatalf("interrupted wait returned %v after %d polls; want the reply after a retry", err, calls)
				}
				if !failure.retry && (err == nil || calls != 1) {
					test.Fatalf("invalid descriptor returned %v after %d polls; want an immediate error", err, calls)
				}
			})
		}
	}
}

func TestClipboardInterruptedReplyRetainsDeadline(test *testing.T) {
	errno := int32(syscall.EINTR)
	calls := 0
	api := &xcbAPI{
		fileDescriptor:     func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
		pollForEvent:       func(uintptr) unsafe.Pointer { return nil },
		errnoLocation:      func() *int32 { return &errno },
		poll: func(_ *pollFD, _ uintptr, timeout int32) int32 {
			calls++
			if calls > 1 {
				test.Fatal("wait repeated a poll after the original deadline")
			}
			time.Sleep(time.Duration(timeout+2) * time.Millisecond)
			return -1
		},
	}
	_, err := waitForSelection(api, 1, 2, 3, 4, 25*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not respond") {
		test.Fatalf("wait returned %v after the original deadline; want a timeout", err)
	}
}

func TestReadSelectionBytesAtForwardsTimestampAndHandlesNoneTargetRefusal(t *testing.T) {
	refusal := xcbSelectionNotifyEvent{
		ResponseType: xcbSelectionNotify,
		Requestor:    2,
		Selection:    3,
		Target:       xcbAtomNone,
		Property:     xcbAtomNone,
	}
	var gotTimestamp uint32
	delivered := false
	api := &xcbAPI{
		convertSelection: func(_ uintptr, _, _, _, _, timestamp uint32) xcbVoidCookie {
			gotTimestamp = timestamp
			return xcbVoidCookie{}
		},
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
		fileDescriptor:     func(uintptr) int32 { return 1 },
		free:               func(unsafe.Pointer) {},
		pollForEvent: func(uintptr) unsafe.Pointer {
			if delivered {
				return nil
			}
			delivered = true
			return unsafe.Pointer(&refusal)
		},
		poll: func(*pollFD, uintptr, int32) int32 {
			t.Fatal("wait polled after receiving a Target=None, Property=None refusal")
			return 0
		},
	}
	const dropTime uint32 = 98765
	data, _, accepted, err := readSelectionBytesAt(api, 1, 2, 3, 4, 5, dropTime, 1024)
	if err != nil || accepted || len(data) != 0 {
		t.Fatalf("readSelectionBytesAt = (%q, accepted=%v, err=%v); want refusal without error", data, accepted, err)
	}
	if gotTimestamp != dropTime {
		t.Fatalf("convertSelection timestamp = %d, want %d", gotTimestamp, dropTime)
	}
}

func TestClipboardHandoffWaitsOnlyJustAfterFocus(t *testing.T) {
	win := &window{}
	previous := activeWindow.Load()
	activeWindow.Store(win)
	t.Cleanup(func() { activeWindow.Store(previous) })

	if _, wait := clipboardHandoffDeadline(); wait {
		t.Fatal("a window that has not gained the keyboard waited for a clipboard owner")
	}
	win.clipboardFocusedAt.Store(monotonicNow())
	if _, wait := clipboardHandoffDeadline(); !wait {
		t.Fatal("a window that just gained the keyboard did not wait for a clipboard owner")
	}
	win.clipboardFocusedAt.Store(monotonicNow() - int64(clipboardFocusWindow) - int64(time.Millisecond))
	if _, wait := clipboardHandoffDeadline(); wait {
		t.Fatal("a focus older than the hand-off window still waited for a clipboard owner")
	}
}

func TestUnavailableSystemIntegrationsAreDetectable(t *testing.T) {
	activeWindow.Store(nil)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
	if err := SetClipboardText("text"); err == nil || !strings.Contains(err.Error(), "running window") {
		t.Fatalf("SetClipboardText error = %v", err)
	}
	if _, _, err := OpenFiles(OpenFileOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("OpenFiles error = %v", err)
	}
	if _, _, err := SaveFile(SaveFileOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("SaveFile error = %v", err)
	}
	if err := OpenURL("https://example.com"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("OpenURL error = %v", err)
	}
	if err := PlaySystemSound(0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("PlaySystemSound error = %v", err)
	}
	if err := SendNotification("title", "body"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("SendNotification error = %v", err)
	}
}

func TestDesktopCommandsPreserveArguments(t *testing.T) {
	directory := t.TempDir()
	capture := filepath.Join(directory, "arguments")
	t.Setenv("PATH", directory)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
	t.Setenv("VIVA_CAPTURE_FILE", capture)
	writeCommandCapture(t, directory, "xdg-open")
	writeCommandCapture(t, directory, "notify-send")

	target := "https://example.com/a b?option=--help"
	if err := OpenURL(target); err != nil {
		t.Fatal(err)
	}
	if arguments := waitCommandCapture(t, capture); !reflect.DeepEqual(arguments, []string{target}) {
		t.Fatalf("xdg-open arguments = %#v", arguments)
	}

	if err := SendNotification("Build --complete", "Body with spaces"); err != nil {
		t.Fatal(err)
	}
	want := []string{"--app-name=" + notificationAppName(), "--", "Build --complete", "Body with spaces"}
	if arguments := readCommandCapture(t, capture); !reflect.DeepEqual(arguments, want) {
		t.Fatalf("notify-send arguments = %#v", arguments)
	}
}

func TestFileDialogArguments(t *testing.T) {
	filters := []FileFilter{{Name: "Text", Pattern: "*.txt; *.md"}}
	zenity, separator, err := openDialogArguments("zenity", OpenFileOptions{
		Title: "Open", Filters: filters, AllowMultiple: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantZenity := []string{"--file-selection", "--title=Open", "--multiple", "--separator=" + dialogSeparator, "--file-filter=Text | *.txt *.md"}
	if !reflect.DeepEqual(zenity, wantZenity) || separator != dialogSeparator {
		t.Fatalf("zenity = %#v, separator = %q", zenity, separator)
	}
	kdialog, separator, err := openDialogArguments("kdialog", OpenFileOptions{
		Title: "Open", Filters: filters, AllowMultiple: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantKDialog := []string{"--getopenfilename", "", "*.txt *.md|Text", "--multiple", "--separate-output", "--title", "Open"}
	if !reflect.DeepEqual(kdialog, wantKDialog) || separator != "\n" {
		t.Fatalf("kdialog = %#v, separator = %q", kdialog, separator)
	}
	save, err := saveDialogArguments("zenity", SaveFileOptions{
		Title: "Save", SuggestedName: "notes", DefaultExtension: ".txt", Filters: filters,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(save, []string{"--file-selection", "--save", "--confirm-overwrite", "--title=Save", "--filename=notes.txt", "--file-filter=Text | *.txt *.md"}) {
		t.Fatalf("save arguments = %#v", save)
	}
	zenityDirectory, err := openDirectoryDialogArguments("zenity", OpenDirectoryOptions{Title: "Choose folder"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(zenityDirectory, []string{"--file-selection", "--directory", "--title=Choose folder"}) {
		t.Fatalf("zenity directory arguments = %#v", zenityDirectory)
	}
	kdialogDirectory, err := openDirectoryDialogArguments("kdialog", OpenDirectoryOptions{Title: "Choose folder"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kdialogDirectory, []string{"--getexistingdirectory", "", "--title", "Choose folder"}) {
		t.Fatalf("kdialog directory arguments = %#v", kdialogDirectory)
	}
}

func TestOpenDirectoriesReturnsAllZenitySelections(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(bin, "no-bus"))
	t.Setenv("PATH", bin)
	// Emulate the helper's command-line contract. Without --multiple Zenity
	// only lets the user select the first directory.
	script := `#!/bin/sh
case " $* " in
  *" --multiple "*) ;;
  *) printf '%s\n' '/tmp/第一组'; exit 0 ;;
esac
for arg do
  case "$arg" in --separator=*) sep=${arg#--separator=} ;; esac
done
printf '%s%s%s\n' '/tmp/第一组' "$sep" '/tmp/with
newline'
`
	if err := os.WriteFile(filepath.Join(bin, "zenity"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	paths, canceled, err := OpenDirectories(OpenDirectoryOptions{}, true)
	if want := []string{"/tmp/第一组", "/tmp/with\nnewline"}; err != nil || canceled || !reflect.DeepEqual(paths, want) {
		t.Fatalf("selected %q, canceled %t, err %v; want %q", paths, canceled, err, want)
	}
}

func TestFileDialogCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialog")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	output, canceled, err := runDialog("test dialog", path, nil)
	if err != nil || !canceled || output != nil {
		t.Fatalf("runDialog = %q, %t, %v", output, canceled, err)
	}
}

func TestSetClipboardTextClaimsSelection(t *testing.T) {
	reply := &xcbSelectionOwnerReply{Owner: 22}
	var owner, selection uint32
	api := &xcbAPI{
		setSelectionOwner: func(_ uintptr, nextOwner, nextSelection, _ uint32) xcbVoidCookie {
			owner, selection = nextOwner, nextSelection
			return xcbVoidCookie{}
		},
		getSelectionOwner: func(uintptr, uint32) xcbSelectionOwnerCookie {
			return xcbSelectionOwnerCookie{}
		},
		selectionOwnerReply: func(uintptr, xcbSelectionOwnerCookie, *unsafe.Pointer) *xcbSelectionOwnerReply {
			return reply
		},
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
		free:               func(unsafe.Pointer) {},
	}
	win := &window{api: api, connection: 11, id: 22, clipboardAtom: 33, utf8Atom: 34, textAtom: 35, targetsAtom: 36}
	activeWindow.Store(win)
	t.Cleanup(func() { activeWindow.Store(nil) })
	if err := SetClipboardText("你好"); err != nil {
		t.Fatal(err)
	}
	if owner != 22 || selection != 33 || !win.ownsClipboard || win.clipboard != "你好" {
		t.Fatalf("clipboard state = owner %d selection %d owned %t value %q", owner, selection, win.ownsClipboard, win.clipboard)
	}
	value, err := ClipboardText()
	if err != nil || value != "你好" {
		t.Fatalf("ClipboardText = %q, %v", value, err)
	}
}

func TestSelectionRequestReturnsUTF8(t *testing.T) {
	var propertyType uint32
	var propertyValue string
	var sent xcbSelectionNotifyWire
	api := &xcbAPI{
		changeProperty: func(_ uintptr, _ uint8, _, _, nextType uint32, format uint8, length uint32, data unsafe.Pointer) xcbVoidCookie {
			if format != 8 {
				t.Fatalf("property format = %d", format)
			}
			propertyType = nextType
			propertyValue = string(unsafe.Slice((*byte)(data), int(length)))
			return xcbVoidCookie{}
		},
		sendEvent: func(_ uintptr, _ uint8, _ uint32, _ uint32, data *byte) xcbVoidCookie {
			copy(unsafe.Slice((*byte)(unsafe.Pointer(&sent)), 32), unsafe.Slice(data, 32))
			return xcbVoidCookie{}
		},
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
	}
	win := &window{
		api: api, connection: 1, id: 2, clipboard: "你好", ownsClipboard: true,
		clipboardAtom: 10, utf8Atom: 11, textAtom: 12, targetsAtom: 13,
	}
	request := xcbSelectionRequestEvent{Time: 20, Owner: 2, Requestor: 3, Selection: 10, Target: 11, Property: 14}
	if err := win.handleSelectionRequest(&request); err != nil {
		t.Fatal(err)
	}
	if propertyType != 11 || propertyValue != "你好" {
		t.Fatalf("property = type %d, value %q", propertyType, propertyValue)
	}
	if sent.ResponseType != xcbSelectionNotify || sent.Time != 20 || sent.Requestor != 3 || sent.Selection != 10 || sent.Target != 11 || sent.Property != 14 {
		t.Fatalf("selection notify = %+v", sent)
	}
}

func TestSelectionClearDropsOwnedText(t *testing.T) {
	win := &window{clipboard: "value", clipboardAtom: 10, ownsClipboard: true}
	win.handleSelectionClear(&xcbSelectionClearEvent{Selection: 10})
	if win.ownsClipboard || win.clipboard != "" {
		t.Fatalf("clipboard remained owned: %t %q", win.ownsClipboard, win.clipboard)
	}
}

func TestClipboardEncodingHelpers(t *testing.T) {
	if got, want := string(latin1Clipboard("Aé中")), "A\xe9?"; got != want {
		t.Fatalf("latin1 clipboard = %q, want %q", got, want)
	}
	if got, want := decodeLatin1("A\xe9"), "Aé"; got != want {
		t.Fatalf("decoded latin1 = %q, want %q", got, want)
	}
	activeWindow.Store(nil)
	if err := SetClipboardText("bad\xff"); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("invalid UTF-8 error = %v", err)
	}
}

func TestSetCursorShapeAppliesAndReleasesEveryFallbackGlyph(t *testing.T) {
	var nextID uint32 = 40
	var fontName string
	var sourceGlyph, maskGlyph uint16
	var cursorValue uint32
	var freed []uint32
	requests := 0
	api := &xcbAPI{
		generateID: func(uintptr) uint32 {
			nextID++
			return nextID
		},
		openFont: func(_ uintptr, _ uint32, length uint16, name *byte) xcbVoidCookie {
			fontName = string(unsafe.Slice(name, int(length)))
			return xcbVoidCookie{Sequence: 1}
		},
		closeFont: func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		createGlyphCursor: func(_ uintptr, _ uint32, _, _ uint32, source, mask, _, _, _, _, _, _ uint16) xcbVoidCookie {
			sourceGlyph, maskGlyph = source, mask
			return xcbVoidCookie{Sequence: 2}
		},
		changeWindow: func(_ uintptr, _ uint32, mask uint32, values *uint32) xcbVoidCookie {
			if mask != xcbCWCursor {
				t.Fatalf("window mask = %#x", mask)
			}
			cursorValue = *values
			return xcbVoidCookie{Sequence: 3}
		},
		freeCursor: func(_ uintptr, cursor uint32) xcbVoidCookie {
			freed = append(freed, cursor)
			return xcbVoidCookie{}
		},
		requestCheck: func(_ uintptr, cookie xcbVoidCookie) *xcbGenericError {
			if cookie.Sequence == 0 {
				t.Fatal("checked an empty request")
			}
			requests++
			return nil
		},
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
	}
	win := &window{api: api, connection: 1, id: 2, cursor: 9}
	activeWindow.Store(win)
	t.Cleanup(func() { activeWindow.Store(nil) })

	glyphs := [len(cursorNames)]uint16{68, 152, 60, 34, 150, 108, 116, 134, 136, 88, 58, 13: 58}
	for shape, glyph := range glyphs {
		if cursorNames[shape] == "" {
			continue
		}
		if glyph == 0 {
			t.Fatalf("missing fallback glyph for %q", cursorNames[shape])
		}
		nextID, fontName, sourceGlyph, maskGlyph = 40, "", 0, 0
		cursorValue, freed, requests = 0, nil, 0
		win.cursor = 9
		if err := SetCursorShape(uint8(shape)); err != nil {
			t.Fatalf("cursor %d: %v", shape, err)
		}
		if fontName != "cursor" || sourceGlyph != glyph || maskGlyph != glyph+1 {
			t.Fatalf("cursor %d: font = %q, glyphs = %d/%d", shape, fontName, sourceGlyph, maskGlyph)
		}
		if requests != 3 || cursorValue != 42 || win.cursor != 42 {
			t.Fatalf("cursor %d: requests = %d, applied = %d, retained = %d", shape, requests, cursorValue, win.cursor)
		}
		if !reflect.DeepEqual(freed, []uint32{9}) {
			t.Fatalf("cursor %d: freed cursors = %v", shape, freed)
		}
	}
}

func TestHandCursorShapes(t *testing.T) {
	for _, tc := range []struct {
		shape   uint8
		name    string
		wayland uint32
	}{
		{10, "grabbing", 17},
		{11, "none", 0},
		{13, "grab", 16},
	} {
		if !validCursorShape(tc.shape) || gdkCursorName(tc.shape) != tc.name || cursorShapes[tc.shape] != tc.wayland {
			t.Errorf("shape %d: want %s, Wayland %d", tc.shape, tc.name, tc.wayland)
		}
	}
}

// The hidden cursor makes a 1x1 bitmap that is cleared first, since a new pixmap has
// undefined contents, and applies it in place of the one the window had.
func TestSetCursorShapeHiddenClearsItsBitmapAndReplacesTheCursor(t *testing.T) {
	var nextID uint32 = 40
	var calls []string
	var cleared xcbRectangle
	var sourcePixmap, maskPixmap, cursorValue uint32
	var freed []uint32
	api := &xcbAPI{
		generateID: func(uintptr) uint32 {
			nextID++
			return nextID
		},
		createPixmap: func(_ uintptr, depth uint8, _, _ uint32, width, height uint16) xcbVoidCookie {
			calls = append(calls, "pixmap")
			if depth != 1 || width != 1 || height != 1 {
				t.Errorf("pixmap = depth %d, %dx%d, want a 1x1 bitmap", depth, width, height)
			}
			return xcbVoidCookie{Sequence: 1}
		},
		createGC: func(_ uintptr, _, _ uint32, mask uint32, _ *uint32) xcbVoidCookie {
			calls = append(calls, "gc")
			if mask != 0 {
				t.Errorf("gc value mask = %#x: the foreground must stay at its default of 0", mask)
			}
			return xcbVoidCookie{Sequence: 2}
		},
		polyFillRectangle: func(_ uintptr, _, _ uint32, count uint32, rectangle *xcbRectangle) xcbVoidCookie {
			calls = append(calls, "fill")
			cleared = *rectangle
			if count != 1 {
				t.Errorf("filled %d rectangles", count)
			}
			return xcbVoidCookie{Sequence: 3}
		},
		freeGC: func(uintptr, uint32) xcbVoidCookie {
			calls = append(calls, "free gc")
			return xcbVoidCookie{}
		},
		createCursor: func(_ uintptr, _ uint32, source, mask uint32, _, _, _, _, _, _, _, _ uint16) xcbVoidCookie {
			calls = append(calls, "cursor")
			sourcePixmap, maskPixmap = source, mask
			return xcbVoidCookie{Sequence: 4}
		},
		freePixmap: func(uintptr, uint32) xcbVoidCookie {
			calls = append(calls, "free pixmap")
			return xcbVoidCookie{}
		},
		changeWindow: func(_ uintptr, _ uint32, mask uint32, values *uint32) xcbVoidCookie {
			if mask != xcbCWCursor {
				t.Fatalf("window mask = %#x", mask)
			}
			cursorValue = *values
			return xcbVoidCookie{Sequence: 5}
		},
		freeCursor: func(_ uintptr, cursor uint32) xcbVoidCookie {
			freed = append(freed, cursor)
			return xcbVoidCookie{}
		},
		requestCheck:       func(uintptr, xcbVoidCookie) *xcbGenericError { return nil },
		flush:              func(uintptr) int32 { return 1 },
		connectionHasError: func(uintptr) int32 { return 0 },
	}
	win := &window{api: api, connection: 1, id: 2, cursor: 9, screen: &xcbScreen{}}
	activeWindow.Store(win)
	t.Cleanup(func() { activeWindow.Store(nil) })

	if err := SetCursorShape(uint8(cursorHidden)); err != nil {
		t.Fatalf("hiding the pointer: %v", err)
	}
	if want := []string{"pixmap", "gc", "fill", "free gc", "cursor", "free pixmap"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("requests = %v, want %v", calls, want)
	}
	if cleared != (xcbRectangle{Width: 1, Height: 1}) {
		t.Fatalf("cleared %+v, want the whole 1x1 bitmap", cleared)
	}
	if sourcePixmap == 0 || sourcePixmap != maskPixmap {
		t.Fatalf("cursor source %d and mask %d must be the one cleared bitmap", sourcePixmap, maskPixmap)
	}
	if cursorValue == 0 || win.cursor != cursorValue || !reflect.DeepEqual(freed, []uint32{9}) {
		t.Fatalf("applied %d, retained %d, freed %v: the previous cursor must be replaced", cursorValue, win.cursor, freed)
	}
	if err := SetCursorShape(uint8(cursorHidden) + 1); err == nil {
		t.Fatal("accepted a cursor image without a picture")
	}
}

func TestSetCursorShapeRequiresWindow(t *testing.T) {
	activeWindow.Store(nil)
	if err := SetCursorShape(0); err == nil || !strings.Contains(err.Error(), "running window") {
		t.Fatalf("SetCursorShape error = %v", err)
	}
	if err := SetCursorShape(255); err == nil || !strings.Contains(err.Error(), "invalid cursor") {
		t.Fatalf("invalid cursor error = %v", err)
	}
}

func TestXCBSystemIntegrationSmoke(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("set VIVA_LINUX_XCB_SMOKE=1 with an X11 display")
	}
	t.Setenv("PATH", t.TempDir())
	win, err := openWindow(platform.Config{
		Title:      "Viva Linux system integration smoke",
		Width:      160,
		Height:     100,
		WindowMode: platform.WindowTitled,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer win.close()
	if !activeWindow.CompareAndSwap(nil, win) {
		t.Fatal("an active window already exists")
	}
	defer activeWindow.Store(nil)
	for shape := uint8(0); int(shape) < len(cursorNames); shape++ {
		if cursorNames[shape] == "" {
			continue
		}
		if err := SetCursorShape(shape); err != nil {
			t.Fatalf("cursor %d: %v", shape, err)
		}
	}
	if err := PlaySystemSound(0); err != nil {
		t.Fatal(err)
	}
	if err := SetClipboardText("Viva 你好"); err != nil {
		t.Fatal(err)
	}
	activeWindow.Store(nil)
	// A clipboard manager on the display asks for the new clipboard first, so the window
	// answers every request until the reader has its text.
	stop := pumpSelectionEvents(win)
	defer stop()
	value, err := ClipboardText()
	if err != nil {
		t.Fatal(err)
	}
	if value != "Viva 你好" {
		t.Fatalf("ClipboardText = %q", value)
	}
}

func writeCommandCapture(t *testing.T, directory, name string) {
	t.Helper()
	path := filepath.Join(directory, name)
	contents := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$VIVA_CAPTURE_FILE\"\n"
	if err := os.WriteFile(path, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readCommandCapture(t *testing.T, path string) []string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n")
}

// waitCommandCapture reads what a command started without waiting wrote, after
// the child has had time to run.
func waitCommandCapture(t *testing.T, path string) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		contents, err := os.ReadFile(path)
		if err == nil && len(contents) > 0 {
			return strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n")
		}
		if time.Now().After(deadline) {
			t.Fatalf("command wrote no arguments to %s", path)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestOpenURLReturnsWhileTheOpenerStillRuns guards the freeze when the browser
// stays open: xdg-open runs the browser in the foreground, so waiting for it
// blocks the UI thread until the user closes the browser.
func TestOpenURLReturnsWhileTheOpenerStillRuns(t *testing.T) {
	directory := t.TempDir()
	capture := filepath.Join(directory, "arguments")
	pidFile := filepath.Join(directory, "pid")
	t.Setenv("PATH", directory)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
	t.Setenv("VIVA_CAPTURE_FILE", capture)
	t.Setenv("VIVA_PID_FILE", pidFile)
	script := "#!/bin/sh\necho $$ > \"$VIVA_PID_FILE\"\nprintf '%s\\n' \"$@\" > \"$VIVA_CAPTURE_FILE\"\nexec /bin/sleep 30\n"
	if err := os.WriteFile(filepath.Join(directory, "xdg-open"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	target := "https://example.com"
	started := time.Now()
	if err := OpenURL(target); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("OpenURL took %v, waiting for the opener to exit", elapsed)
	}
	if arguments := waitCommandCapture(t, capture); !reflect.DeepEqual(arguments, []string{target}) {
		t.Fatalf("xdg-open arguments = %#v", arguments)
	}
}

func TestDarkAppearanceAnswersOnThisMachine(t *testing.T) {
	dark, known := DarkAppearance()
	if dark && !known {
		t.Fatal("a desktop that does not say cannot be dark")
	}
	t.Logf("portal: dark=%v known=%v", dark, known)
}

// X11 and the GTK shell cannot report clipboard changes yet. The caller is told so, with the error a
// caller checks for, instead of being promised news that never comes; stopping needs nothing.
func TestOnClipboardChangeWithoutDisplayReportsUnsupported(t *testing.T) {
	t.Setenv("DISPLAY", "")
	if err := OnClipboardChange(func() {}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("OnClipboardChange = %v, want ErrUnsupported", err)
	}
	if err := OnClipboardChange(nil); err != nil {
		t.Fatalf("stopping a watch that never ran: %v", err)
	}
}

func TestOpenDirectoryInitialDirectory(t *testing.T) {
	for _, directory := range []string{"/tmp/My projects", "/tmp/My projects/"} {
		for _, backend := range []string{"zenity", "kdialog"} {
			t.Run(backend+directory, func(t *testing.T) {
				got, err := openDirectoryDialogArguments(backend, OpenDirectoryOptions{Title: "Choose folder", InitialDirectory: directory}, false)
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"--getexistingdirectory", directory, "--title", "Choose folder"}
				if backend == "zenity" {
					want = []string{"--file-selection", "--directory", "--title=Choose folder", "--filename=/tmp/My projects/"}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("arguments = %#v; want %#v", got, want)
				}
			})
		}
	}
}

func TestOpenFileInitialDirectory(t *testing.T) {
	const directory = "/tmp/My projects"
	for _, backend := range []string{"zenity", "kdialog"} {
		t.Run(backend, func(t *testing.T) {
			got, _, err := openDialogArguments(backend, OpenFileOptions{InitialDirectory: directory})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"--getopenfilename", directory, ""}
			if backend == "zenity" {
				want = []string{"--file-selection", "--filename=" + directory + "/"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("arguments = %#v, want %#v", got, want)
			}
		})
	}
}
