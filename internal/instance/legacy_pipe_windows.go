package instance

import (
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

var usesLegacyPipe = sync.OnceValue(func() bool {
	version := windows.RtlGetVersion()
	return version.MajorVersion == 6 && version.MinorVersion == 1
})

// Windows 7 and Server 2008 R2 can connect to go-winio's unserviced first pipe
// handle (microsoft/go-winio#313). Keep the name with a real listening instance,
// and create its successor before handing a connected handle to the I/O layer.
type legacyPipeListener struct {
	address legacyPipeAddress
	name    *uint16
	attrs   windows.SecurityAttributes
	event   windows.Handle

	acceptMu sync.Mutex
	mu       sync.Mutex
	pending  windows.Handle
	closed   bool
}

func listenLegacyPipe(address string) (net.Listener, error) {
	name, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return nil, err
	}
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid.String() + ")")
	if err != nil {
		return nil, fmt.Errorf("instance: create pipe access control: %w", err)
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	listener := &legacyPipeListener{
		address: legacyPipeAddress(address),
		name:    name,
		attrs:   windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd},
		event:   event,
	}
	listener.pending, err = listener.create(windows.FILE_FLAG_FIRST_PIPE_INSTANCE)
	if err != nil {
		windows.CloseHandle(event)
		return nil, err
	}
	return listener, nil
}

func (listener *legacyPipeListener) create(flags uint32) (windows.Handle, error) {
	return windows.CreateNamedPipe(listener.name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|flags,
		windows.PIPE_REJECT_REMOTE_CLIENTS, windows.PIPE_UNLIMITED_INSTANCES, 0, 0, 0, &listener.attrs)
}

func (listener *legacyPipeListener) Accept() (net.Conn, error) {
	listener.acceptMu.Lock()
	defer listener.acceptMu.Unlock()

	for {
		handle, err := listener.connect()
		if err == windows.ERROR_NO_DATA {
			// The client disconnected before ConnectNamedPipe observed it.
			continue
		}
		if err != nil {
			return nil, err
		}
		file, err := winio.NewOpenFile(handle)
		if err != nil {
			windows.CloseHandle(handle)
			return nil, err
		}
		ioFile, ok := file.(pipeIO)
		if !ok {
			file.Close()
			return nil, errors.New("instance: pipe I/O does not expose deadlines and a handle")
		}
		return &legacyPipeConn{pipeIO: ioFile, address: listener.address}, nil
	}
}

// connect transfers ownership only after replenishing the listening instance.
// Close can cancel the pending operation, but waits for Accept before closing
// the handle or its event.
func (listener *legacyPipeListener) connect() (windows.Handle, error) {
	listener.mu.Lock()
	if listener.closed {
		listener.mu.Unlock()
		return 0, net.ErrClosed
	}
	handle := listener.pending
	operation := windows.Overlapped{HEvent: listener.event}
	if err := windows.ResetEvent(listener.event); err != nil {
		listener.mu.Unlock()
		return 0, err
	}
	err := windows.ConnectNamedPipe(handle, &operation)
	listener.mu.Unlock()
	if err == windows.ERROR_IO_PENDING {
		var transferred uint32
		err = windows.GetOverlappedResult(handle, &operation, &transferred, true)
	}
	if err == windows.ERROR_PIPE_CONNECTED {
		err = nil
	}

	listener.mu.Lock()
	defer listener.mu.Unlock()
	if listener.closed {
		return 0, net.ErrClosed
	}
	if err != nil && err != windows.ERROR_NO_DATA {
		return 0, err
	}
	next, createErr := listener.create(0)
	if createErr != nil {
		return 0, createErr
	}
	listener.pending = next
	if err != nil {
		windows.CloseHandle(handle)
		return 0, err
	}
	return handle, nil
}

func (listener *legacyPipeListener) Close() error {
	listener.mu.Lock()
	if !listener.closed {
		listener.closed = true
		_ = windows.CancelIoEx(listener.pending, nil)
	}
	listener.mu.Unlock()
	listener.acceptMu.Lock()
	defer listener.acceptMu.Unlock()
	if listener.pending != 0 {
		windows.CloseHandle(listener.pending)
		windows.CloseHandle(listener.event)
		listener.pending = 0
	}
	return nil
}

func (listener *legacyPipeListener) Addr() net.Addr { return listener.address }

type legacyPipeAddress string

func (address legacyPipeAddress) Network() string { return "pipe" }
func (address legacyPipeAddress) String() string  { return string(address) }

type pipeIO interface {
	io.ReadWriteCloser
	Fd() uintptr
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
}

type legacyPipeConn struct {
	pipeIO
	address legacyPipeAddress
}

func (conn *legacyPipeConn) LocalAddr() net.Addr  { return conn.address }
func (conn *legacyPipeConn) RemoteAddr() net.Addr { return conn.address }

func (conn *legacyPipeConn) SetDeadline(deadline time.Time) error {
	return errors.Join(conn.SetReadDeadline(deadline), conn.SetWriteDeadline(deadline))
}
