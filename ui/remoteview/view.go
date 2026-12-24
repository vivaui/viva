//go:build darwin || windows || linux

// Package remoteview shows a window painted by another process (package remote)
// inside a page.
//
// The guest lays its page out in the coordinates of this window, so nothing is
// translated: content is clipped to the View's box, while popups, menus and tooltips
// may leave it, as they do for a page of this process. The host draws with its own
// renderer and fonts, and its own text service edits the guest's focused field, which
// is what makes input methods, dictation and the clipboard work.
package remoteview

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/remote"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

const (
	// verdictWait bounds how long a shortcut waits for the guest to say whether it is
	// its own. Past it the chord counts as taken: it was delivered, and giving it to
	// the host as well would run two commands.
	verdictWait = 20 * time.Millisecond
	// maxQueue is how many messages wait for a guest that does not read before further
	// input is refused.
	maxQueue = 4096
	// stallAfter is how long a guest may leave input unanswered before it counts as hung.
	stallAfter = 5 * time.Second
	// editorPart is where the part numbers of text fields start, past every region's.
	editorPart  = 1 << 20
	editorParts = 1 << 10
)

// Options are what the host application gives a View. Invalidate is required.
type Options struct {
	// Invalidate asks the window for a repaint; safe from any goroutine.
	Invalidate func()
	// Post runs fn on the window's thread outside a paint, where a panel may open.
	// Without it the guest is told that panels are not supported.
	Post func(fn func())
	// Message receives data the guest application sent, on a goroutine of the View that
	// it must not hold up.
	Message func(data []byte)
	// Ended runs once, on a goroutine of the View, after the guest closed its window
	// (nil) or went away (the reason). It does not run after Close.
	Ended func(err error)
	// Autofocus gives the guest the keyboard when it first shows.
	Autofocus bool
	// Appearance is the look the host paints with, which the guest is told is the system's.
	// Asked with each paint; without it the guest gets the look of the system.
	Appearance func() app.Appearance
}

// View is one guest window on a page. Declare it once per paint with Box.
type View struct {
	options Options
	conn    io.ReadWriteCloser
	label   string

	handlers ui.Handlers
	// newest is the last complete frame, until the window's thread takes it.
	newest atomic.Pointer[frame]
	spare  chan *frame
	shown  *frame
	box    gfx.Rect
	size   gfx.Size
	sent   remote.Configure
	inside bool
	// dropping says that files are dragged over the guest.
	dropping bool
	ended    atomic.Bool

	// The focused field of the guest, mirrored here for the text service.
	field     uint64
	fieldPart int
	editor    *text.Editor
	state     window.TextState
	edits     uint64
	input     window.TextInput
	placement caretPlace
	focus     gfx.ID
	control   gfx.ID
	parts     gfx.Scope
	focused   bool
	wantFocus bool

	serial   uint64
	queueMu  sync.Mutex
	queued   []queued
	ready    chan struct{}
	verdicts chan remote.Verdict
	// late says that the guest left the last shortcut unanswered: the next ones are not
	// waited for until it answers something.
	late atomic.Bool
	// takesDrop is the guest's last word on the files dragged over it.
	takesDrop atomic.Bool

	// pinged is the serial of the ping the guest has not answered, zero for none.
	pinged  atomic.Uint64
	stalled atomic.Bool
	watch   *time.Timer
	// patience is stallAfter, and pong, under queueMu, the last answer: tests wait on it.
	patience time.Duration
	pong     remote.Pong
}

type queued struct {
	kind remote.Kind
	data []byte
}

type frame struct {
	header     remote.FrameHeader
	regions    []gfx.Region
	base, over gfx.Canvas
}

type caretPlace struct {
	bounds gfx.Rect
	placed bool
}

// OffsetAt leaves a press to the guest, which knows its own rows.
func (place *caretPlace) OffsetAt(gfx.Point) (int, bool) { return 0, false }
func (place *caretPlace) CaretBounds() (gfx.Rect, bool)  { return place.bounds, place.placed }

var namespaces atomic.Uint32

// New shows the window a guest opened for conn (remote.Guest.Show). The View owns conn
// and closes it with Close. label names the View for assistive technology.
func New(conn io.ReadWriteCloser, label string, options Options) *View {
	view := &View{
		options: options, conn: conn, label: label, wantFocus: options.Autofocus, patience: stallAfter,
		spare: make(chan *frame, 3), ready: make(chan struct{}, 1), verdicts: make(chan remote.Verdict, 16),
	}
	for range cap(view.spare) {
		view.spare <- &frame{}
	}
	view.handlers.Role = gfx.RoleGroup
	view.handlers.Pointer = view.pointer
	view.handlers.Scroll = view.scroll
	view.handlers.Key = view.key
	view.handlers.Text = view.text
	view.input.OnEvent = view.edit
	view.watch = time.AfterFunc(time.Hour, view.overdue)
	view.watch.Stop()
	go view.read()
	go view.write()
	return view
}

// SetWindow tells the View how large the window around it is. Popups of the guest may
// use all of it.
func (view *View) SetWindow(size gfx.Size) { view.size = size }

// Title is the guest window's title.
func (view *View) Title() string {
	if view.shown == nil {
		return ""
	}
	return view.shown.header.Title
}

// Ended reports whether the guest is gone. The last frame stays on screen.
func (view *View) Ended() bool { return view.ended.Load() }

// Stalled reports whether the guest has left input unanswered for some seconds, so the
// application can offer to end it. The View asks for a repaint when that changes.
func (view *View) Stalled() bool { return view.stalled.Load() && !view.ended.Load() }

// Focus gives the guest the keyboard with the next paint.
func (view *View) Focus() { view.wantFocus = true }

// Send gives data to the guest application.
func (view *View) Send(data []byte) { view.post(remote.KindApplication, data) }

// RequestClose asks the guest to close its window, as a window's close button does.
func (view *View) RequestClose() { view.post(remote.KindClose, nil) }

// Close drops the connection, which closes the guest's window.
func (view *View) Close() {
	view.ended.Store(true)
	view.watch.Stop()
	_ = view.conn.Close()
	view.wake()
}

// Box declares the View. Give it a size.
func (view *View) Box() ui.Box {
	view.take()
	return ui.Control(view.label, &view.handlers).Draw(view.draw)
}

// Shortcut offers a chord the window received to the guest while it has the keyboard, and
// reports whether it is the guest's. Give it the window's app.Config.OnShortcut first.
func (view *View) Shortcut(event gfx.KeyEvent) bool {
	if !view.focused || view.ended.Load() {
		return false
	}
	for len(view.verdicts) > 0 {
		<-view.verdicts
	}
	late := view.late.Load()
	serial := view.sendInput(remote.KindShortcut, remote.Input{Key: event.Key, Modifiers: event.Modifiers, Repeat: event.Repeat, Text: event.Text})
	if late {
		return true
	}
	timeout := time.NewTimer(verdictWait)
	defer timeout.Stop()
	for {
		select {
		case verdict := <-view.verdicts:
			if verdict.Serial == serial {
				return verdict.Handled
			}
		case <-timeout.C:
			view.late.Store(true)
			return true
		}
	}
}

// Drop passes files dragged over or dropped on the window to the guest while the pointer is
// over the View, and reports whether it takes them. Give it the window's
// app.Config.OnFileDrop. The guest answers a hover while the next one is on its way.
func (view *View) Drop(event gfx.FileDropEvent) bool {
	if view.ended.Load() {
		return false
	}
	over := event.Phase != gfx.FileDropLeave && view.owns(event.Target)
	if !over {
		if !view.dropping {
			return false
		}
		view.dropping = false
		view.takesDrop.Store(false)
		view.sendInput(remote.KindDrop, remote.Input{Drop: gfx.FileDropLeave})
		return false
	}
	view.dropping = event.Phase == gfx.FileDropOver
	view.sendInput(remote.KindDrop, remote.Input{Drop: event.Phase, X: event.X, Y: event.Y, Paths: event.Paths})
	return view.takesDrop.Load()
}

// owns reports whether id is the View's own, or that of one of the guest's controls.
func (view *View) owns(id gfx.ID) bool {
	_, part := id.In(view.parts)
	return part || !id.IsZero() && id == view.control
}

// Access passes a request of assistive technology on to the guest when it names one of
// the guest's controls. Give it the window's app.Config.OnAccess. The answer is not
// awaited: what it did shows in the next frame.
func (view *View) Access(request app.AccessRequest) bool {
	if view.shown == nil || view.ended.Load() {
		return false
	}
	index, ok := request.Node.In(view.parts)
	if !ok {
		return false
	}
	region := index
	if request.Node == view.focus && view.editor != nil {
		region = view.shown.header.Editor.Hit
	}
	if region < 0 || region >= len(view.shown.regions) {
		return false
	}
	view.serial++
	data, err := json.Marshal(remote.Access{
		Serial: view.serial, Frame: view.shown.header.Serial, Region: region, Action: request.Action,
		Number: request.Number, Text: request.Text, Start: request.Start, End: request.End,
	})
	if err != nil {
		return false
	}
	view.post(remote.KindAccess, data)
	view.ask()
	return true
}

func (view *View) post(kind remote.Kind, data []byte) {
	view.queueMu.Lock()
	if last := len(view.queued) - 1; kind == remote.KindPointer && last >= 0 && view.queued[last].kind == kind && isMove(data) && isMove(view.queued[last].data) {
		view.queued[last].data = data
	} else if len(view.queued) < maxQueue {
		view.queued = append(view.queued, queued{kind, data})
	}
	view.queueMu.Unlock()
	view.wake()
}

func (view *View) wake() {
	select {
	case view.ready <- struct{}{}:
	default:
	}
}

// isMove tells a pointer move apart without decoding it: sendInput marks it.
func isMove(data []byte) bool { return len(data) > 0 && data[len(data)-1] == ' ' }

func (view *View) sendInput(kind remote.Kind, input remote.Input) uint64 {
	view.serial++
	input.Serial = view.serial
	data, err := json.Marshal(input)
	if err != nil {
		return 0
	}
	if kind == remote.KindPointer && input.Kind == gfx.PointerMove {
		data = append(data, ' ')
	}
	view.post(kind, data)
	view.ask()
	return input.Serial
}

// ask sends a ping behind the input unless one is on its way. A guest that does not
// answer it in time is hung.
func (view *View) ask() {
	if view.pinged.CompareAndSwap(0, view.serial) {
		view.watch.Reset(view.patience)
		view.post(remote.KindPing, binary.LittleEndian.AppendUint64(nil, view.serial))
	}
}

func (view *View) overdue() {
	if view.pinged.Load() != 0 && !view.stalled.Swap(true) {
		view.options.Invalidate()
	}
}

func (view *View) write() {
	var scratch []byte
	for range view.ready {
		for {
			view.queueMu.Lock()
			batch := view.queued
			view.queued = nil
			view.queueMu.Unlock()
			if view.ended.Load() {
				return
			}
			if len(batch) == 0 {
				break
			}
			for _, next := range batch {
				var err error
				if scratch, err = remote.WriteMessage(view.conn, scratch, next.kind, next.data); err != nil {
					return // the reader reports the loss
				}
			}
		}
	}
}

func (view *View) read() {
	err := view.receive()
	first := !view.ended.Swap(true)
	view.watch.Stop()
	_ = view.conn.Close()
	view.wake()
	if view.options.Ended != nil && first {
		view.options.Ended(err)
	}
	view.options.Invalidate()
}

func (view *View) receive() error {
	decoder := gfx.PaintDecoder{Namespace: namespaces.Add(1)}
	kind, payload, buffer, err := remote.ReadMessage(view.conn, nil)
	if err != nil {
		return err
	}
	var hello remote.Hello
	if kind != remote.KindHello || json.Unmarshal(payload, &hello) != nil {
		return remote.ErrMessage
	}
	if hello.Protocol != remote.Protocol {
		return &remote.ProtocolError{Peer: hello.Protocol}
	}
	for {
		kind, payload, grown, err := remote.ReadMessage(view.conn, remote.KeepBuffer(buffer))
		buffer = grown
		if err != nil {
			return err
		}
		switch kind {
		case remote.KindAssets:
			if err := decoder.Assets(payload); err != nil {
				return err
			}
		case remote.KindFrame:
			header, rest, err := remote.SplitFrame(payload)
			if err != nil {
				return err
			}
			next := view.free()
			next.header = header
			if next.regions, rest, err = decoder.DecodeRegions(rest, next.regions); err != nil {
				return err
			}
			if err := decoder.Decode(rest, &next.base, &next.over); err != nil {
				return err
			}
			if skipped := view.newest.Swap(next); skipped != nil {
				view.spare <- skipped
			}
			view.options.Invalidate()
		case remote.KindVerdict:
			var verdict remote.Verdict
			if err := json.Unmarshal(payload, &verdict); err != nil {
				return err
			}
			view.late.Store(false)
			if verdict.Drop {
				view.takesDrop.Store(verdict.Handled)
				continue
			}
			select {
			case view.verdicts <- verdict:
			default:
			}
		case remote.KindPong:
			var pong remote.Pong
			if err := json.Unmarshal(payload, &pong); err != nil {
				return err
			}
			view.queueMu.Lock()
			view.pong = pong
			view.queueMu.Unlock()
			view.watch.Stop()
			view.pinged.Store(0)
			if view.stalled.Swap(false) {
				view.options.Invalidate()
			}
		case remote.KindRequest:
			var request remote.Request
			if err := json.Unmarshal(payload, &request); err != nil {
				return err
			}
			view.serve(request)
		case remote.KindApplication:
			if view.options.Message != nil {
				view.options.Message(append([]byte(nil), payload...))
			}
		case remote.KindClosed:
			var closed remote.Closed
			if err := json.Unmarshal(payload, &closed); err != nil {
				return err
			}
			if closed.Error != "" {
				return errors.New(closed.Error)
			}
			return nil
		default:
			return remote.ErrMessage
		}
	}
}

// free returns a frame to decode into: one nobody shows, or the newest one when the
// window's thread has fallen behind.
func (view *View) free() *frame {
	select {
	case next := <-view.spare:
		return next
	default:
	}
	if behind := view.newest.Swap(nil); behind != nil {
		return behind
	}
	return <-view.spare
}

// serve answers a request of the guest, which always waits for an answer.
func (view *View) serve(request remote.Request) {
	reply := remote.Reply{ID: request.ID}
	answer := func() {
		if data, err := json.Marshal(reply); err == nil {
			view.post(remote.KindReply, data)
		}
	}
	panel := func(open func() ([]string, error)) {
		if view.options.Post == nil {
			reply.Fail(app.ErrUnsupported)
			answer()
			return
		}
		view.options.Post(func() {
			paths, err := open()
			reply.Paths = paths
			reply.Fail(err)
			answer()
		})
	}
	// The window's thread may be waiting for the guest to take the very key that copies or
	// pastes, so the clipboard is answered from here.
	var err error
	switch request.Operation {
	case remote.ReadText:
		reply.Text, err = app.ClipboardText()
	case remote.WriteText:
		err = app.SetClipboardText(request.Text)
	case remote.WriteHTML:
		err = app.SetClipboardHTML(request.HTML, request.Text)
	case remote.ReadImage:
		reply.Image, err = app.ClipboardImagePNG()
	case remote.WriteImage:
		err = app.SetClipboardImage(request.Image)
	case remote.ReadFiles:
		reply.Paths, err = app.ClipboardFiles()
	case remote.WriteFiles:
		err = app.SetClipboardFiles(request.Paths)
	case remote.OpenFiles:
		if request.Open != nil {
			panel(func() ([]string, error) { return app.OpenFiles(*request.Open) })
			return
		}
		err = remote.ErrMessage
	case remote.OpenDirectories:
		if request.Directories != nil {
			panel(func() ([]string, error) { return app.OpenDirectories(*request.Directories) })
			return
		}
		err = remote.ErrMessage
	case remote.SaveFile:
		if request.Save != nil {
			panel(func() ([]string, error) {
				path, err := app.SaveFile(*request.Save)
				return []string{path}, err
			})
			return
		}
		err = remote.ErrMessage
	default:
		err = app.ErrUnsupported
	}
	reply.Fail(err)
	answer()
}

// take makes the newest frame the one this paint shows, and brings the mirror of the
// guest's focused field up to it.
func (view *View) take() {
	next := view.newest.Swap(nil)
	if next == nil {
		return
	}
	if view.shown != nil {
		view.spare <- view.shown
	}
	view.shown = next
	view.post(remote.KindShown, binary.LittleEndian.AppendUint64(nil, next.header.Serial))

	field := next.header.Editor
	if field == nil {
		view.field, view.editor, view.state = 0, nil, window.TextState{}
		return
	}
	moved := view.editor == nil || view.field != field.Target
	if moved {
		view.field = field.Target
		view.fieldPart = editorPart + (view.fieldPart+1)%editorParts
	}
	// A frame made before the guest saw the last keystroke is older than the mirror:
	// taking it would drop what the user has just typed.
	if moved || next.header.Edit == view.edits && !sameText(view.state, field.State) {
		view.editor = app.TextEditorOf(field.State)
		view.state = app.TextStateOf(view.editor)
	}
	input := &view.input
	input.Bounds, input.FontSize, input.Weight = field.Bounds, field.FontSize, field.Weight
	input.Face, input.MonoFace = gfx.FontFace(next.header.Face.Face()), next.header.Mono.Face()
	input.Color, input.Alignment = field.Color, field.Alignment
	input.AltSendsEscape, input.KeyReleases, input.DisableIME = field.AltSendsEscape, field.KeyReleases, field.DisableIME
	input.HideNativeOverlays, input.NavigationKeys = field.HideNativeOverlays, field.NavigationKeys
	view.placement = caretPlace{bounds: field.Caret, placed: field.Placed && field.Caret.Height > 0}
}

func sameText(left, right window.TextState) bool {
	return left.Value == right.Value && left.Selection == right.Selection && left.SelectionReversed == right.SelectionReversed &&
		left.Composing == right.Composing && (!left.Composing || left.Composition == right.Composition)
}

func (view *View) text(window.TextInputContext) *window.TextInput {
	if view.editor == nil || view.ended.Load() {
		return nil
	}
	view.input.State = view.state
	return &view.input
}

// edit applies one event of the text service to the mirror, which the platform shows at
// once, and sends the same event to the guest, whose next frame settles what it became.
func (view *View) edit(event window.TextEvent) (window.TextState, error) {
	if view.editor == nil {
		return view.state, nil
	}
	event.Apply(view.editor)
	view.state = app.TextStateOf(view.editor)
	view.edits = view.sendInput(remote.KindText, remote.Input{Edit: &event})
	return view.state, nil
}

func (view *View) key(event gfx.KeyEvent) gfx.EventResult {
	if view.ended.Load() {
		return gfx.EventResult{}
	}
	view.sendInput(remote.KindKey, remote.Input{Key: event.Key, Modifiers: event.Modifiers, Repeat: event.Repeat, Release: event.Release, Text: event.Text, Typed: event.Typed})
	return gfx.EventResult{Handled: true}
}

func (view *View) pointer(event gfx.PointerEvent) gfx.EventResult {
	if view.ended.Load() {
		return gfx.EventResult{}
	}
	view.inside = event.Kind != gfx.PointerExit
	view.sendInput(remote.KindPointer, remote.Input{
		Kind: event.Kind, Button: event.Button, Modifiers: event.Modifiers, X: event.X, Y: event.Y,
		ScreenX: event.ScreenX, ScreenY: event.ScreenY, ClickCount: event.ClickCount, Device: event.Device, PointerID: event.PointerID,
	})
	result := gfx.EventResult{Handled: true}
	if event.Kind == gfx.PointerDown && !view.focused {
		result.Focus = view.focus
	}
	return result
}

func (view *View) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if view.ended.Load() {
		return gfx.EventResult{}
	}
	view.sendInput(remote.KindScroll, remote.Input{
		Phase: event.Phase, Modifiers: event.Modifiers, X: event.X, Y: event.Y,
		DeltaX: event.DeltaX, DeltaY: event.DeltaY, Pages: event.Pages, Precise: event.Precise,
	})
	return gfx.EventResult{Handled: true}
}

func (view *View) draw(d *ui.DrawContext) {
	canvas, parts := d.Canvas, view.handlers.Parts()
	view.control, view.parts = d.Node.ID, parts
	view.box = gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: d.Rect.Width, Height: d.Rect.Height}
	view.configure(canvas)

	view.focused = view.owns(canvas.Focused())
	if view.inside && !view.owns(canvas.Hovered()) && canvas.Pressed().IsZero() {
		view.inside = false
		view.sendInput(remote.KindPointer, remote.Input{Kind: gfx.PointerExit})
	}
	view.focus = view.control
	if view.editor != nil {
		view.focus = parts.At(view.fieldPart)
	}
	if view.shown == nil {
		return
	}
	if view.wantFocus || view.focused && canvas.Focused() != view.focus {
		view.wantFocus = false
		canvas.RequestFocusOnce(view.focus)
	}

	whole := gfx.Rect{Width: max(view.size.Width, view.box.X+view.box.Width), Height: max(view.size.Height, view.box.Y+view.box.Height)}
	canvas.Clip(view.box)
	canvas.Embed(&view.shown.base, gfx.Point{}, 0)
	view.declare(canvas, parts, false)
	canvas.Unclip()
	canvas.PushOverlayClip(whole)
	if view.shown.over.Painted() {
		canvas.Embed(&view.shown.over, gfx.Point{}, 0)
	}
	view.declare(canvas, parts, true)
	view.declareField(canvas)
	canvas.PopOverlayClip()
}

func (view *View) configure(canvas *gfx.Canvas) {
	size := view.size
	if size.Width <= 0 || size.Height <= 0 {
		size = gfx.Size{Width: view.box.X + view.box.Width, Height: view.box.Y + view.box.Height}
	}
	appearance := app.SystemAppearance()
	if view.options.Appearance != nil {
		appearance = view.options.Appearance()
	}
	next := remote.Configure{
		Protocol: remote.Protocol, Window: gfx.Size{Width: float32(math.Round(float64(size.Width))), Height: float32(math.Round(float64(size.Height)))},
		Region: view.box, Scale: canvas.PixelScale(), Appearance: appearance, ReduceMotion: canvas.ReduceMotion(), Active: canvas.WindowActive(),
	}
	if next == view.sent {
		return
	}
	view.sent = next
	if data, err := json.Marshal(next); err == nil {
		view.post(remote.KindConfigure, data)
	}
}

// declare repeats the guest's hit regions as parts of the control, in the guest's order,
// so the pointer's shape, a titlebar's drag areas and assistive technology need no
// round trip.
func (view *View) declare(canvas *gfx.Canvas, parts gfx.Scope, floating bool) {
	focused := -1 // the field with the keyboard, which declareField declares
	if view.editor != nil {
		focused = view.shown.header.Editor.Hit
	}
	for index := range view.shown.regions {
		region := &view.shown.regions[index]
		if region.Layer > 0 != floating || index >= editorPart || index == focused {
			continue
		}
		if floating {
			canvas.PushLayer(canvas.CurrentLayer() + region.Layer)
		}
		options := hitOptions(region)
		options.SkipFocus = true
		switch {
		case region.Moves:
			canvas.MoveRegion(region.Bounds)
		case region.Semantic:
			canvas.ContainerWithOptions(region.Bounds, region.Role, region.Label, options)
		default:
			canvas.HitWithOptions(parts.At(index), region.Bounds, region.Label, options)
		}
		if floating {
			canvas.PopLayer()
		}
	}
}

func hitOptions(region *gfx.Region) gfx.HitOptions {
	return gfx.HitOptions{
		Role: region.Role, Cursor: region.Cursor, Value: region.Value, Hint: region.Hint, TakesEdge: region.TakesEdge,
		Multiline: region.Multiline, Secure: region.Secure, Disabled: region.Disabled, Checked: region.Checked, Selected: region.Selected,
		Invalid: region.Invalid, Expandable: region.Expandable, Expanded: region.Expanded,
	}
}

// declareField puts the focus target of the guest's focused field on the field's own
// layer, so what the platform's editor draws for it stands above a popup it is in.
func (view *View) declareField(canvas *gfx.Canvas) {
	if view.editor == nil {
		return
	}
	field := view.shown.header.Editor
	label, options := view.label, gfx.HitOptions{Role: gfx.RoleTextField}
	if field.Hit >= 0 && field.Hit < len(view.shown.regions) {
		label, options = view.shown.regions[field.Hit].Label, hitOptions(&view.shown.regions[field.Hit])
	}
	options.Cursor, options.Multiline, options.Secure, options.NavigationKeys = gfx.PointerCursorText, field.Multiline, field.Secure, field.NavigationKeys
	options.HideNativeOverlays, options.Value = field.HideNativeOverlays, view.state.Value
	options.TextBounds, options.TextSize, options.TextWeight, options.TextColor = field.Bounds, field.FontSize, field.Weight, field.Color
	if field.Raw {
		options.Role = gfx.RoleTerminal
	}
	if field.Placed {
		options.Placement = &view.placement
	}
	canvas.PushLayer(canvas.CurrentLayer() + field.Layer)
	canvas.HitWithOptions(view.focus, field.Bounds, label, options)
	canvas.PopLayer()
}
