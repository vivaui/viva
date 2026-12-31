package gfx

// Key is one normalized, platform-independent keyboard identity.
type Key uint16

const (
	KeyUnknown Key = iota
	KeyTab
	KeyEnter
	KeySpace
	KeyEscape
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeyBackspace
	KeyDelete
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	// The modifier keys themselves. They are delivered only to a terminal that
	// asked for key releases (see app.TextInput.KeyReleases), as a press when
	// the key goes down and a release when it comes up; KeyEvent.Modifiers
	// then holds the modifiers in effect after the change.
	KeyShiftLeft
	KeyShiftRight
	KeyControlLeft
	KeyControlRight
	KeyAltLeft
	KeyAltRight
	KeyMetaLeft
	KeyMetaRight
	// KeyCapsLock is the Caps Lock key. It is a lock key, not a modifier: its
	// press toggles a state on the platform instead of changing the key after
	// it, so it is delivered by Key rather than through Modifiers.
	KeyCapsLock
)

// IsModifier reports whether the key is one of the modifier keys.
func (key Key) IsModifier() bool { return key >= KeyShiftLeft && key <= KeyMetaRight }

// Modifier is the modifier bit the key sets while held, zero for other keys.
func (key Key) Modifier() Modifiers {
	if !key.IsModifier() {
		return 0
	}
	return Modifiers(1) << ((key - KeyShiftLeft) / 2)
}

// Modifiers is a bitset of active keyboard modifiers.
type Modifiers uint8

const (
	ModifierShift Modifiers = 1 << iota
	ModifierControl
	ModifierAlt
	ModifierMeta
)

// LockKeys is which of the keyboard's lock keys are on, as the platform keeps
// them for the whole keyboard: Caps Lock makes letters capitals, Num Lock turns
// the keypad into digits and Scroll Lock changes what the arrow keys scroll.
// A lock key is not a modifier (see KeyCapsLock): it stays on after it is
// released, so a key event cannot be relied on to say what it is now — another
// window may have changed it. An application that shows another machine's
// desktop tells that machine which of them are on, so both keyboards type the
// same.
type LockKeys struct {
	CapsLock   bool
	NumLock    bool
	ScrollLock bool
}

// PointerEventKind identifies one normalized pointer phase.
type PointerEventKind uint8

const (
	PointerDown PointerEventKind = iota + 1
	PointerMove
	PointerUp
	PointerExit
)

// PointerButton identifies the pointer button responsible for an event.
type PointerButton uint8

const (
	PointerButtonNone PointerButton = iota
	PointerButtonPrimary
	PointerButtonSecondary
	PointerButtonMiddle
	// PointerButtonBack and PointerButtonForward are the side buttons of a mouse,
	// which browsers and file managers use to move through history.
	PointerButtonBack
	PointerButtonForward
)

// PointerDevice is what a pointer event comes from, as the Pointer Events
// standard's pointerType: it decides whether the pointer hovers and how a press
// that moves is read.
type PointerDevice uint8

const (
	// PointerMouse is a mouse or a touchpad: it hovers, and a press acts at once.
	PointerMouse PointerDevice = iota
	// PointerTouch is a finger on a screen: it hovers only while it touches, a
	// press that moves at once scrolls instead of pressing, and a long press is a
	// secondary press.
	PointerTouch
	// PointerPen is a stylus: it hovers over the screen and presses as a mouse.
	PointerPen
)

// PointerEvent is delivered in logical window pixels. Target is the stable hit
// ID under the pointer, or the press target while Captured is true. Viewport is
// the current logical window size, allowing coordinate-driven controls to
// derive responsive geometry without mutating application state during Paint.
//
// ClickCount numbers consecutive presses of one button close together in time
// and space, as the operating system defines a double click: 1 for a lone
// press, 2 for the second press of a double click, 3 for a triple click. Down
// and Up events carry the count of their press; other events carry 0. Text
// selection reads the count as it is; a control that acts on a double click asks
// DoubleClick.
type PointerEvent struct {
	Kind      PointerEventKind
	Button    PointerButton
	Modifiers Modifiers
	X         float32
	Y         float32
	// ScreenX and ScreenY are the same point in screen coordinates: logical
	// pixels from the top-left corner of the primary display, y down, the
	// coordinates app.Window.Frame is in. A press that is held keeps reporting
	// them when the pointer leaves the window, which is how a drag finds the
	// window it ends over. Exit events carry none.
	ScreenX, ScreenY float32
	Viewport         Size
	Target           ID
	Captured         bool
	// OnSurface reports a BlockSurface under the pointer, such as the
	// padding of a menu. A zero Target there is not empty window space.
	// During capture Target still names the control that owns the press.
	OnSurface  bool
	ClickCount int
	// Device is what the event comes from, and PointerID tells apart the
	// fingers or pens touching at once; a mouse is pointer 0.
	Device    PointerDevice
	PointerID int32
}

// DoubleClick reports whether the press, or its release, completes a double
// click: every second press of a sequence does, so the third is a new single click, as it is in
// Finder and Explorer. A control that acts on a double click, such as opening a
// row, asks this instead of comparing ClickCount, which keeps counting for text
// selection and would act again on a triple click.
func (event PointerEvent) DoubleClick() bool {
	return ClickInfo{Clicks: event.ClickCount}.DoubleClick()
}

// Win32Key is the Windows console INPUT_RECORD data of a key event: the
// virtual-key and scan codes, the UTF-16 code unit, the control-key state and
// the repeat count. It is set only on Windows, and a terminal forwards it only
// when the program enabled win32-input-mode (CSI ? 9001 h). Other platforms
// leave it zero.
type Win32Key struct {
	VirtualKey   uint16
	ScanCode     uint16
	Unicode      uint16
	ControlState uint16
	Repeat       uint16
}

// KeyEvent is delivered to the currently focused hit target.
//
// While a RoleTerminal hit, or a hit declared with HitOptions.TypeAhead, has
// focus the keyboard is raw: printable characters
// and text-service input (input methods, dead keys, paste) arrive as text
// events (see app.TextInput), and every other key arrives here. Key names the
// navigation, editing and function keys; for a chord such as Ctrl+C, Key is
// KeyUnknown and Text holds the character without the modifiers applied ("c").
// Text is otherwise empty on OnKey events. app.Config.OnShortcut separately
// receives modified printable chords before native text handling, except that a
// focused ordinary text field on Windows claims the standard editing chords.
//
// A terminal that sets app.TextInput.KeyReleases gets the whole keyboard as
// presses and releases instead: every key that is not consumed by input-method
// composition arrives as a press (printable keys with Text, the character
// without modifiers, and Key KeyUnknown), a press that repeats has Repeat set,
// and the same Key and Text come back once with Release set when the key goes
// up, so the pair identifies the key even if the modifiers changed in between.
// Modifier keys are keys of their own then (KeyShiftLeft and so on). A release
// is never sent for a press the application did not receive, and every key
// still down when the terminal loses the keyboard, the window loses focus or
// the terminal stops asking is released first, so a remote never keeps a key.
// Handlers that did not ask for releases never see a Release event. A window
// that only wants to know when a modifier was pressed and released on its own
// sets app.Config.OnModifierTap instead (see ModifierTapEvent).
type KeyEvent struct {
	Key       Key
	Modifiers Modifiers
	Target    ID
	Repeat    bool
	// Release marks a key going up (see above).
	Release bool
	Text    string
	// Typed is the text a printable key types with the modifiers in effect,
	// "A" for Shift+a, "!" for Shift+1 on a US layout, on the press of a
	// terminal that asked for key releases (app.TextInput.KeyReleases). Text
	// stays the character without modifiers and identifies the key. Typed is
	// empty for a key that types nothing, for chords with Control, Command or
	// Alt, and when the platform cannot say. A terminal that shows another
	// machine's desktop uses it where the remote names characters.
	Typed string
	// AltGr marks the physical ISO_Level3_Shift key and keys typed with it.
	// Key remains KeyAltRight on that modifier press. It is distinct from an
	// ordinary right Alt; a remote desktop can use the resolved character
	// without forwarding this local layout modifier.
	AltGr bool
	// Win32 is the console key record on Windows; other platforms leave it zero.
	Win32 Win32Key
}

// ModifierTapEvent reports a modifier key that was pressed and released on its
// own: no other key, modifier, text, pointer press or scroll came between, and
// the window kept the keyboard. Key names the physical key (KeyShiftLeft and so
// on). Target is the hit that had the keyboard when the key went up.
//
// Viva reports each tap and leaves gestures made of several, such as pressing
// Shift twice, to the application, which knows how long it allows between them.
type ModifierTapEvent struct {
	Key    Key
	Target ID
}

// ModifierReleaseEvent reports a modifier key that went up, whatever was pressed while it
// was down. Key names the physical key, and Modifiers what is still held.
type ModifierReleaseEvent struct {
	Key       Key
	Modifiers Modifiers
}

// PinchPhase is where two fingers are in a pinch.
type PinchPhase uint8

const (
	// PinchBegin is the second finger touching: Scale is 1.
	PinchBegin PinchPhase = iota + 1
	// PinchChange is a finger moving.
	PinchChange
	// PinchEnd is a finger lifting, or the system taking the pinch away: Scale is what it
	// was at the last change.
	PinchEnd
)

// PinchEvent is two fingers held on the window, as they move toward or away from each
// other. X and Y are the midpoint in logical window pixels, which a zoom keeps under the
// fingers. Scale is how far apart the fingers are as a multiple of how far apart they began;
// Delta is the same since the last event, which is what a zoom that multiplies its own
// level takes. Target is the stable hit ID at X, Y. A pinch is no scroll and no press:
// what the first finger was doing ended when the second came.
type PinchEvent struct {
	Phase     PinchPhase
	Modifiers Modifiers
	X, Y      float32
	Scale     float32
	Delta     float32
	Viewport  Size
	Target    ID
}

// ScrollEvent is one normalized scroll gesture in logical window pixels.
// Target is the stable hit ID at X,Y. Viewport is the current logical window
// size, allowing coordinate-driven controls to derive their local geometry.
type ScrollEvent struct {
	// Phase says what moves the content; the zero value is a wheel or a touchpad.
	Phase     ScrollPhase
	Modifiers Modifiers
	X         float32
	Y         float32
	DeltaX    float32
	DeltaY    float32
	// Pages is how many screens the gesture is when the system's wheel setting
	// asks for whole screens per notch, zero otherwise, and in the same
	// direction as the delta of its axis. DeltaX and DeltaY are that many
	// screens of the window, which is right only for what the window scrolls:
	// a scroll region moves Pages of its own page instead, as StepYIn and
	// StepXIn give it.
	Pages    float32
	Viewport Size
	Target   ID
	Precise  bool
}

// ScrollPhase is what a scroll event comes from. A wheel or a touchpad is the zero value
// and stops at the ends of what it scrolls; a finger on a touch screen carries the
// content past an end, where it gives like rubber and springs back once the finger lets go.
type ScrollPhase uint8

const (
	// ScrollPhaseWheel is a mouse wheel or a touchpad.
	ScrollPhaseWheel ScrollPhase = iota
	// ScrollPhaseFinger is a finger dragging the content: it follows the finger, and
	// past an end it follows at a fraction.
	ScrollPhaseFinger
	// ScrollPhaseMomentum is the content still moving after the finger lifted.
	ScrollPhaseMomentum
	// ScrollPhaseEnd says the finger lifted. It moves nothing: content held past an end
	// springs back.
	ScrollPhaseEnd
)

// StepY is DeltaY for content that moves in steps of unit pixels, such as the
// rows of a list or terminal. A classic wheel never moves less than one unit per
// event in its direction: macOS reports a slow notch as a fraction of a line,
// which the pixel scale turns into a distance far below one row, so without the
// floor several notches would pass before anything moves. A precise delta is
// the distance the finger moved and is returned as it is.
//
// It is the whole window's step. A scroll region smaller than the window takes
// StepYIn instead, so a page notch is one of its pages and not one of the
// window's.
func (e ScrollEvent) StepY(unit float32) float32 {
	return wheelStep(e.DeltaY, unit, e.Precise)
}

// StepYIn is StepY for content of unit-sized rows inside a scroll region whose
// visible height is viewport. When the system asks for whole screens, the notch
// moves as many of the region's pages, ScrollPage of its viewport, as Pages
// says, rounded down to whole rows, rather than the window-sized distance
// DeltaY carries; the rows at the edge it leaves stay in view at the other.
func (e ScrollEvent) StepYIn(unit, viewport float32) float32 {
	if e.Pages == 0 || unit <= 0 || e.DeltaY == 0 {
		return e.StepY(unit)
	}
	return pageStep(e.DeltaY, e.Pages, unit, viewport)
}

// StepX is StepY for DeltaX.
func (e ScrollEvent) StepX(unit float32) float32 {
	return wheelStep(e.DeltaX, unit, e.Precise)
}

// StepXIn is StepX for a sideways region whose visible width is viewport, as
// StepYIn is for a tall one.
func (e ScrollEvent) StepXIn(unit, viewport float32) float32 {
	if e.Pages == 0 || unit <= 0 || e.DeltaX == 0 {
		return e.StepX(unit)
	}
	return pageStep(e.DeltaX, e.Pages, unit, viewport)
}

// ScrollPage is how far a page of scrolling moves a region whose visible extent
// along the axis is viewport: seven eighths of it, as browsers page, so the
// last lines of one page are still in view at the top of the next and a reader
// keeps their place. A page key and a wheel set to whole screens both move it.
func ScrollPage(viewport float32) float32 {
	return max(viewport, 0) * 7 / 8
}

// pageStep is how far pages of a region of viewport units-by-unit move it in the
// direction of delta.
func pageStep(delta, pages, unit, viewport float32) float32 {
	if pages < 0 {
		pages = -pages
	}
	units := float32(int(pages * ScrollPage(viewport) / unit))
	if units < 1 {
		units = 1
	}
	step := units * unit
	if delta < 0 {
		return -step
	}
	return step
}

func wheelStep(delta, unit float32, precise bool) float32 {
	switch {
	case precise || delta == 0 || unit <= 0:
		return delta
	case delta > 0:
		return max(delta, unit)
	default:
		return min(delta, -unit)
	}
}

// FileDropPhase says where a drag of files from the system is.
type FileDropPhase uint8

const (
	// FileDropOver reports files being dragged over the window, at a new point.
	// It is sent as the pointer moves, and again when it enters. Paths is empty:
	// systems do not always say what is dragged until it is dropped.
	FileDropOver FileDropPhase = iota
	// FileDropLeave reports that the drag left the window or was abandoned.
	FileDropLeave
	// FileDropDrop reports files dropped, with their paths.
	FileDropDrop
)

// FileDropFile is a file made available by a drag and drop. Name, Size, MIME
// and IsDir are known without reading; Read delivers bytes asynchronously, so a
// browser can settle its Promise without blocking the event loop. A directory
// cannot be read.
type FileDropFile interface {
	Name() string
	Size() int64
	MIME() string
	IsDir() bool
	Read(offset int64, length int, done func([]byte, error)) error
}

// FileDropEvent is files dragged from the system over, or dropped on, a window.
// Target is the hit under the point, as for a pointer event, so the application
// need not hit-test itself. Return Handled for FileDropOver and FileDropDrop when
// the target takes files: it is what the system shows to the user as an accepted
// drop. Repaint paints the window again, to show where the files would land.
type FileDropEvent struct {
	Phase  FileDropPhase
	X, Y   float32
	Target ID
	// Paths are absolute file system paths, in the order the system gave them;
	// set only for FileDropDrop, and only on a native target. Browsers do not
	// expose paths; use Files there.
	Paths []string
	// Files are the dropped files, set only for FileDropDrop. Native targets
	// also provide them, opened from Paths, so an application can read the same
	// way on every platform. Folders have IsDir set and cannot be read.
	Files []FileDropFile
}

// EventResult reports how an application handled an input event. Repaint asks
// for one synchronous paint. Focus moves focus to one focusable hit, including
// a hit the event reveals in that paint; Blur clears focus and takes precedence
// over Focus. Handled suppresses the runtime's click (what Clicked reads), activation,
// escape, window-scroll, or default caret-placement behavior for that event.
// ClipboardText, when non-empty, asks the active runtime to copy the text without making
// application code depend on a platform clipboard.
type EventResult struct {
	Focus   ID
	Handled bool
	Repaint bool
	Blur    bool
	// ContinueTraversal asks the runtime to settle the repaint this result
	// requests and then carry the same key on to normal traversal. A menu closes
	// on Tab this way: the popup is gone before the focus moves through the page.
	// It has no effect on a modifier key or a key release.
	ContinueTraversal bool
	FocusVisible      bool
	ClipboardText     string
	// Activate carries out a click on the control it names, as Enter on a focused
	// button does: the paint runs once more as that click's event pass (Clicked is
	// true for it there) and the window repaints. A keyboard shortcut is delivered
	// this way, so the action it names runs where the control is declared.
	Activate ID
}
