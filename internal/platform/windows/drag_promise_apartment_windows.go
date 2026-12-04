//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

var (
	nextDragThread     atomic.Uintptr
	pendingDragThreads sync.Map // numeric callback token to *promiseThreadRequest
	createDragThread   = kernel.NewProc("CreateThread")
	promiseThreadOnce  sync.Once
	promiseThreadProc  uintptr
	getThreadDesktop   = user.NewProc("GetThreadDesktop")
	setThreadDesktop   = user.NewProc("SetThreadDesktop")
	attachThreadInput  = user.NewProc("AttachThreadInput")
)

// The shell may copy every byte inside IDropTarget::Drop. An OLE apartment
// with its own message queue owns that call, the file descriptors and streams.
// The window's normal messages continue to be dispatched during the gesture.
type promiseGesture struct {
	owner    uintptr
	thread   uintptr
	dropped  atomic.Bool
	released atomic.Bool
	canceled atomic.Bool
}

func (gesture *promiseGesture) forward(event message) bool {
	if gesture.released.Load() || gesture.dropped.Load() || gesture.canceled.Load() {
		return false
	}
	switch event.Kind {
	case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
		if event.Kind == wmKeyDown && event.First == 27 {
			gesture.canceled.Store(true)
		}
	case wmLeftDown, wmRightDown, wmMiddleDown, wmXButtonDown:
	case wmMouseMove, wmLeftUp, wmRightUp, wmMiddleUp, wmXButtonUp:
		if event.First&mkAnyButton == 0 {
			gesture.dropped.Store(true)
		}
	default:
		return false
	}
	postThreadMessage.Call(gesture.thread, uintptr(event.Kind), event.First, event.Second)
	return true
}

func (gesture *promiseGesture) releaseInput() {
	if !gesture.released.Swap(true) {
		attachThreadInput.Call(gesture.thread, gesture.owner, 0)
		postThreadMessage.Call(gesture.owner, wmPost, 0, 0)
	}
}

func (gesture *promiseGesture) cancel() {
	if gesture.released.Load() {
		return
	}
	gesture.canceled.Store(true)
	// Wake DoDragDrop even if the source window was closed without another move.
	postThreadMessage.Call(gesture.thread, wmMouseMove, 0, 0)
}

func (state *windowState) finishReleasedDrag() {
	if previous := state.promiseGesture; previous != nil && previous.released.Load() {
		state.promiseGesture = nil
		state.cancelPress()
	}
}

type promisedDrop func(*fileDataObject, *fileDropSource) uintptr

func dropPromisedFiles(data *fileDataObject, source *fileDropSource) uintptr {
	var effect uint32
	status, _, _ := doDragDrop.Call(uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(source)), uintptr(platform.DragEffectCopy), uintptr(unsafe.Pointer(&effect)))
	return status
}

func (state *windowState) dragPromises(files []platform.FilePromise, drop promisedDrop) error {
	state.finishReleasedDrag()
	if state.promiseGesture != nil {
		return fmt.Errorf("windows: a file drag is already in progress")
	}
	gesture := new(promiseGesture)
	started := make(chan error, 1)
	done := make(chan error, 1)
	app := state.application
	window := state.window
	request := &promiseThreadRequest{
		gesture: gesture, roots: slices.Clone(files), owner: uintptr(app.thread), drop: drop, started: started,
		finished: func(err error) { done <- err; app.wake() },
	}
	if err := request.start(); err != nil {
		return err
	}
	state.promiseGesture = gesture
	defer func() {
		gesture.cancel()
		if state.promiseGesture == gesture {
			state.promiseGesture = nil
			if state.window == window {
				state.cancelPress()
			}
		}
	}()
	for app.windows > 0 && state.window == window {
		state.finishReleasedDrag()
		select {
		case err := <-done:
			return err
		default:
		}
		var event message
		received, _, err := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		if int32(received) < 0 {
			return fmt.Errorf("windows: wait for the file drag: %w", err)
		}
		if received == 0 {
			postQuitMessage.Call(event.First)
			return nil
		}
		if event.Window == window && gesture.forward(event) {
			continue
		}
		app.dispatch(&event)
	}
	return nil
}

type promiseThreadRequest struct {
	gesture  *promiseGesture
	roots    []platform.FilePromise
	owner    uintptr
	drop     promisedDrop
	started  chan error
	finished func(error)
}

// An OS thread borrowed from the Go scheduler can already own windows or
// hooks on a different desktop. Windows forbids moving such a thread. Start
// the OLE apartment on a fresh system thread before it creates any windows.
func (request *promiseThreadRequest) start() error {
	promiseThreadOnce.Do(func() {
		promiseThreadProc = syscall.NewCallback(func(arg uintptr) uintptr {
			request, _ := pendingDragThreads.LoadAndDelete(arg)
			request.(*promiseThreadRequest).run()
			return 0
		})
	})
	token := nextDragThread.Add(1)
	pendingDragThreads.Store(token, request)
	thread, _, err := createDragThread.Call(0, 0, promiseThreadProc, token, 0, 0)
	if thread == 0 {
		pendingDragThreads.Delete(token)
		return windowsCallError("start the file drag thread", err)
	}
	closeHandle.Call(thread)
	return <-request.started
}

func (request *promiseThreadRequest) run() {
	gesture := request.gesture
	owner := request.owner
	started := request.started
	tid, _, _ := getCurrentThread.Call()
	desktop, _, err := getThreadDesktop.Call(owner)
	if desktop == 0 {
		started <- windowsCallError("find the drag window's desktop", err)
		return
	}
	current, _, _ := getThreadDesktop.Call(tid)
	if current != desktop {
		if ok, _, err := setThreadDesktop.Call(desktop); ok == 0 {
			started <- windowsCallError("attach to the drag window's desktop", err)
			return
		}
	}
	status, _, _ := oleInitialize.Call(0)
	if err := hresult(status); err != nil {
		started <- err
		return
	}
	defer oleUninitialize.Call()
	descriptor, contents := fileGroupDescriptorFormat(), fileContentsFormat()
	if descriptor == 0 || contents == 0 {
		started <- fmt.Errorf("windows: the shell's file formats could not be registered")
		return
	}
	if ok, _, err := attachThreadInput.Call(tid, owner, 1); ok == 0 {
		started <- windowsCallError("attach the drag input queue", err)
		return
	}
	gesture.thread, gesture.owner = tid, owner
	dataTableOnce.Do(newFileDataTable)
	sourceTableOnce.Do(newFileSourceTable)
	data := &fileDataObject{table: &dataTable, refs: 1}
	data.promise = &promiseDrag{
		apartment:  true,
		roots:      request.roots,
		descriptor: descriptor,
		contents:   contents,
		released:   func() { postQuitMessage.Call(0) },
	}
	pinPromiseDrag(data)
	source := &fileDropSource{table: &sourceTable, refs: 1, gesture: gesture}
	started <- nil
	status = request.drop(data, source)
	gesture.releaseInput()
	finalErr := data.promise.listErr
	if finalErr == nil {
		finalErr = hresult(status)
	}
	dataRelease(uintptr(unsafe.Pointer(data)))
	runtime.KeepAlive(source)
	request.finished(finalErr)
	// A target may still hold the data object or streams after DoDragDrop.
	var event message
	for {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		if int32(n) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&event)))
	}
}
