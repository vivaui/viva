//go:build windows

package windows

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

const wmQuit = 0x0012

func registerSessionTestClass(t *testing.T, className string) (*uint16, uintptr, func()) {
	t.Helper()
	callbackOnce.Do(func() { callback = syscall.NewCallback(windowProc) })
	name, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		t.Fatalf("utf16 class name: %v", err)
	}
	instance, _, _ := getModule.Call(0)
	class := windowClass{
		Size:      uint32(unsafe.Sizeof(windowClass{})),
		Procedure: callback,
		Instance:  instance,
		Name:      name,
	}
	if registered, _, callErr := registerClass.Call(uintptr(unsafe.Pointer(&class))); registered == 0 {
		t.Fatalf("register test class %q: %v", className, callErr)
	}
	return name, instance, func() {
		unregisterClass.Call(uintptr(unsafe.Pointer(name)), instance)
	}
}

func openHiddenTestWindow(t *testing.T, application *windowsApplication, className *uint16, instance uintptr, config platform.Config) (*windowState, uintptr) {
	t.Helper()
	state := &windowState{
		application: application,
		config:      config,
	}
	pending.Store(state)
	hwnd, _, callErr := createWindow.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0,
		0, 0, 0, 0,
		0, 0,
		instance,
		0,
	)
	pending.Store(nil)
	if hwnd == 0 {
		t.Fatalf("create hidden test window: %v", callErr)
	}
	application.windows++
	return state, hwnd
}

func hasQueuedQuit() bool {
	var msg message
	const pmNoRemove = 0
	got, _, _ := peekWakeMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, wmQuit, wmQuit, pmNoRemove)
	return got != 0
}

// Windows Restart Manager and OS shutdown send WM_QUERYENDSESSION followed by
// WM_ENDSESSION. Accepting the query must not close the window yet (shutdown
// can still be cancelled with wParam=0), while WM_ENDSESSION with wParam!=0
// must bypass OnCloseRequest (such as close-to-tray) and tear down all windows.
func TestWindowEndSessionQueriesAndClosesBypassingCloseRequest(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, instance, unregister := registerSessionTestClass(t, "VivaEndSessionWindowTest")
	defer unregister()

	var closeRequests, closed atomic.Int32
	application := &windowsApplication{className: className, instance: instance}
	_, hwnd := openHiddenTestWindow(t, application, className, instance, platform.Config{
		OnCloseRequest: func(allow func()) {
			closeRequests.Add(1)
		},
		OnClosed: func() {
			closed.Add(1)
		},
	})
	defer func() {
		if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
			destroyWindow.Call(hwnd)
		}
	}()

	const endSessionCloseApp = 0x00000001
	if reply, _, _ := sendMessage.Call(hwnd, wmQueryEndSession, 0, endSessionCloseApp); reply != 1 {
		t.Fatalf("WM_QUERYENDSESSION reply = %d, want 1", reply)
	}
	if valid, _, _ := isWindow.Call(hwnd); valid == 0 {
		t.Fatal("WM_QUERYENDSESSION destroyed the window before WM_ENDSESSION arrived")
	}

	// Cancelled session end (wParam=0) must keep the window alive.
	sendMessage.Call(hwnd, wmEndSession, 0, endSessionCloseApp)
	if valid, _, _ := isWindow.Call(hwnd); valid == 0 {
		t.Fatal("WM_ENDSESSION with wParam=0 unexpectedly destroyed the window")
	}

	// Confirmed session / Restart Manager shutdown (wParam=1) must destroy the
	// window without asking OnCloseRequest.
	sendMessage.Call(hwnd, wmEndSession, 1, endSessionCloseApp)
	if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
		t.Fatal("WM_ENDSESSION with wParam=1 left the window alive")
	}
	if got := closed.Load(); got != 1 {
		t.Fatalf("OnClosed count = %d, want 1", got)
	}
	if got := closeRequests.Load(); got != 0 {
		t.Fatalf("OnCloseRequest count = %d, want 0", got)
	}
	if application.windows != 0 {
		t.Fatalf("application.windows = %d, want 0", application.windows)
	}
	if hasQueuedQuit() {
		t.Fatal("destroying a window outside GetMessageW left a stray WM_QUIT in the thread queue")
	}
}

// A tray application's hidden status window is also a top-level window and may
// receive WM_QUERYENDSESSION / WM_ENDSESSION when all normal windows are hidden.
func TestStatusWindowEndSessionClosesApplicationWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, instance, unregister := registerSessionTestClass(t, "VivaEndSessionStatusTest")
	defer unregister()

	var closeRequests, closed atomic.Int32
	application := &windowsApplication{className: className, instance: instance}
	_, hwnd := openHiddenTestWindow(t, application, className, instance, platform.Config{
		OnCloseRequest: func(allow func()) {
			closeRequests.Add(1)
		},
		OnClosed: func() {
			closed.Add(1)
		},
	})
	defer func() {
		if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
			destroyWindow.Call(hwnd)
		}
	}()

	if err := application.ensureStatusWindow(); err != nil {
		t.Fatalf("ensure status window: %v", err)
	}
	defer application.closeStatus()

	statusHWND := application.status.window
	const endSessionCloseApp = 0x00000001
	if reply, _, _ := sendMessage.Call(statusHWND, wmQueryEndSession, 0, endSessionCloseApp); reply != 1 {
		t.Fatalf("status WM_QUERYENDSESSION reply = %d, want 1", reply)
	}

	sendMessage.Call(statusHWND, wmEndSession, 0, endSessionCloseApp)
	if valid, _, _ := isWindow.Call(hwnd); valid == 0 {
		t.Fatal("status WM_ENDSESSION with wParam=0 closed the window")
	}

	sendMessage.Call(statusHWND, wmEndSession, 1, endSessionCloseApp)
	if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
		t.Fatal("status WM_ENDSESSION with wParam=1 did not close the application window")
	}
	if got := closed.Load(); got != 1 || closeRequests.Load() != 0 || application.windows != 0 {
		t.Fatalf("after status WM_ENDSESSION: closed=%d closeRequests=%d windows=%d, want 1/0/0",
			closed.Load(), closeRequests.Load(), application.windows)
	}
}

// When another thread or process sends WM_CLOSE or WM_ENDSESSION synchronously
// (as Restart Manager's RmShutdown does), Win32 dispatches it directly while
// the UI thread is blocked inside GetMessageW. Destroying the last window must
// wake GetMessageW so the event loop exits instead of hanging headless.
func TestSynchronousShutdownMessagesWakeBlockedGetMessage(t *testing.T) {
	const endSessionCloseApp = 0x00000001
	for _, tc := range []struct {
		name          string
		blockCloseReq bool
		sendMsg       uintptr
		sendWParam    uintptr
		sendLParam    uintptr
		wantCloseReqs int32
	}{
		{
			name:    "synchronous WM_CLOSE on plain window",
			sendMsg: wmClose,
		},
		{
			name:          "synchronous WM_ENDSESSION on close-to-tray window",
			blockCloseReq: true,
			sendMsg:       wmEndSession,
			sendWParam:    1,
			sendLParam:    endSessionCloseApp,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hwndCh := make(chan uintptr, 1)
			doneCh := make(chan error, 1)
			var closeRequests, closed atomic.Int32
			var strayQuit atomic.Bool

			go func() {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()

				className, instance, unregister := registerSessionTestClass(t, "VivaSyncWakeTest_"+tc.name)
				defer unregister()

				application := &windowsApplication{className: className, instance: instance}
				cfg := platform.Config{
					OnClosed: func() {
						closed.Add(1)
					},
				}
				if tc.blockCloseReq {
					cfg.OnCloseRequest = func(allow func()) {
						closeRequests.Add(1)
					}
				}
				_, hwnd := openHiddenTestWindow(t, application, className, instance, cfg)
				hwndCh <- hwnd

				var event message
				for application.windows > 0 {
					application.inGetMessage = true
					received, _, messageErr := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
					application.inGetMessage = false
					if int32(received) == -1 {
						application.closeAll()
						doneCh <- messageErr
						return
					}
					if received == 0 {
						break
					}
					application.dispatch(&event)
				}
				strayQuit.Store(hasQueuedQuit())
				doneCh <- nil
			}()

			hwnd := <-hwndCh
			// Give the UI thread a moment to enter GetMessageW.
			time.Sleep(30 * time.Millisecond)

			sendMessage.Call(hwnd, tc.sendMsg, tc.sendWParam, tc.sendLParam)

			select {
			case err := <-doneCh:
				if err != nil {
					t.Fatalf("event loop returned error: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("event loop hung in GetMessageW after synchronous shutdown destroyed the last window")
			}

			if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
				t.Fatal("window was still valid after shutdown")
			}
			if got := closed.Load(); got != 1 {
				t.Fatalf("OnClosed count = %d, want 1", got)
			}
			if got := closeRequests.Load(); got != tc.wantCloseReqs {
				t.Fatalf("OnCloseRequest count = %d, want %d", got, tc.wantCloseReqs)
			}
			if strayQuit.Load() {
				t.Fatal("event loop exited with a stray WM_QUIT left in the thread queue")
			}
		})
	}
}
