package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// ErrElevationDeclined reports that StartElevated did not start the program
// because the user refused the system's consent prompt for administrator
// rights. It is a choice, not a failure: report nothing.
var ErrElevationDeclined = errors.New("app: elevation was declined")

// maxElevatedArguments and maxElevatedArgumentLength bound what a request to
// start an elevated copy carries: the arguments are shown to nobody before the
// prompt, so they stay small and plain.
const (
	maxElevatedArguments      = 64
	maxElevatedArgumentLength = 4096
)

// Elevated reports whether this process runs with an administrator's elevated
// token, as one started through StartElevated does. It is false on a platform
// without such a token (macOS and Linux have no consent prompt that raises a
// running user's own processes; a program there is started under sudo instead).
// Where Windows has User Account Control off, an administrator's every process
// reports true. Supports(CapabilityElevatedLaunch) tells whether StartElevated
// can work at all.
func Elevated() bool { return nativeElevated() }

// StartElevated starts another copy of this program with administrator rights,
// after the system's consent prompt, and returns once the system has started it
// or the user has refused. It does not raise this process: a process keeps the
// rights it began with, and the elevated copy is a separate process with its own
// windows, which an ordinary-rights process cannot type into. That separation is
// the point of the call; an application that wants its elevated copy to share
// state with this one must say how, since the two must not write the same files
// at once.
//
// args are the command line of the new copy, without the program name. They are
// plain data: at most 64 of them, each valid UTF-8 without NUL bytes and at most
// 4096 bytes, and the new copy must treat them as a request from a process of
// lower rights, since any process of the user's can start it the same way.
//
// The refusal of the prompt is ErrElevationDeclined. A target without the
// capability returns an error wrapping ErrUnsupported. The call waits for the
// system, never starts a goroutine or timer, and is safe from any goroutine.
func StartElevated(args ...string) error {
	if len(args) > maxElevatedArguments {
		return fmt.Errorf("app: an elevated start takes at most %d arguments", maxElevatedArguments)
	}
	for _, argument := range args {
		if !utf8.ValidString(argument) || strings.IndexByte(argument, 0) >= 0 || len(argument) > maxElevatedArgumentLength {
			return errors.New("app: an elevated start argument must be valid UTF-8 without NUL bytes and at most 4096 bytes")
		}
	}
	if handled, err := driverStartElevated(args); handled {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return nativeStartElevated(executable, args)
}
