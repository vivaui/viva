// Package filewatch exposes Viva's directory change notification hook for
// external hosts.
//
// Linux targets (including Linux-compatible hosts with inotify) continue using
// Viva's pure-Go inotify backend unless an external Opener is installed with
// UseOpener. Targets without a built-in watcher (or hosts that need custom
// sandboxed watching) can install an Opener so app.WatchDirectory and
// app.WatchTree deliver native file change events.
package filewatch

import internalfw "github.com/vivaui/viva/internal/filewatch"

type (
	Sink   = internalfw.Sink
	Opener = internalfw.Opener
)

const (
	MaxDirectories = internalfw.MaxDirectories
	MaxPending     = internalfw.MaxPending
)

var (
	ErrUnsupported = internalfw.ErrUnsupported
	ErrTooLarge    = internalfw.ErrTooLarge
)

// UseOpener installs an external host's directory watcher opener for future
// app.WatchDirectory and app.WatchTree calls. Passing nil restores
// the built-in OS watcher. The returned release function is idempotent and
// cannot remove a newer registration.
func UseOpener(opener Opener) func() {
	return internalfw.UseOpener(opener)
}
