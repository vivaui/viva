//go:build linux && !android

package linux

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// testGDKEvent has the prefix GDK reads from a selection request event: its type and window.
type testGDKEvent struct {
	typ    gdkEventType
	_      [4]byte
	window uintptr
}

type gtkDragFixture struct {
	g            *gtkLibrary
	app          *gtkApplication
	w            *gtkWindow
	arena        []byte
	eventAt      int
	posted       chan uintptr
	beginContext uintptr
	sourceWindow uintptr
	nextCopy     uintptr

	copied, freed, put, forwarded []uintptr
	cancelled                     []uintptr
	targetName                    string
	targetFlags                   uint32
	targetCount                   int32
	targetList                    uintptr
	begins                        int
	unrefs                        []uintptr
	dragWidget                    uintptr
	dragActions, dragButton       int32
	selectionAtom                 uintptr
	selectionFormat               int32
	selectionBytes                []byte
	selectionSet                  bool
}

func newGTKDragFixture(t *testing.T) *gtkDragFixture {
	t.Helper()
	f := &gtkDragFixture{
		posted:        make(chan uintptr, 4),
		beginContext:  0x55,
		sourceWindow:  0x88,
		targetList:    0x44,
		selectionAtom: 0x777,
	}
	g := &gtkLibrary{}
	g.idleAdd = func(function, data uintptr) uint32 {
		f.posted <- data
		return 1
	}
	g.targetListNew = func(targets uintptr, count int32) uintptr {
		f.targetCount = count
		if targets != 0 && count > 0 {
			f.targetName, f.targetFlags = readGTKTargetEntry(targets)
		}
		return f.targetList
	}
	g.targetListUnref = func(list uintptr) { f.unrefs = append(f.unrefs, list) }
	g.dragBegin = func(widget, targets uintptr, actions, button int32, event uintptr, x, y int32) uintptr {
		f.begins++
		f.dragWidget, f.dragActions, f.dragButton = widget, actions, button
		if targets != f.targetList || event != 0 || x != -1 || y != -1 {
			t.Errorf("gtk_drag_begin_with_coordinates(%#x, %#x, actions=%d, button=%d, event=%#x, x=%d, y=%d)",
				widget, targets, actions, button, event, x, y)
		}
		return f.beginContext
	}
	g.dragCancel = func(context uintptr) { f.cancelled = append(f.cancelled, context) }
	g.gdkDragContextGetSourceWindow = func(context uintptr) uintptr { return f.sourceWindow }
	g.gdkEventGetWindow = func(event uintptr) uintptr {
		return *(*uintptr)(unsafe.Add(unsafePointer(event), 8))
	}
	g.gdkEventCopy = func(event uintptr) uintptr {
		f.copied = append(f.copied, event)
		f.nextCopy++
		return 0x1000 + f.nextCopy
	}
	g.gdkEventFree = func(event uintptr) { f.freed = append(f.freed, event) }
	g.gdkEventPut = func(event uintptr) { f.put = append(f.put, event) }
	g.gtkMainDoEvent = func(event uintptr) { f.forwarded = append(f.forwarded, event) }
	g.atomIntern = func(name *byte, onlyIfExists int32) uintptr {
		if got := cStringAt(name); got != "text/uri-list" {
			t.Errorf("atomIntern(%q, %d), want text/uri-list", got, onlyIfExists)
		}
		return f.selectionAtom
	}
	g.selectionDataSet = func(data, target uintptr, format int32, bytes *byte, length int32) {
		f.selectionSet = true
		f.selectionBytes = append(f.selectionBytes[:0], unsafe.Slice(bytes, int(length))...)
		if target != f.selectionAtom || format != 8 {
			t.Errorf("gtk_selection_data_set(target=%#x, format=%d), want %#x, 8", target, format, f.selectionAtom)
		}
	}
	arena, err := syscall.Mmap(-1, 0, 4<<10, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		t.Fatalf("mmap fake GDK events: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(arena) })
	f.arena = arena
	f.g = g
	f.app = &gtkApplication{g: g, windows: map[uintptr]*gtkWindow{}}
	f.w = &gtkWindow{app: f.app, g: g, id: 1, area: 2}
	f.app.windows[f.w.id] = f.w
	return f
}

// readGTKTargetEntry reads the GtkTargetEntry the shell built. The entry and
// its target name are Go memory during the call; the C-shaped callback only
// hands their address back as a uintptr, which checkptr cannot follow.
//
//go:nocheckptr
func readGTKTargetEntry(address uintptr) (string, uint32) {
	entry := (*gtkTargetEntry)(unsafe.Add(unsafe.Pointer(nil), address))
	var name []byte
	for offset := uintptr(0); entry.target != 0; offset++ {
		b := *(*byte)(unsafe.Add(unsafe.Pointer(nil), entry.target+offset))
		if b == 0 {
			break
		}
		name = append(name, b)
	}
	return string(name), entry.flags
}

// newEvent writes a selection request or another GDK event into memory outside
// the Go heap, as GDK hands events to the shell.
func (f *gtkDragFixture) newEvent(t *testing.T, typ gdkEventType, window uintptr) uintptr {
	t.Helper()
	offset := f.eventAt
	f.eventAt += 16
	if f.eventAt > len(f.arena) {
		t.Fatal("the fake GDK event arena is full")
	}
	event := (*testGDKEvent)(unsafe.Add(unsafe.Pointer(&f.arena[0]), offset))
	*event = testGDKEvent{typ: typ, window: window}
	return uintptr(unsafe.Pointer(event))
}

func (f *gtkDragFixture) runPosted(t *testing.T) {
	t.Helper()
	select {
	case id := <-f.posted:
		function := f.app.tasks.take(id)
		if function == nil {
			t.Fatal("the posted task was gone")
		}
		function()
	case <-time.After(5 * time.Second):
		t.Fatal("the posted task never reached the loop")
	}
}

func (f *gtkDragFixture) startPromise(t *testing.T, promise platform.FilePromise) *gtkFileDrag {
	t.Helper()
	err := f.w.startFileDragOut(nil, []platform.FilePromise{promise})
	if err != nil {
		t.Fatalf("start promised file drag: %v", err)
	}
	drag := f.app.sourceDrag
	if drag == nil {
		t.Fatal("the promised file drag did not become active")
	}
	if f.begins != 0 {
		t.Fatal("the drag started before the idle turn after the pointer press")
	}
	if f.targetName != "text/uri-list" || f.targetFlags != 4 || f.targetCount != 1 {
		t.Fatalf("drag targets = %q flags=%#x count=%d, want text/uri-list for other apps", f.targetName, f.targetFlags, f.targetCount)
	}
	f.runPosted(t)
	if drag.context != f.beginContext || drag.sourceWindow != f.sourceWindow || !drag.stagingStarted {
		t.Fatalf("started drag context=%#x source=%#x stagingStarted=%t", drag.context, drag.sourceWindow, drag.stagingStarted)
	}
	// GDK_ACTION_COPY is 1 << 1; GDK_ACTION_DEFAULT would make the compositor see no action.
	if f.dragWidget != f.w.area || f.dragActions != 2 || f.dragButton != 1 {
		t.Fatalf("drag began on widget %#x actions=%#x button=%d, want area %#x, copy, 1", f.dragWidget, f.dragActions, f.dragButton, f.w.area)
	}
	if len(f.unrefs) != 1 || f.unrefs[0] != f.targetList {
		t.Fatalf("target lists unref'd = %v, want %#x", f.unrefs, f.targetList)
	}
	return drag
}

func TestGTKFileDragPromiseWaitsForStaging(t *testing.T) {
	f := newGTKDragFixture(t)
	opened := make(chan struct{})
	release := make(chan struct{})
	promise := platform.FilePromise{Name: "报告.txt", Size: 5, Open: func() (io.ReadCloser, error) {
		close(opened)
		<-release
		return io.NopCloser(strings.NewReader("hello")), nil
	}}
	drag := f.startPromise(t, promise)
	dir := drag.staging
	t.Cleanup(func() { os.RemoveAll(dir) })

	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("staging never read the promise")
	}
	if drag.ready {
		t.Fatal("the promised drag was ready before its content was staged")
	}

	// The target's selection request arrives while the promise is still
	// staging. It is held as a copied GDK event, not forwarded to GTK, so the
	// main loop stays free.
	requestPtr := f.newEvent(t, gdkSelectionRequest, f.sourceWindow)
	if !f.app.deferFileDragEvent(requestPtr) {
		t.Fatal("the target's selection request was not held while staging")
	}
	if len(f.copied) != 1 || f.copied[0] != requestPtr || len(f.put) != 0 || len(f.forwarded) != 0 {
		t.Fatalf("after holding request: copied=%v put=%v forwarded=%v", f.copied, f.put, f.forwarded)
	}
	if drag.deferred[0] != 0x1001 {
		t.Fatalf("held copy = %#x, want 0x1001", drag.deferred[0])
	}

	// Selection requests for other objects, and other events on the drag
	// window, still go straight to GTK.
	if f.app.deferFileDragEvent(f.newEvent(t, gdkSelectionRequest, f.sourceWindow+1)) {
		t.Fatal("a selection request for another window was held")
	}
	if f.app.deferFileDragEvent(f.newEvent(t, gdkMotionNotify, f.sourceWindow)) {
		t.Fatal("a non-selection event was held")
	}
	f.w.sourceDataGet(drag.context, 0xAAAA, 0)
	if f.selectionSet {
		t.Fatal("drag-data-get answered before the promised files were staged")
	}

	// The staging goroutine posts completion to the loop, which releases the
	// selection request back to GDK.
	close(release)
	f.runPosted(t)
	if !drag.ready || drag.failed || !drag.staged {
		t.Fatalf("after staging: ready=%t failed=%t staged=%t", drag.ready, drag.failed, drag.staged)
	}
	if len(f.put) != 1 || f.put[0] != 0x1001 || len(drag.deferred) != 0 {
		t.Fatalf("released requests = %v deferred=%v, want copy 0x1001", f.put, drag.deferred)
	}
	body, err := os.ReadFile(drag.uris[0])
	if err != nil || string(body) != "hello" {
		t.Fatalf("staged file = %q, %v; want hello", body, err)
	}

	// Once released, the request is forwarded; GTK answers it through
	// drag-data-get with the URI list of the staged files.
	if f.app.deferFileDragEvent(requestPtr) {
		t.Fatal("the released request was held again")
	}
	f.w.sourceDataGet(drag.context, 0xAAAA, 0)
	if !f.selectionSet || !drag.delivered {
		t.Fatalf("after data get: set=%t delivered=%t", f.selectionSet, drag.delivered)
	}
	want := platform.FileURIList(drag.uris)
	if !bytes.Equal(f.selectionBytes, want) {
		t.Fatalf("drag-data-get gave %q, want %q", f.selectionBytes, want)
	}

	f.w.sourceDragEnd(drag.context)
	if f.app.sourceDrag != nil || drag.active {
		t.Fatal("drag-end did not clear the source drag")
	}
	if _, err := os.Stat(drag.uris[0]); err != nil {
		t.Fatalf("the delivered staging file was removed before the target could copy it: %v", err)
	}
}

func TestGTKFileDragPromiseFailureReleasesRequestEmpty(t *testing.T) {
	f := newGTKDragFixture(t)
	opened := make(chan struct{})
	release := make(chan struct{})
	promise := platform.FilePromise{Name: "报告.txt", Open: func() (io.ReadCloser, error) {
		close(opened)
		<-release
		return nil, errors.New("remote file unavailable")
	}}
	drag := f.startPromise(t, promise)
	dir := drag.staging

	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("staging never opened the promise")
	}
	if !f.app.deferFileDragEvent(f.newEvent(t, gdkSelectionRequest, f.sourceWindow)) {
		t.Fatal("the target's selection request was not held while staging")
	}
	close(release)
	f.runPosted(t)
	if drag.ready || !drag.failed || !drag.staged {
		t.Fatalf("after failed staging: ready=%t failed=%t staged=%t", drag.ready, drag.failed, drag.staged)
	}
	if len(f.put) != 1 || f.put[0] != 0x1001 {
		t.Fatalf("released requests = %v, want 0x1001", f.put)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the failed staging directory still exists: %v", err)
	}
	f.w.sourceDataGet(drag.context, 0xAAAA, 0)
	if f.selectionSet {
		t.Fatalf("drag-data-get answered %q for a failed promise", f.selectionBytes)
	}
	f.w.sourceDragEnd(drag.context)
	if drag.active || f.app.sourceDrag != nil {
		t.Fatal("drag-end did not clear the failed drag")
	}
}

func TestGTKFileDragCancelWhileStagingCleansUp(t *testing.T) {
	f := newGTKDragFixture(t)
	opened := make(chan struct{})
	release := make(chan struct{})
	promise := platform.FilePromise{Name: "报告.txt", Open: func() (io.ReadCloser, error) {
		close(opened)
		<-release
		return io.NopCloser(strings.NewReader("late")), nil
	}}
	drag := f.startPromise(t, promise)
	dir := drag.staging

	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("staging never opened the promise")
	}
	if !f.app.deferFileDragEvent(f.newEvent(t, gdkSelectionRequest, f.sourceWindow)) {
		t.Fatal("the target's selection request was not held while staging")
	}
	f.w.sourceDragEnd(drag.context)
	if drag.active || f.app.sourceDrag != nil || len(drag.deferred) != 0 {
		t.Fatalf("after cancel: active=%t source=%v deferred=%v", drag.active, f.app.sourceDrag, drag.deferred)
	}
	if len(f.freed) != 1 || f.freed[0] != 0x1001 {
		t.Fatalf("freed request events = %v, want 0x1001", f.freed)
	}

	// The staging callback still arrives after the drag was cancelled; it must
	// neither revive the drag nor leave its files behind.
	close(release)
	f.runPosted(t)
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the cancelled staging directory still exists: %v", err)
	}
	if f.app.sourceDrag != nil || drag.ready || drag.delivered {
		t.Fatalf("cancel was undone: source=%v ready=%t delivered=%t", f.app.sourceDrag, drag.ready, drag.delivered)
	}
}

func TestGTKFileDragOfExistingPaths(t *testing.T) {
	f := newGTKDragFixture(t)
	paths := []string{"/tmp/报告.txt"}
	if err := f.w.startFileDragOut(paths, nil); err != nil {
		t.Fatalf("start path drag: %v", err)
	}
	f.runPosted(t)
	drag := f.app.sourceDrag
	if drag == nil || !drag.ready || drag.staging != "" || drag.context != f.beginContext {
		t.Fatalf("path drag = %+v, want ready without staging", drag)
	}
	if f.app.deferFileDragEvent(f.newEvent(t, gdkSelectionRequest, f.sourceWindow)) {
		t.Fatal("a path drag held an already answerable selection request")
	}
	if err := f.w.startFileDragOut(paths, nil); err == nil {
		t.Fatal("a second file drag started while one was active")
	}
	f.w.sourceDataGet(drag.context, 0xAAAA, 0)
	if !f.selectionSet || !drag.delivered {
		t.Fatalf("path drag data: set=%t delivered=%t", f.selectionSet, drag.delivered)
	}
	if want := platform.FileURIList(paths); !bytes.Equal(f.selectionBytes, want) {
		t.Fatalf("drag-data-get gave %q, want %q", f.selectionBytes, want)
	}
	f.w.sourceDragEnd(drag.context)
	if f.app.sourceDrag != nil || drag.active {
		t.Fatal("drag-end did not clear the path drag")
	}
}

func TestGTKFileDragStartFailureCleansUp(t *testing.T) {
	f := newGTKDragFixture(t)
	existing := map[string]bool{}
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), dragStagingPrefix) {
			existing[entry.Name()] = true
		}
	}
	f.beginContext = 0
	promise := platform.FilePromise{Name: "报告.txt", Open: func() (io.ReadCloser, error) {
		t.Error("staging ran for a drag GTK did not start")
		return nil, errors.New("unexpected")
	}}
	if err := f.w.startFileDragOut(nil, []platform.FilePromise{promise}); err != nil {
		t.Fatalf("start file drag: %v", err)
	}
	if f.begins != 0 || f.app.sourceDrag == nil {
		t.Fatal("the drag did not wait for its idle turn")
	}
	f.runPosted(t)
	if f.begins != 1 || f.app.sourceDrag != nil {
		t.Fatalf("begins=%d source=%v, want one failed start and no active drag", f.begins, f.app.sourceDrag)
	}
	if len(f.unrefs) != 1 || f.unrefs[0] != f.targetList {
		t.Fatalf("target lists unref'd = %v, want %#x", f.unrefs, f.targetList)
	}
	select {
	case <-f.posted:
		t.Fatal("staging reported completion for a drag GTK did not start")
	case <-time.After(20 * time.Millisecond):
	}
	entries, err = os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), dragStagingPrefix) && !existing[entry.Name()] {
			t.Fatalf("a failed start left staging directory %s behind", entry.Name())
		}
	}
}

func TestGTKFileDragCancelledBeforeStart(t *testing.T) {
	f := newGTKDragFixture(t)
	opened := false
	promise := platform.FilePromise{Name: "报告.txt", Open: func() (io.ReadCloser, error) {
		opened = true
		return io.NopCloser(strings.NewReader("late")), nil
	}}
	if err := f.w.startFileDragOut(nil, []platform.FilePromise{promise}); err != nil {
		t.Fatal(err)
	}
	drag := f.app.sourceDrag
	if drag == nil || drag.staging == "" {
		t.Fatalf("drag = %+v, want staged promise waiting for its idle turn", drag)
	}
	staging := drag.staging
	f.w.cancelFileDrag()
	if drag.active || f.app.sourceDrag != nil {
		t.Fatalf("cancel before start: active=%t source=%v", drag.active, f.app.sourceDrag)
	}
	if _, err := os.Stat(staging); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled drag left staging directory: %v", err)
	}
	f.runPosted(t)
	if f.begins != 0 || opened {
		t.Fatalf("cancelled drag began=%d opened=%t, want neither", f.begins, opened)
	}
	if len(f.unrefs) != 1 || f.unrefs[0] != f.targetList {
		t.Fatalf("target lists unref'd = %v, want %#x", f.unrefs, f.targetList)
	}
}
