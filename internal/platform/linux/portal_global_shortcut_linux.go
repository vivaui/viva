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
	portalRegistry             = "org.freedesktop.host.portal.Registry"
	portalGlobalShortcuts      = "org.freedesktop.portal.GlobalShortcuts"
	portalSession              = "org.freedesktop.portal.Session"
	portalSessions             = portalPath + "/session/"
	portalErrorNotAllowed      = "org.freedesktop.portal.Error.NotAllowed"
	portalShortcutID           = "global-shortcut"
	portalShortcutDescription  = "Global shortcut"
	portalShortcutSetupTimeout = 2 * time.Second
)

// ErrGlobalShortcutUnsupported reports that the current desktop session does
// not provide a session bus or the XDG GlobalShortcuts portal.
var ErrGlobalShortcutUnsupported = errServiceMissing

// ErrGlobalShortcutPermissionDenied reports that the desktop portal denied
// global shortcut registration (for example because an unsandboxed process has
// no resolved application ID matching a desktop entry).
var ErrGlobalShortcutPermissionDenied = errors.New("linux: global shortcut permission denied")

// ErrGlobalShortcutCanceled reports that the user dismissed or rejected the
// desktop portal's shortcut request.
var ErrGlobalShortcutCanceled = errors.New("linux: global shortcut registration was canceled")

// PortalGlobalShortcutStatus is the outcome of an asynchronous XDG Desktop
// Portal BindShortcuts request.
type PortalGlobalShortcutStatus uint8

const (
	PortalGlobalShortcutPending PortalGlobalShortcutStatus = iota
	PortalGlobalShortcutBound
	PortalGlobalShortcutCanceled
	PortalGlobalShortcutFailed
)

// PortalGlobalShortcutResult carries the statically typed completion status of
// BindShortcuts. Trigger is the desktop's human-readable trigger description
// returned in the portal's bound shortcuts list (which may reflect a user
// remap in the portal dialog).
type PortalGlobalShortcutResult struct {
	Status       PortalGlobalShortcutStatus
	Trigger      string
	TriggerUnset bool
	Err          error
}

// LookupGlobalShortcutKey maps a normalized app.GlobalShortcut key name to both
// its X11 keysym (for XCB grabs) and its XDG Shortcuts Specification key name
// (for the XDG GlobalShortcuts portal).
func LookupGlobalShortcutKey(key string) (x11Symbol uint32, xdgName string, ok bool) {
	key = strings.ToUpper(strings.TrimSpace(key))
	switch {
	case len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z':
		lower := key[0] + ('a' - 'A')
		return uint32(lower), string(lower), true
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		return uint32(key[0]), key, true
	case strings.HasPrefix(key, "F"):
		n, err := strconv.Atoi(key[1:])
		if err != nil || n < 1 || n > 24 {
			return 0, "", false
		}
		return 0xffbe + uint32(n-1), "F" + strconv.Itoa(n), true
	case key == "SPACE":
		return ' ', "space", true
	case key == "ENTER":
		return 0xff0d, "Return", true
	case key == "ESCAPE":
		return 0xff1b, "Escape", true
	case key == "TAB":
		return 0xff09, "Tab", true
	case key == "`":
		return '`', "grave", true
	case key == "-":
		return '-', "minus", true
	case key == "=":
		return '=', "equal", true
	case key == "[":
		return '[', "bracketleft", true
	case key == "]":
		return ']', "bracketright", true
	case key == "\\":
		return '\\', "backslash", true
	case key == ";":
		return ';', "semicolon", true
	case key == "'":
		return '\'', "apostrophe", true
	case key == ",":
		return ',', "comma", true
	case key == ".":
		return '.', "period", true
	case key == "/":
		return '/', "slash", true
	default:
		return 0, "", false
	}
}

// RegisterPortalGlobalShortcut registers a system-wide shortcut through the
// XDG Desktop Portal (org.freedesktop.portal.GlobalShortcuts), allowing
// Wayland sessions to deliver global activations without X11 key grabs.
//
// CreateSession is synchronous and bounded (D-Bus call timeout plus
// portalShortcutSetupTimeout) so an absent session bus or missing portal
// interface is reported immediately as ErrGlobalShortcutUnsupported while
// real portal failures return distinct errors. BindShortcuts completes
// asynchronously on the portal loop so the calling thread is never blocked on
// a desktop confirmation dialog; when completed is non-nil it is invoked at
// most once with the portal's BindShortcuts outcome and any bound trigger
// description.
//
// Per the XDG GlobalShortcuts specification, session_handle_token only names
// the per-connection D-Bus session object path; desktop portals persist user
// approvals across restarts by application ID and shortcut ID (portalShortcutID).
//
// The returned stop is idempotent and safe to call from inside pressed or
// completed (an in-flight callback may finish after stop returns).
func RegisterPortalGlobalShortcut(modifiers gfx.Modifiers, xdgKey, appID string, pressed func(), completed func(PortalGlobalShortcutResult)) (func(), error) {
	return registerPortalGlobalShortcutWithDial(dbus.DialSession, modifiers, xdgKey, appID, pressed, completed)
}

func registerPortalGlobalShortcutWithDial(dial func() (*dbus.Conn, error), modifiers gfx.Modifiers, xdgKey, appID string, pressed func(), completed func(PortalGlobalShortcutResult)) (func(), error) {
	if pressed == nil {
		return nil, errors.New("linux: global shortcut callback is nil")
	}
	conn, err := dial()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
	}
	stop, err := registerPortalGlobalShortcutOnConn(conn, modifiers, xdgKey, pressed, completed)
	if err == nil {
		return stop, nil
	}
	conn.Close()
	if !errors.Is(err, ErrGlobalShortcutPermissionDenied) {
		return nil, err
	}
	appID = normalizePortalAppID(appID)
	if appID == "" {
		return nil, err
	}
	// CreateSession already bound conn's sender to an empty app ID inside
	// xdg-desktop-portal, so host registration must happen on a fresh
	// connection before any org.freedesktop.portal call.
	retryConn, dialErr := dial()
	if dialErr != nil {
		return nil, fmt.Errorf("%w (app registry dial failed: %v)", err, dialErr)
	}
	if regErr := registerPortalAppID(retryConn, appID); regErr != nil {
		retryConn.Close()
		return nil, fmt.Errorf("%w (app registry %q: %v)", err, appID, regErr)
	}
	stop, retryErr := registerPortalGlobalShortcutOnConn(retryConn, modifiers, xdgKey, pressed, completed)
	if retryErr != nil {
		retryConn.Close()
		return nil, retryErr
	}
	return stop, nil
}

// normalizePortalAppID returns the trimmed desktop application ID if it is
// safe to send to org.freedesktop.host.portal.Registry.Register, or "".
// It intentionally does not fall back to the executable basename, because an
// unrelated <exe>.desktop file could claim the shortcut or miss the real ID.
func normalizePortalAppID(appID string) string {
	appID = strings.TrimSpace(appID)
	if appID == "" || strings.ContainsAny(appID, `/\`) {
		return ""
	}
	for _, r := range appID {
		if r < ' ' || r == 0x7f {
			return ""
		}
	}
	return appID
}

func registerPortalAppID(conn portalCaller, appID string) error {
	_, err := conn.Call(portalName, portalPath, portalRegistry, "Register", "sa{sv}", encodeRegisterApp(appID))
	return err
}

func encodeRegisterApp(appID string) []byte {
	var encoder dbus.Encoder
	encoder.String(appID)
	options := encoder.BeginArray(8)
	encoder.EndArray(options)
	return encoder.Bytes()
}

func registerPortalGlobalShortcutOnConn(conn *dbus.Conn, modifiers gfx.Modifiers, xdgKey string, pressed func(), completed func(PortalGlobalShortcutResult)) (func(), error) {
	trigger, ok := portalShortcutTrigger(modifiers, xdgKey)
	if !ok {
		return nil, fmt.Errorf("linux: unsupported portal global shortcut key %q", xdgKey)
	}
	createToken := fmt.Sprintf("viva_gs_create_%d_%d", os.Getpid(), requestCounter.Add(1))
	sessionToken := fmt.Sprintf("viva_gs_session_%d_%d", os.Getpid(), requestCounter.Add(1))
	bindToken := fmt.Sprintf("viva_gs_bind_%d_%d", os.Getpid(), requestCounter.Add(1))

	createHandle := requestHandle(conn.UniqueName(), createToken)
	bindHandle := requestHandle(conn.UniqueName(), bindToken)

	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+createHandle+"'"); err != nil {
		if busServiceMissing(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal AddMatch: %w", err)
	}
	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+bindHandle+"'"); err != nil {
		if busServiceMissing(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal AddMatch: %w", err)
	}
	if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalGlobalShortcuts+"',member='Activated'"); err != nil {
		if busServiceMissing(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal AddMatch: %w", err)
	}
	if err := addMatch(conn, portalGoneMatch); err != nil {
		if busServiceMissing(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal AddMatch: %w", err)
	}

	reply, err := conn.Call(portalName, portalPath, portalGlobalShortcuts, "CreateSession", "a{sv}", encodeCreateSessionOptions(createToken, sessionToken))
	if err != nil {
		if busServiceMissing(err) || isPortalNotSupportedError(err) {
			return nil, fmt.Errorf("%w: %v", ErrGlobalShortcutUnsupported, err)
		}
		if isPortalNotAllowedError(err) {
			return nil, fmt.Errorf("%w: %w", ErrGlobalShortcutPermissionDenied, err)
		}
		return nil, fmt.Errorf("linux: global shortcuts portal CreateSession: %w", err)
	}
	if actual := reply.Args().String(); actual != "" && actual != createHandle {
		createHandle = actual
		if err := addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+createHandle+"'"); err != nil {
			return nil, fmt.Errorf("linux: global shortcuts portal AddMatch: %w", err)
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
	callbacks := make(chan struct{}, 1)
	results := make(chan PortalGlobalShortcutResult, 1)

	go func() {
		for {
			select {
			case res, ok := <-results:
				if !ok {
					return
				}
				if completed != nil {
					completed(res)
				}
			case <-callbacks:
				select {
				case <-done:
					return
				default:
				}
				pressed()
			case <-done:
				// Drain any final completion result sent just before the poll
				// loop exited (for example a BindShortcuts failure/cancellation).
				select {
				case res, ok := <-results:
					if ok && completed != nil {
						completed(res)
					}
				default:
				}
				return
			}
		}
	}()

	go func() {
		defer close(done)
		defer wakeRead.Close()
		defer wakeWrite.Close()
		runPortalShortcutLoop(conn, int32(wakeRead.Fd()), sessionPath, bindSerial, bindHandle, callbacks, results)
	}()

	// Wait only on done (the poll loop that owns the D-Bus socket), never on
	// the callback goroutine, so calling stop() from inside pressed or
	// completed cannot deadlock.
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = wakeWrite.Close()
			<-done
		})
	}, nil
}

func runPortalShortcutLoop(
	conn *dbus.Conn,
	wakeFD int32,
	sessionPath string,
	bindSerial uint32,
	bindHandle string,
	callbacks chan<- struct{},
	results chan<- PortalGlobalShortcutResult,
) {
	bindPending := true
	reportResult := func(res PortalGlobalShortcutResult) {
		if !bindPending {
			return
		}
		bindPending = false
		select {
		case results <- res:
		default:
		}
	}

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
			reportResult(PortalGlobalShortcutResult{
				Status: PortalGlobalShortcutFailed,
				Err:    fmt.Errorf("linux: global shortcuts portal connection closed: %w", err),
			})
			return
		}
		for _, message := range messages {
			message.CloseFDs()
			switch message.Type {
			case dbus.TypeReturn:
				if message.ReplySerial == bindSerial && message.Signature == "o" {
					if actual := message.Args().String(); actual != "" && actual != bindHandle {
						bindHandle = actual
						_ = addMatch(conn, "type='signal',sender='"+portalName+"',interface='"+portalRequest+"',member='Response',path='"+bindHandle+"'")
					}
				}
			case dbus.TypeError:
				if message.ReplySerial == bindSerial {
					text := ""
					if message.Signature == "s" {
						text = message.Args().String()
					}
					err := error(&dbus.Error{Name: message.ErrorName, Text: text})
					if isPortalNotAllowedError(err) {
						err = fmt.Errorf("%w: %w", ErrGlobalShortcutPermissionDenied, err)
					}
					reportResult(PortalGlobalShortcutResult{
						Status: PortalGlobalShortcutFailed,
						Err:    err,
					})
					return
				}
			case dbus.TypeSignal:
				switch {
				case message.Interface == portalRequest && message.Member == "Response" && message.Path == bindHandle:
					code, boundTrigger, parseErr := parseBindShortcutsResponse(message.Body, portalShortcutID)
					if parseErr != nil {
						reportResult(PortalGlobalShortcutResult{
							Status: PortalGlobalShortcutFailed,
							Err:    fmt.Errorf("linux: global shortcuts portal BindShortcuts answered badly: %w", parseErr),
						})
						return
					}
					switch code {
					case 0:
						reportResult(PortalGlobalShortcutResult{
							Status:       PortalGlobalShortcutBound,
							Trigger:      boundTrigger,
							TriggerUnset: strings.TrimSpace(boundTrigger) == "",
						})
					case 1:
						reportResult(PortalGlobalShortcutResult{
							Status: PortalGlobalShortcutCanceled,
							Err:    ErrGlobalShortcutCanceled,
						})
						return
					default:
						reportResult(PortalGlobalShortcutResult{
							Status: PortalGlobalShortcutFailed,
							Err:    fmt.Errorf("linux: global shortcuts portal BindShortcuts failed (response %d)", code),
						})
						return
					}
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
						reportResult(PortalGlobalShortcutResult{
							Status: PortalGlobalShortcutFailed,
							Err:    errors.New("linux: desktop portal exited before BindShortcuts completed"),
						})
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
			reportResult(PortalGlobalShortcutResult{
				Status: PortalGlobalShortcutFailed,
				Err:    fmt.Errorf("linux: global shortcuts portal poll: %w", err),
			})
			return
		}
		if fds[1].Revents != 0 {
			// Caller invoked stop().
			return
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			reportResult(PortalGlobalShortcutResult{
				Status: PortalGlobalShortcutFailed,
				Err:    errors.New("linux: global shortcuts portal socket closed"),
			})
			return
		}
	}
}

func waitPortalCreateSession(conn *dbus.Conn, createHandle, fallbackSession string) (string, error) {
	deadline := time.Now().Add(portalShortcutSetupTimeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", errors.New("linux: global shortcuts portal CreateSession timed out")
		}
		messages, err := conn.Wait(remaining)
		if err != nil {
			return "", fmt.Errorf("linux: global shortcuts portal CreateSession: %w", err)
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
					return "", fmt.Errorf("linux: global shortcuts portal CreateSession answered badly: %w", parseErr)
				}
				switch code {
				case 0:
					if sessionPath == "" {
						sessionPath = fallbackSession
					}
					return sessionPath, nil
				case 1:
					return "", fmt.Errorf("%w: CreateSession canceled", ErrGlobalShortcutCanceled)
				default:
					return "", fmt.Errorf("linux: global shortcuts portal CreateSession failed (response %d)", code)
				}
			case message.Member == "NameOwnerChanged" && message.Signature == "sss":
				args := message.Args()
				if name, _, owner := args.String(), args.String(), args.String(); name == portalName && owner == "" {
					return "", errors.New("linux: desktop portal exited during CreateSession")
				}
			}
		}
	}
}

func isPortalNotSupportedError(err error) bool {
	var failure *dbus.Error
	if !errors.As(err, &failure) {
		return false
	}
	return failure.Name == "org.freedesktop.DBus.Error.NotSupported"
}

func isPortalNotAllowedError(err error) bool {
	var failure *dbus.Error
	if !errors.As(err, &failure) {
		return false
	}
	return failure.Name == portalErrorNotAllowed
}

func sessionHandle(uniqueName, token string) string {
	sender := strings.ReplaceAll(strings.TrimPrefix(uniqueName, ":"), ".", "_")
	return portalSessions + sender + "/" + token
}

// portalShortcutTrigger formats modifiers and an XDG Shortcuts Specification
// key name into a preferred_trigger string (for example "CTRL+ALT+m").
func portalShortcutTrigger(modifiers gfx.Modifiers, xdgKey string) (string, bool) {
	if xdgKey == "" || modifiers == 0 || modifiers & ^(gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierShift|gfx.ModifierMeta) != 0 {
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
	parts = append(parts, xdgKey)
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

func parseBindShortcutsResponse(body []byte, targetID string) (code uint32, triggerDescription string, err error) {
	decoder := dbus.NewDecoder(body)
	code = decoder.Uint32()
	end := decoder.ArrayLength(8)
	for decoder.Pos() < end && decoder.Err() == nil {
		decoder.Align(8)
		key := decoder.String()
		signature := decoder.Signature()
		if key == "shortcuts" && signature == "a(sa{sv})" {
			listEnd := decoder.ArrayLength(8)
			for decoder.Pos() < listEnd && decoder.Err() == nil {
				decoder.Align(8)
				id := decoder.String()
				propsEnd := decoder.ArrayLength(8)
				for decoder.Pos() < propsEnd && decoder.Err() == nil {
					decoder.Align(8)
					propKey := decoder.String()
					propSig := decoder.Signature()
					if id == targetID && propKey == "trigger_description" && propSig == "s" {
						triggerDescription = decoder.String()
						continue
					}
					decoder.Skip(propSig)
				}
			}
			continue
		}
		decoder.Skip(signature)
	}
	return code, triggerDescription, decoder.Err()
}

func parseActivatedSignal(body []byte) (sessionPath, shortcutID string, err error) {
	decoder := dbus.NewDecoder(body)
	sessionPath = decoder.String()
	shortcutID = decoder.String()
	return sessionPath, shortcutID, decoder.Err()
}
