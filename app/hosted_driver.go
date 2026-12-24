//go:build darwin || windows || linux

package app

import (
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

// HostedDriver runs an application's window whose pixels and input belong to another
// process: the paint leaves through its Canvas and events arrive as the native window
// there received them. Unlike a Driver used by a test, it follows the real clock and
// reaches the real system, through HostedServices where the showing process must act.
//
// A process may hold several, all opened and used on one goroutine.
type HostedDriver struct {
	driver *Driver
	paints uint64
}

// NewHostedDriver opens config's window, painted once when it returns. The calling
// goroutine is the window's thread until Close. wake is called, from any goroutine, when
// the window wants a Tick outside its own frames.
func NewHostedDriver(config Config, canvas *gfx.Canvas, wake func()) (*HostedDriver, error) {
	hosted := &HostedDriver{}
	paint := config.Paint
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		hosted.paints++
		if paint != nil {
			paint(canvas, size)
		}
	}
	driver, err := newDriver(config, canvas, true, wake)
	if err != nil {
		return nil, err
	}
	hosted.driver = driver
	return hosted, nil
}

// Close closes the window and releases its resources.
func (hosted *HostedDriver) Close() { hosted.driver.Close() }

// Canvas holds the last paint until the next call on the driver.
func (hosted *HostedDriver) Canvas() *gfx.Canvas { return hosted.driver.canvas }

// Paints counts the paints so far, so a caller can tell whether a call painted.
func (hosted *HostedDriver) Paints() uint64 { return hosted.paints }

// NextFrame is when, on the driver's clock, the window wants to paint again; false
// when it is at rest.
func (hosted *HostedDriver) NextFrame() (time.Duration, bool) {
	return hosted.driver.frameDue, hosted.driver.animating
}

// Transitioning reports whether the last paint asked for the next frame at once.
func (hosted *HostedDriver) Transitioning() bool { return hosted.driver.Transitioning() }

// Tick moves the clock to now and paints at most once: for a wake, or for a frame
// that has come due. A window that was not asked for frames for a while catches up in
// one step instead of playing what it missed.
func (hosted *HostedDriver) Tick(now time.Duration) error {
	driver := hosted.driver
	driver.now = max(driver.now, now)
	if driver.animating && driver.now >= driver.frameDue {
		driver.animating = false
		reasons := driver.frameReasons
		driver.frameReasons = 0
		driver.wake.Store(false)
		return driver.redraw(reasons)
	}
	return driver.Pump()
}

// Resize changes the content size and the display scale, zero keeping the scale.
func (hosted *HostedDriver) Resize(size gfx.Size, scale float32) error {
	driver := hosted.driver
	if err := driver.Pump(); err != nil {
		return err
	}
	driver.storeFrame(gfx.Rect{X: driver.origin.X, Y: driver.origin.Y, Width: size.Width, Height: size.Height})
	_, err := driver.painter.resize(platform.Size{Width: size.Width, Height: size.Height, Scale: scale})
	return err
}

// SetSystem tells the window the preferences of the system that shows it.
func (hosted *HostedDriver) SetSystem(appearance Appearance, reduceMotion bool) {
	hosted.driver.canvas.SetReduceMotion(reduceMotion)
	hosted.driver.SetSystemAppearance(appearance)
}

// SetActive says whether the window that shows this one is the active window.
func (hosted *HostedDriver) SetActive(active bool) error {
	if active {
		hosted.driver.painter.canvas.SetWindowActive(true)
		return hosted.driver.redraw(frametrace.Focus)
	}
	_, err := hosted.driver.painter.deactivate()
	return err
}

// Pointer delivers a pointer event as the showing window received it.
func (hosted *HostedDriver) Pointer(event gfx.PointerEvent) error {
	if err := hosted.driver.Pump(); err != nil {
		return err
	}
	_, err := hosted.driver.painter.pointerEvent(platform.PointerEvent{
		Kind: platform.PointerEventKind(event.Kind), Button: event.Button, Modifiers: event.Modifiers,
		X: event.X, Y: event.Y, ScreenX: event.ScreenX, ScreenY: event.ScreenY, ClickCount: event.ClickCount,
		Device: event.Device, PointerID: event.PointerID,
	})
	return err
}

// Scroll delivers a wheel or touchpad event.
func (hosted *HostedDriver) Scroll(event gfx.ScrollEvent) error { return hosted.driver.Scroll(event) }

// Key delivers a named key the text system did not take.
func (hosted *HostedDriver) Key(event gfx.KeyEvent) error {
	if err := hosted.driver.Pump(); err != nil {
		return err
	}
	_, err := hosted.driver.painter.key(hostedKey(event))
	return err
}

// Shortcut offers a printable chord to the window and reports whether it took it.
func (hosted *HostedDriver) Shortcut(event gfx.KeyEvent) (bool, error) {
	if err := hosted.driver.Pump(); err != nil {
		return false, err
	}
	_, handled, err := hosted.driver.painter.shortcut(hostedKey(event))
	return handled, err
}

// Drop delivers files dragged over or dropped on the window and reports whether the hit
// under the point takes them.
func (hosted *HostedDriver) Drop(event gfx.FileDropEvent) (bool, error) {
	return hosted.driver.Drop(event)
}

// Access carries out a request of assistive technology on the control whose hit is at
// index in the canvas. Its Node is ignored: identities stay in their process.
func (hosted *HostedDriver) Access(index int, request AccessRequest) (bool, error) {
	hits := hosted.driver.canvas.Hits()
	if index < 0 || index >= len(hits) || hits[index].ID.IsZero() {
		return false, nil
	}
	request.Node = hits[index].ID
	return hosted.driver.PerformAccess(request)
}

func hostedKey(event gfx.KeyEvent) platform.KeyEvent {
	return platform.KeyEvent{
		Key: event.Key, Modifiers: event.Modifiers, Repeat: event.Repeat, Release: event.Release,
		Text: event.Text, Typed: event.Typed, AltGr: event.AltGr, Win32: event.Win32,
	}
}

// Text applies one event of the showing window's text service to the focused field.
// An event that arrives after the field lost the focus is dropped.
func (hosted *HostedDriver) Text(event window.TextEvent) error {
	if err := hosted.driver.Pump(); err != nil {
		return err
	}
	if !hosted.driver.editing() {
		return nil
	}
	return hosted.driver.textEvent(platform.TextEvent{
		Kind: platform.TextEventKind(event.Kind), Text: event.Text, Rectangular: event.Rectangular,
		Selection: platformTextRange(event.Selection), MarkedSelection: platformTextRange(event.MarkedSelection),
		Replacement: platformTextRange(event.Replacement), HasReplacement: event.HasReplacement,
		Command: platform.TextCommand(event.Command), CompositionPhase: event.CompositionPhase,
		ReplacementUTF16: event.ReplacementUTF16, HasReplacementUTF16: event.HasReplacementUTF16,
	})
}

// HostedEditor is the focused text field, for the showing window to install its text
// service on: what it holds, where it is and where its caret is.
type HostedEditor struct {
	// Target tells one field from another while the window is open, and Hit is the
	// index of its hit in the canvas.
	Target    uint64
	Hit       int
	Bounds    gfx.Rect
	Layer     uint16
	FontSize  float32
	Weight    float32
	Face      gfx.FontFace
	MonoFace  gfx.MonoFace
	Color     gfx.Color
	Alignment gfx.Alignment

	Multiline, Secure, Raw, KeyReleases, AltSendsEscape bool
	NavigationKeys, HideNativeOverlays, DisableIME      bool
	// Placed says the field lays out its own rows; Caret is where it painted the
	// caret then.
	Placed bool
	Caret  gfx.Rect

	State window.TextState
}

// Editor returns the focused text field, false when nothing takes text.
func (hosted *HostedDriver) Editor() (HostedEditor, bool) {
	painter := hosted.driver.painter
	if !hosted.driver.editing() {
		return HostedEditor{}, false
	}
	native := &painter.nativeText
	context, _, index := painter.focusedTextField()
	return HostedEditor{
		Target: native.Target.Bits(), Hit: index, Layer: context.Layer,
		Bounds:   gfx.Rect{X: native.X, Y: native.Y, Width: native.Width, Height: native.Height},
		FontSize: native.FontSize, Weight: native.Weight, Face: native.Face, MonoFace: native.MonoFace, Alignment: native.Alignment,
		Color:     gfx.Color{Red: float32(native.Color.Red), Green: float32(native.Color.Green), Blue: float32(native.Color.Blue), Alpha: float32(native.Color.Alpha)},
		Multiline: native.Multiline, Secure: native.Secure, Raw: native.Terminal, KeyReleases: native.KeyReleases, AltSendsEscape: native.AltSendsEscape,
		NavigationKeys: native.NavigationKeys, HideNativeOverlays: native.HideNativeOverlays, DisableIME: native.DisableIME,
		Placed: native.Placed, Caret: gfx.Rect{X: native.CaretX, Y: native.CaretY, Width: native.CaretWidth, Height: native.CaretHeight},
		State: window.TextState{
			Value: native.State.Value, Selection: appTextRange(native.State.Selection), SelectionReversed: native.State.SelectionReversed,
			Composition: appTextRange(native.State.Composition), Composing: native.State.Composing,
		},
	}, true
}

// TextEditorOf makes the mirror a showing window keeps of a field's state.
func TextEditorOf(state window.TextState) *text.Editor {
	editor := text.NewEditor(state.Value)
	selection := text.Range{Start: state.Selection.Start, End: state.Selection.End}
	if state.SelectionReversed {
		selection.Start, selection.End = selection.End, selection.Start
	}
	editor.SetSelection(selection)
	return editor
}
