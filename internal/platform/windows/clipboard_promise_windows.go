//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// Put files on the clipboard as what the user pasted: unlike SetClipboardFiles,
// which builds a CF_HDROP list of paths that must already exist, this hands OLE
// the same data object a promised drag uses. Explorer's paste asks the object
// for the file group descriptor and then for one IStream per file, so the
// content is produced only when the paste reads it. The object stays the
// clipboard's until something else replaces or clears the clipboard; that is
// when OLE releases it and the caller's release callback runs.
//
// The OLE data object and its content streams live on a dedicated COM STA
// thread so slow remote reads during a paste never block the main window's
// event loop.

const (
	waitObject0   = 0
	waitInfinite  = 0xFFFFFFFF
	qsSendMessage = 0x0040
	pmNoRemove    = 0x0000
)

var (
	oleSetClipboard           = ole.NewProc("OleSetClipboard")
	oleGetClipboard           = ole.NewProc("OleGetClipboard")
	createEvent               = kernel.NewProc("CreateEventW")
	setEvent                  = kernel.NewProc("SetEvent")
	msgWaitForMultipleObjects = user.NewProc("MsgWaitForMultipleObjects")
	peekClipboardMessage      = user.NewProc("PeekMessageW")

	nextClipboardThread     atomic.Uintptr
	pendingClipboardThreads sync.Map // numeric callback token to *clipboardPromiseRequest
	clipboardThreadOnce     sync.Once
	clipboardThreadProc     uintptr
)

type clipboardPromiseRequest struct {
	owner      uintptr
	items      []promiseItem
	descriptor uint16
	contents   uint16
	released   func()
	ready      uintptr
	started    chan error
}

// SetClipboardFilePromises makes files whose content the application produces
// on demand what this computer's clipboard holds, as Windows' own desktop
// client does for files copied inside a remote session. The tree is described
// to the shell before the call returns; each file's Open runs when a paste reads
// it. released, when not nil, runs once when the clipboard no longer holds the
// files, on whatever thread OLE releases the object.
func SetClipboardFilePromises(files []platform.FilePromise, released func()) error {
	state := active.Load()
	if state == nil || state.window == 0 {
		return fmt.Errorf("windows: no window to put files on the clipboard from")
	}
	thread, _, _ := getCurrentThread.Call()
	if uint32(thread) != state.application.thread {
		return fmt.Errorf("windows: clipboard files are promised on the event-loop thread that owns the window")
	}
	if len(files) == 0 {
		return fmt.Errorf("windows: no files to put on the clipboard")
	}
	descriptor, contents := fileGroupDescriptorFormat(), fileContentsFormat()
	if descriptor == 0 || contents == 0 {
		return fmt.Errorf("windows: the shell's file formats could not be registered")
	}
	items, err := promiseItems(files)
	if err != nil {
		return err
	}
	request := &clipboardPromiseRequest{
		owner:      uintptr(state.application.thread),
		items:      items,
		descriptor: descriptor,
		contents:   contents,
		released:   released,
		started:    make(chan error, 1),
	}
	return request.start()
}

func (request *clipboardPromiseRequest) start() error {
	ready, _, err := createEvent.Call(0, 1, 0, 0)
	if ready == 0 {
		return windowsCallError("create clipboard promise event", err)
	}
	defer closeHandle.Call(ready)
	request.ready = ready

	clipboardThreadOnce.Do(func() {
		clipboardThreadProc = syscall.NewCallback(func(arg uintptr) uintptr {
			req, _ := pendingClipboardThreads.LoadAndDelete(arg)
			req.(*clipboardPromiseRequest).run()
			return 0
		})
	})
	token := nextClipboardThread.Add(1)
	pendingClipboardThreads.Store(token, request)
	thread, _, err := createDragThread.Call(0, 0, clipboardThreadProc, token, 0, 0)
	if thread == 0 {
		pendingClipboardThreads.Delete(token)
		return windowsCallError("start the clipboard promise thread", err)
	}
	closeHandle.Call(thread)

	// Pump only incoming cross-thread sent messages (e.g. WM_DESTROYCLIPBOARD
	// if this thread previously owned the clipboard) while waiting for the
	// apartment thread to finish OleSetClipboard, without dispatching posted
	// window messages re-entrantly.
	for {
		res, _, _ := msgWaitForMultipleObjects.Call(1, uintptr(unsafe.Pointer(&ready)), 0, waitInfinite, qsSendMessage)
		if res == waitObject0 {
			break
		}
		if res == waitObject0+1 {
			var msg message
			peekClipboardMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove)
			continue
		}
		break
	}
	return <-request.started
}

func (request *clipboardPromiseRequest) run() {
	finishStart := func(err error) {
		request.started <- err
		setEvent.Call(request.ready)
	}
	tid, _, _ := getCurrentThread.Call()
	desktop, _, err := getThreadDesktop.Call(request.owner)
	if desktop == 0 {
		finishStart(windowsCallError("find the clipboard window's desktop", err))
		return
	}
	current, _, _ := getThreadDesktop.Call(tid)
	if current != desktop {
		if ok, _, err := setThreadDesktop.Call(desktop); ok == 0 {
			finishStart(windowsCallError("attach to the clipboard window's desktop", err))
			return
		}
	}
	status, _, _ := oleInitialize.Call(0)
	if err := hresult(status); err != nil {
		finishStart(err)
		return
	}
	defer oleUninitialize.Call()

	dataTableOnce.Do(newFileDataTable)
	data := &fileDataObject{table: &dataTable, refs: 1}
	data.promise = &promiseDrag{
		apartment:  true,
		items:      request.items,
		descriptor: request.descriptor,
		contents:   request.contents,
		released: func() {
			if request.released != nil {
				request.released()
			}
			postQuitMessage.Call(0)
		},
	}
	pinPromiseDrag(data)
	status, _, _ = oleSetClipboard.Call(uintptr(unsafe.Pointer(data)))
	if err := hresult(status); err != nil {
		// The clipboard never held the object, so it is not "released".
		data.promise.released = nil
		dataRelease(uintptr(unsafe.Pointer(data)))
		finishStart(fmt.Errorf("windows: put promised files on the clipboard: %w", err))
		return
	}
	// OLE took its own reference; ours goes now.
	dataRelease(uintptr(unsafe.Pointer(data)))
	runtime.KeepAlive(data)
	finishStart(nil)

	// Keep the STA message loop running so COM can marshal GetData and
	// IStream::Read calls and deliver WM_DESTROYCLIPBOARD until the object and
	// every stream it created have been released.
	var event message
	for {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		if int32(n) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&event)))
	}
}
