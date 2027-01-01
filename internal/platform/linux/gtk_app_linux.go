package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/internal/platform"
)

// RunGTK runs one window on the GTK shell (ADR 0064).
func RunGTK(config platform.Config) error {
	return RunGTKApplication(func(application platform.Application) error {
		_, err := application.OpenWindow(config)
		return err
	})
}

// gtkApplication owns the GLib main loop and the windows. Everything on it runs on the thread that
// called RunGTKApplication, except post and Quit.
type gtkApplication struct {
	// desktopServices are the session bus connections: the status icons, the watch on the
	// desktop's settings and the accessibility bridge.
	desktopServices
	g        *gtkLibrary
	windows  map[uintptr]*gtkWindow
	nextID   uintptr
	firstErr error
	wayland  bool
	started  bool
	stopping bool

	quitMain func()
	class    string
	qtWeb    *qtWebBridge
	// mainThread is the thread that runs the loop, which is where GTK may be called.
	mainThread int
	// active is the window the keyboard or the pointer was last in.
	active *gtkWindow

	tasks gtkTasks
	// settings are the desktop's settings as last read; settingsPending says a change is being
	// handled.
	settings        xsettings
	settingsPending bool
	// watched are the descriptors of the session bus connections the loop listens to, by the id
	// of the GLib source that does.
	watched map[int]uint32
	// Retired input contexts stay alive until the native callback stack returns.
	retiredIMESources []uint32
	// clipboardGet and clipboardClear answer the clipboard's data callbacks, made
	// once: purego keeps every callback it makes, so a pair per copy would retain
	// what the user copied for the life of the process. clipboardBytes is what they
	// answer now, by target atom, and clipboardGeneration tells a clear from an
	// older copy apart from the current one.
	clipboardGet, clipboardClear uintptr
	clipboardBytes               map[uintptr][]byte
	clipboardGeneration          uintptr
	clipboardWatch               gtkClipboardWatch
	// sourceDrag is the one native drag the application has running, for the GDK event filter.
	sourceDrag *gtkFileDrag
}

// gtkTasks are the functions other goroutines asked the loop to run.
type gtkTasks struct {
	mu      sync.Mutex
	next    uintptr
	waiting map[uintptr]func()
}

func (t *gtkTasks) add(function func()) uintptr {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	if t.waiting == nil {
		t.waiting = map[uintptr]func(){}
	}
	t.waiting[t.next] = function
	return t.next
}

func (t *gtkTasks) take(id uintptr) func() {
	t.mu.Lock()
	defer t.mu.Unlock()
	function := t.waiting[id]
	delete(t.waiting, id)
	return function
}

// gtkRunning is the application the callbacks belong to. A process has one GTK main loop.
var gtkRunning atomic.Pointer[gtkApplication]

// RunGTKApplication is the GTK shell's RunApplication.
func RunGTKApplication(start platform.ApplicationStart) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	g, err := loadGTK()
	if err != nil {
		return err
	}
	return runGTK(g, false, start)
}

func runGTK(g *gtkLibrary, waylandReady bool, start platform.ApplicationStart) error {
	application := &gtkApplication{g: g, wayland: waylandReady, windows: map[uintptr]*gtkWindow{}, watched: map[int]uint32{}}
	application.host = application
	if !gtkRunning.CompareAndSwap(nil, application) {
		return fmt.Errorf("linux: the GTK shell is already running")
	}
	defer gtkRunning.Store(nil)
	defer application.releaseRetiredIME()
	callbacks()
	application.mainThread = syscall.Gettid()
	application.installHooks()
	defer application.removeHooks()
	defer application.clipboardWatch.stop(g)
	// Whoever starts to watch the desktop's settings, from any goroutine, wakes the loop to open the
	// connection that hears them.
	platform.SetWatchHook(func() {
		application.desktopRetryRequested.Store(true)
		application.enqueue(application.syncDesktopWatch)
	})
	defer platform.SetWatchHook(nil)
	defer application.closeServices()
	if err := start(application); err != nil {
		application.destroyAll()
		return err
	}
	g.gdkEventHandlerSet(callbacks().gdkEvent, 0, 0)
	if len(application.windows) > 0 && !application.stopping {
		application.runMain()
	}
	application.destroyAll()
	return application.firstErr
}

func (a *gtkApplication) runMain() {
	defer func() { a.quitMain = nil }()
	if a.qtWeb == nil {
		a.quitMain = a.g.mainQuit
		a.g.main()
	}
	if a.qtWeb != nil && !a.stopping {
		// Qt's dispatcher delivers X11 events and drives GTK's sources on the
		// same GLib context. An application that opens no page keeps GTK's loop.
		a.quitMain = a.qtWeb.quit
		a.qtWeb.run()
	}
}

// The first window supplies the application identity. Automatic builds have
// already opened the Wayland display before invoking the startup callback.
func (a *gtkApplication) initialize(class string) error {
	if a.started {
		return nil
	}
	if class == "" {
		if executable, err := os.Executable(); err == nil {
			class = filepath.Base(executable)
		}
	}
	a.class = class
	if class != "" {
		name := cString(class)
		a.g.setPrgname(&name[0])
		a.g.gdkSetProgramClass(&name[0])
	}
	// The launcher entry the progress bar is drawn on is the desktop file of
	// this same name, so the entry is told which one the program is.
	launcherProgress.noteClass(class)
	if !a.wayland && a.g.initCheck(nil, 0) == 0 {
		return fmt.Errorf("linux: GTK could not open a display (neither WAYLAND_DISPLAY nor DISPLAY is usable)")
	}
	display := a.g.gdkDisplayDefault()
	a.wayland = typeNameOf(a.g, display) == "GdkWaylandDisplay"
	a.started = true
	a.watchSettings()
	return nil
}

// enqueue runs function on the loop's thread. It is safe from any goroutine.
func (a *gtkApplication) enqueue(function func()) {
	a.g.idleAdd(callbacks().task, a.tasks.add(function))
}

func (a *gtkApplication) retireIME(context uintptr) {
	active := a.retiredIMESources[:0]
	for _, source := range a.retiredIMESources {
		if a.g.sourceFind(0, source) != 0 {
			active = append(active, source)
		}
	}
	cb := callbacks()
	source := a.g.idleAddFull(200, cb.retireIME, context, cb.releaseIME)
	a.retiredIMESources = append(active, source)
}

func (a *gtkApplication) releaseRetiredIME() {
	for _, source := range a.retiredIMESources {
		if a.g.sourceFind(0, source) != 0 {
			a.g.sourceRemove(source)
		}
	}
	a.retiredIMESources = nil
}

// Post runs fn on the main loop. GLib's idle callbacks keep the order work was
// enqueued in, and the task table takes concurrent callers under one lock.
func (a *gtkApplication) Post(fn func()) {
	if fn != nil {
		a.enqueue(fn)
	}
}

// fail ends the loop with an error, once.
func (a *gtkApplication) fail(err error) {
	if a.firstErr == nil {
		a.firstErr = err
	}
	a.stop()
}

// stop ends the main loop; the windows left are destroyed by RunGTKApplication.
func (a *gtkApplication) stop() {
	if !a.stopping {
		a.stopping = true
		if a.quitMain != nil {
			a.quitMain()
		}
	}
}

func (a *gtkApplication) destroyAll() {
	for len(a.windows) > 0 {
		for _, window := range a.windows {
			window.destroy()
			break
		}
	}
}

// Quit closes every window, whatever they would answer a close request, and ends the loop.
func (a *gtkApplication) Quit() {
	a.enqueue(func() {
		a.destroyAll()
		a.stop()
	})
}

func (a *gtkApplication) SetDockBadge(string) {}

func (a *gtkApplication) SetProgress(fraction float32) { launcherProgress.set(fraction) }

func (a *gtkApplication) retryDesktopWatch() { a.desktopServices.retryDesktopWatch() }

// post is a command to the loop, from the services (see commandHide and the rest).
func (a *gtkApplication) post(command uint32) {
	switch command {
	case commandStatus:
		a.enqueue(a.drainStatusRemovals)
	case commandDesktop:
		a.enqueue(a.syncDesktopWatch)
	case commandQuit:
		a.Quit()
	}
}

// sleepsUntilWoken is true: GLib's loop sleeps until a descriptor or an idle
// callback wakes it, so the desktop services wake it with a timer for a retry.
func (a *gtkApplication) sleepsUntilWoken() bool { return true }

// refreshText draws every window's text again, with the fonts now in force.
func (a *gtkApplication) refreshText() {
	for _, w := range a.windows {
		w.refreshText()
	}
}

func (a *gtkApplication) atspiShells() []atspiShell {
	shells := make([]atspiShell, 0, len(a.windows))
	for _, w := range a.windows {
		shells = append(shells, w)
	}
	return shells
}

// rebuildPoll brings the descriptors the GLib loop listens to in line with the services' connections.
func (a *gtkApplication) rebuildPoll() {
	wanted := map[int]bool{}
	if fd := a.atspi.fd(); fd >= 0 {
		wanted[fd] = true
	}
	if a.desktop != nil {
		wanted[a.desktop.conn.FD()] = true
	}
	if a.status != nil {
		wanted[a.status.conn.FD()] = true
	}
	for fd, source := range a.watched {
		if !wanted[fd] {
			a.g.sourceRemove(source)
			delete(a.watched, fd)
		}
	}
	for fd := range wanted {
		if _, ok := a.watched[fd]; !ok {
			const gioIn, gioHup, gioErr = 1, 16, 8
			a.watched[fd] = a.g.unixFDAdd(int32(fd), gioIn|gioHup|gioErr, callbacks().descriptor, uintptr(fd))
		}
	}
}

// serveDescriptor handles what arrived on one of the services' connections.
func (a *gtkApplication) serveDescriptor(fd int) {
	switch {
	case a.atspi.fd() == fd:
		a.serveAtspi()
	case a.desktop != nil && a.desktop.conn.FD() == fd:
		a.serveDesktop()
	case a.status != nil && a.status.conn.FD() == fd:
		a.serveStatus()
	}
}

// closeServices lets go of the services' connections when the loop has ended.
func (a *gtkApplication) closeServices() {
	a.closeDesktop()
	a.closeStatus()
	a.atspiClose()
	for fd, source := range a.watched {
		a.g.sourceRemove(source)
		delete(a.watched, fd)
	}
}

// typeNameOf is the name of an object's GType, such as GdkWaylandDisplay.
func typeNameOf(g *gtkLibrary, object uintptr) string {
	class := *(*uintptr)(unsafePointer(object))
	return goString(g.typeName(*(*uintptr)(unsafePointer(class))))
}

// gtkCallbacks are the C-callable functions the shell hands GTK. Each is made once: purego never
// frees a callback and allows a fixed number, so a window must not make its own. The window a call
// is for travels in the data pointer, as its id.
type gtkCallbacks struct {
	task, descriptor, settings, dragMotion, dragLeave, dragDrop, dragData, sourceDataGet, sourceDragEnd, gdkEvent, event, capturePress, draw, allocate, destroy, deleteEvent, mapped, unmapped, commit, preeditStart, preedit, preeditEnd, surrounding, deleteSurrounding, retireIME, releaseIME, redraw, webMessage, webLoad, webFailed, webProcessTerminated, webScheme, webDecide, webCreate, webDownload, webDestination, webDownloadFailed, webDownloadFinished uintptr
}

var (
	callbackOnce sync.Once
	callbackSet  gtkCallbacks
)

func callbacks() *gtkCallbacks {
	callbackOnce.Do(func() {
		callbackSet = gtkCallbacks{
			// gboolean (*GSourceFunc)(gpointer): return FALSE to remove the source.
			task: purego.NewCallback(func(id uintptr) uintptr {
				if a := gtkRunning.Load(); a != nil {
					if function := a.tasks.take(id); function != nil {
						function()
					}
				}
				return 0
			}),
			// gboolean (*GUnixFDSourceFunc)(gint fd, GIOCondition condition, gpointer data): TRUE keeps
			// the source.
			descriptor: purego.NewCallback(func(fd, condition, data uintptr) uintptr {
				if a := gtkRunning.Load(); a != nil {
					a.serveDescriptor(int(fd))
				}
				return 1
			}),
			// void (*notify)(GObject *settings, GParamSpec *, gpointer).
			settings: purego.NewCallback(func(object, pspec, data uintptr) uintptr {
				if a := gtkRunning.Load(); a != nil {
					a.settingsChanged()
				}
				return 0
			}),
			// gboolean drag-motion(widget, context, x, y, time) and drag-drop(same).
			dragMotion: purego.NewCallback(func(widget, context, x, y, t, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					return w.dragMotion(context, int32(x), int32(y), uint32(t))
				}
				return 0
			}),
			dragLeave: purego.NewCallback(func(widget, context, t, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.dragLeave()
				}
				return 0
			}),
			dragDrop: purego.NewCallback(func(widget, context, x, y, t, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					return w.dragDrop(widget, context, int32(x), int32(y), uint32(t))
				}
				return 0
			}),
			// void drag-data-received(widget, context, x, y, data, info, time).
			dragData: purego.NewCallback(func(widget, context, x, y, data, info, t, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.dragData(context, int32(x), int32(y), data, uint32(t))
				}
				return 0
			}),
			// void drag-data-get(widget, context, selection_data, info, time).
			sourceDataGet: purego.NewCallback(func(widget, context, data, info, t, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.sourceDataGet(context, data, uint32(info))
				}
				return 0
			}),
			// void drag-end(widget, context).
			sourceDragEnd: purego.NewCallback(func(widget, context, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.sourceDragEnd(context)
				}
				return 0
			}),
			// void (*GdkEventFunc)(GdkEvent *event, gpointer data).
			gdkEvent: purego.NewCallback(func(event, data uintptr) uintptr {
				if a := gtkRunning.Load(); a != nil {
					if !a.deferFileDragEvent(event) {
						a.g.gtkMainDoEvent(event)
					}
				}
				return 0
			}),
			redraw: purego.NewCallback(func(id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.redrawRequested.Store(false)
					w.redraw()
				}
				return 0
			}),
			event: purego.NewCallback(func(widget, event, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					return w.handleEvent(widget, event)
				}
				return 0
			}),
			capturePress: purego.NewCallback(func(gesture, sequence, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil && w.wl != nil && w.wl.s.focus == w.wl {
					w.g.gestureSetState(gesture, 1) // GTK_EVENT_SEQUENCE_CLAIMED
				}
				return 0
			}),
			draw: purego.NewCallback(func(widget, cr, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.draw(widget, cr)
				}
				return 1
			}),
			allocate: purego.NewCallback(func(widget, rect, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					r := (*[4]int32)(unsafePointer(rect))
					w.allocated(widget, r[0], r[1], r[2], r[3])
				}
				return 0
			}),
			destroy: purego.NewCallback(func(widget, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					w.destroyed()
				}
				return 0
			}),
			deleteEvent: purego.NewCallback(func(widget, event, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil {
					if !w.closeRequested() {
						w.destroy()
					}
					return 1
				}
				return 0
			}),
			mapped: purego.NewCallback(func(widget, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil && widget == w.toplevel {
					w.mapChanged(true)
				}
				return 0
			}),
			unmapped: purego.NewCallback(func(widget, id uintptr) uintptr {
				if w := gtkWindowByID(id); w != nil && widget == w.toplevel {
					w.mapChanged(false)
				}
				return 0
			}),
			// void script-message-received(manager, value, handle).
			webMessage: purego.NewCallback(func(manager, value, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.message(value)
				}
				return 0
			}),
			// void load-changed(view, WebKitLoadEvent, handle).
			webLoad: purego.NewCallback(func(view, event, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.loadChanged(int32(event))
				}
				return 0
			}),
			// gboolean load-failed(view, WebKitLoadEvent, failing URI, GError, handle). The engine
			// shows its own error page, so the signal is left unhandled after it is read.
			webFailed: purego.NewCallback(func(view, event, uri, failure, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.loadFailed(uri, failure)
				}
				return 0
			}),
			// void web-process-terminated(view, WebKitWebProcessTerminationReason, handle).
			webProcessTerminated: purego.NewCallback(func(view, reason, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.processTerminated(int32(reason))
				}
				return 0
			}),
			// void (*WebKitURISchemeRequestCallback)(request, user_data).
			webScheme: purego.NewCallback(func(request, data uintptr) uintptr {
				if a := gtkRunning.Load(); a != nil {
					serveScheme(a.g, request)
				}
				return 0
			}),
			// gboolean decide-policy(view, policy decision, type, handle).
			webDecide: purego.NewCallback(func(view, decision, kind, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					return v.decidePolicy(decision, int32(kind))
				}
				return 0
			}),
			// GtkWidget *create(view, navigation action, handle).
			webCreate: purego.NewCallback(func(view, action, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.createWindow(action)
				}
				return 0
			}),
			// void download-started(session or context, download, handle).
			webDownload: purego.NewCallback(func(owner, download, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.downloadStarted(download)
				}
				return 0
			}),
			// gboolean decide-destination(download, suggested filename, handle).
			webDestination: purego.NewCallback(func(download, suggested, handle uintptr) uintptr {
				v := webViews[handle]
				if v == nil {
					// The page's view went away before the download got here. Letting the
					// signal go unhandled (returning FALSE) would make WebKitGTK write the file
					// into its default XDG downloads folder: a download the application never
					// allowed. Cancel it instead, and say it was handled so the default cannot
					// run.
					if k := webAPI; k != nil && k.downloadCancel != nil {
						k.downloadCancel(download)
					}
					return 1
				}
				v.downloadDestination(download, goString(suggested))
				return 1
			}),
			// void failed(download, error, handle).
			webDownloadFailed: purego.NewCallback(func(download, _, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.downloadFailed(download)
				}
				return 0
			}),
			// void finished(download, handle).
			webDownloadFinished: purego.NewCallback(func(download, handle uintptr) uintptr {
				if v := webViews[handle]; v != nil {
					v.downloadFinished(download)
				}
				return 0
			}),
			commit: purego.NewCallback(func(context, text, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					ime.commit(goString(text))
				}
				return 0
			}),
			preeditStart: purego.NewCallback(func(context, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					ime.preeditStarted()
				}
				return 0
			}),
			preedit: purego.NewCallback(func(context, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					ime.preeditChanged()
				}
				return 0
			}),
			preeditEnd: purego.NewCallback(func(context, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					ime.preeditEnded()
				}
				return 0
			}),
			surrounding: purego.NewCallback(func(context, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					return ime.retrieveSurrounding()
				}
				return 0
			}),
			deleteSurrounding: purego.NewCallback(func(context, offset, count, id uintptr) uintptr {
				if ime := gtkIMEByContext(context, id); ime != nil {
					return ime.deleteSurrounding(int(int32(offset)), int(int32(count)))
				}
				return 0
			}),
			retireIME: purego.NewCallback(func(uintptr) uintptr { return 0 }),
			releaseIME: purego.NewCallback(func(context uintptr) uintptr {
				gtkLoaded.objectUnref(context)
				return 0
			}),
		}
	})
	return &callbackSet
}

// gtkWindowByID finds the window a callback is for, nil once it is gone. Only the loop's thread
// calls it.
func gtkWindowByID(id uintptr) *gtkWindow {
	if a := gtkRunning.Load(); a != nil {
		return a.windows[id]
	}
	return nil
}

func gtkIMEByContext(context, id uintptr) *gtkIME {
	if w := gtkWindowByID(id); w != nil && w.ime != nil && w.ime.current(context) {
		return w.ime
	}
	return nil
}
