package filewatch

import "sync"

// Sink delivers file change notifications from an external host watcher into a
// Watch. Its methods are safe to call from background goroutines.
type Sink interface {
	// Post reports one changed entry name (a direct entry name for Open, or a
	// slash-separated path relative to the watched directory for OpenTree).
	Post(name string)
	// Resync reports that event detail was lost or the watched root moved or
	// disappeared.
	Resync()
}

// Opener starts an external host's directory watcher for dir. When tree is
// true, events cover the directory tree below dir and skip reports path
// components that should be excluded. The returned close function must stop
// delivering events to sink before returning; it may be nil if no teardown is
// needed.
type Opener func(dir string, tree bool, skip func(name string) bool, sink Sink) (close func(), err error)

type openerBinding struct {
	open Opener
}

var externalOpener struct {
	sync.RWMutex
	current *openerBinding
}

// UseOpener installs an external host's directory watcher opener for future
// Open and OpenTree calls. Passing nil restores the built-in OS watcher. The
// returned release function is idempotent and cannot remove a newer
// registration.
func UseOpener(opener Opener) func() {
	b := &openerBinding{open: opener}
	externalOpener.Lock()
	externalOpener.current = b
	externalOpener.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalOpener.Lock()
			if externalOpener.current == b {
				externalOpener.current = nil
			}
			externalOpener.Unlock()
		})
	}
}

func selectedOpener() Opener {
	externalOpener.RLock()
	defer externalOpener.RUnlock()
	if b := externalOpener.current; b != nil {
		return b.open
	}
	return nil
}

type watchSink struct {
	w *Watch
}

func (s watchSink) Post(name string) { s.w.post(name) }
func (s watchSink) Resync()          { s.w.postResync() }

type funcBackend struct {
	closeFn func()
}

func (b funcBackend) close() {
	if b.closeFn != nil {
		b.closeFn()
	}
}
