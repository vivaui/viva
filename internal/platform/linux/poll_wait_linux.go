package linux

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"syscall"
	"time"
)

// loopWait lets the Go scheduler park a window goroutine between events.
// A long blocking foreign poll keeps a scheduler processor in a syscall
// until the runtime monitor retakes it. Instead, park on an epoll file
// through the runtime poller. The X11 loop still owns all dispatch.
type loopWait struct {
	first  *pollFD
	file   *os.File
	raw    syscall.RawConn
	events []unix.EpollEvent
}

func (w *loopWait) close() {
	if w.file != nil {
		w.file.Close()
	}
	*w = loopWait{}
}

// rebuildPoll allocates a new slice for every change of descriptor set.
// Holding its first element keeps the old address from being recycled.
func (w *loopWait) open(fds []pollFD) {
	w.close()
	w.first = &fds[0]
	fd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return
	}
	defer func() {
		if w.file == nil {
			unix.Close(fd)
		}
	}()
	for i, f := range fds {
		if f.Events != unix.POLLIN || f.FD == int32(fd) || unix.EpollCtl(fd, unix.EPOLL_CTL_ADD, int(f.FD), &unix.EpollEvent{Events: unix.EPOLLIN, Fd: int32(i)}) != nil {
			return
		}
	}
	if unix.SetNonblock(fd, true) != nil {
		return
	}
	w.file = os.NewFile(uintptr(fd), "x11-ready")
	w.raw, err = w.file.SyscallConn()
	if err != nil || w.file.SetReadDeadline(time.Time{}) != nil {
		w.file.Close()
		w.raw = nil
		return
	}
	w.events = make([]unix.EpollEvent, len(fds))
}

func (w *loopWait) wait(fds []pollFD, timeout int32) bool {
	if timeout == 0 {
		return false
	}
	if w.first != &fds[0] {
		w.open(fds)
	}
	if w.raw == nil {
		return false
	}
	var until time.Time
	if timeout > 0 {
		until = time.Now().Add(time.Duration(timeout) * time.Millisecond)
	}
	if w.file.SetReadDeadline(until) != nil {
		return false
	}
	var n int
	var err error
	readErr := w.raw.Read(func(fd uintptr) bool {
		for {
			n, err = unix.EpollWait(int(fd), w.events, 0)
			if err != unix.EINTR {
				return err != nil || n > 0
			}
		}
	})
	if err != nil || (readErr != nil && !errors.Is(readErr, os.ErrDeadlineExceeded)) {
		return false
	}
	for i := range fds {
		fds[i].REvents = 0
	}
	for _, event := range w.events[:n] {
		fds[event.Fd].REvents = int16(event.Events)
	}
	return true
}
