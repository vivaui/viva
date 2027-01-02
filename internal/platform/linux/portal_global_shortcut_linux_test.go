package linux

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/dbus"
)

func TestLookupGlobalShortcutKeyAndTrigger(t *testing.T) {
	cases := []struct {
		name        string
		modifiers   gfx.Modifiers
		key         string
		wantSymbol  uint32
		wantXDG     string
		wantTrigger string
		ok          bool
	}{
		{"Ctrl+Alt+M", gfx.ModifierControl | gfx.ModifierAlt, "M", 'm', "m", "CTRL+ALT+m", true},
		{"Ctrl+Shift+Space", gfx.ModifierControl | gfx.ModifierShift, "SPACE", ' ', "space", "CTRL+SHIFT+space", true},
		{"Meta+F12", gfx.ModifierMeta, "F12", 0xffc9, "F12", "LOGO+F12", true},
		{"Alt+Enter", gfx.ModifierAlt, "ENTER", 0xff0d, "Return", "ALT+Return", true},
		{"Ctrl+Tab", gfx.ModifierControl, "TAB", 0xff09, "Tab", "CTRL+Tab", true},
		{"Alt+Escape", gfx.ModifierAlt, "ESCAPE", 0xff1b, "Escape", "ALT+Escape", true},
		{"Ctrl+Alt+5", gfx.ModifierControl | gfx.ModifierAlt, "5", '5', "5", "CTRL+ALT+5", true},
		{"Meta+`", gfx.ModifierMeta, "`", '`', "grave", "LOGO+grave", true},
		{"Meta+-", gfx.ModifierMeta, "-", '-', "minus", "LOGO+minus", true},
		{"Meta+=", gfx.ModifierMeta, "=", '=', "equal", "LOGO+equal", true},
		{"Meta+[", gfx.ModifierMeta, "[", '[', "bracketleft", "LOGO+bracketleft", true},
		{"Meta+]", gfx.ModifierMeta, "]", ']', "bracketright", "LOGO+bracketright", true},
		{"Meta+\\", gfx.ModifierMeta, "\\", '\\', "backslash", "LOGO+backslash", true},
		{"Meta+;", gfx.ModifierMeta, ";", ';', "semicolon", "LOGO+semicolon", true},
		{"Meta+'", gfx.ModifierMeta, "'", '\'', "apostrophe", "LOGO+apostrophe", true},
		{"Meta+,", gfx.ModifierMeta, ",", ',', "comma", "LOGO+comma", true},
		{"Meta+.", gfx.ModifierMeta, ".", '.', "period", "LOGO+period", true},
		{"Meta+/", gfx.ModifierMeta, "/", '/', "slash", "LOGO+slash", true},
		{"unsupported key", gfx.ModifierControl, "HOME", 0, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sym, xdg, ok := LookupGlobalShortcutKey(tc.key)
			if ok != tc.ok || sym != tc.wantSymbol || xdg != tc.wantXDG {
				t.Fatalf("LookupGlobalShortcutKey(%q) = (%#x, %q, %v), want (%#x, %q, %v)", tc.key, sym, xdg, ok, tc.wantSymbol, tc.wantXDG, tc.ok)
			}
			if !tc.ok {
				return
			}
			got, trigOK := portalShortcutTrigger(tc.modifiers, xdg)
			if !trigOK || got != tc.wantTrigger {
				t.Fatalf("portalShortcutTrigger(%v, %q) = (%q, %v), want (%q, true)", tc.modifiers, xdg, got, trigOK, tc.wantTrigger)
			}
		})
	}
	if _, ok := portalShortcutTrigger(0, "m"); ok {
		t.Fatal("portalShortcutTrigger accepted zero modifiers")
	}
}

func TestPortalCreateSessionResponseParsing(t *testing.T) {
	var body dbus.Encoder
	body.Uint32(0)
	entries := body.BeginArray(8)
	body.Align(8)
	body.String("version")
	body.Variant("u")
	body.Uint32(1)
	body.Align(8)
	body.String("session_handle")
	body.Variant("o")
	body.String("/org/freedesktop/portal/desktop/session/1_42/tok")
	body.EndArray(entries)

	code, path, err := parseCreateSessionResponse(body.Bytes())
	if err != nil || code != 0 || path != "/org/freedesktop/portal/desktop/session/1_42/tok" {
		t.Fatalf("parseCreateSessionResponse = (%d, %q, %v)", code, path, err)
	}
}

type fakeGlobalShortcutPortal struct {
	conn             net.Conn
	reader           *bufio.Reader
	requireAppID     bool
	acceptAppID      string
	registerErrName  string
	registerErrText  string
	createErrName    string
	createErrText    string
	createRespCode   uint32
	bindErrName      string
	bindRespCode     uint32
	bindTriggerDesc  string
	holdBindResponse bool

	mu                          sync.Mutex
	serial                      uint32
	registeredAppID             string
	appIDLocked                 bool
	registerCalls               []string
	sawPortalCallBeforeRegister bool
	sessionPath                 string
	boundID                     string
	boundTrigger                string
	bindReceived                chan struct{}
	requestClosed               chan struct{}
	sessionClosed               chan struct{}
	closed                      chan struct{}
}

func newFakeGlobalShortcutPortal(conn net.Conn) *fakeGlobalShortcutPortal {
	return &fakeGlobalShortcutPortal{
		conn:          conn,
		reader:        bufio.NewReader(conn),
		bindReceived:  make(chan struct{}),
		requestClosed: make(chan struct{}),
		sessionClosed: make(chan struct{}),
		closed:        make(chan struct{}),
	}
}

func (f *fakeGlobalShortcutPortal) writeMsg(msgType byte, replySerial uint32, path, iface, member, errName, sig string, body []byte) error {
	f.mu.Lock()
	f.serial++
	serial := f.serial
	f.mu.Unlock()

	var e dbus.Encoder
	e.Byte('l')
	e.Byte(msgType)
	e.Byte(0)
	e.Byte(1)
	e.Uint32(uint32(len(body)))
	e.Uint32(serial)
	fields := e.BeginArray(8)
	writeField := func(code byte, fieldSig string, writeVal func()) {
		e.Align(8)
		e.Byte(code)
		e.Signature(fieldSig)
		writeVal()
	}
	if path != "" {
		writeField(1, "o", func() { e.String(path) })
	}
	if iface != "" {
		writeField(2, "s", func() { e.String(iface) })
	}
	if member != "" {
		writeField(3, "s", func() { e.String(member) })
	}
	if errName != "" {
		writeField(4, "s", func() { e.String(errName) })
	}
	if msgType == dbus.TypeReturn || msgType == dbus.TypeError {
		writeField(5, "u", func() { e.Uint32(replySerial) })
	}
	if sig != "" {
		writeField(8, "g", func() { e.Signature(sig) })
	}
	e.EndArray(fields)
	e.Align(8)
	raw := append(e.Bytes(), body...)
	_, err := f.conn.Write(raw)
	return err
}

func (f *fakeGlobalShortcutPortal) readMsg() (*dbus.Message, error) {
	var fixed [16]byte
	if _, err := io.ReadFull(f.reader, fixed[:]); err != nil {
		return nil, err
	}
	bodyLen := binary.LittleEndian.Uint32(fixed[4:8])
	serial := binary.LittleEndian.Uint32(fixed[8:12])
	fieldsLen := binary.LittleEndian.Uint32(fixed[12:16])
	paddedFields := (int(fieldsLen) + 7) &^ 7
	rest := make([]byte, paddedFields+int(bodyLen))
	if _, err := io.ReadFull(f.reader, rest); err != nil {
		return nil, err
	}
	msg := &dbus.Message{
		Type:   fixed[1],
		Flags:  fixed[2],
		Serial: serial,
		Body:   rest[paddedFields:],
	}
	fd := dbus.NewDecoder(rest[:fieldsLen])
	for fd.Pos() < int(fieldsLen) && fd.Err() == nil {
		fd.Align(8)
		if fd.Pos() >= int(fieldsLen) {
			break
		}
		code := fd.Byte()
		sig := fd.Signature()
		switch code {
		case 1:
			msg.Path = fd.String()
		case 2:
			msg.Interface = fd.String()
		case 3:
			msg.Member = fd.String()
		case 4:
			msg.ErrorName = fd.String()
		case 5:
			msg.ReplySerial = fd.Uint32()
		case 6:
			msg.Destination = fd.String()
		case 7:
			msg.Sender = fd.String()
		case 8:
			msg.Signature = fd.Signature()
		default:
			fd.Skip(sig)
		}
	}
	return msg, fd.Err()
}

func readStringMap(d *dbus.Decoder) map[string]string {
	out := map[string]string{}
	end := d.ArrayLength(8)
	for d.Pos() < end && d.Err() == nil {
		d.Align(8)
		k := d.String()
		sig := d.Signature()
		if sig == "s" || sig == "o" {
			out[k] = d.String()
		} else {
			d.Skip(sig)
		}
	}
	return out
}

func (f *fakeGlobalShortcutPortal) run() {
	line, err := f.reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "\x00AUTH EXTERNAL ") {
		return
	}
	_, _ = f.conn.Write([]byte("OK 0123456789abcdef\r\n"))
	begin, err := f.reader.ReadString('\n')
	if err != nil || strings.TrimSpace(begin) != "BEGIN" {
		return
	}

	defer close(f.closed)
	var bindOnce, reqCloseOnce, sessCloseOnce sync.Once
	for {
		msg, err := f.readMsg()
		if err != nil {
			return
		}
		switch {
		case msg.Interface == dbusName && msg.Member == "Hello":
			var b dbus.Encoder
			b.String(":1.42")
			_ = f.writeMsg(dbus.TypeReturn, msg.Serial, "", "", "", "", "s", b.Bytes())

		case msg.Interface == dbusName && msg.Member == "AddMatch":
			_ = f.writeMsg(dbus.TypeReturn, msg.Serial, "", "", "", "", "", nil)

		case msg.Interface == portalRegistry && msg.Member == "Register":
			d := dbus.NewDecoder(msg.Body)
			appID := d.String()
			_ = readStringMap(d)
			f.mu.Lock()
			f.registerCalls = append(f.registerCalls, appID)
			locked := f.appIDLocked
			f.mu.Unlock()
			if locked {
				var b dbus.Encoder
				b.String("Could not register app ID: Connection already associated with an application ID")
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", "org.freedesktop.portal.Error.Failed", "s", b.Bytes())
				continue
			}
			if f.registerErrName != "" {
				var b dbus.Encoder
				b.String(f.registerErrText)
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", f.registerErrName, "s", b.Bytes())
				continue
			}
			if f.acceptAppID != "" && appID != f.acceptAppID {
				var b dbus.Encoder
				b.String("Could not register app ID: App info not found for '" + appID + "'")
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", "org.freedesktop.portal.Error.Failed", "s", b.Bytes())
				continue
			}
			f.mu.Lock()
			f.registeredAppID = appID
			f.appIDLocked = true
			f.mu.Unlock()
			_ = f.writeMsg(dbus.TypeReturn, msg.Serial, "", "", "", "", "", nil)

		case msg.Interface == portalGlobalShortcuts && msg.Member == "CreateSession":
			f.mu.Lock()
			if len(f.registerCalls) == 0 {
				f.sawPortalCallBeforeRegister = true
			}
			hasAppID := f.registeredAppID != ""
			f.appIDLocked = true
			f.mu.Unlock()
			if f.requireAppID && !hasAppID {
				var b dbus.Encoder
				b.String("An app id is required")
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", portalErrorNotAllowed, "s", b.Bytes())
				continue
			}
			if f.createErrName != "" {
				text := f.createErrText
				if text == "" {
					text = "not available"
				}
				var b dbus.Encoder
				b.String(text)
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", f.createErrName, "s", b.Bytes())
				continue
			}
			opts := readStringMap(dbus.NewDecoder(msg.Body))
			reqPath := requestHandle(":1.42", opts["handle_token"])
			sessPath := sessionHandle(":1.42", opts["session_handle_token"])
			f.mu.Lock()
			f.sessionPath = sessPath
			f.mu.Unlock()

			var ret dbus.Encoder
			ret.String(reqPath)
			_ = f.writeMsg(dbus.TypeReturn, msg.Serial, "", "", "", "", "o", ret.Bytes())

			var sig dbus.Encoder
			sig.Uint32(f.createRespCode)
			m := sig.BeginArray(8)
			if f.createRespCode == 0 {
				writeStringOption(&sig, "session_handle", sessPath)
			}
			sig.EndArray(m)
			_ = f.writeMsg(dbus.TypeSignal, 0, reqPath, portalRequest, "Response", "", "ua{sv}", sig.Bytes())

		case msg.Interface == portalGlobalShortcuts && msg.Member == "BindShortcuts":
			d := dbus.NewDecoder(msg.Body)
			_ = d.String()
			arrEnd := d.ArrayLength(8)
			var id string
			var props map[string]string
			if d.Pos() < arrEnd {
				d.Align(8)
				id = d.String()
				props = readStringMap(d)
			}
			_ = d.String()
			callOpts := readStringMap(d)
			reqPath := requestHandle(":1.42", callOpts["handle_token"])

			f.mu.Lock()
			f.boundID = id
			f.boundTrigger = props["preferred_trigger"]
			f.mu.Unlock()

			if f.bindErrName != "" {
				var b dbus.Encoder
				b.String("bind rejected by desktop")
				_ = f.writeMsg(dbus.TypeError, msg.Serial, "", "", "", f.bindErrName, "s", b.Bytes())
				bindOnce.Do(func() { close(f.bindReceived) })
				continue
			}

			var ret dbus.Encoder
			ret.String(reqPath)
			_ = f.writeMsg(dbus.TypeReturn, msg.Serial, "", "", "", "", "o", ret.Bytes())

			if !f.holdBindResponse {
				var sig dbus.Encoder
				sig.Uint32(f.bindRespCode)
				m := sig.BeginArray(8)
				if f.bindRespCode == 0 && f.bindTriggerDesc != "" {
					sig.Align(8)
					sig.String("shortcuts")
					sig.Variant("a(sa{sv})")
					scArr := sig.BeginArray(8)
					sig.Align(8)
					sig.String(id)
					scProps := sig.BeginArray(8)
					writeStringOption(&sig, "trigger_description", f.bindTriggerDesc)
					sig.EndArray(scProps)
					sig.EndArray(scArr)
				}
				sig.EndArray(m)
				_ = f.writeMsg(dbus.TypeSignal, 0, reqPath, portalRequest, "Response", "", "ua{sv}", sig.Bytes())
			}
			bindOnce.Do(func() { close(f.bindReceived) })

		case msg.Interface == portalRequest && msg.Member == "Close":
			reqCloseOnce.Do(func() { close(f.requestClosed) })

		case msg.Interface == portalSession && msg.Member == "Close":
			sessCloseOnce.Do(func() { close(f.sessionClosed) })
		}
	}
}

func (f *fakeGlobalShortcutPortal) emitActivated(shortcutID string) error {
	f.mu.Lock()
	sessPath := f.sessionPath
	f.mu.Unlock()
	var body dbus.Encoder
	body.String(sessPath)
	body.String(shortcutID)
	body.Align(8)
	body.Uint32(0)
	body.Uint32(0)
	m := body.BeginArray(8)
	body.EndArray(m)
	return f.writeMsg(dbus.TypeSignal, 0, portalPath, portalGlobalShortcuts, "Activated", "", "osta{sv}", body.Bytes())
}

func startFakePortalSocket(t *testing.T, configure func(*fakeGlobalShortcutPortal)) (string, <-chan *fakeGlobalShortcutPortal) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "bus")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	srvCh := make(chan *fakeGlobalShortcutPortal, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		srv := newFakeGlobalShortcutPortal(conn)
		if configure != nil {
			configure(srv)
		}
		srvCh <- srv
		srv.run()
	}()
	return "unix:path=" + sock, srvCh
}

func TestPortalGlobalShortcutEndToEndOverUnixSocket(t *testing.T) {
	addr, srvCh := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.bindTriggerDesc = "Ctrl+Shift+M"
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	pressed := make(chan struct{}, 2)
	results := make(chan PortalGlobalShortcutResult, 1)
	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {
		pressed <- struct{}{}
	}, func(res PortalGlobalShortcutResult) {
		results <- res
	})
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}

	srv := <-srvCh
	select {
	case <-srv.bindReceived:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BindShortcuts")
	}

	select {
	case res := <-results:
		if res.Status != PortalGlobalShortcutBound || res.Err != nil || res.Trigger != "Ctrl+Shift+M" || res.TriggerUnset {
			t.Fatalf("completion = %+v, want Bound with Trigger=%q and TriggerUnset=false", res, "Ctrl+Shift+M")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BindShortcuts completion result")
	}

	srv.mu.Lock()
	gotID, gotTrigger := srv.boundID, srv.boundTrigger
	srv.mu.Unlock()
	if gotID != portalShortcutID || gotTrigger != "CTRL+ALT+m" {
		t.Fatalf("BindShortcuts got (%q, %q), want (%q, %q)", gotID, gotTrigger, portalShortcutID, "CTRL+ALT+m")
	}

	if err := srv.emitActivated("unrelated"); err != nil {
		t.Fatalf("emitActivated(unrelated): %v", err)
	}
	if err := srv.emitActivated(portalShortcutID); err != nil {
		t.Fatalf("emitActivated(match): %v", err)
	}
	select {
	case <-pressed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for portal shortcut callback")
	}

	stop()
	stop()
	select {
	case <-srv.sessionClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Session.Close on stop")
	}
}

func TestPortalGlobalShortcutBindCanceledResponse(t *testing.T) {
	addr, _ := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.bindRespCode = 1
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	results := make(chan PortalGlobalShortcutResult, 1)
	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, func(res PortalGlobalShortcutResult) {
		results <- res
	})
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}
	defer stop()

	select {
	case res := <-results:
		if res.Status != PortalGlobalShortcutCanceled || !errors.Is(res.Err, ErrGlobalShortcutCanceled) {
			t.Fatalf("completion = %+v, want Canceled with ErrGlobalShortcutCanceled", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for canceled completion result")
	}
}

func TestPortalGlobalShortcutBindFailedResponse(t *testing.T) {
	addr, _ := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.bindRespCode = 2
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	results := make(chan PortalGlobalShortcutResult, 1)
	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, func(res PortalGlobalShortcutResult) {
		results <- res
	})
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}
	defer stop()

	select {
	case res := <-results:
		if res.Status != PortalGlobalShortcutFailed || res.Err == nil || errors.Is(res.Err, ErrGlobalShortcutUnsupported) {
			t.Fatalf("completion = %+v, want Failed with distinct error", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for failed completion result")
	}
}

func TestPortalGlobalShortcutBindDBusError(t *testing.T) {
	addr, _ := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.bindErrName = "org.freedesktop.portal.Error.NotAllowed"
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	results := make(chan PortalGlobalShortcutResult, 1)
	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, func(res PortalGlobalShortcutResult) {
		results <- res
	})
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}
	defer stop()

	select {
	case res := <-results:
		var dbusErr *dbus.Error
		if res.Status != PortalGlobalShortcutFailed || !errors.Is(res.Err, ErrGlobalShortcutPermissionDenied) || !errors.As(res.Err, &dbusErr) || dbusErr.Name != "org.freedesktop.portal.Error.NotAllowed" {
			t.Fatalf("completion = %+v, want Failed with ErrGlobalShortcutPermissionDenied and dbus.Error NotAllowed", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BindShortcuts D-Bus error result")
	}
}

func TestPortalGlobalShortcutCreateSessionFailedIsNotUnsupported(t *testing.T) {
	addr, _ := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.createRespCode = 2
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if err == nil {
		t.Fatal("expected error for non-zero CreateSession response")
	}
	if errors.Is(err, ErrGlobalShortcutUnsupported) {
		t.Fatalf("CreateSession response 2 must not be mapped to ErrGlobalShortcutUnsupported: %v", err)
	}
}

func TestPortalGlobalShortcutReturnsUnsupportedWhenPortalMissing(t *testing.T) {
	addr, _ := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.createErrName = "org.freedesktop.DBus.Error.UnknownInterface"
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if !errors.Is(err, ErrGlobalShortcutUnsupported) {
		t.Fatalf("err = %v, want ErrGlobalShortcutUnsupported", err)
	}
}

func TestPortalGlobalShortcutStopCancelsPendingBind(t *testing.T) {
	addr, srvCh := startFakePortalSocket(t, func(s *fakeGlobalShortcutPortal) {
		s.holdBindResponse = true
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}

	srv := <-srvCh
	select {
	case <-srv.bindReceived:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BindShortcuts")
	}

	stop()
	select {
	case <-srv.requestClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Request.Close when stopping with pending BindShortcuts")
	}
	select {
	case <-srv.sessionClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Session.Close on stop")
	}
}

func startMultiConnFakePortalSocket(t *testing.T, configure func(index int, s *fakeGlobalShortcutPortal)) (string, func() []*fakeGlobalShortcutPortal) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "bus")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	var mu sync.Mutex
	var servers []*fakeGlobalShortcutPortal
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	go func() {
		for index := 0; ; index++ {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			srv := newFakeGlobalShortcutPortal(conn)
			if configure != nil {
				configure(index, srv)
			}
			mu.Lock()
			servers = append(servers, srv)
			mu.Unlock()
			wg.Add(1)
			go func(c net.Conn, s *fakeGlobalShortcutPortal) {
				defer wg.Done()
				defer c.Close()
				s.run()
			}(conn, srv)
		}
	}()
	return "unix:path=" + sock, func() []*fakeGlobalShortcutPortal {
		mu.Lock()
		defer mu.Unlock()
		return append([]*fakeGlobalShortcutPortal(nil), servers...)
	}
}

func TestPortalGlobalShortcutRegisterEncoding(t *testing.T) {
	body := encodeRegisterApp("motty")
	d := dbus.NewDecoder(body)
	if got := d.String(); got != "motty" {
		t.Fatalf("appID = %q, want %q", got, "motty")
	}
	if opts := readStringMap(d); len(opts) != 0 {
		t.Fatalf("options = %v, want empty map", opts)
	}
	if err := d.Err(); err != nil || !d.Done() {
		t.Fatalf("decoder err=%v done=%v", err, d.Done())
	}
}

func TestPortalGlobalShortcutRegistersDesktopAppIDWhenDifferentFromExecutable(t *testing.T) {
	const wantAppID = "dev.example.desktop-app"
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if exeBase := filepath.Base(exe); exeBase == wantAppID {
		t.Fatalf("test fixture requires desktop app ID %q to differ from executable %q", wantAppID, exeBase)
	}
	addr, getServers := startMultiConnFakePortalSocket(t, func(_ int, s *fakeGlobalShortcutPortal) {
		s.requireAppID = true
		s.acceptAppID = wantAppID
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	pressed := make(chan struct{}, 1)
	results := make(chan PortalGlobalShortcutResult, 1)
	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "  "+wantAppID+"  ", func() {
		pressed <- struct{}{}
	}, func(res PortalGlobalShortcutResult) {
		results <- res
	})
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}

	servers := getServers()
	if len(servers) != 2 {
		stop()
		t.Fatalf("connection count = %d, want 2", len(servers))
	}
	first, second := servers[0], servers[1]
	select {
	case <-first.closed:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("first connection was not closed after NotAllowed retry")
	}
	select {
	case res := <-results:
		if res.Status != PortalGlobalShortcutBound || res.Err != nil || !res.TriggerUnset {
			stop()
			t.Fatalf("completion = %+v, want Bound with TriggerUnset=true", res)
		}
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("timed out waiting for BindShortcuts completion")
	}

	first.mu.Lock()
	firstReg := append([]string(nil), first.registerCalls...)
	first.mu.Unlock()
	second.mu.Lock()
	secondReg := append([]string(nil), second.registerCalls...)
	sawBefore := second.sawPortalCallBeforeRegister
	second.mu.Unlock()

	if len(firstReg) != 0 {
		stop()
		t.Fatalf("first connection unexpectedly called Register: %v", firstReg)
	}
	if len(secondReg) != 1 || secondReg[0] != wantAppID || sawBefore {
		stop()
		t.Fatalf("second connection Register=%v sawPortalCallBeforeRegister=%v, want [%q] before CreateSession", secondReg, sawBefore, wantAppID)
	}

	if err := second.emitActivated(portalShortcutID); err != nil {
		stop()
		t.Fatalf("emitActivated: %v", err)
	}
	select {
	case <-pressed:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("timed out waiting for Activated callback on registered connection")
	}

	stop()
	select {
	case <-second.sessionClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Session.Close on stop")
	}
}

func TestPortalGlobalShortcutSkipsRegistryWithoutValidAppID(t *testing.T) {
	for _, tc := range []struct {
		name  string
		appID string
	}{
		{"empty", ""},
		{"whitespace", "   "},
		{"slash", "dev/example.app"},
		{"backslash", `dev\example.app`},
		{"control", "dev.example\napp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr, getServers := startMultiConnFakePortalSocket(t, func(_ int, s *fakeGlobalShortcutPortal) {
				s.requireAppID = true
			})
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

			_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", tc.appID, func() {}, nil)
			if !errors.Is(err, ErrGlobalShortcutPermissionDenied) {
				t.Fatalf("err = %v, want ErrGlobalShortcutPermissionDenied", err)
			}
			servers := getServers()
			if len(servers) != 1 {
				t.Fatalf("connection count = %d, want 1 (must not fall back to executable basename)", len(servers))
			}
			servers[0].mu.Lock()
			regCalls := append([]string(nil), servers[0].registerCalls...)
			servers[0].mu.Unlock()
			if len(regCalls) != 0 {
				t.Fatalf("unexpected Registry.Register calls: %v", regCalls)
			}
			select {
			case <-servers[0].closed:
			case <-time.After(2 * time.Second):
				t.Fatal("connection was not closed")
			}
		})
	}
}

func TestPortalGlobalShortcutDoesNotCallRegistryWhenCreateSessionSucceeds(t *testing.T) {
	addr, getServers := startMultiConnFakePortalSocket(t, nil)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	stop, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}
	defer stop()

	servers := getServers()
	if len(servers) != 1 {
		t.Fatalf("connection count = %d, want 1", len(servers))
	}
	servers[0].mu.Lock()
	regCalls := append([]string(nil), servers[0].registerCalls...)
	servers[0].mu.Unlock()
	if len(regCalls) != 0 {
		t.Fatalf("Registry.Register must not be called when CreateSession already succeeds: %v", regCalls)
	}
}

func TestPortalGlobalShortcutRegistryMissingReturnsPermissionDenied(t *testing.T) {
	addr, getServers := startMultiConnFakePortalSocket(t, func(index int, s *fakeGlobalShortcutPortal) {
		s.requireAppID = true
		if index == 1 {
			s.registerErrName = "org.freedesktop.DBus.Error.UnknownInterface"
			s.registerErrText = "No such interface"
		}
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if err == nil {
		t.Fatal("expected error when Registry interface is missing")
	}
	if !errors.Is(err, ErrGlobalShortcutPermissionDenied) {
		t.Fatalf("err = %v, want ErrGlobalShortcutPermissionDenied", err)
	}
	if errors.Is(err, ErrGlobalShortcutUnsupported) {
		t.Fatalf("err = %v must not be mapped to ErrGlobalShortcutUnsupported", err)
	}
	var dbusErr *dbus.Error
	if !errors.As(err, &dbusErr) || dbusErr.Name != portalErrorNotAllowed {
		t.Fatalf("err = %v, want wrapped dbus.Error %s", err, portalErrorNotAllowed)
	}
	servers := getServers()
	if len(servers) != 2 {
		t.Fatalf("connection count = %d, want 2", len(servers))
	}
	for i, s := range servers {
		select {
		case <-s.closed:
		case <-time.After(2 * time.Second):
			t.Fatalf("connection %d was not closed", i)
		}
	}
}

func TestPortalGlobalShortcutRegistryFailureReturnsPermissionDenied(t *testing.T) {
	const wantAppID = "dev.example.missing"
	addr, getServers := startMultiConnFakePortalSocket(t, func(_ int, s *fakeGlobalShortcutPortal) {
		s.requireAppID = true
		s.acceptAppID = "other.desktop.id"
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", wantAppID, func() {}, nil)
	if !errors.Is(err, ErrGlobalShortcutPermissionDenied) {
		t.Fatalf("err = %v, want ErrGlobalShortcutPermissionDenied", err)
	}
	if !strings.Contains(err.Error(), wantAppID) {
		t.Fatalf("err = %q, want attempted app ID %q in diagnostics", err.Error(), wantAppID)
	}
	servers := getServers()
	if len(servers) != 2 {
		t.Fatalf("connection count = %d, want 2", len(servers))
	}
	for i, s := range servers {
		select {
		case <-s.closed:
		case <-time.After(2 * time.Second):
			t.Fatalf("connection %d was not closed", i)
		}
	}
}

func TestPortalGlobalShortcutRetryStillNotAllowedStopsAfterOneRetry(t *testing.T) {
	addr, getServers := startMultiConnFakePortalSocket(t, func(_ int, s *fakeGlobalShortcutPortal) {
		s.createErrName = portalErrorNotAllowed
		s.createErrText = "denied by policy"
	})
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	_, err := RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {}, nil)
	if !errors.Is(err, ErrGlobalShortcutPermissionDenied) {
		t.Fatalf("err = %v, want ErrGlobalShortcutPermissionDenied", err)
	}
	servers := getServers()
	if len(servers) != 2 {
		t.Fatalf("connection count = %d, want exactly 2 (one retry)", len(servers))
	}
	for i, s := range servers {
		select {
		case <-s.closed:
		case <-time.After(2 * time.Second):
			t.Fatalf("connection %d was not closed", i)
		}
	}
}

func TestPortalGlobalShortcutStopFromCallbackDoesNotDeadlock(t *testing.T) {
	addr, srvCh := startFakePortalSocket(t, nil)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	var stop func()
	ready := make(chan struct{})
	stoppedInCallback := make(chan struct{})
	var err error
	stop, err = RegisterPortalGlobalShortcut(gfx.ModifierControl|gfx.ModifierAlt, "m", "dev.example.app", func() {
		<-ready
		stop()
		close(stoppedInCallback)
	}, nil)
	if err != nil {
		t.Fatalf("RegisterPortalGlobalShortcut failed: %v", err)
	}
	close(ready)

	srv := <-srvCh
	select {
	case <-srv.bindReceived:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BindShortcuts")
	}
	if err := srv.emitActivated(portalShortcutID); err != nil {
		t.Fatalf("emitActivated: %v", err)
	}

	select {
	case <-stoppedInCallback:
	case <-time.After(2 * time.Second):
		t.Fatal("calling stop() from inside pressed callback deadlocked")
	}
}
