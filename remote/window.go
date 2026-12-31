//go:build darwin || windows || linux

package remote

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// Window is one window of a Guest. Its methods belong to the windows' thread unless they
// say otherwise.
type Window struct {
	guest *Guest
	conn  io.ReadWriteCloser
	open  func(*app.Application, *Window) error

	writeMu  sync.Mutex
	out      chan []byte
	queued   int
	closing  bool
	stopped  chan struct{}
	stopOnce sync.Once
	woken    atomic.Bool
	// lost says that the host is gone; the guest's mutex guards it.
	lost bool

	driver       *app.HostedDriver
	config       Configure
	title        string
	closed       func()
	closeRequest func(func())
	receive      func([]byte)

	// busy is set while the application handles an event of the window. An event that
	// arrives meanwhile, while the handler waits for a panel, is held.
	busy  bool
	held  []message
	ended bool

	encoder       gfx.PaintEncoder
	assets, paint []byte
	header        []byte
	last          []byte
	lastHeader    FrameHeader
	painted       uint64
	serial, edit  uint64
	// controls are the identities behind the regions of the last frame and of the one
	// before it, which the host may still show: the frame n is at n%2.
	controls [2][]gfx.ID
	// awaiting says that the host has not shown the last frame yet.
	awaiting bool
	ticked   time.Duration
	ping     []byte
}

// Region is the part of the host's window the page fills. A page lays itself out there and
// leaves the rest untouched, but its popups may leave it. It may change with every paint.
func (window *Window) Region() gfx.Rect { return window.config.Region }

// Size is the size of the host's window.
func (window *Window) Size() gfx.Size { return window.config.Window }

// OnMessage makes receive take the data the host application sends to this window.
func (window *Window) OnMessage(receive func(data []byte)) { window.receive = receive }

// Send queues a copy for the host application. It is safe from any goroutine.
// A host that falls behind the queue limit is disconnected.
func (window *Window) Send(data []byte) error { return window.write(KindApplication, data) }

// Close, Hide, Show and Frame implement app.WindowControl.
func (window *Window) Close() {
	window.guest.Post(func() {
		if window.busy {
			window.held = append(window.held, message{window: window, kind: kindLost})
			return
		}
		window.finish(nil)
	})
}
func (window *Window) Hide() {}
func (window *Window) Show() {}
func (window *Window) Frame() (gfx.Rect, bool) {
	return gfx.Rect{Width: window.config.Window.Width, Height: window.config.Window.Height}, true
}

// SetTitle changes the title the host may show for the window.
func (window *Window) SetTitle(title string) error {
	window.guest.Post(func() { window.title = title })
	return nil
}

func (window *Window) read() {
	guest := window.guest
	deliver := func(next message) bool {
		select {
		case guest.inbox <- next:
			return true
		case <-guest.done:
			return false
		}
	}
	err := window.writeJSON(KindHello, Hello{Protocol: Protocol})
	for err == nil {
		var kind Kind
		var payload []byte
		if kind, payload, _, err = ReadMessage(window.conn, nil); err != nil {
			break
		}
		if kind == KindReply {
			// The windows' thread may be waiting for it inside a call.
			guest.answer(payload)
		} else if !deliver(message{window, kind, payload}) {
			return
		}
	}
	window.stop()
	guest.cancel(window)
	deliver(message{window: window, kind: kindLost})
}

func (window *Window) stop() {
	window.stopOnce.Do(func() { close(window.stopped) })
}

// Only this goroutine touches the connection's write side. A packet owns its
// bytes until Write returns; the encoder can reuse the canvas immediately.
func (window *Window) sendLoop() {
	defer window.stop()
	for {
		select {
		case <-window.stopped:
			return
		case packet := <-window.out:
			n, err := window.conn.Write(packet)
			if err != nil || n != len(packet) || Kind(packet[4]) == KindClosed {
				return
			}
			window.writeMu.Lock()
			window.queued -= len(packet)
			window.writeMu.Unlock()
		}
	}
}

func (window *Window) write(kind Kind, parts ...[]byte) error {
	window.writeMu.Lock()
	defer window.writeMu.Unlock()
	if window.closing {
		return io.ErrClosedPipe
	}
	select {
	case <-window.stopped:
		return io.ErrClosedPipe
	default:
	}
	packet, err := encodeMessage(nil, kind, parts...)
	if err != nil {
		return err
	}
	// Leave room for a maximum-sized asset and its frame, including headers.
	if window.queued+len(packet) <= 2*(maxMessage+4) {
		select {
		case window.out <- packet:
			window.queued += len(packet)
			if kind == KindClosed {
				window.closing = true
				// Give the final reason a bounded chance to reach the peer.
				time.AfterFunc(time.Second, window.stop)
			}
			return nil
		default:
		}
	}
	window.stop()
	return io.ErrClosedPipe
}

func (window *Window) writeJSON(kind Kind, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return window.write(kind, data)
}

// attach opens the application's window with the host's first message.
func (window *Window) attach(first message) error {
	if first.kind == kindLost {
		return io.ErrUnexpectedEOF
	}
	if first.kind != KindConfigure {
		return ErrMessage
	}
	if err := json.Unmarshal(first.data, &window.config); err != nil {
		return err
	}
	if window.config.Protocol != Protocol {
		return &ProtocolError{Peer: window.config.Protocol}
	}
	guest := window.guest
	guest.windows = append(guest.windows, window)
	guest.opening = window
	guest.asker.Store(window)
	window.busy = true
	err := window.open(guest.application, window)
	window.busy = false
	guest.opening = nil
	if err != nil {
		return err
	}
	if window.driver == nil {
		return errNoWindow
	}
	return window.configure(window.config)
}

// act runs fn, which runs the application's code, and ends the window when it fails.
func (window *Window) act(fn func() error) {
	window.busy = true
	window.guest.asker.Store(window)
	err := fn()
	window.busy = false
	if err != nil {
		window.finish(err)
	}
}

// settle handles what was held back and sends what the window shows now.
func (window *Window) settle() {
	for !window.busy && !window.ended && len(window.held) > 0 {
		next := window.held[0]
		window.held = slices.Delete(window.held, 0, 1)
		window.act(func() error { return window.handle(next) })
	}
	if window.busy || window.ended {
		return
	}
	if window.publish() != nil {
		window.finish(nil) // the host is gone
		return
	}
	if window.ping != nil {
		data := window.ping
		window.ping = nil
		window.pong(data)
	}
}

// due is when the window wants a tick. A frame the host has not shown holds the
// animation: the next one is painted when it can be seen.
func (window *Window) due() (time.Duration, bool) {
	if window.busy || window.ended || window.driver == nil {
		return 0, false
	}
	if window.woken.Load() {
		if window.awaiting {
			return window.ticked + heldTick, true
		}
		return 0, true
	}
	at, wants := window.driver.NextFrame()
	return at, wants && !window.awaiting
}

func (window *Window) tick() error {
	window.woken.Store(false)
	window.ticked = window.guest.now()
	return window.driver.Tick(window.ticked)
}

func (window *Window) configure(config Configure) error {
	window.config = config
	window.driver.SetSystem(config.Appearance, config.ReduceMotion)
	if err := window.driver.Resize(config.Window, config.Scale); err != nil {
		return err
	}
	return window.driver.SetActive(config.Active)
}

func (window *Window) handle(next message) error {
	switch next.kind {
	case kindLost:
		window.finish(nil)
		return nil
	case KindPing:
		window.ping = next.data
		return nil
	case KindShown:
		if len(next.data) != 8 {
			return ErrMessage
		}
		if binary.LittleEndian.Uint64(next.data) == window.serial {
			window.awaiting = false
		}
		return nil
	case KindApplication:
		if window.receive != nil {
			window.receive(next.data)
		}
		return nil
	case KindClose:
		if window.closeRequest != nil {
			window.closeRequest(window.Close)
		} else {
			window.finish(nil)
		}
		return nil
	}

	// What follows reaches the page, which is first brought up to the present.
	if err := window.tick(); err != nil {
		return err
	}
	driver := window.driver
	switch next.kind {
	case KindConfigure:
		var config Configure
		if err := json.Unmarshal(next.data, &config); err != nil {
			return err
		}
		return window.configure(config)
	case KindAccess:
		var access Access
		if err := json.Unmarshal(next.data, &access); err != nil {
			return err
		}
		control := window.control(access.Frame, access.Region)
		if control.IsZero() {
			return nil
		}
		_, err := driver.Access(app.AccessRequest{Node: control, Action: access.Action, Number: access.Number, Text: access.Text, Start: access.Start, End: access.End})
		return err
	}
	var input Input
	if err := json.Unmarshal(next.data, &input); err != nil {
		return err
	}
	key := gfx.KeyEvent{Key: input.Key, Modifiers: input.Modifiers, Repeat: input.Repeat, Release: input.Release, Text: input.Text, Typed: input.Typed}
	switch next.kind {
	case KindPointer:
		return driver.Pointer(gfx.PointerEvent{
			Kind: input.Kind, Button: input.Button, Modifiers: input.Modifiers, X: input.X, Y: input.Y,
			ScreenX: input.ScreenX, ScreenY: input.ScreenY, ClickCount: input.ClickCount, Device: input.Device, PointerID: input.PointerID,
		})
	case KindScroll:
		return driver.Scroll(gfx.ScrollEvent{
			Phase: input.Phase, Modifiers: input.Modifiers, X: input.X, Y: input.Y,
			DeltaX: input.DeltaX, DeltaY: input.DeltaY, Pages: input.Pages, Precise: input.Precise,
		})
	case KindKey:
		return driver.Key(key)
	case KindShortcut:
		handled, err := driver.Shortcut(key)
		if err != nil {
			return err
		}
		return window.writeJSON(KindVerdict, Verdict{Serial: input.Serial, Handled: handled})
	case KindDrop:
		handled, err := driver.Drop(gfx.FileDropEvent{Phase: input.Drop, X: input.X, Y: input.Y, Paths: input.Paths})
		if err != nil {
			return err
		}
		return window.writeJSON(KindVerdict, Verdict{Serial: input.Serial, Drop: true, Handled: handled})
	case KindText:
		window.edit = input.Serial
		if input.Edit == nil {
			return ErrMessage
		}
		return driver.Text(*input.Edit)
	}
	return ErrMessage
}

// publish sends what the window shows now, unless the host has not shown the last frame
// or nothing it would see has changed.
func (window *Window) publish() error {
	if window.awaiting {
		return nil
	}
	header := FrameHeader{Edit: window.edit, Title: window.title}
	if editor, ok := window.driver.Editor(); ok {
		header.Editor = &editor
	}
	unchanged := window.serial > 0 && sameHeader(header, window.lastHeader)
	if unchanged && window.painted == window.driver.Paints() {
		return nil
	}
	window.painted = window.driver.Paints()
	canvas := window.driver.Canvas()
	window.paint = gfx.AppendRegions(window.paint[:0], canvas)
	window.assets, window.paint = window.encoder.Encode(canvas, window.assets[:0], window.paint)
	if len(window.assets) > 0 {
		// The paint stream refers to bitmap IDs, not their pixel versions.
		unchanged = false
		err := window.write(KindAssets, window.assets)
		window.assets = KeepBuffer(window.assets)
		if err != nil {
			return err
		}
	}
	if unchanged && bytes.Equal(window.paint, window.last) {
		window.remember(canvas)
		return nil
	}
	window.last = append(window.last[:0], window.paint...)
	window.lastHeader = header
	window.serial++
	window.remember(canvas)
	header.Serial = window.serial
	if header.Editor != nil {
		header.Face, header.Mono = fontOf(gfx.MonoFace(header.Editor.Face)), fontOf(header.Editor.MonoFace)
	}
	encoded, err := json.Marshal(header)
	if err != nil {
		return err
	}
	window.header = append(binary.LittleEndian.AppendUint32(window.header[:0], uint32(len(encoded))), encoded...)
	window.awaiting = true
	return window.write(KindFrame, window.header, window.paint)
}

// remember keeps which controls the regions of the current frame are.
func (window *Window) remember(canvas *gfx.Canvas) {
	controls := window.controls[window.serial%2][:0]
	for index := range canvas.Hits() {
		controls = append(controls, canvas.Hits()[index].ID)
	}
	window.controls[window.serial%2] = controls
}

// control is the control at region of a frame, zero when the frame is gone. A request the
// host sends right behind another one names the frame before the last: the first request
// painted a new one.
func (window *Window) control(frame uint64, region int) gfx.ID {
	if frame > window.serial || window.serial-frame > 1 {
		return gfx.ID{}
	}
	if controls := window.controls[frame%2]; region >= 0 && region < len(controls) {
		return controls[region]
	}
	return gfx.ID{}
}

func sameHeader(left, right FrameHeader) bool {
	if left.Edit != right.Edit || left.Title != right.Title || (left.Editor == nil) != (right.Editor == nil) {
		return false
	}
	return left.Editor == nil || *left.Editor == *right.Editor
}

func (window *Window) pong(ping []byte) {
	if len(ping) != 8 {
		return
	}
	resting := !window.busy && !window.awaiting && !window.woken.Load() && window.driver != nil && !window.driver.Transitioning()
	_ = window.writeJSON(KindPong, Pong{Serial: binary.LittleEndian.Uint64(ping), Frame: window.serial, Resting: resting}) // the reader reports a lost connection
}

// finish closes the window and tells the host why: err, or nil when it simply closed.
func (window *Window) finish(err error) {
	if window.ended {
		return
	}
	window.ended = true
	guest := window.guest
	guest.cancel(window)
	if index := slices.Index(guest.windows, window); index >= 0 {
		guest.windows = slices.Delete(guest.windows, index, index+1)
	}
	if guest.asker.Load() == window {
		var next *Window
		if len(guest.windows) > 0 {
			next = guest.windows[len(guest.windows)-1]
		}
		guest.asker.Store(next)
	}
	if window.driver != nil {
		window.driver.Close()
	}
	var closed Closed
	if err != nil {
		closed.Error = err.Error()
	}
	_ = window.writeJSON(KindClosed, closed) // the host may be gone already
	if window.closed != nil {
		window.closed()
	}
}
