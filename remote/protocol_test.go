//go:build darwin || windows || linux

package remote

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

// The two processes may be built from different versions of Viva, and these constants travel
// as their values. When this test fails because one was added at the end, extend it. When
// one moved, raise Protocol as well.
func TestValuesThatTravelKeepTheirNumbers(t *testing.T) {
	for _, value := range []struct {
		name      string
		got, want int
	}{
		{"gfx.KeyTab", int(gfx.KeyTab), 1}, {"gfx.KeyInsert", int(gfx.KeyInsert), 15}, {"gfx.KeyF12", int(gfx.KeyF12), 27},
		{"gfx.KeyMetaRight", int(gfx.KeyMetaRight), 35}, {"gfx.KeyCapsLock", int(gfx.KeyCapsLock), 36},
		{"gfx.ModifierShift", int(gfx.ModifierShift), 1}, {"gfx.ModifierMeta", int(gfx.ModifierMeta), 8},
		{"gfx.PointerDown", int(gfx.PointerDown), 1}, {"gfx.PointerExit", int(gfx.PointerExit), 4},
		{"gfx.PointerButtonForward", int(gfx.PointerButtonForward), 5}, {"gfx.PointerPen", int(gfx.PointerPen), 2},
		{"gfx.ScrollPhaseEnd", int(gfx.ScrollPhaseEnd), 3}, {"gfx.FileDropDrop", int(gfx.FileDropDrop), 2},
		{"gfx.RoleButton", int(gfx.RoleButton), 1}, {"gfx.RoleTextField", int(gfx.RoleTextField), 9}, {"gfx.RoleColumnHeader", int(gfx.RoleColumnHeader), 23},
		{"gfx.PointerCursorImage", int(gfx.PointerCursorImage), 12}, {"gfx.DirectionRTL", int(gfx.DirectionRTL), 2},
		{"gfx.AlignRight", int(gfx.AlignRight), 2}, {"gfx.MonoClassic", int(gfx.MonoClassic), 1},
		{"app.AccessPress", int(app.AccessPress), 1}, {"app.AccessSetSelection", int(app.AccessSetSelection), 7},
		{"app.AppearanceDark", int(app.AppearanceDark), 2},
		{"window.TextInsert", int(window.TextInsert), 1}, {"window.TextCancelComposition", int(window.TextCancelComposition), 8},
		{"window.TextDeleteBackward", int(window.TextDeleteBackward), 1}, {"window.TextDeleteToLineEnd", int(window.TextDeleteToLineEnd), 28},
		{"text.CompositionEmptyCommit", int(text.CompositionEmptyCommit), 5},
		{"KindClose", int(KindClose), 12}, {"KindClosed", int(KindClosed), 71}, {"KindApplication", int(KindApplication), 129},
	} {
		if value.got != value.want {
			t.Errorf("%s is %d and was %d", value.name, value.got, value.want)
		}
	}
}

func TestMessagesKeepTheirBounds(t *testing.T) {
	var stream bytes.Buffer
	scratch, err := WriteMessage(&stream, nil, KindApplication, []byte("one "), []byte("message"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = WriteMessage(&stream, scratch, KindShown); err != nil {
		t.Fatal(err)
	}
	whole := append([]byte(nil), stream.Bytes()...)
	kind, payload, buffer, err := ReadMessage(&stream, nil)
	if err != nil || kind != KindApplication || string(payload) != "one message" {
		t.Fatal(kind, string(payload), err)
	}
	if kind, payload, _, err = ReadMessage(&stream, buffer); err != nil || kind != KindShown || len(payload) != 0 {
		t.Fatal(kind, payload, err)
	}
	if _, _, _, err = ReadMessage(bytes.NewReader(whole[:9]), nil); err == nil {
		t.Error("a message that was cut off was taken")
	}
	for _, size := range []uint32{0, maxMessage + 2, 1<<32 - 1} {
		head := append(binary.LittleEndian.AppendUint32(nil, size), 1)
		if _, _, _, err = ReadMessage(bytes.NewReader(head), nil); !errors.Is(err, ErrMessage) {
			t.Errorf("a message of %d bytes: %v", size, err)
		}
	}
	for _, payload := range [][]byte{nil, {1, 0}, {9, 0, 0, 0, '{', '}'}, {2, 0, 0, 0, 'n', 'o'}, {255, 255, 255, 255}} {
		if _, _, err = SplitFrame(payload); !errors.Is(err, ErrMessage) {
			t.Errorf("the frame % x: %v", payload, err)
		}
	}
	if KeepBuffer(make([]byte, keptBuffer+1)) != nil {
		t.Error("the buffer of a large picture is kept")
	}
}

func TestErrorsKeepTheirIdentity(t *testing.T) {
	travel := func(err error) error {
		var reply Reply
		reply.Fail(err)
		data, _ := json.Marshal(reply)
		reply = Reply{}
		if json.Unmarshal(data, &reply) != nil {
			t.Fatal(string(data))
		}
		return reply.Err()
	}
	for _, known := range []error{app.ErrCanceled, app.ErrUnsupported, app.ErrNoImage, app.ErrNoFiles} {
		if got := travel(fmt.Errorf("app: %w", known)); !errors.Is(got, known) {
			t.Errorf("%v arrived as %v", known, got)
		}
	}
	if got := travel(errors.New("disk full")); got == nil || got.Error() != "disk full" {
		t.Errorf("another error arrived as %v", got)
	}
	if got := travel(nil); got != nil {
		t.Errorf("success arrived as %v", got)
	}
}

type observedConn struct {
	net.Conn
	closed chan struct{}
}

func (c observedConn) Close() error {
	err := c.Conn.Close()
	close(c.closed)
	return err
}

func TestBlockedFrameDoesNotStopOtherWindows(t *testing.T) {
	guest := NewGuest()
	done := make(chan error, 1)
	go func() { done <- guest.Run(func(*app.Application) error { return nil }) }()
	defer guest.Quit()
	connect := func() (net.Conn, <-chan struct{}) {
		host, conn := net.Pipe()
		closed := make(chan struct{})
		t.Cleanup(func() { host.Close() })
		host.SetDeadline(time.Now().Add(3 * time.Second))
		guest.Show(observedConn{conn, closed}, func(a *app.Application, w *Window) error {
			_, err := a.OpenWindow(app.Config{Title: "test", Width: 10, Height: 10, Paint: func(*gfx.Canvas, gfx.Size) {}}, nil)
			return err
		})
		if k, _, _, err := ReadMessage(host, nil); err != nil || k != KindHello {
			t.Fatalf("hello: %v %v", k, err)
		}
		data, _ := json.Marshal(Configure{Protocol: Protocol, Window: gfx.Size{Width: 10, Height: 10}, Scale: 1})
		if _, err := WriteMessage(host, nil, KindConfigure, data); err != nil {
			t.Fatal(err)
		}
		return host, closed
	}
	a, closed := connect()
	// Consume just the prefix: the writer is now inside the first frame.
	var prefix [1]byte
	if _, err := a.Read(prefix[:]); err != nil {
		t.Fatal(err)
	}
	b, _ := connect()
	if _, err := WriteMessage(b, nil, KindPing, binary.LittleEndian.AppendUint64(nil, 1)); err != nil {
		t.Fatal(err)
	}
	for {
		k, _, _, err := ReadMessage(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if k == KindPong {
			break
		}
	}
	guest.Quit()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run blocked on shutdown")
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("blocked connection survived shutdown")
	}
}

func TestFullQueueDisconnectsSlowHost(t *testing.T) {
	w := &Window{out: make(chan []byte, 1), stopped: make(chan struct{})}
	data := []byte("a")
	if err := w.Send(data); err != nil {
		t.Fatal(err)
	}
	data[0] = 'b'
	if err := w.Send(data); err == nil {
		t.Fatal("full queue accepted another message")
	}
	select {
	case <-w.stopped:
	default:
		t.Fatal("slow host still connected")
	}
	if got := <-w.out; string(got[5:]) != "a" {
		t.Fatalf("queued bytes changed: %q", got)
	}
}

// The guest refuses a host of another protocol, says why, and goes on without the window.
func TestAGuestRefusesAnotherProtocol(t *testing.T) {
	host, conn := net.Pipe()
	defer host.Close()
	guest := NewGuest()
	guest.Show(conn, func(*app.Application, *Window) error {
		t.Error("the window was opened")
		return nil
	})
	reason := make(chan string, 1)
	go func() {
		defer guest.Quit()
		if kind, _, _, err := ReadMessage(host, nil); kind != KindHello || err != nil {
			reason <- fmt.Sprint(kind, err)
			return
		}
		data, _ := json.Marshal(Configure{Protocol: Protocol + 1})
		if _, err := WriteMessage(host, nil, KindConfigure, data); err != nil {
			reason <- err.Error()
			return
		}
		_, payload, _, err := ReadMessage(host, nil)
		reason <- fmt.Sprint(string(payload), err)
	}()
	if err := guest.Run(func(*app.Application) error { return nil }); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{"Error":%q}<nil>`, (&ProtocolError{Peer: Protocol + 1}).Error())
	if got := <-reason; got != want {
		t.Fatalf("the host was told %s", got)
	}
}
