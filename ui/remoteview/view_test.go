//go:build darwin || windows || linux

package remoteview

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/remote"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

const (
	guestVariable = "VIVA_REMOTE_TEST_GUEST"
	pagesVariable = "VIVA_REMOTE_TEST_PAGES"
)

func TestMain(m *testing.M) {
	if address := os.Getenv(guestVariable); address != "" {
		if err := runGuest(address); err != nil {
			fmt.Fprintln(os.Stderr, "guest:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// sample is the page both the guest and the reference window show.
type sample struct {
	name, note string
	on         bool
	pick       int
	menu       bool
	clicks     int
	place      func() gfx.Rect
	window     func() gfx.Size
}

func newSample() *sample { return &sample{name: "模块 module", on: true} }

func (s *sample) page() {
	root := ui.Column().Fill()
	if s.place != nil {
		region := s.place()
		size := s.window()
		root = root.PadSides(region.Y, size.Width-region.X-region.Width, size.Height-region.Y-region.Height, region.X)
	}
	root.Children(func() {
		ui.Column().Grow(1).FillWidth().Pad(20).Gap(10).Children(func() {
			ui.Text("进程外界面 Remote page 🎉").FontSize(18).Bold()
			ui.TextField(&s.name, "Name", "Your name")
			ui.Text("Typed: " + s.name)
			ui.TextArea(&s.note, "Note", "Write a note").Height(70).FillWidth()
			ui.Text("Note: " + strings.ReplaceAll(s.note, "\n", "|"))
			ui.Checkbox(&s.on, "Enabled")
			ui.Select(&s.pick, []int{0, 1, 2}, func(pick int) string { return []string{"First choice", "Second choice", "Third choice"}[pick] }).Label("Choice")
			more := ui.Button("More")
			if more.Clicked() {
				s.menu = !s.menu
			}
			ui.Menu(more, &s.menu, func(menu *ui.MenuItems) {
				if menu.Item("Count one with a rather long name").Clicked() {
					s.clicks++
				}
				menu.Item("Another")
			})
			ui.Text(fmt.Sprintf("Clicks: %d", s.clicks))
			ui.Scroll().Grow(1).FillWidth().Children(func() {
				for row := range 60 {
					ui.Text(fmt.Sprintf("Row %02d 行", row))
				}
			})
		})
	})
}

// tools is a page that uses the system: the clipboard, a panel, dropped files.
type tools struct {
	status string
	clicks int
	drop   ui.FileDropState
}

func (page *tools) page() {
	report := func(value any, err error) { page.status = fmt.Sprintf("%v / %v", value, err) }
	ui.Column().Fill().Pad(12).Gap(6).DropFiles(&page.drop).Children(func() {
		if ui.Button("Open").Clicked() {
			page.status = "asking"
			report(app.OpenFiles(app.OpenFileOptions{Title: "Pick"}))
		}
		if ui.Button("Copy picture").Clicked() {
			report("copied", app.SetClipboardImage(picture()))
		}
		if ui.Button("Paste picture").Clicked() {
			data, err := app.ClipboardImagePNG()
			report(bytes.Equal(data, picture()), err)
		}
		if ui.Button("Copy rich").Clicked() {
			report("copied", app.SetClipboardHTML("<b>rich</b>", "rich"))
		}
		if ui.Button("Paste files").Clicked() {
			report(app.ClipboardFiles())
		}
		if ui.Button("Count").Clicked() {
			page.clicks++
		}
		ui.Text(fmt.Sprintf("Look %d", app.SystemAppearance()))
		if page.drop.Over() {
			ui.Text("Files over")
		}
		if _, paths := page.drop.Dropped(); len(paths) > 0 {
			page.status = "dropped " + strings.Join(paths, ",")
		}
		ui.Text(fmt.Sprintf("Clicks: %d", page.clicks))
		ui.Text("Status: " + page.status)
	})
}

func picture() []byte {
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// runGuest is the guest process: one application with a window for each named page.
func runGuest(address string) error {
	guest := remote.NewGuest()
	for _, name := range strings.Split(os.Getenv(pagesVariable), ",") {
		conn, err := net.Dial("unix", address)
		if err != nil {
			return err
		}
		guest.Show(conn, func(application *app.Application, window *remote.Window) error {
			var view func()
			var invalidator app.Invalidator
			switch name {
			case "bitmap":
				pixel := byte(1)
				window.OnMessage(func([]byte) { pixel++; invalidator.Invalidate() })
				view = func() {
					ui.Image(gfx.Bitmap{ID: 1, Version: uint32(pixel), Width: 1, Height: 1, Stride: 4,
						Pix: []byte{pixel, 0, 0, 255}}).Fill()
				}
			case "sample", "region":
				s := newSample()
				if name == "region" {
					s.place, s.window = window.Region, window.Size
				}
				view = s.page
			case "tools":
				view = new(tools).page
			case "echo":
				window.OnMessage(func(data []byte) { _ = window.Send(append(data, " back"...)) })
				view = func() { ui.Text("Echo") }
			default:
				return fmt.Errorf("no page named %s", name)
			}
			_, err := application.OpenWindow(desktop.Configure(ui.NewPage(ui.PageConfig{View: view, Invalidator: &invalidator}), app.Config{Title: "Guest " + name, Width: 1, Height: 1, Invalidator: &invalidator}), nil)
			return err
		})
	}
	return guest.Run(func(*app.Application) error { return nil })
}

type fixture struct {
	t       *testing.T
	session *headless.Session
	view    *View
	ended   chan error
	message chan string
	posted  chan func()
	command *exec.Cmd
	pings   uint64
	// look is what the host says it paints with.
	look app.Appearance
}

const narrowWidth = 170

// open starts a guest process with a window for each page. Each is shown by a headless
// window of its own: all of it, or for the page "region" a narrow part at its right.
func open(t *testing.T, width, height int, pages ...string) []*fixture {
	t.Helper()
	// The socket's path is short: a sockaddr holds about a hundred bytes.
	directory, err := os.MkdirTemp("", "rv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	address := filepath.Join(directory, "s")
	listener, err := net.Listen("unix", address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), guestVariable+"="+address, pagesVariable+"="+strings.Join(pages, ","))
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	_ = listener.(*net.UnixListener).SetDeadline(time.Now().Add(patience))
	fixtures := make([]*fixture, len(pages))
	for index, name := range pages {
		conn, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		fixtures[index] = show(t, conn, width, height, name == "region")
		fixtures[index].command = command
	}
	return fixtures
}

func show(t *testing.T, conn net.Conn, width, height int, narrow bool) *fixture {
	t.Helper()
	f := &fixture{t: t, ended: make(chan error, 1), message: make(chan string, 1), posted: make(chan func(), 1)}
	invalidator := &app.Invalidator{}
	f.view = New(conn, "Guest", Options{
		Invalidate: invalidator.Invalidate, Autofocus: true,
		Post:       func(fn func()) { f.posted <- fn },
		Appearance: func() app.Appearance { return f.look },
		Message:    func(data []byte) { f.message <- string(data) },
		Ended:      func(err error) { f.ended <- err },
	})
	f.view.SetWindow(gfx.Size{Width: float32(width), Height: float32(height)})
	page := ui.NewPage(ui.PageConfig{Invalidator: invalidator, View: func() {
		if !narrow {
			f.view.Box().Fill()
			return
		}
		ui.Row().Fill().Children(func() {
			ui.Column().Grow(1).FillHeight().Pad(20).Children(func() { ui.Text("Host content") })
			f.view.Box().FillHeight().Width(narrowWidth)
		})
	}})
	config := app.Config{Title: "Host", Width: width, Height: height, Invalidator: invalidator,
		OnShortcut: func(event gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{Handled: f.view.Shortcut(event)} },
		OnFileDrop: func(event gfx.FileDropEvent) gfx.EventResult { return gfx.EventResult{Handled: f.view.Drop(event)} },
		OnAccess: func(request app.AccessRequest) gfx.EventResult {
			return gfx.EventResult{Handled: f.view.Access(request)}
		}}
	var err error
	if f.session, err = headless.Open(desktop.Configure(page, config), nil, headless.Options{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.session.Close(); f.view.Close() })
	return f
}

// patience is how long a test waits for the guest before it fails.
const patience = 10 * time.Second

// ping asks the guest whether it handled everything sent before.
func (f *fixture) ping() remote.Pong {
	f.t.Helper()
	f.pings++
	serial := uint64(1)<<40 | f.pings
	f.view.post(remote.KindPing, binary.LittleEndian.AppendUint64(nil, serial))
	return wait(f.t, "an answer of the guest", func() (remote.Pong, bool) {
		f.view.queueMu.Lock()
		defer f.view.queueMu.Unlock()
		return f.view.pong, f.view.pong.Serial == serial
	})
}

func wait[Value any](t *testing.T, what string, ready func() (Value, bool)) Value {
	t.Helper()
	for deadline := time.Now().Add(patience); ; time.Sleep(time.Millisecond) {
		value, ok := ready()
		if ok {
			return value
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain for %s", what)
		}
	}
}

// settle shows the guest's frames until it is at rest and the last one is on screen.
func (f *fixture) settle() {
	f.t.Helper()
	wait(f.t, "the guest to come to rest", func() (struct{}, bool) {
		f.must(f.session.Frame())
		pong := f.ping()
		return struct{}{}, pong.Resting && f.view.shown != nil && f.view.shown.header.Serial == pong.Frame
	})
}

func (f *fixture) click(label string) {
	f.t.Helper()
	f.settle()
	f.must(f.session.ClickLabel(label))
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) expect(text string) {
	f.t.Helper()
	f.settle()
	if !f.session.HasText(text) && !hasPainted(f.view, text) {
		f.t.Fatalf("no %q on screen; the guest shows %q", text, painted(f.view))
	}
}

func painted(view *View) []string {
	var values []string
	if view.shown != nil {
		for _, canvas := range []*gfx.Canvas{&view.shown.base, &view.shown.over} {
			for _, text := range canvas.Texts() {
				values = append(values, text.Value)
			}
		}
	}
	return values
}

func hasPainted(view *View, text string) bool {
	for _, value := range painted(view) {
		if strings.Contains(value, text) {
			return true
		}
	}
	return false
}

func save(t *testing.T, name string, picture image.Image) {
	directory := os.Getenv("VIVA_REMOTE_TEST_OUT")
	if directory == "" {
		return
	}
	file, err := os.Create(filepath.Join(directory, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
}

func different(left, right *image.RGBA) (count, largest int) {
	for index := 0; index < len(left.Pix); index += 4 {
		worst := 0
		for channel := range 4 {
			worst = max(worst, max(int(left.Pix[index+channel])-int(right.Pix[index+channel]), int(right.Pix[index+channel])-int(left.Pix[index+channel])))
		}
		if worst > 0 {
			count++
			largest = max(largest, worst)
		}
	}
	return count, largest
}

func TestRemotePageLooksLikeALocalOne(t *testing.T) {
	const width, height = 520, 640
	local, err := headless.Open(desktop.Configure(ui.NewPage(ui.PageConfig{View: newSample().page}), app.Config{Title: "Local", Width: width, Height: height}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	f := open(t, width, height, "sample")[0]
	step := func(name string, act func(*headless.Session) error) {
		t.Helper()
		if act != nil {
			f.must(act(f.session))
			f.must(act(local))
		}
		f.must(local.Rest())
		f.settle()
		want, err := local.Image()
		if errors.Is(err, headless.ErrNoRenderer) {
			t.Skip(err)
		}
		f.must(err)
		got, err := f.session.Image()
		f.must(err)
		save(t, name+"-local", want)
		save(t, name+"-remote", got)
		if want.Bounds() != got.Bounds() {
			t.Fatalf("%s: %v and %v", name, want.Bounds(), got.Bounds())
		}
		if count, largest := different(want, got); count > 0 {
			t.Errorf("%s: %d of %d pixels differ, by up to %d", name, count, len(want.Pix)/4, largest)
		}
	}
	center := func(session *headless.Session, label string) (float32, float32) {
		hit, ok := session.Hit(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		return hit.Bounds.X + hit.Bounds.Width/2, hit.Bounds.Y + hit.Bounds.Height/2
	}
	step("rest", nil)
	x, y := center(local, "More")
	step("menu", func(session *headless.Session) error { return session.Click(x, y) })
	step("scrolled", func(session *headless.Session) error {
		if err := session.Keys("Escape"); err != nil {
			return err
		}
		return session.Scroll(gfx.ScrollEvent{X: 200, Y: 600, DeltaY: 133, Precise: true})
	})
}

func TestRemoteBitmapVersion(t *testing.T) {
	f := open(t, 64, 64, "bitmap")[0]
	for _, want := range []byte{1, 2} {
		if want == 2 {
			f.view.Send([]byte("update"))
		}
		f.settle()
		images := f.session.Snapshot().Images
		if len(images) != 1 || !bytes.Equal(images[0].Bitmap.Pix, []byte{want, 0, 0, 255}) {
			t.Fatalf("host images = %+v, want red channel %d", images, want)
		}
	}
}

func TestRemoteTextInput(t *testing.T) {
	f := open(t, 520, 640, "sample")[0]
	f.click("Name")
	f.settle()
	f.must(f.session.Keys("Cmd+A"))
	f.must(f.session.Type("abc"))
	f.expect("Typed: abc")

	// An input method composes, changes its mind and commits.
	f.must(f.session.Compose("ni hao"))
	f.settle()
	if editor := f.session.Snapshot().Editor; editor == nil || !editor.Composing {
		t.Fatalf("the host's text service is not composing: %+v", editor)
	}
	f.must(f.session.Compose("nihao"))
	f.must(f.session.Type("你好"))
	f.expect("Typed: abc你好")

	f.must(f.session.Keys("Cmd+Z"))
	f.settle()
	if editor := f.session.Snapshot().Editor; editor == nil || editor.Value == "abc你好" {
		t.Fatalf("undo did not change the focused editor: %+v", editor)
	}

	f.click("Note")
	f.settle()
	f.must(f.session.Type("one"))
	f.must(f.session.Keys("Enter"))
	f.must(f.session.Type("二"))
	f.expect("Note: one|二")
	editor := f.session.Snapshot().Editor
	if editor == nil || !editor.Multiline {
		t.Fatalf("the note is not edited as several lines: %+v", editor)
	}
	// Typing faster than the frames come back loses nothing.
	for _, letter := range strings.Split("the quick brown fox", "") {
		f.must(f.session.Type(letter))
	}
	f.expect("Note: one|二the quick brown fox")
}

func TestRemotePopupLeavesItsRegion(t *testing.T) {
	f := open(t, 620, 640, "region")[0]
	f.click("More")
	f.settle()
	picture, err := f.session.Image()
	if err == nil {
		save(t, "narrow-menu", picture)
	}
	hit, ok := f.session.Hit("Count one with a rather long name")
	if !ok {
		t.Fatalf("the menu is not reachable; the guest shows %q", painted(f.view))
	}
	if hit.Bounds.X >= f.view.box.X {
		t.Fatalf("the menu item at %v does not leave the view at %v, so nothing was tested", hit.Bounds, f.view.box)
	}
	// The part of the menu over the host's own content takes the press.
	f.must(f.session.Click(hit.Bounds.X+4, hit.Bounds.Y+hit.Bounds.Height/2))
	f.expect("Clicks: 1")
}

func TestRemoteGuestDies(t *testing.T) {
	f := open(t, 520, 640, "sample")[0]
	f.settle()
	f.must(f.command.Process.Kill())
	if err := f.end(); err == nil {
		t.Fatal("the loss was reported as a window that closed")
	}
	f.must(f.session.Frame())
	if !hasPainted(f.view, "Remote page") {
		t.Fatal("the last frame is gone")
	}
	f.must(f.session.Click(100, 100))
	f.must(f.session.Keys("Tab"))
}

// end waits for the guest's window to end and returns the reason.
func (f *fixture) end() error {
	f.t.Helper()
	select {
	case err := <-f.ended:
		return err
	case <-time.After(patience):
		f.t.Fatal("the end was not reported")
		return nil
	}
}

func TestOneGuestShowsSeveralWindows(t *testing.T) {
	windows := open(t, 420, 420, "tools", "tools", "missing", "echo")
	first, second, missing, echo := windows[0], windows[1], windows[2], windows[3]
	if err := missing.end(); err == nil || err.Error() != "no page named missing" {
		t.Fatalf("the reason a window did not open: %v", err)
	}
	first.click("Count")
	first.click("Count")
	second.click("Count")
	first.expect("Clicks: 2")
	second.expect("Clicks: 1")

	echo.settle()
	echo.view.Send([]byte("there and"))
	select {
	case got := <-echo.message:
		if got != "there and back" {
			t.Fatalf("the application received %q", got)
		}
	case <-time.After(patience):
		t.Fatal("no answer of the application")
	}

	// A panel holds up only the window that asked for it.
	first.click("Open")
	panel := <-first.posted
	second.click("Count")
	second.expect("Clicks: 2")
	if first.ping().Resting {
		t.Fatal("a window that waits for its panel says it is at rest")
	}
	first.must(first.session.Driver().QueueOpenFiles([]string{"/picked"}, nil))
	first.must(first.session.Frame()) // the headless window used last answers for the system
	panel()
	first.expect("Status: [/picked] / <nil>")

	// Neither does the end of one window end the others, or the panel it had open.
	first.click("Open")
	<-first.posted
	first.view.Close()
	second.click("Count")
	second.expect("Clicks: 3")
	second.view.RequestClose()
	if err := second.end(); err != nil {
		t.Fatalf("a window that closed when asked: %v", err)
	}
	echo.settle()
}

func TestRemoteClipboardAndPanels(t *testing.T) {
	f := open(t, 420, 420, "tools")[0]
	f.click("Paste picture")
	f.expect("Status: false / " + app.ErrNoImage.Error())
	f.click("Copy picture")
	f.expect("Status: copied / <nil>")
	if !bytes.Equal(f.session.Driver().ClipboardImage(), picture()) {
		t.Fatal("the picture is not on the host's clipboard")
	}
	f.click("Paste picture")
	f.expect("Status: true / <nil>")
	f.click("Copy rich")
	f.expect("Status: copied / <nil>")
	if html := f.session.Driver().ClipboardHTML(); html != "<b>rich</b>" {
		t.Fatalf("the host's clipboard holds %q", html)
	}
	f.session.Driver().SetClipboardFiles([]string{"/one", "/two"})
	f.click("Paste files")
	f.expect("Status: [/one /two] / <nil>")

	f.click("Open")
	f.must(f.session.Driver().QueueOpenFiles(nil, app.ErrCanceled))
	(<-f.posted)()
	f.expect("Status: [] / " + app.ErrCanceled.Error())
}

func TestFilesDroppedOnARemotePage(t *testing.T) {
	f := open(t, 420, 420, "tools")[0]
	f.settle()
	over := gfx.FileDropEvent{Phase: gfx.FileDropOver, X: 200, Y: 200}
	drop := func(event gfx.FileDropEvent) bool {
		t.Helper()
		taken, err := f.session.Drop(event)
		f.must(err)
		return taken
	}
	drop(over)
	f.expect("Files over")
	if !drop(over) {
		t.Fatal("the page takes files, but the host does not say so")
	}
	drop(gfx.FileDropEvent{Phase: gfx.FileDropLeave})
	f.settle()
	if hasPainted(f.view, "Files over") {
		t.Fatal("the page still shows files over it")
	}
	drop(over)
	f.settle()
	path := filepath.Join(t.TempDir(), "file")
	f.must(os.WriteFile(path, nil, 0o600))
	if !drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: 200, Y: 200, Paths: []string{path}}) {
		t.Fatal("the drop was refused")
	}
	f.expect("Status: dropped " + path)
}

func TestAssistiveTechnologyReachesARemoteControl(t *testing.T) {
	f := open(t, 420, 420, "tools")[0]
	f.settle()
	hit, ok := f.session.Hit("Count")
	if !ok {
		t.Fatal("the button is not declared")
	}
	if done, err := f.session.Driver().PerformAccess(app.AccessRequest{Node: hit.ID, Action: app.AccessPress}); err != nil || !done {
		t.Fatal(done, err)
	}
	f.expect("Clicks: 1")
}

// An automation tool focuses a field and writes to it at once. The focus paints a new frame,
// so the text arrives naming a control of the frame before.
func TestAccessRequestsInARowAllArrive(t *testing.T) {
	f := open(t, 520, 640, "sample")[0]
	f.settle()
	hit, ok := f.session.Hit("Name")
	if !ok {
		t.Fatal("the field is not declared")
	}
	for _, request := range []app.AccessRequest{
		{Node: hit.ID, Action: app.AccessFocus},
		{Node: hit.ID, Action: app.AccessSetText, Text: "written"},
	} {
		if !f.view.Access(request) {
			t.Fatalf("the view did not take %+v", request)
		}
	}
	f.expect("Typed: written")
}

// guestOf is the guest's end of a View without a guest: the test writes what it says.
func guestOf(t *testing.T) (*fixture, net.Conn, <-chan remote.Kind) {
	host, guest := net.Pipe()
	kinds := make(chan remote.Kind, 256)
	go func() {
		defer close(kinds)
		for {
			kind, _, _, err := remote.ReadMessage(guest, nil)
			if err != nil {
				return
			}
			kinds <- kind
		}
	}()
	t.Cleanup(func() { _ = guest.Close() })
	return show(t, host, 200, 200, false), guest, kinds
}

func say(t *testing.T, guest net.Conn, kind remote.Kind, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err == nil {
		_, err = remote.WriteMessage(guest, nil, kind, data)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// The host's own look, which may differ from the system's, is what the guest takes for the system's.
func TestAGuestFollowsTheLookOfItsHost(t *testing.T) {
	f := open(t, 400, 300, "tools")[0]
	for _, look := range []app.Appearance{app.AppearanceDark, app.AppearanceLight} {
		f.look = look
		f.expect(fmt.Sprintf("Look %d", look))
	}
}

func TestAnotherProtocolIsRefused(t *testing.T) {
	f, guest, _ := guestOf(t)
	say(t, guest, remote.KindHello, remote.Hello{Protocol: remote.Protocol + 1})
	var mismatch *remote.ProtocolError
	if err := f.end(); !errors.As(err, &mismatch) || mismatch.Peer != remote.Protocol+1 {
		t.Fatalf("a guest of another protocol: %v", err)
	}
}

func TestAHungGuestIsReported(t *testing.T) {
	f, guest, kinds := guestOf(t)
	f.view.patience = time.Millisecond
	say(t, guest, remote.KindHello, remote.Hello{Protocol: remote.Protocol})
	if f.view.Stalled() {
		t.Fatal("a guest nobody asked anything counts as hung")
	}
	f.must(f.session.Click(100, 100))
	for kind := range kinds {
		if kind == remote.KindPing {
			break
		}
	}
	wait(t, "the guest to count as hung", func() (bool, bool) { return true, f.view.Stalled() })
	say(t, guest, remote.KindPong, remote.Pong{Serial: 1})
	wait(t, "the guest to recover", func() (bool, bool) { return true, !f.view.Stalled() })
}
