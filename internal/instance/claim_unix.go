//go:build (darwin || linux) && !android

package instance

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

// maxSocketPath is below the 104 bytes a Unix socket path may have on macOS.
const maxSocketPath = 100

// claimDirectory is the directory a claim lives in. It is a variable so tests
// can use a directory of their own; the program never changes it.
var claimDirectory = defaultClaimDirectory

// claimAddress is where the id's socket lives: in a directory only this user can
// enter, short enough for the 104-byte limit of a Unix socket path.
func claimAddress(id string) (string, error) {
	dir, err := claimDirectory()
	if err != nil {
		return "", err
	}
	return socketPathIn(dir, id)
}

// defaultClaimDirectory is the per-user directory claims live in. It is derived
// from the user, not from the environment: a copy started from a desktop and one
// started from a terminal must find each other, and their TMPDIR and
// XDG_RUNTIME_DIR can differ (an SSH session, a service or a shell profile can
// leave the first unset or set it to another place). If the claim followed the
// environment, both copies would bind a socket and both would believe they are
// the one running copy, writing the same saved data from two processes.
func defaultClaimDirectory() (string, error) {
	if runtime.GOOS == "linux" {
		// The session runtime directory, derived from the user rather than read
		// from XDG_RUNTIME_DIR, so a launch without the variable agrees with the
		// desktop's own.
		session := fmt.Sprintf("/run/user/%d", os.Getuid())
		if info, err := os.Stat(session); err == nil && info.IsDir() && ownedByUser(info) {
			return filepath.Join(session, "viva"), nil
		}
		return filepath.Join("/tmp", fmt.Sprintf("viva-%d", os.Getuid())), nil
	}
	// ~/Library/Application Support on macOS. The cache directory can be purged
	// under disk pressure, which would remove the socket of a running copy and
	// let a second one claim the application.
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "viva"), nil
}

// socketPathIn is claimAddress for a claim directory. The split lets a test
// reach the length fallback without a machine whose home directory is that deep.
func socketPathIn(dir, id string) (string, error) {
	name := claimName(id) + ".sock"
	if len(dir)+len(name)+1 > maxSocketPath {
		// A very long home directory: /tmp is always short, and every copy
		// derives the same fallback from the user, not from the environment.
		dir = filepath.Join("/tmp", fmt.Sprintf("viva-%d", os.Getuid()))
	}
	socket := filepath.Join(dir, name)
	if len(socket) > maxSocketPath {
		return "", fmt.Errorf("instance: the claim path %s is %d bytes, over the %d-byte limit; the user's home directory is too deep", socket, len(socket), maxSocketPath)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("instance: %s is not a directory", dir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("instance: %s is open to other users: %w", dir, err)
		}
	}
	if !ownedByUser(info) {
		return "", fmt.Errorf("instance: %s belongs to another user", dir)
	}
	return socket, nil
}

type staleClaim struct {
	info os.FileInfo
	pin  *os.File
}

func (claim staleClaim) close() {
	if claim.pin != nil {
		_ = claim.pin.Close()
	}
}

func lockPathFor(address string) string {
	return address + ".lock"
}

func lockClaimFile(lockPath string) (*os.File, error) {
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX)
		if err == nil {
			return f, nil
		}
		if err != unix.EINTR {
			_ = f.Close()
			return nil, err
		}
	}
}

func unlockClaimFile(f *os.File) {
	if f == nil {
		return
	}
	_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
	_ = f.Close()
}

// listen takes the address under a short-lived flock so concurrent claims do
// not race on socket creation or stale-file removal. It disables automatic
// unlink-on-close on the Unix listener so only the verified owner removes the
// socket file while holding the lock.
func listen(address string) (net.Listener, func(), staleClaim, error) {
	lockPath := lockPathFor(address)
	lockFile, err := lockClaimFile(lockPath)
	if err != nil {
		return nil, nil, staleClaim{}, err
	}
	defer unlockClaimFile(lockFile)

	listener, err := net.Listen("unix", address)
	if err != nil {
		stale, _ := observeSocket(address)
		return nil, nil, stale, err
	}
	if ul, ok := listener.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	if err := os.Chmod(address, 0o600); err != nil {
		_ = listener.Close()
		_ = os.Remove(address)
		return nil, nil, staleClaim{}, err
	}
	owner, err := observeSocket(address)
	if err != nil {
		_ = listener.Close()
		_ = os.Remove(address)
		return nil, nil, staleClaim{}, err
	}
	release := func() {
		defer owner.close()
		lf, lockErr := lockClaimFile(lockPath)
		_ = listener.Close()
		if lockErr == nil {
			if cur, statErr := os.Lstat(address); statErr == nil && os.SameFile(cur, owner.info) {
				_ = os.Remove(address)
			}
			unlockClaimFile(lf)
		}
	}
	return listener, release, staleClaim{}, nil
}

// peerElevated reports false: these platforms have no elevated-token concept
// that distinguishes two processes of the same user.
func peerElevated(net.Conn) bool { return false }

// send hands args to the copy listening on the socket. A socket that nobody
// listens on — or a listener that closes its unaccepted queue mid-handshake —
// means the primary is gone, so the caller may reclaim the address after errNobody.
func send(address string, args []string, _ bool) error {
	conn, err := net.DialTimeout("unix", address, ioDeadline)
	if err != nil {
		return fmt.Errorf("%w: %v", errNobody, err)
	}
	if err := sendArgs(conn, args); err != nil {
		if peerDisconnected(err) {
			return fmt.Errorf("%w: %v", errNobody, err)
		}
		return err
	}
	return nil
}

// Closing a listener with an unaccepted connection can surface as ENOTCONN
// on Darwin. A timeout or a rejected argument does not imply a dead peer.
func peerDisconnected(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ENOTCONN)
}

// discard removes a stale socket only if the path still points to the same file
// observed when listen failed, preventing a late starter from unlinking a newer
// primary's socket.
func discard(address string, stale staleClaim) {
	if stale.info == nil {
		return
	}
	lockFile, err := lockClaimFile(lockPathFor(address))
	if err != nil {
		return
	}
	defer unlockClaimFile(lockFile)

	if cur, err := os.Lstat(address); err == nil && os.SameFile(cur, stale.info) {
		_ = os.Remove(address)
	}
}
