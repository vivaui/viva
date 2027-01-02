package linux

import (
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLoopWaitReadiness(t *testing.T) {
	var w loopWait
	defer w.close()
	var a, b linuxApplication
	a.openLoopWake()
	defer a.closeLoopWake()
	b.openLoopWake()
	defer b.closeLoopWake()
	if !a.loopWakeReady.Load() || !b.loopWakeReady.Load() {
		t.Fatal("wake pipe unavailable")
	}
	fds := []pollFD{{FD: int32(a.loopWake[0]), Events: unix.POLLIN}, {FD: int32(b.loopWake[0]), Events: unix.POLLIN}}
	if w.wait(fds, 0) {
		t.Fatal("buffered X event must bypass the wait")
	}
	for i := range 8 {
		which := i % 2
		target := []*linuxApplication{&a, &b}[which]
		timer := time.AfterFunc(time.Millisecond, target.notifyLoop)
		if !w.wait(fds, 500) || fds[which].REvents&unix.POLLIN == 0 || fds[1-which].REvents != 0 {
			timer.Stop()
			t.Fatalf("wake %d: %+v", i, fds)
		}
		if !w.wait(fds, 100) || fds[which].REvents&unix.POLLIN == 0 {
			t.Fatal("unread wake lost")
		}
		target.drainLoopWake()
	}
	if !w.wait(fds, 5) || fds[0].REvents != 0 || fds[1].REvents != 0 {
		t.Fatal("stale events after timeout")
	}
	a.notifyLoop()
	subset := []pollFD{fds[1]}
	if !w.wait(subset, 5) || subset[0].REvents != 0 {
		t.Fatal("removed fd still watched")
	}
	if w.wait([]pollFD{{FD: -1, Events: unix.POLLIN}}, 1) {
		t.Fatal("expected fallback for invalid descriptor")
	}
	if !w.wait(fds, 100) || fds[0].REvents&unix.POLLIN == 0 {
		t.Fatal("failed to rebuild after fallback")
	}
}

func TestLoopWaitHangup(t *testing.T) {
	var w loopWait
	defer w.close()
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pipe[0])
	unix.Close(pipe[1])
	fds := []pollFD{{FD: int32(pipe[0]), Events: unix.POLLIN}}
	if !w.wait(fds, 100) || fds[0].REvents&unix.POLLHUP == 0 {
		t.Fatalf("missing hangup: %+v", fds)
	}
}
