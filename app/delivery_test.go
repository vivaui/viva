package app

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// queuedHost is a loop that runs what is posted to it when the test says so.
type queuedHost struct {
	mu      sync.Mutex
	pending []func()
}

func (host *queuedHost) OpenWindow(Config, *gfx.Canvas, func()) (WindowControl, error) {
	return nil, errors.New("app: no windows in this test")
}
func (host *queuedHost) AddStatusItem(StatusItemConfig) (StatusItemControl, error) {
	return nil, errors.New("app: no status items in this test")
}
func (host *queuedHost) SetDockBadge(string) {}
func (host *queuedHost) SetProgress(float32) {}
func (host *queuedHost) Quit()               {}

func (host *queuedHost) Post(fn func()) {
	host.mu.Lock()
	host.pending = append(host.pending, fn)
	host.mu.Unlock()
}

// run runs what was posted before it was called, as one turn of a loop does.
func (host *queuedHost) run() {
	host.mu.Lock()
	batch := host.pending
	host.pending = nil
	host.mu.Unlock()
	for _, fn := range batch {
		fn()
	}
}

func (host *queuedHost) asked() int {
	host.mu.Lock()
	defer host.mu.Unlock()
	return len(host.pending)
}

// Updates reach the application's thread in the order they were posted, and
// not on the goroutine that posted them. An application that has ended takes
// no more.
func TestDeliveryRunsUpdatesOnTheApplicationThread(t *testing.T) {
	host := &queuedHost{}
	application := &Application{host: host}
	delivery := application.Delivery()
	ran := 0
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if !delivery.Post(func() { ran++ }) {
				t.Error("a running application refused an update")
			}
		})
	}
	wg.Wait()
	if ran != 0 {
		t.Fatal("an update ran on the posting goroutine")
	}
	if host.asked() != 1 {
		t.Fatalf("the loop was asked to drain %d times for one batch", host.asked())
	}
	host.run()
	if ran != 8 {
		t.Fatalf("%d of 8 updates ran", ran)
	}
	if delivery.Post(nil) {
		t.Fatal("a nil update was accepted")
	}
	var stopped *Application
	if stopped.Delivery().Post(func() { t.Error("an application that is not running ran work") }) {
		t.Fatal("an application that is not running accepted an update")
	}
	application.closeDelivery()
	if delivery.Post(func() { t.Error("an update ran after the application ended") }) {
		t.Fatal("Post accepted an update after the application ended")
	}
	host.run()
}

// A loop that cannot keep up is refused updates past the limit instead of
// holding an unbounded backlog, and takes them again once it has drained.
func TestDeliveryIsBounded(t *testing.T) {
	host := &queuedHost{}
	delivery := (&Application{host: host}).Delivery()
	ran := 0
	for range PostLimit {
		if !delivery.Post(func() { ran++ }) {
			t.Fatal("an update under the limit was refused")
		}
	}
	if delivery.Post(func() { ran++ }) {
		t.Fatal("an update past the limit was accepted")
	}
	host.run()
	if ran != PostLimit || !delivery.Post(func() { ran++ }) {
		t.Fatalf("ran %d of %d, and the drained queue must take updates again", ran, PostLimit)
	}
}

// A Latest keeps the newest update for its place, where the one it replaced
// would have run, and never fails for a full queue.
func TestDeliveryLatestKeepsTheNewestForItsPlace(t *testing.T) {
	host := &queuedHost{}
	delivery := (&Application{host: host}).Delivery()
	first, second := delivery.NewLatest(), delivery.NewLatest()
	var order []string
	delivery.PostLatest(first, func() { order = append(order, "a1") })
	delivery.Post(func() { order = append(order, "b") })
	delivery.PostLatest(first, func() { order = append(order, "a2") })
	delivery.PostLatest(second, func() { order = append(order, "c") })
	delivery.PostLatest(second, func() { order = append(order, "c2") })
	if host.asked() != 1 {
		t.Fatal("replacing an update asked the loop to drain again")
	}
	host.run()
	if want := []string{"a2", "b", "c2"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}

	for range PostLimit {
		delivery.Post(func() {})
	}
	ran := 0
	delivery.PostLatest(first, func() { ran++ })
	if delivery.Post(func() {}) {
		t.Fatal("an update past the limit was accepted")
	}
	host.run()
	if ran != 1 {
		t.Fatal("a snapshot was lost to a full queue")
	}
}

// A released Latest takes its waiting update with it.
func TestDeliveryReleasedLatestDropsItsUpdate(t *testing.T) {
	host := &queuedHost{}
	delivery := (&Application{host: host}).Delivery()
	slot := delivery.NewLatest()
	ran := 0
	delivery.PostLatest(slot, func() { ran++ })
	slot.Release()
	host.run()
	if ran != 0 {
		t.Fatal("a released place's update ran")
	}
	delivery.PostLatest(slot, func() { ran++ })
	host.run()
	if ran != 0 {
		t.Fatal("a released place accepted an update")
	}
}

// A drain runs what was queued when it began: an update posted from an update
// waits for the next one, so a backlog cannot keep the thread from painting.
func TestDeliveryRunsWhatWasQueuedWhenTheWakeBegan(t *testing.T) {
	host := &queuedHost{}
	delivery := (&Application{host: host}).Delivery()
	var order []string
	delivery.Post(func() {
		order = append(order, "first")
		delivery.Post(func() { order = append(order, "second") })
	})
	host.run()
	if want := []string{"first"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	host.run()
	if want := []string{"first", "second"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

// A window's Delivery runs its updates on the window thread, before OnWake and
// the repaint they asked for, and not on the goroutine. A window that has
// closed takes no more.
func TestWindowDeliveryRunsUpdatesBeforeOnWakeUntilItCloses(t *testing.T) {
	delivery := new(Delivery)
	if delivery.Post(func() { t.Error("an update posted before the window opened ran") }) {
		t.Fatal("Post accepted an update before the window opened")
	}
	status, painted, order := "", "", []string{}
	driver, err := NewDriver(Config{
		Delivery: delivery,
		OnWake:   func() { order = append(order, "wake:"+status) },
		Paint:    func(*gfx.Canvas, gfx.Size) { painted = status },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if !delivery.Post(func() { status += "x" }) {
				t.Error("a live window refused an update")
			}
		})
	}
	wg.Wait()
	if status != "" {
		t.Fatal("an update ran on the posting goroutine")
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if status != "xxxxxxxx" || painted != status || len(order) != 1 || order[0] != "wake:"+status {
		t.Fatalf("status %q painted %q wakes %v: want every update applied before OnWake and the paint", status, painted, order)
	}
	driver.Close()
	if delivery.Post(func() { t.Error("an update ran after the window closed") }) {
		t.Fatal("Post accepted an update after the window closed")
	}
}

// failingWindowHost keeps the config of a window it could not open, as a
// platform that bound its waker before it failed does.
type failingWindowHost struct {
	queuedHost
	config Config
}

func (host *failingWindowHost) OpenWindow(config Config, _ *gfx.Canvas, _ func()) (WindowControl, error) {
	host.config = config
	return nil, errors.New("app: no windows in this test")
}

// A window that could not be opened ends the Delivery it was given and itself,
// as a closed window does: nothing waits for a loop that does not exist, and a
// redraw that still arrives runs nothing of the window's.
func TestWindowThatNeverOpenedEndsItsDelivery(t *testing.T) {
	host := &failingWindowHost{}
	delivery := new(Delivery)
	woke := 0
	config := Config{Delivery: delivery, OnWake: func() { woke++ }}
	if _, err := (&Application{host: host}).OpenWindow(config, nil); err == nil {
		t.Fatal("the host opened a window it has none of")
	}
	if delivery.Post(func() { t.Error("an update ran for a window that never opened") }) {
		t.Fatal("Post accepted an update for a window that never opened")
	}
	if delivery.NewLatest() != nil {
		t.Fatal("an ended Delivery registered a Latest")
	}
	host.config.OnWake()
	if woke != 0 {
		t.Fatalf("OnWake ran %d times for a window that never opened", woke)
	}
}

// A Delivery that ended with its window is not a mistake for the next one:
// the window opens with none, and nothing is accepted for it. The next window
// after that is given one that ended just the same.
func TestWindowGivenAnEndedDeliveryGetsNone(t *testing.T) {
	delivery := new(Delivery)
	first := Config{Delivery: delivery}
	first.attachDelivery()
	first.OnClosed()
	driver, err := NewDriver(Config{Delivery: delivery, Paint: func(*gfx.Canvas, gfx.Size) {}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if delivery.Post(func() { t.Error("an update ran for an ended Delivery") }) {
		t.Fatal("Post accepted an update for an ended Delivery")
	}
	driver.Close()
}

// A Delivery is bound to one loop: the second window given it is a mistake,
// and is told so where the first is still holding it. The config it was given
// in is left as it was: it is attached to no window, and runs nothing of the
// first one's Delivery.
func TestDeliveryBindsToOneWindow(t *testing.T) {
	delivery := new(Delivery)
	first := Config{Delivery: delivery}
	first.attachDelivery()
	second := Config{Delivery: delivery}
	defer func() {
		if recover() == nil {
			t.Fatal("a second window took a Delivery the first holds")
		}
		if second.attached || second.wake != nil {
			t.Fatal("the config of a refused Delivery was left attached to it")
		}
	}()
	second.attachDelivery()
}

// An update that panics ends its drain all the same: the Delivery is not left
// draining, the updates behind it are not lost, and they run before what was
// posted while it ran.
func TestDeliveryDrainsAgainAfterAnUpdatePanics(t *testing.T) {
	delivery := new(Delivery)
	var posts []func()
	delivery.bind(func(fn func()) { posts = append(posts, fn) }, &wakeState{})
	var order []string
	delivery.Post(func() {
		delivery.Post(func() { order = append(order, "posted while it ran") })
		panic("app: update failed")
	})
	delivery.Post(func() { order = append(order, "behind it") })
	if len(posts) != 1 {
		t.Fatalf("posts = %d, want the first drain", len(posts))
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the panicking update did not panic")
			}
		}()
		posts[0]()
	}()
	if len(posts) != 2 {
		t.Fatalf("posts = %d, want the update posted while it ran to ask for a drain", len(posts))
	}
	posts[1]()
	if want := []string{"behind it", "posted while it ran"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}
