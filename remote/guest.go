//go:build darwin || windows || linux

package remote

import (
	"encoding/json"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// heldTick is how often a window whose frame the host has not shown yet still runs what
// background goroutines posted to it: a hidden window keeps working, without painting
// for nobody.
const heldTick = 100 * time.Millisecond

var (
	errNoWindow = errors.New("remote: no window was opened for the connection")
	errNoConn   = errors.New("remote: a window opens only for a connection given to Show")
)

// Guest is an application whose windows are shown by other processes. All its windows
// share one goroutine, the windows' thread, on which every callback runs.
type Guest struct {
	inbox chan message
	wakes chan struct{}
	posts chan struct{}
	quit  chan struct{}
	done  chan struct{}
	once  sync.Once
	epoch time.Time

	mu      sync.Mutex
	posted  []func()
	replies map[uint64]waiting
	nextID  uint64

	// asker is the window that took part in an event last: a request to the host goes to
	// the process that shows it.
	asker  atomic.Pointer[Window]
	thread int64

	// Only the windows' thread uses these.
	application *app.Application
	windows     []*Window
	opening     *Window
}

type message struct {
	window *Window
	kind   Kind
	data   []byte
}

// kindLost says that a window's connection ended.
const kindLost Kind = 0

type waiting struct {
	window *Window
	answer chan Reply
}

// NewGuest makes a guest without windows.
func NewGuest() *Guest {
	return &Guest{
		inbox: make(chan message, 256), wakes: make(chan struct{}, 1), posts: make(chan struct{}, 1),
		quit: make(chan struct{}), done: make(chan struct{}), epoch: time.Now(), replies: make(map[uint64]waiting),
	}
}

// Run runs start's application until its Quit. The calling goroutine becomes the
// windows' thread. start opens no window itself: Show does.
func (guest *Guest) Run(start func(*app.Application) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	guest.thread = app.ThreadID()
	app.UseHostedServices(guest.services())
	defer app.UseHostedServices(nil)
	defer app.UseApplicationRunner(nil)
	app.UseApplicationRunner(func(run func(app.Host) error) error {
		// The windows open later, one for each connection.
		if err := run(guest); err != nil && !errors.Is(err, app.ErrNoWindows) {
			close(guest.done)
			return err
		}
		guest.run(nil)
		for len(guest.windows) > 0 {
			guest.windows[0].finish(nil)
		}
		close(guest.done)
		return nil
	})
	return app.RunApplication(func(application *app.Application) error {
		guest.application = application
		return start(application)
	})
}

// Show opens a window shown through conn, which the guest owns from now on. open runs on
// the windows' thread once the host has said how large the window is, and opens exactly
// one window with application.OpenWindow. Close must interrupt pending reads and writes.
// An error of open reaches the host as the reason
// the window ended. Show is safe from any goroutine, also before Run.
func (guest *Guest) Show(conn io.ReadWriteCloser, open func(application *app.Application, window *Window) error) {
	w := &Window{guest: guest, conn: conn, open: open, out: make(chan []byte, 64), stopped: make(chan struct{})}
	go w.sendLoop()
	go w.read()
	go func() {
		select {
		case <-guest.done:
			w.stop()
		case <-w.stopped:
		}
		_ = conn.Close() // also interrupts a blocked Hello before attach
	}()
}

// Quit implements app.Host: it closes every window and ends Run.
func (guest *Guest) Quit() { guest.once.Do(func() { close(guest.quit) }) }

// Post implements app.Host.
func (guest *Guest) Post(fn func()) {
	guest.mu.Lock()
	guest.posted = append(guest.posted, fn)
	guest.mu.Unlock()
	signal(guest.posts)
}

// AddStatusItem, SetDockBadge and SetProgress belong to the application with the windows.
func (guest *Guest) AddStatusItem(app.StatusItemConfig) (app.StatusItemControl, error) {
	return nil, app.ErrUnsupported
}
func (guest *Guest) SetDockBadge(string) {}
func (guest *Guest) SetProgress(float32) {}

// OpenWindow implements app.Host for the window Show is opening.
func (guest *Guest) OpenWindow(config app.Config, canvas *gfx.Canvas, closed func()) (app.WindowControl, error) {
	window := guest.opening
	if window == nil || window.driver != nil {
		return nil, errNoConn
	}
	config.Width, config.Height = max(1, int(window.config.Window.Width)), max(1, int(window.config.Window.Height))
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	if window.config.Scale > 0 {
		canvas.SetPixelScale(window.config.Scale)
	}
	canvas.SetTextEngine(app.PlatformTextEngine())
	driver, err := app.NewHostedDriver(config, canvas, func() {
		window.woken.Store(true)
		signal(guest.wakes)
	})
	if err != nil {
		return nil, err
	}
	window.driver, window.title, window.closed, window.closeRequest = driver, config.Title, closed, config.OnCloseRequest
	return window, nil
}

func signal(channel chan struct{}) {
	select {
	case channel <- struct{}{}:
	default:
	}
}

// run is the windows' event loop. It sleeps until something arrives: no timer runs while
// every window is at rest.
//
// A panel the application opens is answered in a loop of its own, given until, as a
// system's modal loop does: the window that asked waits, and the others go on.
func (guest *Guest) run(until <-chan Reply) Reply {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		guest.each((*Window).settle)
		var due <-chan time.Time
		if at, wants := guest.next(); wants {
			timer.Reset(max(0, at-guest.now()))
			due = timer.C
		}
		select {
		case reply := <-until:
			return reply
		case <-guest.quit:
			return Reply{Failure: "canceled"}
		case next := <-guest.inbox:
			guest.take(next)
			guest.drain()
		case <-guest.posts:
			guest.mu.Lock()
			posted := guest.posted
			guest.posted = nil
			guest.mu.Unlock()
			for _, fn := range posted {
				fn()
			}
		case <-guest.wakes:
			guest.tick()
		case <-due:
			guest.tick()
		}
	}
}

// drain takes what else has arrived, so a burst of input is painted once. A handler that
// waits for the host takes messages itself, so there may be none left.
func (guest *Guest) drain() {
	for range cap(guest.inbox) {
		select {
		case next := <-guest.inbox:
			guest.take(next)
		default:
			return
		}
	}
}

func (guest *Guest) now() time.Duration { return time.Since(guest.epoch) }

func (guest *Guest) next() (at time.Duration, wants bool) {
	for _, window := range guest.windows {
		if due, ok := window.due(); ok && (!wants || due < at) {
			at, wants = due, true
		}
	}
	return at, wants
}

func (guest *Guest) tick() {
	guest.each(func(window *Window) {
		if due, ok := window.due(); ok && due <= guest.now() {
			window.act(window.tick)
		}
	})
}

// each calls fn for every window. fn may open and close windows: from the last to the
// first, a window that goes shifts only windows that had their turn.
func (guest *Guest) each(fn func(*Window)) {
	for index := len(guest.windows) - 1; index >= 0; index-- {
		if index < len(guest.windows) {
			fn(guest.windows[index])
		}
	}
}

func (guest *Guest) take(next message) {
	window := next.window
	switch {
	case window.ended:
	case window.busy && next.kind == KindPing:
		window.ping = nil // this answer covers it
		window.pong(next.data)
	case window.busy:
		window.held = append(window.held, next)
	case window.driver == nil:
		if err := window.attach(next); err != nil {
			window.finish(err)
		}
	default:
		window.act(func() error { return window.handle(next) })
	}
}

// services takes the system requests of the application to the host.
func (guest *Guest) services() *app.HostedServices {
	return &app.HostedServices{
		ClipboardText: func() (string, error) {
			reply := guest.ask(Request{Operation: ReadText})
			return reply.Text, reply.Err()
		},
		SetClipboardText: func(text string) error {
			reply := guest.ask(Request{Operation: WriteText, Text: text})
			return reply.Err()
		},
		SetClipboardHTML: func(html, alt string) error {
			reply := guest.ask(Request{Operation: WriteHTML, HTML: html, Text: alt})
			return reply.Err()
		},
		ClipboardImage: func() ([]byte, error) {
			reply := guest.ask(Request{Operation: ReadImage})
			return reply.Image, reply.Err()
		},
		SetClipboardImage: func(png []byte) error {
			reply := guest.ask(Request{Operation: WriteImage, Image: png})
			return reply.Err()
		},
		ClipboardFiles: func() ([]string, error) {
			reply := guest.ask(Request{Operation: ReadFiles})
			return reply.Paths, reply.Err()
		},
		SetClipboardFiles: func(paths []string) error {
			reply := guest.ask(Request{Operation: WriteFiles, Paths: paths})
			return reply.Err()
		},
		OpenFiles: func(options app.OpenFileOptions) ([]string, error) {
			reply := guest.ask(Request{Operation: OpenFiles, Open: &options})
			return reply.Paths, reply.Err()
		},
		OpenDirectories: func(options app.OpenDirectoryOptions) ([]string, error) {
			reply := guest.ask(Request{Operation: OpenDirectories, Directories: &options})
			return reply.Paths, reply.Err()
		},
		SaveFile: func(options app.SaveFileOptions) (string, error) {
			reply := guest.ask(Request{Operation: SaveFile, Save: &options})
			if err := reply.Err(); err != nil || len(reply.Paths) == 0 {
				return "", err
			}
			return reply.Paths[0], nil
		},
	}
}

// ask waits for the host's answer. On the windows' thread the other windows go on
// meanwhile.
func (guest *Guest) ask(request Request) Reply {
	window := guest.asker.Load()
	if window == nil {
		return Reply{Failure: "unsupported"} // no window to ask through
	}
	answer := make(chan Reply, 1)
	guest.mu.Lock()
	guest.nextID++
	request.ID = guest.nextID
	guest.replies[request.ID] = waiting{window, answer}
	lost := window.lost
	guest.mu.Unlock()
	if lost {
		guest.cancel(window)
	} else if err := window.writeJSON(KindRequest, request); err != nil {
		guest.cancel(window)
	}
	if app.ThreadID() == guest.thread {
		reply := guest.run(answer)
		// The handler that asked goes on, and may ask again.
		guest.asker.Store(window)
		return reply
	}
	select {
	case reply := <-answer:
		return reply
	case <-guest.done:
		return Reply{Failure: "canceled"}
	}
}

// answer gives a reply to the call that waits for it.
func (guest *Guest) answer(data []byte) {
	var reply Reply
	if json.Unmarshal(data, &reply) != nil {
		return
	}
	guest.mu.Lock()
	asked, known := guest.replies[reply.ID]
	delete(guest.replies, reply.ID)
	guest.mu.Unlock()
	if known {
		asked.answer <- reply
	}
}

// cancel ends the calls that wait for the host of window.
func (guest *Guest) cancel(window *Window) {
	guest.mu.Lock()
	defer guest.mu.Unlock()
	window.lost = true
	for id, asked := range guest.replies {
		if asked.window == window {
			asked.answer <- Reply{Failure: "canceled"}
			delete(guest.replies, id)
		}
	}
}
