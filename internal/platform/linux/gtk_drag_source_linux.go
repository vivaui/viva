//go:build linux && !android

package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// Dragging files out of a GTK window uses GTK's managed drag and drop. On Wayland GTK reaches
// the compositor through GDK's existing data device. The shell must not make a data device of
// its own on GDK's seat: Mutter keeps one per client and a newer one replaces GDK's, which then
// receives no clipboard offers either (the same constraint as file drops in gtk_drop_linux.go).
//
// A promised drag needs real files before the target may read the URI list. The promise is
// staged in a private temporary directory while the pointer moves. If the drop happens first,
// GDK queues a GDK_SELECTION_REQUEST event for GTK to answer with drag-data-get, and does not
// write to the target's pipe until GTK answers. The event filter keeps that selection request
// until staging has finished, so the target waits for its data without blocking Viva's loop.
//
// On Wayland the drag starts on the next idle turn, not inside the pointer callback. The shell's
// own wl_pointer receives the button press before GDK's pointer proxy is dispatched, and GDK
// starts the drag with the serial it last received from its proxy, which is still the keyboard
// enter serial. The compositor checks that serial against the press that grabbed the pointer and
// cancels a drag that names another one. By the idle turn GDK has dispatched the press.

const (
	gtkTargetOtherApp = 1 << 2 // GTK_TARGET_OTHER_APP
	gtkDragActionCopy = 1 << 1 // GDK_ACTION_COPY
)

// gtkFileDrag is one drag out of a GTK window. It is created and changed on the loop's thread;
// the staging goroutine reports completion through gtkApplication.Post.
type gtkFileDrag struct {
	window         *gtkWindow
	context        uintptr
	sourceWindow   uintptr // GTK's IPC window that owns drag selection and receives data requests
	active         bool
	ready          bool
	failed         bool
	staged         bool
	stagingStarted bool // the staging goroutine has been launched
	delivered      bool
	uris           []string
	staging        string
	deferred       []uintptr // gdk_event_copy() results held until staging ends
}

// activeGTKWindow is the window the event loop last gave the pointer or focus. StartFileDrag and
// StartFilePromiseDrag run from the application's pointer handler on that window's event.
func activeGTKWindow() *gtkWindow {
	app := gtkRunning.Load()
	if app == nil || app.active == nil || app.active.closed || app.active.destroying {
		return nil
	}
	return app.active
}

// startFileDragOut starts a managed drag from this window. Exactly one of paths and files is
// non-empty: paths already exist and files are staged first.
func (w *gtkWindow) startFileDragOut(paths []string, files []platform.FilePromise) error {
	app := w.app
	if app == nil || w.g == nil || w.closed || w.destroying || w.area == 0 {
		return fmt.Errorf("linux: dragging files out needs a running window")
	}
	if app.mainThread != 0 && app.mainThread != syscall.Gettid() {
		return fmt.Errorf("linux: dragging files out must start on the event-loop thread")
	}
	if app.sourceDrag != nil {
		return fmt.Errorf("linux: another file drag is already running")
	}
	drag := &gtkFileDrag{window: w, active: true}
	if files != nil {
		removeStaleDragStaging()
		dir, err := os.MkdirTemp("", dragStagingPrefix)
		if err != nil {
			return fmt.Errorf("linux: stage the dragged files: %w", err)
		}
		drag.staging = dir
		drag.uris = make([]string, len(files))
		for index, promise := range files {
			drag.uris[index] = filepath.Join(dir, promise.Name)
		}
	} else {
		drag.uris = append([]string(nil), paths...)
		drag.ready = true
	}
	name := cString("text/uri-list")
	entry := gtkTargetEntry{target: uintptr(unsafe.Pointer(&name[0])), flags: gtkTargetOtherApp}
	targets := w.g.targetListNew(uintptr(unsafe.Pointer(&entry)), 1)
	runtime.KeepAlive(name)
	runtime.KeepAlive(entry)
	if targets == 0 {
		if drag.staging != "" {
			os.RemoveAll(drag.staging)
		}
		return fmt.Errorf("linux: GTK could not make the file drag targets")
	}
	app.sourceDrag = drag
	app.Post(func() { w.beginFileDrag(drag, targets, files) })
	return nil
}

// beginFileDrag starts the GDK drag on the loop's next idle turn, after GDK has dispatched the
// pointer press that came before it (see the note at the top of the file). A drag that was
// cancelled, or that GTK fails to start, is cleaned up here rather than reported to the caller,
// which already returned.
func (w *gtkWindow) beginFileDrag(drag *gtkFileDrag, targets uintptr, files []platform.FilePromise) {
	app := w.app
	defer w.g.targetListUnref(targets)
	if app == nil || app.sourceDrag != drag || !drag.active {
		return
	}
	if w.closed || w.destroying || w.area == 0 {
		app.finishGTKFileDrag(drag)
		return
	}
	context := w.g.dragBegin(w.area, targets, gtkDragActionCopy, 1, 0, -1, -1)
	if context == 0 {
		app.finishGTKFileDrag(drag)
		return
	}
	drag.context = context
	drag.sourceWindow = w.g.gdkDragContextGetSourceWindow(context)
	if files != nil && drag.sourceWindow == 0 {
		w.g.dragCancel(context)
		app.finishGTKFileDrag(drag)
		return
	}
	if files != nil {
		drag.stagingStarted = true
		go func() {
			err := stageFilePromises(files, drag.staging)
			app.Post(func() { w.finishFileDragStaging(drag, err) })
		}()
	}
}

// finishFileDragStaging marks the promised files ready, or failed, and releases the selection
// requests GDK queued for them. It runs on the loop's thread.
func (w *gtkWindow) finishFileDragStaging(drag *gtkFileDrag, err error) {
	app := w.app
	drag.stagingStarted = false
	if app == nil || app.sourceDrag != drag || !drag.active {
		drag.staged = true
		if !drag.delivered && drag.staging != "" {
			os.RemoveAll(drag.staging)
			drag.staging = ""
		}
		return
	}
	drag.staged = true
	if err != nil {
		drag.failed = true
		if drag.staging != "" {
			os.RemoveAll(drag.staging)
			drag.staging = ""
		}
	} else {
		drag.ready = true
	}
	deferred := drag.deferred
	drag.deferred = nil
	for _, event := range deferred {
		app.g.gdkEventPut(event)
	}
}

// deferFileDragEvent keeps GDK's selection request for the active promised drag until its files
// are staged. GDK hands GTK a selection request through the event queue for every drag target
// read, so holding that one event leaves the target's fd pending without blocking the main loop.
func (a *gtkApplication) deferFileDragEvent(event uintptr) bool {
	drag := a.sourceDrag
	if drag == nil || !drag.active || drag.ready || drag.failed {
		return false
	}
	if eventType(event) != gdkSelectionRequest {
		return false
	}
	if drag.sourceWindow == 0 || a.g.gdkEventGetWindow(event) != drag.sourceWindow {
		return false
	}
	copy := a.g.gdkEventCopy(event)
	if copy == 0 {
		return false
	}
	drag.deferred = append(drag.deferred, copy)
	return true
}

// sourceDataGet answers GTK's drag-data-get for the active drag with the URI list. GTK sets the
// data on the drag's selection; GDK writes it to the target's fd asynchronously.
func (w *gtkWindow) sourceDataGet(context, selection uintptr, info uint32) {
	drag := w.app.sourceDrag
	if drag == nil || drag.window != w || drag.context != context || !drag.ready || drag.failed {
		return
	}
	uriList := platform.FileURIList(drag.uris)
	if len(uriList) == 0 {
		return
	}
	name := cString("text/uri-list")
	target := w.g.atomIntern(&name[0], 0)
	w.g.selectionDataSet(selection, target, 8, &uriList[0], int32(len(uriList)))
	runtime.KeepAlive(name)
	runtime.KeepAlive(uriList)
	drag.delivered = true
}

// sourceDragEnd is GTK saying the drag is over. A staged directory is kept after a delivery:
// the target reads the files after receiving their URIs, and removeStaleDragStaging clears it
// on a later drag.
func (w *gtkWindow) sourceDragEnd(context uintptr) {
	if w.app == nil {
		return
	}
	drag := w.app.sourceDrag
	if drag != nil && drag.window == w && drag.context == context {
		w.app.finishGTKFileDrag(drag)
	}
}

func (app *gtkApplication) finishGTKFileDrag(drag *gtkFileDrag) {
	if drag == nil || !drag.active {
		return
	}
	if app.sourceDrag == drag {
		app.sourceDrag = nil
	}
	drag.active = false
	for _, event := range drag.deferred {
		app.g.gdkEventFree(event)
	}
	drag.deferred = nil
	if !drag.delivered && drag.staging != "" && !drag.stagingStarted {
		os.RemoveAll(drag.staging)
		drag.staging = ""
	}
}

func (w *gtkWindow) cancelFileDrag() {
	if w.app != nil && w.app.sourceDrag != nil && w.app.sourceDrag.window == w {
		w.app.finishGTKFileDrag(w.app.sourceDrag)
	}
}
