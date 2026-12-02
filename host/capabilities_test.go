//go:build darwin || windows || linux || viva_host

package host_test

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/host"
)

// Compile-time checks verifying fullWindow and fullApp satisfy every exported
// optional capability interface in package host.
var (
	_ host.Window                 = (*fullWindow)(nil)
	_ host.WindowSizer            = (*fullWindow)(nil)
	_ host.WindowMover            = (*fullWindow)(nil)
	_ host.WindowIconSetter       = (*fullWindow)(nil)
	_ host.WindowFullscreen       = (*fullWindow)(nil)
	_ host.WindowMonitors         = (*fullWindow)(nil)
	_ host.WindowTitle            = (*fullWindow)(nil)
	_ host.WindowAlwaysOnTop      = (*fullWindow)(nil)
	_ host.WindowDecoration       = (*fullWindow)(nil)
	_ host.WindowWatermark        = (*fullWindow)(nil)
	_ host.WindowShortcutCapturer = (*fullWindow)(nil)

	_ host.Application            = (*fullApp)(nil)
	_ host.ApplicationMenuBar     = (*fullApp)(nil)
	_ host.ApplicationDragPreview = (*fullApp)(nil)
	_ host.ApplicationOpenURL     = (*fullApp)(nil)
	_ host.ApplicationOpenFile    = (*fullApp)(nil)
	_ host.ApplicationQuitRequest = (*fullApp)(nil)
	_ host.ApplicationReopen      = (*fullApp)(nil)

	_ host.LocatedFileRef = (*memFileRef)(nil)
)

type fullWindow struct {
	onClosed      func()
	onFullscreen  func(bool)
	closed        bool
	hidden        bool
	width, height int
	origin        gfx.Point
	fullscreen    bool
	allMonitors   bool
	title         string
	iconSize      int
	alwaysOnTop   bool
	decorated     bool
	watermark     host.Watermark
	captureKeys   bool
}

func (w *fullWindow) Close() {
	if !w.closed {
		w.closed = true
		if w.onClosed != nil {
			w.onClosed()
		}
	}
}
func (w *fullWindow) Hide() { w.hidden = true }
func (w *fullWindow) Show() { w.hidden = false }
func (w *fullWindow) Frame() (gfx.Rect, bool) {
	return gfx.Rect{X: w.origin.X, Y: w.origin.Y, Width: float32(w.width), Height: float32(w.height)}, !w.closed
}
func (w *fullWindow) SetSize(width, height int) error {
	w.width, w.height = width, height
	return nil
}
func (w *fullWindow) MoveTo(origin gfx.Point) { w.origin = origin }
func (w *fullWindow) SetIcon(icon host.WindowIcon) error {
	w.iconSize = icon.Size
	return nil
}
func (w *fullWindow) SetFullscreen(fullscreen bool) error {
	w.fullscreen = fullscreen
	if w.onFullscreen != nil {
		w.onFullscreen(fullscreen)
	}
	return nil
}
func (w *fullWindow) Fullscreen() bool { return w.fullscreen }
func (w *fullWindow) Monitors() ([]host.Monitor, error) {
	return []host.Monitor{{Width: 1920, Height: 1080, Scale: 2, Primary: true}}, nil
}
func (w *fullWindow) SetFullscreenAllMonitors(fullscreen bool) error {
	w.allMonitors = fullscreen
	return nil
}
func (w *fullWindow) SetTitle(title string) error {
	w.title = title
	return nil
}
func (w *fullWindow) SetAlwaysOnTop(enabled bool) error {
	w.alwaysOnTop = enabled
	return nil
}
func (w *fullWindow) SetDecorated(decorated bool, done func(error)) error {
	w.decorated = decorated
	if done != nil {
		done(nil)
	}
	return nil
}
func (w *fullWindow) SetWatermark(wm host.Watermark) error {
	w.watermark = wm
	return nil
}
func (w *fullWindow) CaptureSystemShortcuts(capture bool) error {
	w.captureKeys = capture
	return nil
}

type fullApp struct {
	windows     []*fullWindow
	menus       []host.MenuBarMenu
	openURL     func(string)
	openFile    func(string)
	quitRequest func()
	reopen      func()
	quitCalled  bool
}

func (a *fullApp) OpenWindow(config host.Config) (host.Window, error) {
	w := &fullWindow{
		onClosed:     config.OnClosed,
		onFullscreen: config.OnFullscreen,
		width:        config.Width,
		height:       config.Height,
		title:        config.Title,
	}
	a.windows = append(a.windows, w)
	return w, nil
}
func (a *fullApp) AddStatusItem(host.StatusItemConfig) (host.StatusItem, error) {
	return nil, host.ErrStatusAreaUnavailable
}
func (*fullApp) SetDockBadge(string) {}
func (*fullApp) SetProgress(float32) {}
func (a *fullApp) Quit()             { a.quitCalled = true }
func (*fullApp) Post(fn func())      { fn() }
func (a *fullApp) SetMenuBar(m []host.MenuBarMenu) error {
	a.menus = m
	return nil
}
func (*fullApp) SupportsDragPreview()                {}
func (a *fullApp) SetOpenURLHandler(h func(string))  { a.openURL = h }
func (a *fullApp) SetOpenFileHandler(h func(string)) { a.openFile = h }
func (a *fullApp) SetQuitRequestHandler(h func())    { a.quitRequest = h }
func (a *fullApp) SetReopenHandler(h func())         { a.reopen = h }

type fullBackend struct {
	app      *fullApp
	services host.Services
}

func (*fullBackend) Run(host.Config) error { return app.ErrUnsupported }
func (b *fullBackend) RunApplication(start host.ApplicationStart) error {
	return start(b.app)
}
func (*fullBackend) TextEngine() gfx.TextEngine { return gfx.ReferenceTextEngine() }
func (b *fullBackend) Services() host.Services  { return b.services }

func TestOptionalWindowAndApplicationCapabilities(t *testing.T) {
	nativeApp := &fullApp{}
	if err := host.Use(&fullBackend{app: nativeApp}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })

	var (
		gotURL, gotFile      string
		gotQuit, gotReopen   bool
		gotDecorateCompleted bool
	)
	err := app.RunApplication(func(application *app.Application) error {
		application.OnOpenURL(func(u string) { gotURL = u })
		application.OnOpenFile(func(p string) { gotFile = p })
		application.OnQuitRequest(func(allow func()) { gotQuit = true; allow() })
		application.OnReopen(func() { gotReopen = true })

		if err := application.SetMenuBar([]app.Menu{{
			Title: "File",
			Items: []app.MenuBarItem{{Title: "Open"}},
		}}); err != nil {
			t.Fatalf("SetMenuBar: %v", err)
		}

		win, err := application.OpenWindow(app.Config{
			Title:  "Initial",
			Width:  400,
			Height: 300,
			Paint:  func(*gfx.Canvas, gfx.Size) {},
		}, nil)
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		if err := win.SetSize(640, 480); err != nil {
			t.Fatalf("SetSize: %v", err)
		}
		if err := win.SetFullscreen(true); err != nil || !win.Fullscreen() {
			t.Fatalf("SetFullscreen: err=%v fullscreen=%v", err, win.Fullscreen())
		}
		monitors, err := win.Monitors()
		if err != nil || len(monitors) != 1 || monitors[0].Width != 1920 || !monitors[0].Primary {
			t.Fatalf("Monitors = (%+v, %v)", monitors, err)
		}
		if err := win.SetFullscreenAllMonitors(true); err != nil {
			t.Fatalf("SetFullscreenAllMonitors: %v", err)
		}
		if err := win.SetTitle("Updated"); err != nil {
			t.Fatalf("SetTitle: %v", err)
		}
		if err := win.SetIcon(app.WindowIcon{Size: 2, RGBA: make([]byte, 2*2*4)}); err != nil {
			t.Fatalf("SetIcon: %v", err)
		}
		if err := win.SetAlwaysOnTop(true); err != nil {
			t.Fatalf("SetAlwaysOnTop: %v", err)
		}
		if err := win.SetDecorated(false, func(err error) {
			if err != nil {
				t.Errorf("SetDecorated callback: %v", err)
			}
			gotDecorateCompleted = true
		}); err != nil {
			t.Fatalf("SetDecorated: %v", err)
		}
		if err := win.SetWatermark(app.Watermark{Text: "CONFIDENTIAL", Color: app.Color{Alpha: 0.2}, FontSize: 16, TileWidth: 200, TileHeight: 100}); err != nil {
			t.Fatalf("SetWatermark: %v", err)
		}
		if err := win.CaptureSystemShortcuts(true); err != nil {
			t.Fatalf("CaptureSystemShortcuts: %v", err)
		}

		preview, err := application.OpenDragPreview(app.DragPreviewConfig{
			Width:  80,
			Height: 40,
			Origin: gfx.Point{X: 10, Y: 20},
			Paint:  func(*gfx.Canvas, gfx.Size) {},
		})
		if err != nil {
			t.Fatalf("OpenDragPreview: %v", err)
		}
		preview.MoveTo(gfx.Point{X: 50, Y: 60})
		preview.Close()

		nativeApp.openURL("viva://open")
		nativeApp.openFile("/tmp/doc.txt")
		nativeApp.quitRequest()
		nativeApp.reopen()

		win.Close()
		return nil
	})
	if err != nil {
		t.Fatalf("RunApplication: %v", err)
	}

	if len(nativeApp.menus) != 1 || nativeApp.menus[0].Title != "File" {
		t.Fatalf("menus = %+v", nativeApp.menus)
	}
	if gotURL != "viva://open" || gotFile != "/tmp/doc.txt" || !gotQuit || !gotReopen || !nativeApp.quitCalled {
		t.Fatalf("app events: url=%q file=%q quit=%v reopen=%v quitCalled=%v", gotURL, gotFile, gotQuit, gotReopen, nativeApp.quitCalled)
	}
	if len(nativeApp.windows) != 2 {
		t.Fatalf("opened %d native windows, want 2 (main + preview)", len(nativeApp.windows))
	}
	mainWin := nativeApp.windows[0]
	if mainWin.width != 640 || mainWin.height != 480 || !mainWin.fullscreen || !mainWin.allMonitors ||
		mainWin.title != "Updated" || mainWin.iconSize != 2 || !mainWin.alwaysOnTop ||
		mainWin.decorated || !gotDecorateCompleted || mainWin.watermark.Text != "CONFIDENTIAL" || !mainWin.captureKeys {
		t.Fatalf("unexpected main window state: %+v", mainWin)
	}
	previewWin := nativeApp.windows[1]
	if previewWin.origin != (gfx.Point{X: 50, Y: 60}) || !previewWin.closed {
		t.Fatalf("unexpected preview window state: %+v", previewWin)
	}
}

type memFileRef struct {
	name string
	path string
	data []byte
}

func (f *memFileRef) Name() string { return f.name }
func (f *memFileRef) Path() string { return f.path }
func (f *memFileRef) Size() int64  { return int64(len(f.data)) }
func (f *memFileRef) MIME() string { return "text/plain" }
func (f *memFileRef) IsDir() bool  { return false }
func (f *memFileRef) Read(offset int64, length int, done func([]byte, error)) error {
	end := min(int(offset)+length, len(f.data))
	done(append([]byte(nil), f.data[offset:end]...), nil)
	return nil
}

type memFileSink struct {
	name   string
	buf    bytes.Buffer
	closed bool
}

func (s *memFileSink) Name() string { return s.name }
func (s *memFileSink) Write(data []byte, done func(error)) error {
	s.buf.Write(data)
	done(nil)
	return nil
}
func (s *memFileSink) Close(done func(error)) error {
	s.closed = true
	done(nil)
	return nil
}

func TestAsyncServicesAndHostNativeTextures(t *testing.T) {
	sink := &memFileSink{name: "out.txt"}
	var sawTexture bool
	b := &externalBackend{
		run: func(c host.Config) error {
			for _, label := range c.TextLabels {
				if label.TextureID == 99 && label.TextureHandle == uintptr(0xBEEF) {
					sawTexture = true
				}
			}
			c.OnClosed()
			return nil
		},
		services: host.Services{
			NativeTextures: func() bool { return true },
			RequestNotificationPermission: func(done func(app.NotificationPermission, error)) error {
				done(app.NotificationPermissionDenied, nil)
				return nil
			},
			OpenFilesAsync: func(options app.OpenFileOptions, done func([]host.FileRef, error)) error {
				done([]host.FileRef{&memFileRef{name: "note.txt", path: "/uri/note.txt", data: []byte("hello async")}}, nil)
				return nil
			},
			SaveFileAsync: func(options app.SaveFileOptions, done func(host.FileSink, error)) error {
				done(sink, nil)
				return nil
			},
		},
	}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })

	// 1. RequestNotificationPermission
	var perm app.NotificationPermission
	if err := app.RequestNotificationPermission(func(p app.NotificationPermission, err error) {
		if err != nil {
			t.Errorf("RequestNotificationPermission: %v", err)
		}
		perm = p
	}); err != nil {
		t.Fatalf("RequestNotificationPermission start: %v", err)
	}
	if perm != app.NotificationPermissionDenied {
		t.Fatalf("permission = %v, want NotificationPermissionDenied", perm)
	}

	// 2. OpenFilesAsync with LocatedFileRef
	var readBytes []byte
	var gotPath string
	if err := app.OpenFilesAsync(app.OpenFileOptions{Title: "Pick"}, func(files []app.FileRef, err error) {
		if err != nil || len(files) != 1 {
			t.Fatalf("OpenFilesAsync callback = (%d, %v)", len(files), err)
		}
		gotPath = files[0].Path()
		if err := files[0].ReadAll(func(data []byte, err error) {
			if err != nil {
				t.Errorf("ReadAll: %v", err)
			}
			readBytes = data
		}); err != nil {
			t.Errorf("ReadAll start: %v", err)
		}
	}); err != nil {
		t.Fatalf("OpenFilesAsync start: %v", err)
	}
	if gotPath != "/uri/note.txt" || string(readBytes) != "hello async" {
		t.Fatalf("OpenFilesAsync got path=%q bytes=%q", gotPath, readBytes)
	}

	// 3. SaveFileAsync
	if err := app.SaveFileAsync(app.SaveFileOptions{SuggestedName: "out.txt"}, func(s *app.FileSink, err error) {
		if err != nil || s == nil {
			t.Fatalf("SaveFileAsync callback = (%v, %v)", s, err)
		}
		if err := s.Write([]byte("saved!"), func(err error) {
			if err != nil {
				t.Errorf("Write: %v", err)
			}
		}); err != nil {
			t.Errorf("Write start: %v", err)
		}
		if err := s.Close(func(err error) {
			if err != nil {
				t.Errorf("Close: %v", err)
			}
		}); err != nil {
			t.Errorf("Close start: %v", err)
		}
	}); err != nil {
		t.Fatalf("SaveFileAsync start: %v", err)
	}
	if sink.buf.String() != "saved!" || !sink.closed {
		t.Fatalf("SaveFileAsync sink = (%q, closed=%v)", sink.buf.String(), sink.closed)
	}

	// 4. NativeTextures via Services.NativeTextures
	if err := app.RunCanvas(app.Config{
		Width:  200,
		Height: 120,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.DrawTexture(&gfx.NativeTexture{ID: 99, Handle: uintptr(0xBEEF), Width: 64, Height: 64, Version: 1}, gfx.Rect{Width: 64, Height: 64}, 1)
		},
	}, nil); err != nil {
		t.Fatalf("RunCanvas: %v", err)
	}
	if !sawTexture {
		t.Fatal("Services.NativeTextures did not enable gfx.NativeTexture emission")
	}

	// Resetting host via host.Use(nil) turns off host native textures.
	if err := host.Use(nil); err != nil {
		t.Fatal(err)
	}
	if !host.NativeTextures {
		sawTexture = false
		if err := host.Use(&externalBackend{run: b.run}); err != nil {
			t.Fatal(err)
		}
		if err := app.RunCanvas(app.Config{
			Width:  200,
			Height: 120,
			Paint: func(canvas *gfx.Canvas, size gfx.Size) {
				canvas.DrawTexture(&gfx.NativeTexture{ID: 99, Handle: uintptr(0xBEEF), Width: 64, Height: 64, Version: 1}, gfx.Rect{Width: 64, Height: 64}, 1)
			},
		}, nil); err != nil {
			t.Fatalf("RunCanvas after reset: %v", err)
		}
		if sawTexture {
			t.Fatal("host native textures stayed enabled after installing backend without NativeTextures")
		}
	}
}
