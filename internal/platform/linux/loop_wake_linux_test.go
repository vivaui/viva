//go:build !android

package linux

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"golang.org/x/sys/unix"
)

// A frame clock wakes the loop from another thread. The X socket is the wrong
// place to wait for that: the flush that posts the message can read it back
// into libxcb's queue, and poll never notices. The pipe has to interrupt poll
// by itself.
func TestALoopWakeReachesPollWithoutAnXEvent(t *testing.T) {
	var application linuxApplication
	application.openLoopWake()
	t.Cleanup(application.closeLoopWake)
	application.rebuildPoll()
	if len(application.pollFDs) != 1 || int(application.pollFDs[0].FD) != application.loopWake[0] {
		t.Fatalf("poll set = %+v, wake %d", application.pollFDs, application.loopWake[0])
	}
	application.notifyLoop()
	fds := []unix.PollFd{{Fd: int32(application.loopWake[0]), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, 200)
	if err != nil || n != 1 || fds[0].Revents&unix.POLLIN == 0 {
		t.Fatalf("poll = %d, %v, revents %#x", n, err, fds[0].Revents)
	}
	application.drainLoopWake()
	n, err = unix.Poll(fds, 0)
	if err != nil || n != 0 {
		t.Fatalf("poll after drain = %d, %v, revents %#x", n, err, fds[0].Revents)
	}
}

// The redraw itself runs from the flag the wake sets, so a loop that has no X
// event still paints the frame the clock asked for, and only that one.
func TestAnAskedRedrawRunsWithoutAnXEvent(t *testing.T) {
	var redraws int
	state := &linuxWindowState{
		config: platform.Config{OnRedraw: func() (platform.Frame, error) {
			redraws++
			return platform.Frame{}, nil
		}},
		win: &window{},
	}
	state.win.redrawAsked.Store(true)
	state.router.present = func(platform.Frame) error { return nil }
	application := &linuxApplication{windows: []*linuxWindowState{state}}
	if err := application.dispatchAskedRedraws(); err != nil {
		t.Fatal(err)
	}
	if redraws != 1 {
		t.Fatalf("redraws = %d, want 1", redraws)
	}
	if err := application.dispatchAskedRedraws(); err != nil {
		t.Fatal(err)
	}
	if redraws != 1 {
		t.Fatalf("redraws after the ask was taken = %d, want 1", redraws)
	}
}
