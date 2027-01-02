package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform/windowframe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/dbus"
	"github.com/vivaui/viva/internal/dbusmenu"
	"github.com/vivaui/viva/internal/platform"
)

const (
	xcbNotifyGrab     = 1
	xcbNotifyUngrab   = 2
	xcbNotifyInferior = 2
	// FocusIn details that say this window itself gained the keyboard.
	xcbNotifyAncestor  = 0
	xcbNotifyNonlinear = 3

	xcbAtomWMNormalHints = 40
	xcbAtomWMSizeHints   = 41
	xcbAtomCardinal      = 6

	sizeHintUSPosition = 1 << 0
	sizeHintPPosition  = 1 << 2
	sizeHintPMinSize   = 1 << 4
	sizeHintPMaxSize   = 1 << 5

	itemPath          = "/StatusNotifierItem"
	itemInterface     = "org.kde.StatusNotifierItem"
	propsInterface    = "org.freedesktop.DBus.Properties"
	watcherPath       = "/StatusNotifierWatcher"
	busName           = "org.freedesktop.DBus"
	requestDoNotQueue = 4
)

// The watcher answers under the KDE name; the freedesktop name is its
// standardized alias that some hosts own instead.
var watcherNames = [...]string{"org.kde.StatusNotifierWatcher", "org.freedesktop.StatusNotifierWatcher"}

// statusIconSizes are the sizes offered to the host, which draws the nearest.
var statusIconSizes = [...]int{22, 44}

var panelDismissedAt atomic.Int64
var processStart = time.Now()

func monotonicNow() int64 { return int64(time.Since(processStart)) }

const panelDismissWindow = 350 * time.Millisecond

// panelOrigin is where a panel's window is created: beside its anchor, or in the
// middle of the screen without one.
func (win *window) panelOrigin(config platform.Config) (x, y int16) {
	if config.WindowMode == platform.WindowPreview {
		scale := win.displayScale()
		return clampInt16(int(config.Origin.X * scale)), clampInt16(int(config.Origin.Y * scale))
	}
	monitors := win.placementMonitors()
	if config.WindowMode != platform.WindowPanel && config.WindowMode != platform.WindowNotification {
		if config.HasOrigin {
			// The origin is in logical screen coordinates, like Frame's result.
			scale := win.displayScale()
			// The origin is the content's; the window starts a margin before it.
			originX, originY := int(config.Origin.X*scale)-int(win.margin), int(config.Origin.Y*scale)-int(win.margin)
			// A position remembered on a monitor that is no longer there would
			// open the window out of reach.
			originX, originY, _ = visiblePosition(monitors, originX, originY, int(win.width), int(win.height))
			return clampInt16(originX), clampInt16(originY)
		}
		return 0, 0
	}
	// A panel is placed in device pixels, as the host reports the anchor, on the
	// monitor the anchor is on (the pointer's, without one) and within the part
	// of it the desktop's panels leave free.
	width, height := float32(win.width), float32(win.height)
	area := platform.ScreenRect{Width: float32(win.screen.WidthPixels), Height: float32(win.screen.HeightPixels)}
	focusX, focusY := int(area.Width)/2, int(area.Height)/2
	if config.WindowMode == platform.WindowPanel && config.HasAnchor {
		focusX, focusY = int(config.Anchor.X+config.Anchor.Width/2), int(config.Anchor.Y+config.Anchor.Height/2)
	} else if pointerX, pointerY, ok := win.pointerPosition(); ok {
		focusX, focusY = pointerX, pointerY
	}
	monitor, ok := monitorAt(monitors, focusX, focusY)
	if config.WindowMode == platform.WindowNotification && config.HasOrigin {
		scale := win.displayScale()
		monitor, ok = notificationMonitorAt(monitors, int(config.Origin.X*scale), int(config.Origin.Y*scale))
	}
	if ok && monitor.Width > 0 && monitor.Height > 0 {
		work, haveWork := win.workArea()
		usable := usableArea(monitorRect(monitor), work, haveWork)
		area = platform.ScreenRect{X: float32(usable.x), Y: float32(usable.y), Width: float32(usable.width), Height: float32(usable.height)}
	}
	var fx, fy float32
	if config.WindowMode == platform.WindowNotification {
		fx, fy = platform.PlaceNotification(width, height, 12*win.displayScale(), area)
		if config.HasOrigin {
			scale := win.displayScale()
			fx, fy = platform.RestoreNotification(config.Origin.X*scale, config.Origin.Y*scale, width, height, area)
		}
	} else if config.HasAnchor {
		fx, fy = platform.PlacePanel(config.Anchor, width, height, area)
	} else {
		fx, fy = area.X+(area.Width-width)/2, area.Y+(area.Height-height)/2
	}
	return clampInt16(int(fx)), clampInt16(int(fy))
}

// clampInt16 is a root coordinate as the 16 bits X gives a window position;
// a monitor left of or above the primary one has negative ones.
func clampInt16(value int) int16 {
	return int16(min(max(value, math.MinInt16), math.MaxInt16))
}

// markPanel tells the window manager what a panel is: a small floating dialog
// that stays above others, has no taskbar entry, appears where it asked and keeps
// its size. It is a dialog rather than a utility or popup window because window
// managers do not give those the focus on mapping, and a panel that cannot take
// the focus cannot notice losing it.
func (win *window) markPanel(config platform.Config, x, y int16) error {
	api, connection := win.api, win.connection
	setAtoms := func(property string, values ...string) error {
		name, err := api.atom(connection, property)
		if err != nil {
			return err
		}
		atoms := make([]uint32, len(values))
		for index, value := range values {
			if atoms[index], err = api.atom(connection, value); err != nil {
				return err
			}
		}
		api.changeProperty(connection, xcbPropertyReplace, win.id, name, xcbAtomAtom, 32, uint32(len(atoms)), unsafe.Pointer(&atoms[0]))
		return nil
	}
	windowType := "_NET_WM_WINDOW_TYPE_DIALOG"
	if config.WindowMode == platform.WindowNotification {
		windowType = "_NET_WM_WINDOW_TYPE_NOTIFICATION"
		atom, err := api.atom(connection, "_NET_WM_USER_TIME")
		if err != nil {
			return err
		}
		input, err := api.atom(connection, "WM_HINTS")
		if err != nil {
			return err
		}
		hints := [9]uint32{1, 0} // ICCCM input hint: clicks act without moving keyboard focus.
		api.changeProperty(connection, xcbPropertyReplace, win.id, input, input, 32, uint32(len(hints)), unsafe.Pointer(&hints[0]))
		var timestamp uint32 // EWMH: mapping this window should not acquire focus.
		api.changeProperty(connection, xcbPropertyReplace, win.id, atom, xcbAtomCardinal, 32, 1, unsafe.Pointer(&timestamp))
	}
	if err := setAtoms("_NET_WM_WINDOW_TYPE", windowType); err != nil {
		return err
	}
	if err := setAtoms("_NET_WM_STATE", "_NET_WM_STATE_ABOVE", "_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_SKIP_PAGER"); err != nil {
		return err
	}
	// WM_SIZE_HINTS: a user-specified position, and a fixed size.
	var hints [18]uint32
	hints[0] = sizeHintUSPosition | sizeHintPPosition | sizeHintPMinSize | sizeHintPMaxSize
	hints[1], hints[2] = uint32(int32(x)), uint32(int32(y))
	hints[3], hints[4] = win.width, win.height
	hints[5], hints[6], hints[7], hints[8] = win.width, win.height, win.width, win.height
	api.changeProperty(connection, xcbPropertyReplace, win.id, xcbAtomWMNormalHints, xcbAtomWMSizeHints, 32, uint32(len(hints)), unsafe.Pointer(&hints[0]))
	return nil
}

// command runs one request another goroutine posted to this window's loop.
func (state *linuxWindowState) command(command uint32, data []byte) error {
	win := state.win
	switch command {
	case commandMinimize:
		win.minimize()
	case commandBeginMoveResize:
		if len(data) < 8 || win.minimized || win.fullscreen.Load() {
			return nil
		}
		win.beginMoveResize(binary.LittleEndian.Uint32(data[4:8]))
	case commandSetTitle:
		win.applyPendingTitle()
	case commandSetIcon:
		win.applyPendingIcon()
	case commandSetSize:
		if len(data) < 12 || win.frame.maximized || win.minimized || win.fullscreen.Load() {
			return nil
		}
		width := int(binary.LittleEndian.Uint32(data[4:8]))
		height := int(binary.LittleEndian.Uint32(data[8:12]))
		margin := uint32(0)
		if win.margin > 0 {
			margin = windowframe.Margin(win.displayScale())
		}
		if width < 1 || height < 1 {
			return nil
		}
		size := [2]uint32{
			min(deviceLength(width, win.displayScale())+2*margin, 65535),
			min(deviceLength(height, win.displayScale())+2*margin, 65535),
		}
		var area platform.ScreenRect
		if win.screen != nil {
			area = platform.ScreenRect{Width: float32(win.screen.WidthPixels), Height: float32(win.screen.HeightPixels)}
		}
		if state.config.WindowMode == platform.WindowNotification && !state.config.HasAnchor && area.Width > 0 && area.Height > 0 {
			originX, originY := win.rootOrigin()
			monitors := win.placementMonitors()
			if monitor, ok := monitorAt(monitors, int(originX)+int(win.width)/2, int(originY)+int(win.height)/2); ok && monitor.Width > 0 && monitor.Height > 0 {
				work, haveWork := win.workArea()
				usable := usableArea(monitorRect(monitor), work, haveWork)
				area = platform.ScreenRect{X: float32(usable.x), Y: float32(usable.y), Width: float32(usable.width), Height: float32(usable.height)}
			}
			cur := platform.ScreenRect{X: float32(originX), Y: float32(originY), Width: float32(win.width), Height: float32(win.height)}
			next := platform.ResizeNotificationFrame(cur, area, float32(size[0]), float32(size[1]))
			nx, ny := clampInt16(int(math.Round(float64(next.X)))), clampInt16(int(math.Round(float64(next.Y))))
			nw, nh := uint32(max(1, int(math.Round(float64(next.Width))))), uint32(max(1, int(math.Round(float64(next.Height)))))
			var hints [18]uint32
			hints[0] = sizeHintUSPosition | sizeHintPPosition | sizeHintPMinSize | sizeHintPMaxSize
			hints[1], hints[2] = uint32(int32(nx)), uint32(int32(ny))
			hints[3], hints[4] = nw, nh
			hints[5], hints[6], hints[7], hints[8] = nw, nh, nw, nh
			win.api.changeProperty(win.connection, xcbPropertyReplace, win.id, xcbAtomWMNormalHints, xcbAtomWMSizeHints, 32, uint32(len(hints)), unsafe.Pointer(&hints[0]))
			values := [4]uint32{uint32(int32(nx)), uint32(int32(ny)), nw, nh}
			win.api.configureWindow(win.connection, win.id,
				xcbConfigWindowX|xcbConfigWindowY|xcbConfigWindowWidth|xcbConfigWindowHeight, &values[0])
			win.api.flush(win.connection)
			break
		}
		win.api.configureWindow(win.connection, win.id,
			xcbConfigWindowWidth|xcbConfigWindowHeight, &size[0])
		win.api.flush(win.connection)
	case commandSetPosition:
		if len(data) < 12 || win.frame.maximized || win.minimized || win.fullscreen.Load() {
			return nil
		}
		x := int(int32(binary.LittleEndian.Uint32(data[4:8])))
		y := int(int32(binary.LittleEndian.Uint32(data[8:12])))
		scale := win.positionScale(x, y)
		margin := 0
		if win.margin > 0 {
			margin = int(windowframe.Margin(scale))
		}
		px, py := positionCoordinates(x, y, scale, margin, state.positionFrameExtents())
		position := [2]uint32{uint32(int32(px)), uint32(int32(py))}
		win.api.configureWindow(win.connection, win.id,
			xcbConfigWindowX|xcbConfigWindowY, &position[0])
		win.api.flush(win.connection)
	case commandEnterFullscreen:
		win.enterFullscreen(false)
	case commandFullscreenAllMonitors:
		win.enterFullscreen(true)
	case commandExitFullscreen:
		win.exitFullscreen()
		if win.topmostConfigured.Load() && win.topmost.Load() {
			win.sendToRoot(win.frame.stateAtom, [5]uint32{1, win.frame.above, 0, sourceApp})
		}
	case commandWake:
	case commandHide:
		if !state.hidden {
			win.frame.restoreMaximized = win.frame.maximized
		}
		state.hidden = true
		state.exposed = false
		win.api.unmapWindow(win.connection, win.id)
		win.api.flush(win.connection)
		// Hide may arrive before the window manager has mapped a new window: the
		// unmap is then a no-op and no UnmapNotify follows. Report the window as
		// hidden now, so no wake paints what the user just hid.
		if state.config.OnVisibility != nil && state.visible {
			state.visible = false
			state.config.OnVisibility(false)
		}
	case commandShow:
		restoreMaximized := win.frame.restoreMaximized
		win.frame.restoreMaximized = false
		if state.config.WindowMode == platform.WindowNotification {
			if state.hidden {
				x, y := win.panelOrigin(state.config)
				if err := win.markPanel(state.config, x, y); err != nil {
					return err
				}
			}
		} else {
			win.setUserTime(state.application.lastUserTime)
		}
		state.hidden = false
		win.api.mapWindow(win.connection, win.id)
		if state.config.WindowMode == platform.WindowNotification {
			win.sendToRoot(win.frame.stateAtom, [5]uint32{1, win.frame.above, 0, sourceApp})
		} else {
			if restoreMaximized && state.config.WindowMode != platform.WindowPanel && state.config.WindowMode != platform.WindowPreview && win.frame.maximizedVertical != 0 && win.frame.maximizedHorizontal != 0 {
				win.frame.maximizePending = true
				win.frame.maximizeTarget = true
				win.sendToRoot(win.frame.stateAtom, [5]uint32{netWMStateAdd, win.frame.maximizedVertical, win.frame.maximizedHorizontal, sourceApp})
			}
			if win.topmostConfigured.Load() {
				action := uint32(0)
				if win.topmost.Load() {
					action = 1
				}
				win.sendToRoot(win.frame.stateAtom, [5]uint32{action, win.frame.above, 0, sourceApp})
			}
		}
		if state.config.WindowMode != platform.WindowPanel && state.config.WindowMode != platform.WindowNotification {
			if err := state.requestActivation(); err != nil {
				return err
			}
		}
		win.api.flush(win.connection)
	case commandQuit:
		state.application.quit = true
	case commandStatus:
		state.application.drainStatusRemovals()
	case commandDesktop:
		state.application.syncDesktopWatch()
	case commandPost:
		state.application.drainPosts()
	}
	return nil
}

func (win *window) setUserTime(timestamp uint32) {
	if timestamp != 0 && win.userTimeAtom != 0 {
		win.api.changeProperty(win.connection, xcbPropertyReplace, win.id, win.userTimeAtom, xcbAtomCardinal, 32, 1, unsafe.Pointer(&timestamp))
	}
}

// Send the user action along with the request. A focus-stealing policy may
// reject a transfer between two application windows without this information.
func (state *linuxWindowState) requestActivation() error {
	win := state.win
	active, err := win.api.atom(win.connection, "_NET_ACTIVE_WINDOW")
	if err != nil {
		return err
	}
	const xcbAtomWindow = 33
	var requestor uint32
	if data, ok := win.tracker.property(win.screen.Root, active, xcbAtomWindow); ok && len(data) == 4 {
		id := binary.LittleEndian.Uint32(data)
		for _, other := range state.application.windows {
			if other.win.id == id {
				requestor = id
				break
			}
		}
	}
	win.sendToRoot(active, [5]uint32{sourceApp, state.application.lastUserTime, requestor})
	return nil
}

// Frame is the content area in screen coordinates. It asks the X server, so any
// goroutine may call it; the connection is guarded by the window lock.
func (window *nativeWindow) Frame() (gfx.Rect, bool) {
	if window == nil || window.closed.Load() || window.state == nil || window.state.win == nil {
		return gfx.Rect{}, false
	}
	win := window.state.win
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 {
		return gfx.Rect{}, false
	}
	x, y := win.contentOrigin()
	scale := win.displayScale()
	return gfx.Rect{X: float32(x) / scale, Y: float32(y) / scale, Width: float32(windowframe.ContentSize(win.width, win.margin)) / scale, Height: float32(windowframe.ContentSize(win.height, win.margin)) / scale}, true
}

// Hide and Show post to the window's loop, so they may be called anywhere.
func (window *nativeWindow) Hide() {
	if window != nil && !window.closed.Load() {
		window.state.win.postClientMessage(window.state.win.commandAtom, commandHide)
	}
}

func (window *nativeWindow) Show() {
	if window != nil && !window.closed.Load() {
		window.state.win.postClientMessage(window.state.win.commandAtom, commandShow)
	}
}

// Quit closes every window and ends the loop. It posts to the windows' loops, so
// it may be called anywhere.
func (application *linuxApplication) Quit() { application.post(commandQuit) }

// post sends a command to every window that is still open and lets whichever
// handles it first act. Posting to just one would lose the request when that
// window closes before it reads it, as the tray's panel does when it quits.
func (application *linuxApplication) post(command uint32) { application.deliver(command) }

// deliver is post for a caller that cannot afford to lose the request: it
// reports whether a window existed to carry it.
func (application *linuxApplication) deliver(command uint32) bool {
	application.liveMu.Lock()
	windows := append([]*window(nil), application.live...)
	application.liveMu.Unlock()
	for _, win := range windows {
		win.postClientMessage(win.commandAtom, command)
	}
	return len(windows) > 0
}

// statusConnection is the session bus connection the status icons own. It is an
// interface so a test can script the bus and the host, as the desktop watch's
// connection lets its tests do.
type statusConnection interface {
	Call(destination, path, iface, member, signature string, body []byte) (*dbus.Message, error)
	Send(destination, path, iface, member, signature string, body []byte) (uint32, error)
	Receive() ([]*dbus.Message, error)
	Reply(call *dbus.Message, signature string, body []byte) error
	ReplyError(call *dbus.Message, name, text string) error
	Emit(path, iface, member, signature string, body []byte) error
	FD() int
	Close()
}

var dialStatus = func() (statusConnection, error) { return dbus.DialSession() }

// statusNotifier is the application's connection to the session bus and the
// icons it has registered with the desktop's StatusNotifier host.
type statusNotifier struct {
	conn  statusConnection
	items map[string]*linuxStatusItem // by the bus name each is registered under
	post  func(command uint32)        // wakes the event loop from another goroutine
	// pending is the registration call in flight to each watcher, by the serial
	// the call was sent with. The host may answer it long after it was sent,
	// while the icon already serves the properties the host asks for.
	pending map[uint32]pendingRegistration

	mu       sync.Mutex
	removals []string
	nextID   uint32
}

// pendingRegistration is one item's call to one watcher, still unanswered.
type pendingRegistration struct {
	item    *linuxStatusItem
	watcher int // index in watcherNames the call was sent to
}

type linuxStatusItem struct {
	notifier *statusNotifier
	name     string
	id       string
	tooltip  string
	icon     platform.StatusIcon
	iconFile string
	onClick  func(platform.StatusClick)
	menu     *dbusmenu.Object // nil for an icon without a menu
	removed  atomic.Bool
}

// nextItemID returns a stable, PID-free StatusNotifierItem Id for this process.
// The StatusNotifierItem specification expects Id to stay consistent across
// restarts so shells remember tray placement, while the D-Bus service name
// carries the PID to stay unique on the session bus.
func (notifier *statusNotifier) nextItemID() string {
	base := notificationAppName()
	for slot := 1; ; slot++ {
		candidate := base
		if slot > 1 {
			candidate = fmt.Sprintf("%s-%d", base, slot)
		}
		taken := false
		for _, item := range notifier.items {
			if item.id == candidate {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
	}
}

// AddStatusItem registers an icon with the desktop's StatusNotifier host.
func (services *desktopServices) AddStatusItem(config platform.StatusItemConfig) (platform.StatusItem, error) {
	if !config.Icon.Valid() {
		return nil, errors.New("linux: status icon pixels do not match its size")
	}
	if services.status == nil {
		conn, err := dialStatus()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", platform.ErrStatusAreaUnavailable, err)
		}
		// A host that starts again forgets its items; its name appearing is the cue
		// to register them anew.
		var match dbus.Encoder
		match.String("type='signal',sender='" + busName + "',interface='" + busName + "',member='NameOwnerChanged'")
		if _, err := conn.Call(busName, "/org/freedesktop/DBus", busName, "AddMatch", "s", match.Bytes()); err != nil {
			conn.Close()
			return nil, err
		}
		services.status = &statusNotifier{
			conn: conn, items: make(map[string]*linuxStatusItem), pending: make(map[uint32]pendingRegistration), post: services.host.post,
		}
		services.host.rebuildPoll()
	}
	notifier := services.status
	if !notifier.hostPresent() {
		// No desktop is drawing status icons. Saying so keeps a window from
		// disappearing into a status area that is not there.
		services.dropStatusIfEmpty()
		return nil, fmt.Errorf("%w: no StatusNotifier host", platform.ErrStatusAreaUnavailable)
	}
	// Remove may have run earlier in this callback. Release old bus names
	// before reusing their stable IDs, keeping this connection for the new item.
	notifier.releaseRemovedItems()
	notifier.nextID++
	item := &linuxStatusItem{
		notifier: notifier, tooltip: config.Tooltip, icon: config.Icon, onClick: config.OnClick,
		name: fmt.Sprintf("org.kde.StatusNotifierItem-%d-%d", os.Getpid(), notifier.nextID),
		id:   notifier.nextItemID(),
	}
	if config.Menu != nil {
		item.menu = dbusmenu.New(config.Menu)
	}
	var request dbus.Encoder
	request.String(item.name)
	request.Uint32(requestDoNotQueue)
	reply, err := notifier.conn.Call(busName, "/org/freedesktop/DBus", busName, "RequestName", "su", request.Bytes())
	if err != nil {
		services.dropStatusIfEmpty()
		return nil, err
	}
	if reply.Args().Uint32() != 1 {
		services.dropStatusIfEmpty()
		return nil, fmt.Errorf("linux: the bus name %s is taken", item.name)
	}
	if err := item.storeIcon(config.Icon); err != nil {
		notifier.release(item)
		services.dropStatusIfEmpty()
		return nil, err
	}
	notifier.items[item.name] = item
	if err := notifier.register(item); err != nil {
		notifier.release(item)
		item.clearIconFile()
		delete(notifier.items, item.name)
		services.dropStatusIfEmpty()
		return nil, fmt.Errorf("%w: %v", platform.ErrStatusAreaUnavailable, err)
	}
	return item, nil
}

// dropStatusIfEmpty closes a bus connection that has no item to serve.
func (services *desktopServices) dropStatusIfEmpty() {
	if status := services.status; status != nil && len(status.items) == 0 {
		services.closeStatus()
	}
}

// hostPresent asks the bus whether a desktop is drawing status icons. The
// question goes to the bus daemon, which answers at once even while the host
// itself is still starting and slow to answer the calls made to it.
func (notifier *statusNotifier) hostPresent() bool {
	for _, watcher := range watcherNames {
		var arguments dbus.Encoder
		arguments.String(watcher)
		reply, err := notifier.conn.Call(busName, "/org/freedesktop/DBus", busName, "NameHasOwner", "s", arguments.Bytes())
		if err != nil {
			continue
		}
		if reply.Args().Bool() {
			return true
		}
	}
	return false
}

// register tells a watcher about an item without waiting for its answer. A host
// that is still starting can take seconds to answer, and the icon has to read
// the properties the host asks for meanwhile; serveStatus reads the answer and
// tries the other watcher name when one refuses.
func (notifier *statusNotifier) register(item *linuxStatusItem) error {
	if notifier.sendRegistration(item, 0) {
		return nil
	}
	return errors.New("linux: no StatusNotifier watcher took the registration")
}

// sendRegistration sends the registration call to the first watcher name from
// watcher on that is not already waiting for an answer, and reports whether a
// call was sent or is already in flight.
func (notifier *statusNotifier) sendRegistration(item *linuxStatusItem, watcher int) bool {
	for ; watcher < len(watcherNames); watcher++ {
		if notifier.awaitingAnswer(item, watcher) {
			return true
		}
		var arguments dbus.Encoder
		arguments.String(item.name)
		name := watcherNames[watcher]
		serial, err := notifier.conn.Send(name, watcherPath, name, "RegisterStatusNotifierItem", "s", arguments.Bytes())
		if err != nil {
			continue
		}
		notifier.pending[serial] = pendingRegistration{item: item, watcher: watcher}
		return true
	}
	return false
}

// awaitingAnswer reports whether this item's call to this watcher name is
// still unanswered.
func (notifier *statusNotifier) awaitingAnswer(item *linuxStatusItem, watcher int) bool {
	for _, pending := range notifier.pending {
		if pending.item == item && pending.watcher == watcher {
			return true
		}
	}
	return false
}

// settleRegistration reads the answer to a registration that was in flight. A
// refusal is tried on the next watcher name; an acceptance, and an item that
// was removed meanwhile, need nothing more.
func (notifier *statusNotifier) settleRegistration(message *dbus.Message) {
	pending, ok := notifier.pending[message.ReplySerial]
	if !ok {
		return
	}
	delete(notifier.pending, message.ReplySerial)
	if message.Type == dbus.TypeError && !pending.item.removed.Load() {
		notifier.sendRegistration(pending.item, pending.watcher+1)
	}
}

// forgetPending drops the registrations waiting on one watcher name: when its
// owner changes, the call that was in flight went to the owner that is gone.
func (notifier *statusNotifier) forgetPending(watcher string) {
	for serial, pending := range notifier.pending {
		if watcherNames[pending.watcher] == watcher {
			delete(notifier.pending, serial)
		}
	}
}

// forgetItem drops the registrations of an item that is gone. Its calls may
// never be answered, and no answer can matter after its bus name is released.
func (notifier *statusNotifier) forgetItem(item *linuxStatusItem) {
	for serial, pending := range notifier.pending {
		if pending.item == item {
			delete(notifier.pending, serial)
		}
	}
}

func (notifier *statusNotifier) release(item *linuxStatusItem) {
	var name dbus.Encoder
	name.String(item.name)
	notifier.conn.Call(busName, "/org/freedesktop/DBus", busName, "ReleaseName", "s", name.Bytes())
}

// closeStatus drops the bus connection, and with it every icon.
func (services *desktopServices) closeStatus() {
	if services.status != nil {
		for _, item := range services.status.items {
			item.removed.Store(true)
			item.clearIconFile()
		}
		services.status.conn.Close()
		services.status = nil
		services.host.rebuildPoll()
	}
}

// serveStatus handles what the bus has sent: calls to an icon, and the watcher
// coming back.
func (services *desktopServices) serveStatus() {
	notifier := services.status
	messages, err := notifier.conn.Receive()
	if err != nil {
		// The session bus went away; the application goes on without its icons.
		services.closeStatus()
		return
	}
	for _, message := range messages {
		switch message.Type {
		case dbus.TypeCall:
			notifier.handle(message)
		case dbus.TypeReturn, dbus.TypeError:
			notifier.settleRegistration(message)
		case dbus.TypeSignal:
			if message.Member == "NameOwnerChanged" && message.Signature == "sss" {
				args := message.Args()
				name, _, owner := args.String(), args.String(), args.String()
				for _, watcher := range watcherNames {
					if name != watcher {
						continue
					}
					notifier.forgetPending(watcher)
					if owner == "" {
						continue
					}
					for _, item := range notifier.items {
						if !item.removed.Load() {
							notifier.register(item)
						}
					}
				}
			}
		}
	}
}

// drainStatusRemovals releases the names of items removed from other goroutines.
func (services *desktopServices) drainStatusRemovals() {
	notifier := services.status
	if notifier == nil {
		return
	}
	notifier.releaseRemovedItems()
	services.dropStatusIfEmpty()
}

func (notifier *statusNotifier) releaseRemovedItems() {
	notifier.mu.Lock()
	names := notifier.removals
	notifier.removals = nil
	notifier.mu.Unlock()
	for _, name := range names {
		if item := notifier.items[name]; item != nil {
			notifier.release(item)
			item.clearIconFile()
			notifier.forgetItem(item)
			delete(notifier.items, name)
		}
	}
}

// handle answers one call made to an icon.
func (notifier *statusNotifier) handle(call *dbus.Message) {
	conn := notifier.conn
	item := notifier.items[call.Destination]
	if item == nil && len(notifier.items) == 1 {
		// A call addressed to the connection's own name, not the one registered.
		for _, only := range notifier.items {
			item = only
		}
	}
	if item != nil && item.menu != nil && call.Path == dbusmenu.Path && call.Interface != "org.freedesktop.DBus.Peer" {
		item.handleMenu(call)
		return
	}
	if item == nil || call.Path != itemPath && call.Interface != "org.freedesktop.DBus.Peer" {
		conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownObject", "no such object")
		return
	}
	switch call.Interface {
	case "org.freedesktop.DBus.Peer":
		switch call.Member {
		case "Ping":
			conn.Reply(call, "", nil)
		case "GetMachineId":
			var id dbus.Encoder
			id.String("00000000000000000000000000000000")
			conn.Reply(call, "s", id.Bytes())
		default:
			conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownMethod", call.Member)
		}
	case "org.freedesktop.DBus.Introspectable":
		var xml dbus.Encoder
		xml.String(introspection)
		conn.Reply(call, "s", xml.Bytes())
	case propsInterface:
		item.handleProperties(call)
	case itemInterface:
		item.handleMethod(call)
	default:
		conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownInterface", call.Interface)
	}
}

// handleMenu answers a call made to the icon's menu, which runs the application's
// handlers for it here, on the event-loop thread.
func (item *linuxStatusItem) handleMenu(call *dbus.Message) {
	conn := item.notifier.conn
	if call.Interface == "org.freedesktop.DBus.Introspectable" {
		var xml dbus.Encoder
		xml.String(menuIntrospection)
		conn.Reply(call, "s", xml.Bytes())
		return
	}
	result := item.menu.Call(call)
	if result.ErrName != "" {
		conn.ReplyError(call, result.ErrName, result.ErrText)
		return
	}
	conn.Reply(call, result.Signature, result.Body)
	item.publishMenu(result)
}

func (item *linuxStatusItem) SetHover(handler func(platform.StatusHover)) bool {
	return handler == nil && !item.removed.Load()
}

func (item *linuxStatusItem) RefreshMenu() {
	if !item.removed.Load() && item.menu != nil {
		item.publishMenu(item.menu.Refresh())
	}
}

func (item *linuxStatusItem) publishMenu(result dbusmenu.Result) {
	conn := item.notifier.conn
	if result.LayoutUpdated != 0 {
		// A host that kept the ids of the last layout is told, the way the
		// interface says, that the menu it is showing was rebuilt and that its
		// ids no longer apply. The reply comes first, so a host that reads the
		// layout in answer to this signal sees the build this call made.
		var signal dbus.Encoder
		signal.Uint32(result.LayoutUpdated)
		signal.Int32(0)
		conn.Emit(dbusmenu.Path, dbusmenu.Interface, "LayoutUpdated", "ui", signal.Bytes())
	}
	if len(result.ItemsUpdated) != 0 {
		// The entries kept the ids the host holds; only what it draws changed.
		// The host applies the properties where they are, and does not have to
		// read the layout again to keep choosing entries by their ids.
		conn.Emit(dbusmenu.Path, dbusmenu.Interface, "ItemsPropertiesUpdated", dbusmenu.ItemsUpdatedSignature, result.ItemsUpdated)
	}
}

func (item *linuxStatusItem) handleMethod(call *dbus.Message) {
	conn := item.notifier.conn
	var button gfx.PointerButton
	switch call.Member {
	case "Activate":
		button = gfx.PointerButtonPrimary
	case "ContextMenu", "SecondaryActivate":
		button = gfx.PointerButtonSecondary
	case "Scroll":
		conn.Reply(call, "", nil)
		return
	default:
		conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownMethod", call.Member)
		return
	}
	args := call.Args()
	x, y := args.Int32(), args.Int32()
	if args.Err() != nil || call.Signature != "ii" {
		conn.ReplyError(call, "org.freedesktop.DBus.Error.InvalidArgs", "expected (ii)")
		return
	}
	conn.Reply(call, "", nil)
	if item.removed.Load() || item.onClick == nil {
		return
	}
	dismissed := time.Duration(monotonicNow()-panelDismissedAt.Load()) < panelDismissWindow
	// Use the host's point unchanged. Activate does not identify a coordinate
	// scale or input device: proximity to the pointer cannot distinguish a
	// keyboard activation from a host using logical pixels.
	anchor := platform.ScreenRect{X: float32(x), Y: float32(y)}
	item.onClick(platform.StatusClick{
		Button:         button,
		Anchor:         anchor,
		PanelDismissed: dismissed,
	})
}

func (item *linuxStatusItem) handleProperties(call *dbus.Message) {
	conn := item.notifier.conn
	args := call.Args()
	switch call.Member {
	case "Get":
		iface, name := args.String(), args.String()
		var out dbus.Encoder
		if args.Err() != nil || iface != itemInterface || !item.writeProperty(&out, name) {
			conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownProperty", name)
			return
		}
		conn.Reply(call, "v", out.Bytes())
	case "GetAll":
		iface := args.String()
		var out dbus.Encoder
		mark := out.BeginArray(8)
		if iface == itemInterface {
			for _, name := range propertyNames {
				out.Align(8)
				out.String(name)
				item.writeProperty(&out, name)
			}
		}
		out.EndArray(mark)
		conn.Reply(call, "a{sv}", out.Bytes())
	case "Set":
		conn.ReplyError(call, "org.freedesktop.DBus.Error.PropertyReadOnly", "read-only")
	default:
		conn.ReplyError(call, "org.freedesktop.DBus.Error.UnknownMethod", call.Member)
	}
}

var propertyNames = [...]string{
	"Category", "Id", "Title", "Status", "WindowId", "IconName", "IconPixmap",
	"OverlayIconName", "OverlayIconPixmap", "AttentionIconName", "AttentionIconPixmap",
	"AttentionMovieName", "ToolTip", "ItemIsMenu", "Menu",
}

// writeProperty writes the property as a variant, and reports whether the item
// has such a property.
func (item *linuxStatusItem) writeProperty(e *dbus.Encoder, name string) bool {
	switch name {
	case "Category":
		e.Variant("s")
		e.String("ApplicationStatus")
	case "Id":
		e.Variant("s")
		e.String(item.id)
	case "Title":
		e.Variant("s")
		e.String(item.tooltip)
	case "Status":
		e.Variant("s")
		e.String("Active")
	case "WindowId":
		e.Variant("u")
		e.Uint32(0)
	case "IconName":
		e.Variant("s")
		e.String(item.iconFile)
	case "OverlayIconName", "AttentionIconName", "AttentionMovieName":
		e.Variant("s")
		e.String("")
	case "IconPixmap":
		e.Variant("a(iiay)")
		item.writePixmaps(e)
	case "OverlayIconPixmap", "AttentionIconPixmap":
		e.Variant("a(iiay)")
		e.EndArray(e.BeginArray(8))
	case "ToolTip":
		e.Variant("(sa(iiay)ss)")
		e.Align(8)
		e.String("")
		e.EndArray(e.BeginArray(8))
		e.String(item.tooltip)
		e.String("")
	case "ItemIsMenu":
		// True asks a host to show the menu for a primary press too, and to
		// send no Activate. An icon that has a click handler of its own wants
		// that press, and the menu stays on the secondary one.
		e.Variant("b")
		e.Bool(item.menu != nil && item.onClick == nil)
	case "Menu":
		e.Variant("o")
		if item.menu != nil {
			e.String(dbusmenu.Path)
		} else {
			e.String("/NO_DBUSMENU")
		}
	default:
		return false
	}
	return true
}

// writePixmaps writes the icon at each size as (width, height, ARGB32 bytes).
func (item *linuxStatusItem) writePixmaps(e *dbus.Encoder) {
	mark := e.BeginArray(8)
	for _, size := range statusIconSizes {
		scaled := item.icon.Scaled(size)
		e.Align(8)
		e.Int32(int32(size))
		e.Int32(int32(size))
		data := e.BeginArray(1)
		for index := 0; index < len(scaled.RGBA); index += 4 {
			e.Byte(scaled.RGBA[index+3])
			e.Byte(scaled.RGBA[index])
			e.Byte(scaled.RGBA[index+1])
			e.Byte(scaled.RGBA[index+2])
		}
		e.EndArray(data)
	}
	e.EndArray(mark)
}

// menuIntrospection is what the icon's menu object answers to Introspect.
const menuIntrospection = `<!DOCTYPE node PUBLIC "-//freedesktop//DTD D-BUS Object Introspection 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd">
<node>
 <interface name="org.freedesktop.DBus.Introspectable"><method name="Introspect"><arg type="s" direction="out"/></method></interface>
 <interface name="org.freedesktop.DBus.Properties">
  <method name="Get"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="out"/></method>
  <method name="GetAll"><arg type="s" direction="in"/><arg type="a{sv}" direction="out"/></method>
  <method name="Set"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="in"/></method>
 </interface>
` + dbusmenu.Introspection + `
</node>`

const introspection = `<!DOCTYPE node PUBLIC "-//freedesktop//DTD D-BUS Object Introspection 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd">
<node>
 <interface name="org.freedesktop.DBus.Introspectable"><method name="Introspect"><arg type="s" direction="out"/></method></interface>
 <interface name="org.freedesktop.DBus.Properties">
  <method name="Get"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="out"/></method>
  <method name="GetAll"><arg type="s" direction="in"/><arg type="a{sv}" direction="out"/></method>
  <method name="Set"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="in"/></method>
 </interface>
 <interface name="org.kde.StatusNotifierItem">
  <property name="Category" type="s" access="read"/>
  <property name="Id" type="s" access="read"/>
  <property name="Title" type="s" access="read"/>
  <property name="Status" type="s" access="read"/>
  <property name="WindowId" type="u" access="read"/>
  <property name="IconName" type="s" access="read"/>
  <property name="IconPixmap" type="a(iiay)" access="read"/>
  <property name="OverlayIconName" type="s" access="read"/>
  <property name="OverlayIconPixmap" type="a(iiay)" access="read"/>
  <property name="AttentionIconName" type="s" access="read"/>
  <property name="AttentionIconPixmap" type="a(iiay)" access="read"/>
  <property name="AttentionMovieName" type="s" access="read"/>
  <property name="ToolTip" type="(sa(iiay)ss)" access="read"/>
  <property name="ItemIsMenu" type="b" access="read"/>
  <property name="Menu" type="o" access="read"/>
  <method name="ContextMenu"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
  <method name="Activate"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
  <method name="SecondaryActivate"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
  <method name="Scroll"><arg type="i" direction="in"/><arg type="s" direction="in"/></method>
  <signal name="NewTitle"/><signal name="NewIcon"/><signal name="NewToolTip"/><signal name="NewStatus"><arg type="s"/></signal>
 </interface>
</node>`

// SetIcon replaces the icon and tells the host. It must run on the event-loop
// thread.
func (item *linuxStatusItem) SetIcon(icon platform.StatusIcon) error {
	if !icon.Valid() {
		return errors.New("linux: status icon pixels do not match its size")
	}
	if item.removed.Load() {
		return errors.New("linux: status item is removed")
	}
	if err := item.storeIcon(icon); err != nil {
		return err
	}
	item.icon = icon
	return item.notifier.conn.Emit(itemPath, itemInterface, "NewIcon", "", nil)
}

// SetTooltip replaces the tooltip and tells the host. It must run on the
// event-loop thread.
func (item *linuxStatusItem) SetTooltip(tooltip string) {
	if item.removed.Load() || tooltip == item.tooltip {
		return
	}
	item.tooltip = tooltip
	conn := item.notifier.conn
	conn.Emit(itemPath, itemInterface, "NewTitle", "", nil)
	conn.Emit(itemPath, itemInterface, "NewToolTip", "", nil)
}

// Remove queues the item for removal and wakes the event loop, so it may be
// called from any goroutine.
func (item *linuxStatusItem) Remove() {
	if item.removed.Swap(true) {
		return
	}
	notifier := item.notifier
	notifier.mu.Lock()
	notifier.removals = append(notifier.removals, item.name)
	notifier.mu.Unlock()
	notifier.post(commandStatus)
}
