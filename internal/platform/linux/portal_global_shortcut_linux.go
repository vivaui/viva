//go:build !android

package linux

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/dbus"
	"golang.org/x/sys/unix"
)

const (
	portalGlobalShortcuts      = "org.freedesktop.portal.GlobalShortcuts"
	portalSession              = "org.freedesktop.portal.Session"
	portalSessions             = portalPath + "/session/"
	portalShortcutID           = "global-shortcut"
	portalShortcutDescription  = "Global shortcut"
	portalShortcutSetupTimeout = 3 * time.Second
)

// ErrGlobalShortcutUnsupported reports that the current desktop session does
// not provide the XDG GlobalShortcuts portal.
var ErrGlobalShortcutUnsupported = errServiceMissing

// RegisterPortalGlobalShortcut registers a system-wide shortcut through the
// XDG Desktop Portal (org.freedesktop.portal.GlobalShortcuts), allowing
// Wayland sessions to deliver global activations without X11 key grabs.
// If the session bus or GlobalShortcuts portal is unavailable, the returned
// error wraps ErrGlobalShortcutUnsupported.
func RegisterPortalGlobalShortcut(modifiers gfx.Modifiers, key string, pressed func()) (func(), error) {
	if pressed == nil {
		return nil, errors.New("linux: global shortcut callback is nil")
	}
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}
	stop, err := registerPortalGlobalShortcutOnConn(conn, modifiers, key, pressed)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return stop, nil
}

func registerPortalGlobalShortcutOnConn(conn *dbus.Conn, modifiers gfx.Modifiers, key string, pressed func()) (func(), error) {
	trigger, ok := portalShortcutTrigger(modifiers, key)
	if !ok {
		return nil, fmt.Errorf("linux: unsupported portal global shortcut key %q", key)
	}
	createToken := fmt.Sprintf("viva_gs_create_%d_%d", os.Getpid(), requestCounter.Add(1))
	sessionToken := fmt.Sprintf("viva_gs_session_%d_%d", os.Getpid(), requestCounter.Add(1))
	bindToken := fmt.Sprintf("viva_gs_bind_%d_%d", os.Getpid(), requestCounter.Add(1))

	createHandle := requestHandle(conn.UniqueName(), createToken)
	bindHandle := requestHandle(conn.UniqueName(), bindToken)

	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+createHandle+"'"); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}
	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+bindHandle+"'"); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}
	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalGlobalShortcuts+"',member='Activated'"); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}
	if err := addMatch(conn, portalGoneMatch); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}

	reply, err := conn.Call(portalName, portalPath, portalGlobalShortcuts, "CreateSession", "a{sv}", encodeCreateSessionOptions(createToken, sessionToken))
	if err != nil {
		if busServiceMissing(err) || isPortalBackendError(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal CreateSession: %w", err)
	}
	if actual := reply.Args().String(); actual != "" && actual != createHandle {
		createHandle = actual
		if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+createHandle+"'"); err != nil {
			return nil, err
		}
	}

	sessionPath, err := waitPortalCreateSession(conn, createHandle, sessionHandle(conn.UniqueName(), sessionToken))
	if err != nil {
		return nil, err
	}

	// Send BindShortcuts without blocking on its Request.Response so a desktop
	// confirmation dialog never stalls the caller's UI thread.
	bindSerial, err := conn.Send(
		portalName,
		portalPath,
		portalGlobalShortcuts,
		"BindShortcuts",
		"oa(sa{sv})sa{sv}",
		encodeBindShortcuts(sessionPath, portalShortcutID, portalShortcutDescription, trigger, bindToken),
	)
	if err != nil {
		_, _ = conn.Send(portalName, sessionPath, portalSession, "Close", "", nil)
		return nil, fmt.Errorf("linux: global shortcuts portal BindShortcuts: %w", err)
	}

	wakeRead, wakeWrite, err := os.Pipe()
	if err != nil {
		_, _ = conn.Send(portalName, sessionPath, portalSession, "Close", "", nil)
		return nil, err
	}

	done := make(chan struct{})
	callbackDone := make(chan struct{})
	callbacks := make(chan struct{}, 1)

	go func() {
		defer close(callbackDone)
		for {
			select {
			case <-done:
				return
			case <-callbacks:
				select {
				case <-done:
					return
				default:
				}
				pressed()
			}
		}
	}()

	go func() {
		defer close(done)
		defer wakeRead.Close()
		defer wakeWrite.Close()
		runPortalShortcutLoop(conn, int32(wakeRead.Fd()), sessionPath, bindSerial, bindHandle, callbacks)
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			_ = wakeWrite.Close()
			<-done
			<-callbackDone
		})
	}, nil
}

func runPortalShortcutLoop(conn *dbus.Conn, wakeFD int32, sessionPath string, bindSerial uint32, bindHandle string, callbacks chan<- struct{}) {
	bindPending := true
	defer func() {
		if bindPending && bindHandle != "" {
			_, _ = conn.Send(portalName, bindHandle, portalRequest, "Close", "", nil)
		}
		_, _ = conn.Send(portalName, sessionPath, portalSession, "Close", "", nil)
		conn.Close()
	}()

	fds := []unix.PollFd{
		{Fd: int32(conn.FD()), Events: unix.POLLIN},
		{Fd: wakeFD, Events: unix.POLLIN},
	}

	for {
		messages, err := conn.Receive()
		if err != nil {
			return
		}
		for _, message := range messages {
			message.CloseFDs()
			switch message.Type {
			case dbus.TypeReturn:
				if message.ReplySerial == bindSerial && message.Signature == "o" {
					if actual := message.Args().String(); actual != "" {
						bindHandle = actual
					}
				}
			case dbus.TypeError:
				if message.ReplySerial == bindSerial {
					bindPending = false
				}
			case dbus.TypeSignal:
				switch {
				case message.Interface == portalRequest && message.Member == "Response" && message.Path == bindHandle:
					bindPending = false
				case message.Interface == portalGlobalShortcuts && message.Member == "Activated":
					sigSession, sigID, parseErr := parseActivatedSignal(message.Body)
					if parseErr == nil && sigSession == sessionPath && sigID == portalShortcutID {
						select {
						case callbacks <- struct{}{}:
						default:
						}
					}
				case message.Member == "NameOwnerChanged" && message.Signature == "sss":
					args := message.Args()
					if name, _, owner := args.String(), args.String(), args.String(); name == portalName && owner == "" {
						return
					}
				}
			}
		}

		_, err = unix.Poll(fds, -1)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return
		}
		if fds[1].Revents != 0 || fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			return
		}
	}
}

func waitPortalCreateSession(conn *dbus.Conn, createHandle, fallbackSession string) (string, error) {
	deadline := time.Now().Add(portalShortcutSetupTimeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", fmt.Errorf("%w: global shortcuts portal CreateSession timed out", ErrGlobalShortcutUnsupported)
		}
		messages, err := conn.Wait(remaining)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		for _, message := range messages {
			message.CloseFDs()
			if message.Type != dbus.TypeSignal {
				continue
			}
			switch {
			case message.Interface == portalRequest && message.Member == "Response" && message.Path == createHandle:
				code, sessionPath, parseErr := parseCreateSessionResponse(message.Body)
				if parseErr != nil {
					return "", fmt.Errorf("linux: global shortcuts portal answered badly: %w", parseErr)
				}
				if code != 0 {
					return "", fmt.Errorf("%w: global shortcuts session rejected (%d)", ErrGlobalShortcutUnsupported, code)
				}
				if sessionPath == "" {
					sessionPath = fallbackSession
				}
				return sessionPath, nil
			case message.Member == "NameOwnerChanged" && message.Signature == "sss":
				args := message.Args()
				if name, _, owner := args.String(), args.String(), args.String(); name == portalName && owner == "" {
					return "", fmt.Errorf("%w: desktop portal exited", ErrGlobalShortcutUnsupported)
				}
			}
		}
	}
}

func isPortalBackendError(err error) bool {
	var failure *dbus.Error
	if !errors.As(err, &failure) {
		return false
	}
	return strings.HasPrefix(failure.Name, "org.freedesktop.portal.Error") ||
		failure.Name == "org.freedesktop.DBus.Error.NotSupported"
}

func sessionHandle(uniqueName, token string) string {
	sender := strings.ReplaceAll(strings.TrimPrefix(uniqueName, ":"), ".", "_")
	return portalSessions + sender + "/" + token
}

// portalShortcutTrigger formats a normalized global shortcut into an XDG
// Shortcuts Specification trigger string (for example "CTRL+ALT+m").
func portalShortcutTrigger(modifiers gfx.Modifiers, key string) (string, bool) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if modifiers == 0 || modifiers & ^(gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierShift|gfx.ModifierMeta) != 0 {
		return "", false
	}
	var keySym string
	switch {
	case len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z':
		keySym = strings.ToLower(key)
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		keySym = key
	case strings.HasPrefix(key, "F"):
		n, err := strconv.Atoi(key[1:])
		if err != nil || n < 1 || n > 24 {
			return "", false
		}
		keySym = "F" + strconv.Itoa(n)
	case key == "SPACE":
		keySym = "space"
	case key == "ENTER":
		keySym = "Return"
	case key == "ESCAPE":
		keySym = "Escape"
	case key == "TAB":
		keySym = "Tab"
	default:
		return "", false
	}

	var parts []string
	if modifiers&gfx.ModifierControl != 0 {
		parts = append(parts, "CTRL")
	}
	if modifiers&gfx.ModifierAlt != 0 {
		parts = append(parts, "ALT")
	}
	if modifiers&gfx.ModifierShift != 0 {
		parts = append(parts, "SHIFT")
	}
	if modifiers&gfx.ModifierMeta != 0 {
		parts = append(parts, "LOGO")
	}
	parts = append(parts, keySym)
	return strings.Join(parts, "+"), true
}

func encodeCreateSessionOptions(handleToken, sessionToken string) []byte {
	var encoder dbus.Encoder
	options := encoder.BeginArray(8)
	writeStringOption(&encoder, "handle_token", handleToken)
	writeStringOption(&encoder, "session_handle_token", sessionToken)
	encoder.EndArray(options)
	return encoder.Bytes()
}

func encodeBindShortcuts(sessionPath, shortcutID, description, trigger, handleToken string) []byte {
	var encoder dbus.Encoder
	encoder.String(sessionPath)
	shortcuts := encoder.BeginArray(8)
	encoder.Align(8)
	encoder.String(shortcutID)
	props := encoder.BeginArray(8)
	writeStringOption(&encoder, "description", description)
	writeStringOption(&encoder, "preferred_trigger", trigger)
	encoder.EndArray(props)
	encoder.EndArray(shortcuts)
	encoder.String("") // parent_window
	options := encoder.BeginArray(8)
	writeStringOption(&encoder, "handle_token", handleToken)
	encoder.EndArray(options)
	return encoder.Bytes()
}

func writeStringOption(encoder *dbus.Encoder, key, value string) {
	encoder.Align(8)
	encoder.String(key)
	encoder.Variant("s")
	encoder.String(value)
}

func parseCreateSessionResponse(body []byte) (code uint32, sessionPath string, err error) {
	decoder := dbus.NewDecoder(body)
	code = decoder.Uint32()
	end := decoder.ArrayLength(8)
	for decoder.Pos() < end && decoder.Err() == nil {
		decoder.Align(8)
		key := decoder.String()
		signature := decoder.Signature()
		if key == "session_handle" && (signature == "s" || signature == "o") {
			sessionPath = decoder.String()
			continue
		}
		decoder.Skip(signature)
	}
	return code, sessionPath, decoder.Err()
}

func parseActivatedSignal(body []byte) (sessionPath, shortcutID string, err error) {
	decoder := dbus.NewDecoder(body)
	sessionPath = decoder.String()
	shortcutID = decoder.String()
	return sessionPath, shortcutID, decoder.Err()
}
