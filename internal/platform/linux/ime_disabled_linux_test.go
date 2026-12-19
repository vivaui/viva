//go:build !android

package linux

import (
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/fcitx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

type restoringIMEDaemon struct{ opened []*fakeIMEContext }

func (*restoringIMEDaemon) FD() int                     { return -1 }
func (*restoringIMEDaemon) Dispatch() error             { return nil }
func (*restoringIMEDaemon) Err() error                  { return nil }
func (*restoringIMEDaemon) Deadline() (time.Time, bool) { return time.Time{}, false }
func (*restoringIMEDaemon) Expire()                     {}
func (d *restoringIMEDaemon) open(*linuxIME) (inputMethodContext, error) {
	c := &fakeIMEContext{}
	d.opened = append(d.opened, c)
	return c, nil
}

func setDisabledIME(t testing.TB, h *imeHarness, disabled bool) {
	t.Helper()
	field := h.input.input
	field.DisableIME = disabled
	field.Terminal, field.KeyReleases = disabled, disabled
	if _, _, err := h.input.prepare(platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: &field}}); err != nil {
		t.Fatal(err)
	}
}

func TestDisabledIMEDropsPendingResultsAndRestoresTextInput(t *testing.T) {
	h := newIMEHarness(t)
	daemon := &restoringIMEDaemon{}
	h.ime.app.inputMethod = daemon
	h.focus(t)
	stale := h.ime.fcitxHandler()
	h.ime.processKey('n', &xcbInputEvent{Detail: 57}, platform.KeyEvent{Text: "n"})
	pending := h.context.keys[0].done
	setDisabledIME(t, h, true)
	// The flag must take effect even before the post-frame sync runs.
	stale.Commit("旧文本")
	stale.Preedit(fcitx.PreeditEvent{Text: "ni", Visible: true})
	stale.Forward('x', 0, false)
	if h.editor.String() != "" || len(h.delivered) != 0 {
		t.Fatal("old IME text reached the raw-key surface")
	}
	h.ime.sync()
	if !h.context.closed || h.ime.active || h.ime.context != nil || h.ime.pendingKeys != 0 {
		t.Fatal("disabled input retained its native context or pending keys")
	}
	pending(false)
	keymap, event := letterKey(0)
	if err := h.ime.router.key(keymap, event, false); err != nil {
		t.Fatal(err)
	}
	h.ime.pressModifier(0xffe1, &xcbInputEvent{Detail: 50})
	h.ime.release(keymap, event)
	if len(h.context.keys) != 1 || len(h.delivered) != 1 || h.delivered[0].Typed != "n" || h.delivered[0].Code != 57 {
		t.Fatalf("raw key was intercepted: daemon=%d delivered=%+v", len(h.context.keys), h.delivered)
	}
	setDisabledIME(t, h, false)
	h.ime.sync()
	if !h.ime.active || len(daemon.opened) != 1 {
		t.Fatal("text input did not reopen its native context")
	}
	stale.Commit("过期")
	if h.editor.String() != "" {
		t.Fatal("retired context committed into the restored field")
	}
	if !h.ime.processKey('n', event, platform.KeyEvent{Text: "n"}) {
		t.Fatal("restored field bypassed IME")
	}
	h.ime.commit("你")
	daemon.opened[0].keys[0].done(true)
	if h.editor.String() != "你" {
		t.Fatalf("restored composition=%q", h.editor.String())
	}
}

func TestDisabledIMEBypassesComposeAndDoesNotResumeOldDeadKey(t *testing.T) {
	h := newIMEHarness(t)
	h.input.compose.feed(0xfe51) // dead acute
	setDisabledIME(t, h, true)
	if h.input.compose.pending() {
		t.Fatal("entering raw input kept a pending dead key")
	}
	if err := h.ime.router.deliverTyped(platform.KeyEvent{Text: "n", Typed: "n", Code: 57}, 'n'); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0].Typed != "n" {
		t.Fatalf("raw key composed: %+v", h.delivered)
	}
	// Compose itself must not consume a key pressed while IME is disabled.
	if err := h.ime.router.deliverTyped(platform.KeyEvent{}, 0xfe51); err != nil {
		t.Fatal(err)
	}
	if h.input.compose.pending() {
		t.Fatal("disabled input started local compose")
	}
	setDisabledIME(t, h, false)
	if err := h.ime.router.deliverTyped(platform.KeyEvent{Text: "n"}, 'n'); err != nil {
		t.Fatal(err)
	}
	if h.editor.String() != "n" {
		t.Fatalf("old dead key affected restored field: %q", h.editor.String())
	}
}

// This uses the real Fcitx 4 protocol, engine, preedit and commit callbacks.
func TestNativeFcitxDisabledIME(t *testing.T) {
	if os.Getenv("VIVA_FCITX_NATIVE") != "1" {
		t.Skip("requires a private Fcitx 4 daemon")
	}
	bus, err := fcitx.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	h := newIMEHarness(t)
	h.ime.context = nil
	h.ime.app.inputMethod = fcitxDaemon{bus}
	h.ime.sync()
	h.focus(t)
	defer h.ime.close()
	press := func(symbol uint32, code uint8, state uint16) {
		t.Helper()
		if !h.ime.processKey(symbol, &xcbInputEvent{Detail: code, State: state}, platform.KeyEvent{}) {
			t.Fatal("native context refused key")
		}
		deadline := time.Now().Add(3 * time.Second)
		for h.ime.pendingKeys != 0 {
			if time.Now().After(deadline) {
				t.Fatal("Fcitx key timed out")
			}
			if err := bus.Dispatch(); err != nil {
				t.Fatal(err)
			}
			bus.Expire()
			if err := bus.Err(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Millisecond)
		}
	}
	compose := func() {
		press(' ', 65, 4) // enable pinyin for this new context
		for _, k := range []struct {
			s uint32
			c uint8
		}{{'n', 57}, {'i', 31}, {'h', 43}, {'a', 38}, {'o', 32}} {
			press(k.s, k.c, 0)
		}
		if !h.input.state.Composing {
			t.Fatalf("no native preedit: %q", h.editor.String())
		}
	}
	compose()
	// A desktop has its own text owner; local preedit must never become remote text.
	setDisabledIME(t, h, true)
	h.ime.sync()
	if h.ime.context != nil || h.ime.active {
		t.Fatal("native context remains active")
	}
	before := h.editor.String()
	keymap, event := letterKey(0)
	if err := h.ime.router.key(keymap, event, false); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0].Typed != "n" || h.editor.String() != before {
		t.Fatal("native IME consumed a desktop key")
	}
	// Return to an empty ordinary editor, as focus moving back to an app field does.
	h.editor = text.NewEditor("")
	h.input.state = platform.EditorState(h.editor)
	h.input.input.State = h.input.state
	setDisabledIME(t, h, false)
	h.ime.sync()
	compose()
	press(' ', 65, 0)
	if h.editor.String() != "你好" || h.input.state.Composing {
		t.Fatalf("native input did not restore: %q", h.editor.String())
	}
}

func BenchmarkDisabledIMEKey(b *testing.B) {
	h := newIMEHarness(b)
	setDisabledIME(b, h, true)
	h.ime.sync()
	event := &xcbInputEvent{Detail: 57}
	b.ReportAllocs()
	for b.Loop() {
		if h.ime.processKey('n', event, platform.KeyEvent{Text: "n"}) {
			b.Fatal("disabled IME took key")
		}
	}
}
