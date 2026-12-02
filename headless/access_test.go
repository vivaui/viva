//go:build darwin || windows || linux

package headless

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// accessApp is a form a screen reader operates: a button, a disabled button,
// a text field, a slider, and a modal dialog that opens over them.
type accessApp struct {
	saves, deletes, oks int
	volume              float64
	modal               bool
	editor              text.Editor
}

var accessDialog = gfx.Item(100)

func (a *accessApp) config() app.Config {
	return app.Config{
		Title: "access", Width: 320, Height: 240,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.HitWithLabel(gfx.Item(1), gfx.Rect{X: 16, Y: 16, Width: 80, Height: 24}, "Save")
			if canvas.Clicked(gfx.Item(1)) {
				a.saves++
			}
			canvas.HitWithOptions(gfx.Item(2), gfx.Rect{X: 112, Y: 16, Width: 80, Height: 24}, "Delete", gfx.HitOptions{Disabled: true})
			if canvas.Clicked(gfx.Item(2)) {
				a.deletes++
			}
			canvas.HitWithOptions(gfx.Item(3), gfx.Rect{X: 16, Y: 56, Width: 200, Height: 24}, "Name",
				gfx.HitOptions{Role: gfx.RoleTextField, Value: a.editor.String()})
			canvas.HitWithOptions(gfx.Item(4), gfx.Rect{X: 16, Y: 96, Width: 200, Height: 16}, "Volume", gfx.HitOptions{
				Role: gfx.RoleSlider, Range: gfx.ValueRange{Now: a.volume, Min: 0, Max: 100, Step: 10, Set: true},
			})
			if a.modal {
				canvas.PushFocusScope(accessDialog)
				canvas.TrapFocus(accessDialog)
				canvas.Block(gfx.Rect{Width: size.Width, Height: size.Height})
				canvas.HitWithLabel(gfx.Item(5), gfx.Rect{X: 120, Y: 180, Width: 80, Height: 24}, "OK")
				if canvas.Clicked(gfx.Item(5)) {
					a.oks++
				}
				canvas.PopFocusScope()
			}
		},
		OnKey: func(event gfx.KeyEvent) gfx.EventResult {
			switch event.Key {
			case gfx.KeyUp:
				a.volume = min(a.volume+10, 100)
			case gfx.KeyDown:
				a.volume = max(a.volume-10, 0)
			case gfx.KeyHome:
				a.volume = 0
			case gfx.KeyEnd:
				a.volume = 100
			default:
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		},
		TextInput: func(app.TextInputContext) *app.TextInput {
			return &app.TextInput{Editor: &a.editor, Bounds: gfx.Rect{X: 16, Y: 56, Width: 200, Height: 24}, FontSize: 13}
		},
	}
}

func openAccessApp(t *testing.T) (*Session, *accessApp) {
	t.Helper()
	target := &accessApp{}
	session, err := Open(target.config(), nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(session.Close)
	return session, target
}

// perform names a node as a test does, by selector, and makes one request of it.
func perform(t *testing.T, session *Session, selector string, request app.AccessRequest) bool {
	t.Helper()
	hit, err := session.LocateNode(selector)
	if err != nil {
		t.Fatal(err)
	}
	request.Node = hit.ID
	handled, err := session.PerformAccess(request)
	if err != nil {
		t.Fatal(err)
	}
	return handled
}

func TestPerformAccessOperatesControlsAsTheirKeysAndClicksDo(t *testing.T) {
	session, target := openAccessApp(t)

	if !perform(t, session, "Save", app.AccessRequest{Action: app.AccessPress}) || target.saves != 1 {
		t.Fatalf("press: saves = %d", target.saves)
	}
	if focus, _ := session.AccessByName("Save"); !focus.Focused {
		t.Error("a pressed button does not have the keyboard, as a Tab onto it and Space would leave it")
	}

	if perform(t, session, "Delete", app.AccessRequest{Action: app.AccessPress}) || target.deletes != 0 {
		t.Fatalf("a disabled control took a press: deletes = %d", target.deletes)
	}

	if !perform(t, session, "textfield:Name", app.AccessRequest{Action: app.AccessSetText, Text: "web-01"}) {
		t.Fatal("set text refused")
	}
	if got := target.editor.String(); got != "web-01" {
		t.Fatalf("editor = %q", got)
	}
	if node, _ := session.AccessByRole(gfx.RoleTextField, "Name"); node.Value != "web-01" || !node.Focused {
		t.Errorf("the tree does not report the new text on the focused field: %+v", node)
	}

	before := target.volume
	if !perform(t, session, "slider:Volume", app.AccessRequest{Action: app.AccessIncrement}) || target.volume <= before {
		t.Fatalf("increment: volume %v -> %v", before, target.volume)
	}
	if !perform(t, session, "slider:Volume", app.AccessRequest{Action: app.AccessSetNumber, Number: 70}) || target.volume != 70 {
		t.Fatalf("set number: volume = %v", target.volume)
	}
	if node, _ := session.AccessByRole(gfx.RoleSlider, "Volume"); node.Range.Now != target.volume {
		t.Errorf("the tree reports %v, the slider holds %v", node.Range.Now, target.volume)
	}

	// An action a node's role does not offer is refused, not turned into another.
	if perform(t, session, "Save", app.AccessRequest{Action: app.AccessIncrement}) {
		t.Error("a button took an increment")
	}
}

func TestPerformAccessDropsRequestsForNodesBehindAModal(t *testing.T) {
	session, target := openAccessApp(t)
	// Name the node while the page is live, as a screen reader holds it.
	save, err := session.LocateNode("Save")
	if err != nil {
		t.Fatal(err)
	}
	target.modal = true
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if _, ok := session.AccessByName("Save"); ok {
		t.Fatal("the tree still shows a node behind the modal")
	}
	for _, request := range []app.AccessRequest{
		{Node: save.ID, Action: app.AccessPress},
		{Node: save.ID, Action: app.AccessFocus},
	} {
		if handled, err := session.PerformAccess(request); handled || err != nil {
			t.Fatalf("request %d behind the modal = %v, %v", request.Action, handled, err)
		}
	}
	if target.saves != 0 {
		t.Fatalf("a button behind the modal was pressed %d times", target.saves)
	}
	if focus := session.Snapshot().Focused; focus == save.ID {
		t.Fatal("the keyboard moved behind the modal")
	}
	if !perform(t, session, "OK", app.AccessRequest{Action: app.AccessPress}) || target.oks != 1 {
		t.Fatalf("the dialog's own button: oks = %d", target.oks)
	}

	target.modal = false
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if handled, _ := session.PerformAccess(app.AccessRequest{Node: save.ID, Action: app.AccessPress}); !handled || target.saves != 1 {
		t.Fatalf("after the modal closed: handled %v, saves %d", handled, target.saves)
	}
}

func TestAccessCommand(t *testing.T) {
	session, target := openAccessApp(t)
	for _, step := range [][2]string{
		{"access press Save", "ok handled\n"},
		{"access press Delete", "ok refused\n"},
		{`access set textfield:Name "db 02"`, "ok handled\n"},
		{"access increment slider:Volume", "ok handled\n"},
		{"access decrement slider:Volume", "ok handled\n"},
		{"access set slider:Volume 40", "ok handled\n"},
		{"access select textfield:Name 0 2", "ok handled\n"},
		{"access focus Save", "ok handled\n"},
	} {
		if reply, _ := execute(session, step[0]); reply != step[1] {
			t.Fatalf("%s: %q, want %q", step[0], reply, step[1])
		}
	}
	if target.saves != 1 || target.deletes != 0 || target.editor.String() != "db 02" || target.volume != 40 {
		t.Fatalf("saves %d deletes %d editor %q volume %v", target.saves, target.deletes, target.editor.String(), target.volume)
	}
	if selection := target.editor.Selection(); selection.Start != 0 || selection.End != 2 {
		t.Errorf("selection = %+v", selection)
	}

	target.modal = true
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if reply, _ := execute(session, "access press Save"); reply != "ok refused\n" {
		t.Fatalf("behind the modal: %q", reply)
	}
	if target.saves != 1 {
		t.Fatalf("saves = %d", target.saves)
	}

	for _, command := range []string{
		"access", "access press", "access wave Save", "access set slider:Volume loud",
		"access select textfield:Name 1", "access press Save extra", `access press "no such control"`,
	} {
		if reply, _ := execute(session, command); !strings.HasPrefix(reply, "error ") {
			t.Errorf("%s: %q", command, reply)
		}
	}
}
