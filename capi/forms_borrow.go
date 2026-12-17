//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"sync/atomic"
	"unsafe"
)

// maxBorrowBytes, maxBorrowSpans and maxScopeBorrowBytes bound the read-only
// snapshots handed to C. One returned span is capped at maxBorrowBytes; all
// non-empty spans borrowed by one plugin draw callback share maxBorrowSpans and
// maxScopeBorrowBytes. The span cap bounds pinned metadata even for many tiny
// reads.
const (
	maxBorrowBytes      = maxTextBytes
	maxBorrowSpans      = 256
	maxScopeBorrowBytes = maxFrameTextBytes
)

// liveBorrowPins counts pinned byte snapshots and callback event structs. Tests
// use it to prove every path, including failure exits and disable, unpins what
// it acquired.
var liveBorrowPins atomic.Int64

// borrowedSnapshot is an immutable copy pinned at a fixed address for as long
// as C may read it. A snapshot must not be copied after first use, and release
// must run on the goroutine that created it. release is idempotent.
type borrowedSnapshot struct {
	data     []byte
	pins     runtime.Pinner
	released bool
}

func newBorrowedSnapshot(value string) *borrowedSnapshot {
	if value == "" {
		return nil
	}
	snapshot := &borrowedSnapshot{data: make([]byte, len(value))}
	copy(snapshot.data, value)
	snapshot.pins.Pin(&snapshot.data[0])
	liveBorrowPins.Add(1)
	return snapshot
}

func (s *borrowedSnapshot) ptr() uintptr {
	if s == nil || len(s.data) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&s.data[0]))
}

func (s *borrowedSnapshot) length() uint32 {
	if s == nil {
		return 0
	}
	return uint32(len(s.data))
}

func (s *borrowedSnapshot) release() {
	if s == nil || s.released {
		return
	}
	s.released = true
	s.pins.Unpin()
	liveBorrowPins.Add(-1)
	s.data = nil
}

// borrowArena owns the read-only snapshots returned to C during one outer
// plugin draw callback. Every read gets an independent snapshot, so repeated
// reads and reentrant children callbacks never invalidate an earlier span. All
// snapshots are released together when the draw callback returns.
type borrowArena struct {
	spans []*borrowedSnapshot
	total int
}

func (a *borrowArena) check(n int) int32 {
	if n <= 0 {
		return statusOK
	}
	if n > maxBorrowBytes || len(a.spans) >= maxBorrowSpans || a.total > maxScopeBorrowBytes || n > maxScopeBorrowBytes-a.total {
		stats.rejectedLimit.Add(1)
		return statusLimit
	}
	return statusOK
}

func (a *borrowArena) snapshot(value string) (*borrowedSnapshot, int32) {
	n := len(value)
	if code := a.check(n); code != statusOK {
		return nil, code
	}
	if n == 0 {
		return nil, statusOK
	}
	snapshot := newBorrowedSnapshot(value)
	a.spans = append(a.spans, snapshot)
	a.total += n
	return snapshot, statusOK
}

func (a *borrowArena) release() {
	if a == nil {
		return
	}
	for i := range a.spans {
		a.spans[i].release()
		a.spans[i] = nil
	}
	a.spans = nil
	a.total = 0
}

// pinnedEditEvent pins both the event struct and an independent copy of its
// value bytes for the duration of one edit callback. release is idempotent and
// safe to defer.
type pinnedEditEvent struct {
	ev       *editEventC
	value    *borrowedSnapshot
	eventPin runtime.Pinner
	released bool
}

func newPinnedEditEvent(key, action uint32, value string) *pinnedEditEvent {
	ev := new(editEventC)
	pinned := &pinnedEditEvent{ev: ev}
	pinned.eventPin.Pin(ev)
	liveBorrowPins.Add(1)
	ev.Size = abiSizeVivaEditEvent
	ev.Key = key
	ev.Action = action
	if value != "" {
		pinned.value = newBorrowedSnapshot(value)
		ev.Value.Data = pinned.value.ptr()
		ev.Value.Len = pinned.value.length()
	}
	return pinned
}

func (p *pinnedEditEvent) release() {
	if p == nil || p.released {
		return
	}
	p.released = true
	runtime.KeepAlive(p.ev)
	runtime.KeepAlive(p.value)
	p.value.release()
	p.eventPin.Unpin()
	liveBorrowPins.Add(-1)
	p.value = nil
	p.ev = nil
}
