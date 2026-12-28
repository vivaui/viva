//go:build !android

package instance

import (
	"os"

	"golang.org/x/sys/unix"
)

// An unlinked Unix socket's inode can be reused immediately, even before
// another process returns from Dial. Keep a reference to the directory
// entry through the identity check. O_PATH does not connect to the listener.
func observeSocket(address string) (staleClaim, error) {
	pin, err := os.OpenFile(address, unix.O_PATH|unix.O_NOFOLLOW, 0)
	if err != nil {
		return staleClaim{}, err
	}
	info, err := pin.Stat()
	if err != nil {
		_ = pin.Close()
		return staleClaim{}, err
	}
	return staleClaim{info: info, pin: pin}, nil
}
