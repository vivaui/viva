//go:build windows

package instance

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// pipePrefix is where the named pipes of the machine live.
const pipePrefix = `\\.\pipe\`

var (
	allowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")
	grantForeground          = func(pid uint32) { allowSetForegroundWindow.Call(uintptr(pid)) }

	pipeServerPID = func(handle windows.Handle) (uint32, error) {
		var pid uint32
		if err := windows.GetNamedPipeServerProcessId(handle, &pid); err != nil {
			return 0, err
		}
		return pid, nil
	}
	pipeClientPID = func(handle windows.Handle) (uint32, error) {
		var pid uint32
		if err := windows.GetNamedPipeClientProcessId(handle, &pid); err != nil {
			return 0, err
		}
		return pid, nil
	}
	processElevated = func(pid uint32) (bool, error) {
		proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return false, fmt.Errorf("instance: cannot open requesting process %d: %w", pid, err)
		}
		defer windows.CloseHandle(proc)
		var token windows.Token
		if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
			return false, fmt.Errorf("instance: cannot open requesting process token for %d: %w", pid, err)
		}
		defer token.Close()
		return token.IsElevated(), nil
	}
	processUserSID = func(pid uint32) (*windows.SID, error) {
		proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return nil, fmt.Errorf("instance: cannot open pipe server process %d: %w", pid, err)
		}
		defer windows.CloseHandle(proc)

		var token windows.Token
		if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
			return nil, fmt.Errorf("instance: cannot open pipe server token for process %d: %w", pid, err)
		}
		defer token.Close()

		user, err := token.GetTokenUser()
		if err != nil {
			return nil, fmt.Errorf("instance: cannot read pipe server user for process %d: %w", pid, err)
		}
		return user.User.Sid.Copy()
	}
	currentUserSID = func() (*windows.SID, error) {
		token := windows.GetCurrentProcessToken()
		if usesLegacyPipe() {
			// The current process token pseudo-handle requires Windows 8.
			var owned windows.Token
			if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &owned); err != nil {
				return nil, fmt.Errorf("instance: cannot open current process token: %w", err)
			}
			defer owned.Close()
			token = owned
		}
		user, err := token.GetTokenUser()
		if err != nil {
			return nil, fmt.Errorf("instance: cannot read current process user: %w", err)
		}
		return user.User.Sid.Copy()
	}
)

type staleClaim struct{}

func (staleClaim) close() {}

// claimAddress is the pipe the claim lives at. The pipe namespace is
// machine-wide, not per user like the Unix claim directory, so the name carries
// a digest of the user's SID: two users running the same application must not
// find each other's pipe in the way. The pipe itself rejects remote clients and
// admits only the user who made it, so the name is the other half of keeping
// copies apart. Unlike a socket file, the pipe needs no directory, no permission
// check and no clean-up: it exists exactly as long as its process does.
func claimAddress(id string) (string, error) {
	sid, err := currentUserSID()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(sid.String()))
	return pipePrefix + "viva-" + hex.EncodeToString(sum[:6]) + "-" + claimName(id), nil
}

// listen takes the pipe name. It fails while another copy's pipe has it, which
// is what makes the first process the one that runs.
func listen(address string) (net.Listener, func(), staleClaim, error) {
	if usesLegacyPipe() {
		listener, err := listenLegacyPipe(address)
		return listener, nil, staleClaim{}, err
	}
	listener, err := winio.ListenPipe(address, nil)
	if err != nil {
		return nil, nil, staleClaim{}, err
	}
	return listener, nil, staleClaim{}, nil
}

// verifyPipeServer checks that the connected named pipe server belongs to the
// same user as the current process and returns its PID.
func verifyPipeServer(conn net.Conn) (uint32, error) {
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return 0, errors.New("instance: pipe connection does not expose a handle")
	}
	pid, err := pipeServerPID(windows.Handle(pipe.Fd()))
	if err != nil {
		return 0, fmt.Errorf("instance: cannot identify pipe server process: %w", err)
	}
	if pid == 0 || pid == ^uint32(0) {
		return 0, fmt.Errorf("instance: invalid pipe server process id %d", pid)
	}
	serverSID, err := processUserSID(pid)
	if err != nil {
		return 0, err
	}
	selfSID, err := currentUserSID()
	if err != nil {
		return 0, err
	}
	if !windows.EqualSid(serverSID, selfSID) {
		return 0, fmt.Errorf("instance: pipe server process %d belongs to another user", pid)
	}
	return pid, nil
}

// peerElevated reports whether the process at the other end of conn runs with
// an elevated administrator token. An error identifying the peer counts as not
// elevated, so a privileged copy treats an unverified request as ordinary.
func peerElevated(conn net.Conn) bool {
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	pid, err := pipeClientPID(windows.Handle(pipe.Fd()))
	if err != nil || pid == 0 || pid == ^uint32(0) {
		return false
	}
	elevated, err := processElevated(pid)
	return err == nil && elevated
}

// send hands args to the copy listening on the pipe. A pipe that is not there
// fails with ERROR_FILE_NOT_FOUND, which means no copy is running; any other
// failure (including an unverified or foreign-user server) means the claim is
// not taken over and arguments are not delivered.
func send(address string, args []string, allowForeground bool) error {
	timeout := ioDeadline
	conn, err := winio.DialPipe(address, &timeout)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %v", errNobody, err)
		}
		return fmt.Errorf("instance: the running copy cannot be reached: %w", err)
	}
	pid, err := verifyPipeServer(conn)
	if err != nil {
		_ = conn.Close()
		return err
	}
	if allowForeground {
		// Transfer only to the verified process serving this connection, before
		// it is woken by the arguments. Windows may deny foreground permission;
		// the launch must still be delivered in that case.
		grantForeground(pid)
	}
	return sendArgs(conn, args)
}

// discard has nothing to remove: a named pipe goes away with the process that
// made it, so a claim left by a crash is not there for the next launch to find.
func discard(string, staleClaim) {}
