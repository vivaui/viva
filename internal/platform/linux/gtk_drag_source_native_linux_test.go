//go:build linux && vivagtk

package linux

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// The GTK Wayland shell starts drags through GDK's data device and answers GTK's drag-data-get.
// The source is a Viva window (pointer through the shell's own wl_pointer); the target is another
// GTK client that accepts text/uri-list and reads the files the URI list names. The compositor is
// a private Weston under Xvfb, and xdotool moves the real pointer.
//
// The promised files are held in Open until the drop has already asked for the data, so the test
// covers both the deferred selection request and the event loop staying responsive while the
// promise is being staged. VIVA_TEST_GTK_DRAG_OUT=wayland enables it.
func TestGTKDragOutNative(t *testing.T) {
	if os.Getenv("VIVA_TEST_GTK_DRAG_OUT") != "wayland" {
		t.Skip("requires a private Wayland display")
	}
	xdotool, err := exec.LookPath("xdotool")
	if err != nil {
		t.Skip("requires xdotool")
	}
	python := "/usr/bin/python3"
	if _, err := os.Stat(python); err != nil {
		python = "python3"
	}
	script := filepath.Join(t.TempDir(), "target.py")
	if err := os.WriteFile(script, []byte(gtkDragTargetScript), 0o600); err != nil {
		t.Fatal(err)
	}

	target := exec.Command(python, script)
	target.Env = os.Environ()
	target.Stderr = os.Stderr
	stdout, err := target.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = target.Process.Kill()
		_ = target.Wait()
	})
	events := make(chan []string, 64)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			var parts []string
			if err := json.Unmarshal(scanner.Bytes(), &parts); err == nil && len(parts) > 0 {
				events <- parts
			}
		}
		close(events)
	}()
	next := func(what string, timeout time.Duration) []string {
		t.Helper()
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		for {
			select {
			case parts, ok := <-events:
				if !ok {
					t.Fatalf("drag target exited before %q", what)
				}
				t.Logf("target: %v", parts)
				if parts[0] == what {
					return parts[1:]
				}
			case <-timer.C:
				t.Fatalf("drag target did not report %q", what)
			}
		}
	}
	next("ready", 20*time.Second)

	opened := make(chan struct{})
	release := make(chan struct{})
	var openOnce sync.Once
	started := make(chan error, 2)
	var moves atomic.Int64
	localPath := filepath.Join(t.TempDir(), "本地.txt")
	if err := os.WriteFile(localPath, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	var drags atomic.Int32
	var lastPress time.Time // OnPointer runs on the loop thread
	windowReady := make(chan struct{})
	quit := make(chan struct{})
	appDone := make(chan error, 1)
	go func() {
		appDone <- RunGTKApplication(func(application platform.Application) error {
			app := application.(*gtkApplication)
			_, err := app.OpenWindow(platform.Config{
				Title: "Viva drag source", Width: 320, Height: 220,
				ClearColor: platform.Color{Red: 0.2, Green: 0.4, Blue: 0.8, Alpha: 1},
				OnPointer: func(event platform.PointerEvent) (platform.Frame, error) {
					switch event.Kind {
					case platform.PointerMove:
						moves.Add(1)
					case platform.PointerDown:
						if event.Button != gfx.PointerButtonPrimary {
							return platform.Frame{}, nil
						}
						// Xvfb delivers the XTest press through two slave pointers.
						if time.Since(lastPress) < 100*time.Millisecond {
							return platform.Frame{}, nil
						}
						lastPress = time.Now()
						switch drags.Add(1) {
						case 1:
							started <- StartFilePromiseDrag([]platform.FilePromise{{
								Name: "报告.txt", Size: 5,
								Open: func() (io.ReadCloser, error) {
									openOnce.Do(func() { close(opened) })
									<-release
									return io.NopCloser(strings.NewReader("hello")), nil
								},
							}})
						case 2:
							started <- StartFileDrag([]string{localPath}, platform.DragEffectCopy)
						}
					}
					return platform.Frame{}, nil
				},
				OnRedraw: func() (platform.Frame, error) { return platform.Frame{}, nil },
			})
			if err != nil {
				return err
			}
			close(windowReady)
			go func() {
				<-quit
				app.Quit()
			}()
			return nil
		})
	}()
	t.Cleanup(func() {
		select {
		case <-quit:
		default:
			close(quit)
		}
		select {
		case <-appDone:
		case <-time.After(5 * time.Second):
		}
	})
	select {
	case err := <-appDone:
		t.Fatalf("RunGTKApplication returned before opening the window: %v", err)
	case <-windowReady:
	}
	if gtkRunning.Load() == nil || !gtkRunning.Load().wayland {
		t.Fatal("the shell did not open a Wayland GTK window")
	}
	time.Sleep(300 * time.Millisecond)

	run := func(arguments ...string) string {
		t.Helper()
		output, err := exec.Command(xdotool, arguments...).CombinedOutput()
		if err != nil {
			t.Fatalf("xdotool %v: %v\n%s", arguments, err, output)
		}
		return string(output)
	}
	move := func(x, y int) { run("mousemove", strconv.Itoa(x), strconv.Itoa(y)) }

	var weston struct{ x, y, width, height int }
	ids := strings.Fields(run("search", "--onlyvisible", "--class", "weston"))
	if len(ids) == 0 {
		t.Fatal("no visible Weston X11 window")
	}
	for _, line := range strings.Split(run("getwindowgeometry", "--shell", ids[len(ids)-1]), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		number, _ := strconv.Atoi(value)
		switch key {
		case "X":
			weston.x = number
		case "Y":
			weston.y = number
		case "WIDTH":
			weston.width = number
		case "HEIGHT":
			weston.height = number
		}
	}
	t.Logf("Weston window: %+v", weston)
	if weston.width == 0 || weston.height == 0 {
		t.Fatalf("Weston geometry %+v", weston)
	}

	// Find the content area of the Viva window. The shell's wl_pointer only reports motion over
	// the Viva subsurface, not over the title bar GTK draws.
	type point struct{ x, y int }
	var hits []point
	const step = 36
	for y := weston.y + 12; y < weston.y+weston.height-12; y += step {
		for x := weston.x + 12; x < weston.x+weston.width-12; x += step {
			before := moves.Load()
			move(x, y)
			deadline := time.Now().Add(20 * time.Millisecond)
			for moves.Load() == before && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if moves.Load() != before {
				hits = append(hits, point{x, y})
			}
		}
	}
	if len(hits) == 0 {
		t.Fatal("the pointer never entered the Viva window")
	}
	box := hits[0]
	minX, maxX, minY, maxY := box.x, box.x, box.y, box.y
	for _, hit := range hits {
		minX, maxX = min(minX, hit.x), max(maxX, hit.x)
		minY, maxY = min(minY, hit.y), max(maxY, hit.y)
	}
	start := point{(minX + maxX) / 2, (minY + maxY) / 2}
	drop := point{weston.x + 40, weston.y + weston.height - 40}
	for _, candidate := range []point{
		{weston.x + weston.width - 40, weston.y + weston.height - 40},
		{weston.x + 40, weston.y + 100},
		{weston.x + weston.width - 40, weston.y + 100},
	} {
		if candidate.x < minX-24 || candidate.x > maxX+24 || candidate.y < minY-24 || candidate.y > maxY+24 {
			if drop.x < minX-24 || drop.x > maxX+24 || drop.y < minY-24 || drop.y > maxY+24 {
				drop = candidate
			}
			break
		}
	}
	t.Logf("source hits %v..%v, start %v, drop %v", point{minX, minY}, point{maxX, maxY}, start, drop)

	pressAndMove := func(from, to point) {
		t.Helper()
		move(from.x, from.y)
		time.Sleep(40 * time.Millisecond)
		run("mousedown", "1")
		select {
		case err := <-started:
			if err != nil {
				t.Fatalf("start drag: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the Viva pointer handler did not start the drag")
		}
		for index := 1; index <= 12; index++ {
			x := from.x + (to.x-from.x)*index/12
			y := from.y + (to.y-from.y)*index/12
			move(x, y)
			time.Sleep(15 * time.Millisecond)
		}
	}

	pressAndMove(start, drop)
	next("motion", 5*time.Second)
	run("mouseup", "1")
	next("drop", 5*time.Second)
	select {
	case <-opened:
	case <-time.After(3 * time.Second):
		t.Fatal("staging did not call Open")
	}
	select {
	case parts := <-events:
		t.Fatalf("the target received %v before the promised file was staged", parts)
	case <-time.After(250 * time.Millisecond):
	}
	posted := make(chan struct{})
	gtkRunning.Load().Post(func() { close(posted) })
	select {
	case <-posted:
	case <-time.After(3 * time.Second):
		t.Fatal("the event loop did not run while staging waited")
	}
	close(release)
	data := next("data", 5*time.Second)
	if len(data) < 2 {
		t.Fatalf("drag data event %v lacks the URI list or contents", data)
	}
	var contents []string
	if err := json.Unmarshal([]byte(data[1]), &contents); err != nil {
		t.Fatalf("contents %q: %v", data[1], err)
	}
	if len(contents) != 1 || contents[0] != "hello" {
		t.Fatalf("copied contents %v, want [hello]", contents)
	}
	uris := strings.Fields(data[0])
	if len(uris) != 1 || !strings.HasPrefix(uris[0], "file://") || !strings.HasSuffix(uris[0], "/%E6%8A%A5%E5%91%8A.txt") {
		t.Fatalf("URI list %q", data[0])
	}
	stagedPath := strings.TrimPrefix(uris[0], "file://")
	if dir := filepath.Dir(stagedPath); strings.HasPrefix(filepath.Base(dir), dragStagingPrefix) {
		t.Cleanup(func() { os.RemoveAll(dir) })
	}
	waitDropped := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			done := make(chan bool, 1)
			gtkRunning.Load().Post(func() {
				done <- gtkRunning.Load().sourceDrag == nil
			})
			select {
			case idle := <-done:
				if idle {
					return
				}
			case <-time.After(time.Second):
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("the GTK drag did not end after the target read the files")
	}
	waitDropped()

	// A second drag carries a file that already exists: no staging, no waiting.
	for {
		select {
		case parts := <-events:
			t.Logf("target (drained): %v", parts)
			continue
		default:
		}
		break
	}
	pressAndMove(start, drop)
	next("motion", 5*time.Second)
	run("mouseup", "1")
	next("drop", 5*time.Second)
	data = next("data", 5*time.Second)
	contents = nil
	if len(data) >= 2 {
		if err := json.Unmarshal([]byte(data[1]), &contents); err != nil {
			t.Fatalf("contents %q: %v", data[1], err)
		}
	}
	if len(contents) != 1 || contents[0] != "local" {
		t.Fatalf("local path contents %v from %v, want [local]", contents, data)
	}
	waitDropped()

	close(quit)
	select {
	case err := <-appDone:
		if err != nil {
			t.Fatalf("RunGTKApplication: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the application did not quit")
	}
}

const gtkDragTargetScript = `
import json, sys, urllib.parse
from gi.repository import Gtk, Gdk

def emit(*parts):
    print(json.dumps([str(part) for part in parts]), flush=True)

window = Gtk.Window(title="Viva drag target")
window.set_decorated(False)
window.maximize()
window.drag_dest_set(Gtk.DestDefaults.ALL, [], Gdk.DragAction.COPY)
window.drag_dest_add_uri_targets()

def on_map(widget, event):
    emit("ready")
    return False

def on_motion(widget, context, x, y, time):
    emit("motion", int(x), int(y))
    Gdk.drag_status(context, Gdk.DragAction.COPY, time)
    return True

def on_drop(widget, context, x, y, time):
    emit("drop", int(x), int(y))
    widget.drag_get_data(context, Gdk.Atom.intern("text/uri-list", False), time)
    return True

def on_data(widget, context, x, y, data, info, time):
    raw = data.get_data()
    if isinstance(raw, bytes):
        raw = raw.decode("utf-8", "replace")
    contents = []
    for line in raw.splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        parsed = urllib.parse.urlparse(line)
        if parsed.scheme == "file":
            with open(urllib.parse.unquote(parsed.path), "r", encoding="utf-8") as file:
                contents.append(file.read())
    emit("data", raw, json.dumps(contents))
    Gtk.drag_finish(context, True, False, time)

window.connect("map-event", on_map)
window.connect("drag-motion", on_motion)
window.connect("drag-drop", on_drop)
window.connect("drag-data-received", on_data)
window.show_all()
Gtk.main()
`
