//go:build windows

package windows

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestPromisedFileDragKeepsTheWindowResponsiveDuringASlowDrop(t *testing.T) {
	state, closeWindow := openDropWindow(t, false, make(chan platform.FileDropEvent, 1))
	defer closeWindow()
	listed := make(chan struct{})
	keyboard := make(chan struct{}, 1)
	allowList := make(chan struct{})
	copied := make(chan string, 1)
	complete := make(chan error, 1)
	files := []platform.FilePromise{{Name: "models", Directory: true, List: func() ([]platform.FilePromise, error) {
		close(listed)
		<-allowList
		return []platform.FilePromise{{Name: "tile.glb", Size: 3, Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("glb")), nil }}}, nil
	}}}
	// Simulate a synchronous target that requests the tree after button-up and
	// holds Drop open until it has read the last stream.
	state.application.Post(func() {
		state.config.OnKey = func(platform.KeyEvent) (platform.Frame, error) { keyboard <- struct{}{}; return platform.Frame{}, nil }
		complete <- state.dragPromises(files, func(data *fileDataObject, source *fileDropSource) uintptr {
			if got := sourceQueryContinueDrag(uintptr(unsafe.Pointer(source)), 0, 0); got != dragdropSDrop {
				return eFail
			}
			format := contentsFormat(fileContentsFormat(), 1)
			var medium storageMedium
			status := data.promiseGetData(format, uintptr(unsafe.Pointer(&medium)))
			if status != sOK {
				return status
			}
			defer releaseStgMedium.Call(uintptr(unsafe.Pointer(&medium)))
			var bytes [3]byte
			var n uint32
			status = comCall3(medium.Handle, 3, uintptr(unsafe.Pointer(&bytes[0])), 3, uintptr(unsafe.Pointer(&n)))
			if status != sOK || n != 3 {
				return eFail
			}
			copied <- string(bytes[:])
			return dragdropSDrop
		})
	})
	select {
	case <-listed:
	case err := <-complete:
		t.Fatalf("drag ended before listing: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("folder was never requested")
	}
	posted := make(chan struct{})
	state.application.Post(func() { close(posted) })
	postMessage.Call(state.window, wmKeyDown, 0x25, 0) // VK_LEFT after releasing the drag
	var gotPost, gotKey bool
	select {
	case <-posted:
		gotPost = true
	case <-time.After(3 * time.Second):
	}
	select {
	case <-keyboard:
		gotKey = true
	case <-time.After(3 * time.Second):
	}
	close(allowList)
	select {
	case err := <-complete:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("drop never finished")
	}
	if !gotPost || !gotKey {
		t.Fatalf("while Drop waited: posted work ran = %v, keyboard delivered = %v", gotPost, gotKey)
	}
	if body := <-copied; body != "glb" {
		t.Fatalf("copied %q", body)
	}
}

func TestPromisedFileDragCanReportAFolderErrorAfterCancel(t *testing.T) {
	state, closeWindow := openDropWindow(t, false, make(chan platform.FileDropEvent, 1))
	defer closeWindow()
	listErr := errors.New("read directory failed")
	listed := 0
	files := []platform.FilePromise{{Name: "models", Directory: true, List: func() ([]platform.FilePromise, error) { listed++; return nil, listErr }}}
	complete := make(chan error, 1)
	state.application.Post(func() {
		err := state.dragPromises(files, func(_ *fileDataObject, source *fileDropSource) uintptr {
			return sourceQueryContinueDrag(uintptr(unsafe.Pointer(source)), 1, 1)
		})
		if err != nil || listed != 0 {
			complete <- errors.New("cancel did not end the drag without listing")
			return
		}
		err = state.dragPromises(files, func(data *fileDataObject, _ *fileDropSource) uintptr {
			var medium storageMedium
			return data.promiseGetData(descriptorFormat(fileGroupDescriptorFormat()), uintptr(unsafe.Pointer(&medium)))
		})
		complete <- err
	})
	select {
	case err := <-complete:
		if !errors.Is(err, listErr) || listed != 1 {
			t.Fatalf("after cancel and a second drag: lists %d, error %v", listed, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the next drag never finished")
	}
}

func TestPromisedFileDragStreamsAndEnumeratorsKeepTheirApartment(t *testing.T) {
	data, object := newPromiseObject(t, promiseFixture(t))
	released := false
	data.promise.apartment = true
	data.promise.released = func() { released = true }
	stream := data.promise.newStream(data, 0)
	var enum uintptr
	dataEnumFormatEtc(object, dataDirGet, uintptr(unsafe.Pointer(&enum)))
	dataRelease(object)
	if released {
		t.Fatal("the drag apartment ended with a stream and enumerator outstanding")
	}
	enumRelease(enum)
	if released {
		t.Fatal("the drag apartment ended with a stream outstanding")
	}
	streamRelease(uintptr(unsafe.Pointer(stream)))
	if !released {
		t.Fatal("the last stream did not release its apartment")
	}
}

func TestPromisedFileDragReportsAnOverLimitFolderToTheSource(t *testing.T) {
	state, closeWindow := openDropWindow(t, false, make(chan platform.FileDropEvent, 1))
	defer closeWindow()
	files := []platform.FilePromise{{Name: "models", Directory: true, List: func() ([]platform.FilePromise, error) {
		children := make([]platform.FilePromise, platform.MaxClipboardFiles)
		for i := range children {
			children[i] = platform.FilePromise{Name: strconv.Itoa(i), Open: func() (io.ReadCloser, error) { return nil, errors.New("file content was requested") }}
		}
		return children, nil
	}}}
	done := make(chan error, 1)
	state.application.Post(func() {
		done <- state.dragPromises(files, func(data *fileDataObject, _ *fileDropSource) uintptr {
			var medium storageMedium
			return data.promiseGetData(descriptorFormat(fileGroupDescriptorFormat()), uintptr(unsafe.Pointer(&medium)))
		})
	})
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), strconv.Itoa(platform.MaxClipboardFiles)) {
			t.Fatalf("over-limit directory: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("over-limit drag did not finish")
	}
}

func TestPromisedFileDragDoesNotCancelTheNextGesture(t *testing.T) {
	state, closeWindow := openDropWindow(t, false, make(chan platform.FileDropEvent, 1))
	defer closeWindow()
	roots := promiseFixture(t)
	firstReleased := make(chan struct{})
	secondStarted := make(chan struct{})
	stopFirst := make(chan struct{})
	stopSecond := make(chan struct{})
	finished := make(chan error, 2)
	canceled := 0
	state.application.Post(func() {
		state.config.OnPointer = func(event platform.PointerEvent) (platform.Frame, error) {
			if event.Kind == platform.PointerCancel {
				canceled++
			}
			return platform.Frame{}, nil
		}
		finished <- state.dragPromises(roots, func(_ *fileDataObject, source *fileDropSource) uintptr {
			sourceQueryContinueDrag(uintptr(unsafe.Pointer(source)), 0, 0)
			close(firstReleased)
			<-stopFirst
			return dragdropSDrop
		})
	})
	select {
	case <-firstReleased:
	case err := <-finished:
		t.Fatalf("first drag ended before release: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("first release not delivered")
	}
	state.application.Post(func() {
		finished <- state.dragPromises(roots, func(_ *fileDataObject, _ *fileDropSource) uintptr {
			close(secondStarted)
			<-stopSecond
			return dragdropSCancel
		})
	})
	select {
	case <-secondStarted:
	case err := <-finished:
		t.Fatalf("first or second drag ended early: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the next drag could not start during the copy")
	}
	close(stopFirst)
	seen := make(chan int, 1)
	state.application.Post(func() { seen <- canceled })
	select {
	case n := <-seen:
		if n != 1 {
			t.Errorf("previous copy cancelled %d presses, want one", n)
		}
	case <-time.After(10 * time.Second):
		t.Error("source stopped dispatching during second drag")
	}
	close(stopSecond)
	for range 2 {
		select {
		case err := <-finished:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("gesture did not return")
		}
	}
	if canceled != 2 {
		t.Fatalf("got %d pointer cancellations for two gestures", canceled)
	}
}
