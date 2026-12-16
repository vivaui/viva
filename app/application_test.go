//go:build darwin || windows || linux

package app

import (
	"bytes"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// fakeHost is an event loop with no windows: it records what the application
// asked of it and lets a test play the platform's part.
type fakeHost struct {
	windows []*fakeWindow
	items   []*fakeStatusItem
	quits   int
	reject  string
	// menuBar is the menu bar the application installed, already wrapped so its
	// actions carry out what they did in the active window.
	menuBar []Menu
	// badge is the label the application last put on the Dock tile.
	badge string
	// progress is the fraction the application last asked the icon to show.
	progress float32
	// icon is the application icon the application last set, separately from
	// any window's icon.
	icon WindowIcon
}

type fakeWindow struct {
	config       Config
	closed       func()
	hides, shows int
	attentions   int
	done         bool
	// focused is the control that holds the keyboard, which a menu shortcut
	// aims at before the entry's own action.
	focused gfx.ID
	// applied is what an application menu action asked the window to carry
	// out, in order; redraws counts the frames it asked for.
	applied []gfx.EventResult
	redraws int
}

func (window *fakeWindow) Close() {
	if !window.done {
		window.done = true
		window.closed()
	}
}
func (window *fakeWindow) Hide() { window.hides++ }
func (window *fakeWindow) Show() { window.shows++ }

func (window *fakeWindow) RequestAttention() error { window.attentions++; return nil }

func (window *fakeWindow) applyResult(result gfx.EventResult) bool {
	window.applied = append(window.applied, result)
	return !result.Focus.IsZero()
}

func (window *fakeWindow) requestRedraw() { window.redraws++ }

// runShortcut plays the platform offering a menu entry's chord to the
// application, as pressing the same key would deliver it.
func (window *fakeWindow) runShortcut(chord keymap.Chord) (gfx.EventResult, bool) {
	if !chord.Valid() {
		return gfx.EventResult{}, false
	}
	handler := window.config.OnKey
	event := gfx.KeyEvent{Key: chord.Key, Modifiers: chord.Modifiers, Target: window.focused}
	if chord.Char != 0 {
		handler = window.config.OnShortcut
		event.Key = gfx.KeyUnknown
		event.Text = string(chord.Char)
	}
	if handler == nil {
		return gfx.EventResult{}, false
	}
	response := handler(event)
	return response, response.Handled
}

// Frame is where the window's Config.Origin put it.
func (window *fakeWindow) Frame() (gfx.Rect, bool) {
	origin := window.config.originPoint()
	return gfx.Rect{X: origin.X, Y: origin.Y, Width: float32(window.config.Width), Height: float32(window.config.Height)}, true
}

type fakeStatusItem struct {
	config  StatusItemConfig
	icon    StatusIcon
	tooltip string
	removed int
}

func (item *fakeStatusItem) SetIcon(icon StatusIcon) error { item.icon = icon; return nil }
func (item *fakeStatusItem) SetTooltip(tooltip string)     { item.tooltip = tooltip }
func (item *fakeStatusItem) Remove()                       { item.removed++ }

func (host *fakeHost) OpenWindow(config Config, canvas *gfx.Canvas, closed func()) (WindowControl, error) {
	if host.reject != "" && config.Title == host.reject {
		return nil, errors.New("rejected")
	}
	window := &fakeWindow{config: config, closed: closed}
	host.windows = append(host.windows, window)
	return window, nil
}

func (host *fakeHost) AddStatusItem(config StatusItemConfig) (StatusItemControl, error) {
	item := &fakeStatusItem{config: config, icon: config.Icon, tooltip: config.Tooltip}
	host.items = append(host.items, item)
	return item, nil
}

func (host *fakeHost) SetDockBadge(text string) { host.badge = text }

func (host *fakeHost) SetProgress(fraction float32) { host.progress = fraction }

func (host *fakeHost) SetIcon(icon WindowIcon) error {
	host.icon = icon
	return nil
}

func (host *fakeHost) SetMenuBar(menus []Menu) error {
	host.menuBar = menus
	return nil
}

func (host *fakeHost) Post(fn func()) {
	if fn != nil {
		fn()
	}
}

func (host *fakeHost) Quit() { host.quits++ }

func useHost(t *testing.T, host *fakeHost) {
	t.Helper()
	previous := applicationRunner
	t.Cleanup(func() {
		applicationRunner = previous
		// A window the test left open is the host's to close when the test ends.
		for _, window := range host.windows {
			window.Close()
		}
	})
	applicationRunner = func(start func(Host) error) error { return start(host) }
}

func TestRunApplicationOwnsIndependentWindowsUntilEachCloses(t *testing.T) {
	host := &fakeHost{reject: "rejected"}
	useHost(t, host)

	var first, second *Window
	err := RunApplication(func(application *Application) error {
		var err error
		first, err = application.OpenWindow(Config{Title: "first"}, nil)
		if err != nil {
			return err
		}
		second, err = application.OpenWindow(Config{Title: "second"}, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first.Closed() || second.Closed() {
		t.Fatalf("initial windows first=%p closed=%t second=%p closed=%t", first, first.Closed(), second, second.Closed())
	}
	host.windows[1].Close()
	if first.Closed() || !second.Closed() {
		t.Fatalf("closing second leaked across windows: first=%t second=%t", first.Closed(), second.Closed())
	}
	first.Close()
	first.Close()
	if !first.Closed() {
		t.Fatal("first window did not finish closing")
	}
}

func TestRunApplicationRequiresAWindowAndDoesNotRetainRejectedOpen(t *testing.T) {
	useHost(t, &fakeHost{reject: "rejected"})
	if err := RunApplication(func(*Application) error { return nil }); !errors.Is(err, ErrNoWindows) {
		t.Fatalf("empty application error = %v", err)
	}
	if err := RunApplication(func(application *Application) error {
		_, err := application.OpenWindow(Config{Title: "rejected"}, nil)
		return err
	}); err == nil || err.Error() != "rejected" {
		t.Fatalf("rejected open error = %v", err)
	}
}

func TestWindowTracksTheMinimizeThePlatformReports(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	var reported []bool
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main", OnMinimize: func(minimized bool) {
			reported = append(reported, minimized)
		}}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if window.Minimized() {
		t.Fatal("a new window is minimized")
	}
	// The platform reports a minimize through the config it was opened with.
	host.windows[0].config.OnMinimize(true)
	if !window.Minimized() {
		t.Fatal("Minimized did not follow the platform")
	}
	host.windows[0].config.OnMinimize(false)
	if window.Minimized() {
		t.Fatal("Minimized did not follow the restore")
	}
	if len(reported) != 2 || !reported[0] || reported[1] {
		t.Fatalf("OnMinimize calls = %v", reported)
	}
}

func TestRequestAttentionSkipsTheActiveWindow(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main"}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	attention := func() int { return host.windows[0].attentions }

	if err := window.RequestAttention(); err != nil {
		t.Fatal(err)
	}
	if attention() != 1 {
		t.Fatalf("a background window asked %d times, want 1", attention())
	}
	// The platform reports the window taking the user's attention through the
	// config it was opened with; an active window must not flash or bounce.
	host.windows[0].config.OnActivate()
	if err := window.RequestAttention(); err != nil {
		t.Fatal(err)
	}
	if attention() != 1 {
		t.Fatalf("the active window asked %d times, want 1", attention())
	}
	host.windows[0].config.OnDeactivate()
	if err := window.RequestAttention(); err != nil {
		t.Fatal(err)
	}
	if attention() != 2 {
		t.Fatalf("the deactivated window asked %d times, want 2", attention())
	}
	// A minimized window is not the one the user works in, even if the platform
	// reports the focus before the minimize.
	host.windows[0].config.OnActivate()
	host.windows[0].config.OnMinimize(true)
	if err := window.RequestAttention(); err != nil {
		t.Fatal(err)
	}
	if attention() != 3 {
		t.Fatalf("the minimized window asked %d times, want 3", attention())
	}
	window.Close()
	if err := window.RequestAttention(); err == nil {
		t.Fatal("a closed window asked for attention")
	}
}

func TestWindowFollowsPlatformMaximize(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	var reported []bool
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main", OnMaximize: func(maximized bool) {
			reported = append(reported, maximized)
		}}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if window.Maximized() {
		t.Fatal("a new window is maximized")
	}
	// The platform reports a maximize through the config it was opened with.
	host.windows[0].config.OnMaximize(true)
	if !window.Maximized() {
		t.Fatal("Maximized did not follow the platform")
	}
	host.windows[0].config.OnMaximize(false)
	if window.Maximized() {
		t.Fatal("Maximized did not follow the restore")
	}
	if len(reported) != 2 || !reported[0] || reported[1] {
		t.Fatalf("OnMaximize calls = %v", reported)
	}
}

func TestHiddenWindowStaysOpenAndShowBringsItBack(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main"}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	window.Hide()
	window.Hide()
	if !window.Hidden() || window.Closed() || host.windows[0].hides != 1 {
		t.Fatalf("after Hide: hidden=%t closed=%t hides=%d", window.Hidden(), window.Closed(), host.windows[0].hides)
	}
	window.Show()
	if window.Hidden() || host.windows[0].shows != 1 {
		t.Fatalf("after Show: hidden=%t shows=%d", window.Hidden(), host.windows[0].shows)
	}
	// Showing a window that is on screen raises it, and hiding does not touch a
	// window that has already closed.
	window.Show()
	window.Close()
	window.Hide()
	window.Show()
	if host.windows[0].shows != 2 || host.windows[0].hides != 1 {
		t.Fatalf("closed window was driven: shows=%d hides=%d", host.windows[0].shows, host.windows[0].hides)
	}
}

// A window that hides on close puts back what it holds when it is shown again,
// before it is on screen; a raise or a restore from minimized is not a return.
func TestOnShowRunsWhenAHiddenWindowComesBack(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	var shown []int // the native shows already made when OnShow ran
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main", OnShow: func() {
			shown = append(shown, host.windows[0].shows)
		}}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	window.Show()
	host.windows[0].config.OnMinimize(true)
	window.Show()
	if len(shown) != 0 {
		t.Fatalf("OnShow ran for a window that was on screen: %v", shown)
	}
	window.Hide()
	window.Show()
	window.Show()
	if len(shown) != 1 || shown[0] != host.windows[0].shows-2 {
		t.Fatalf("OnShow calls = %v with native shows %d, want one before the hidden window's show", shown, host.windows[0].shows)
	}
	if runtime.GOOS == "darwin" {
		window.Hide()
		host.windows[0].config.onReopen()
		if len(shown) != 2 {
			t.Fatalf("a Dock reopen of the hidden window did not run OnShow: %v", shown)
		}
	}
	calls := len(shown)
	window.Hide()
	window.Close()
	window.Show()
	if len(shown) != calls {
		t.Fatalf("a closed window ran OnShow: %v", shown)
	}
}

func TestDockReopenThenHideReachesNativeWindow(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Dock reopen is macOS-specific")
	}
	host := &fakeHost{}
	useHost(t, host)
	var window, other *Window
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{
			Title: "Dock reopen regression",
			OnCloseRequest: func(allow func()) {
				window.Hide()
			},
		}, nil)
		if err != nil {
			return err
		}
		other, err = application.OpenWindow(Config{Title: "other"}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	native := host.windows[0]
	if native.config.onReopen == nil {
		t.Fatal("the platform was given no reopen handler")
	}
	other.Hide()
	for cycle := 1; cycle <= 3; cycle++ {
		native.config.OnCloseRequest(func() { t.Fatal("close-to-tray request closed the window") })
		window.Hide()
		if !window.Hidden() || window.Closed() || native.hides != cycle {
			t.Fatalf("cycle %d after close: hidden=%t closed=%t native hides=%d", cycle, window.Hidden(), window.Closed(), native.hides)
		}
		// A Dock click asks the platform to reopen, without a caller using Show.
		native.config.onReopen()
		if window.Hidden() || window.Closed() || native.shows != cycle {
			t.Fatalf("cycle %d after Dock reopen: hidden=%t closed=%t native shows=%d", cycle, window.Hidden(), window.Closed(), native.shows)
		}
		if !other.Hidden() || host.windows[1].shows != 0 {
			t.Fatal("reopening one window changed another window's state")
		}
	}
	window.Close()
	native.config.onReopen()
	if native.shows != 3 {
		t.Fatal("a Dock reopen showed a closed window")
	}
}

func TestStatusItemReportsClicksAndRemovesOnce(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var clicks []StatusClick
	var item *StatusItem
	if err := RunApplication(func(application *Application) error {
		var err error
		item, err = application.AddStatusItem(StatusItemConfig{
			Tooltip: "Sessions",
			Icon:    StatusIcon{Size: 2, RGBA: make([]byte, 16), Template: true},
			OnClick: func(click StatusClick) { clicks = append(clicks, click) },
		})
		if err != nil {
			return err
		}
		_, err = application.OpenWindow(Config{}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	host.items[0].config.OnClick(StatusClick{Button: gfx.PointerButtonSecondary, PanelDismissed: true})
	if len(clicks) != 1 || clicks[0].Button != gfx.PointerButtonSecondary || !clicks[0].PanelDismissed {
		t.Fatalf("clicks = %+v", clicks)
	}
	item.SetTooltip("Two sessions")
	if host.items[0].tooltip != "Two sessions" {
		t.Fatalf("tooltip = %q", host.items[0].tooltip)
	}
	if err := item.SetIcon(StatusIcon{Size: 1, RGBA: make([]byte, 4)}); err != nil || host.items[0].icon.Size != 1 {
		t.Fatalf("SetIcon: err=%v icon=%+v", err, host.items[0].icon)
	}
	item.Remove()
	item.Remove()
	if host.items[0].removed != 1 {
		t.Fatalf("Remove reached the host %d times", host.items[0].removed)
	}
	if err := item.SetIcon(StatusIcon{Size: 1, RGBA: make([]byte, 4)}); err == nil {
		t.Fatal("a removed item accepted an icon")
	}
}

func TestStatusItemRejectsIconsWhosePixelsDoNotMatchTheirSize(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	for _, icon := range []StatusIcon{
		{},
		{Size: 2, RGBA: make([]byte, 15)},
		{Size: 2000, RGBA: nil},
		{Size: -1, RGBA: make([]byte, 4)},
	} {
		err := RunApplication(func(application *Application) error {
			_, err := application.AddStatusItem(StatusItemConfig{Icon: icon})
			return err
		})
		if err == nil {
			t.Fatalf("icon %d with %d bytes was accepted", icon.Size, len(icon.RGBA))
		}
	}
	if len(host.items) != 0 {
		t.Fatalf("%d invalid items reached the host", len(host.items))
	}
}

func TestApplicationQuitReachesTheHost(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var application *Application
	if err := RunApplication(func(started *Application) error {
		application = started
		_, err := started.OpenWindow(Config{}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	application.Quit()
	if host.quits != 1 {
		t.Fatalf("quits = %d", host.quits)
	}
	(*Application)(nil).Quit()
}

func BenchmarkApplicationOpenClosePair(b *testing.B) {
	previous := applicationRunner
	b.Cleanup(func() { applicationRunner = previous })
	host := &fakeHost{}
	applicationRunner = func(start func(Host) error) error { return start(host) }
	b.ReportAllocs()
	for b.Loop() {
		host.windows = host.windows[:0]
		if err := RunApplication(func(application *Application) error {
			first, err := application.OpenWindow(Config{}, nil)
			if err != nil {
				return err
			}
			second, err := application.OpenWindow(Config{}, nil)
			if err != nil {
				return err
			}
			second.Close()
			first.Close()
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestPlatformMenuCopiesEveryLevelAndItsSelectHandler(t *testing.T) {
	var chosen []string
	items := []MenuItem{
		{ID: "open", Title: "Open", OnSelect: func() { chosen = append(chosen, "open") }},
		{Separator: true},
		{ID: "recent", Title: "Recent", Submenu: []MenuItem{
			{ID: "one", Title: "One", Checked: true, OnSelect: func() { chosen = append(chosen, "one") }},
			{Title: "Two", Disabled: true},
		}},
	}
	menu := platformMenu(items)
	if len(menu) != 3 || menu[0].Title != "Open" || !menu[1].Separator || len(menu[2].Submenu) != 2 {
		t.Fatalf("menu = %+v", menu)
	}
	// The ID an application gives an entry is what the Linux menu keeps across
	// builds, at every level, and an entry without one stays without one.
	if menu[0].ID != "open" || menu[1].ID != "" || menu[2].ID != "recent" || menu[2].Submenu[0].ID != "one" {
		t.Fatalf("ids lost: %+v", menu)
	}
	if !menu[2].Submenu[0].Checked || !menu[2].Submenu[1].Disabled {
		t.Fatalf("submenu flags lost: %+v", menu[2].Submenu)
	}
	menu[0].OnSelect()
	menu[2].Submenu[0].OnSelect()
	if len(chosen) != 2 || chosen[0] != "open" || chosen[1] != "one" {
		t.Fatalf("chosen = %v", chosen)
	}
	if platformMenu(nil) != nil {
		t.Fatal("an empty menu allocated")
	}
}

func TestWindowFrameIsWhereTheOriginPutIt(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	window, err := application.OpenWindow(Config{Width: 300, Height: 200, Origin: &gfx.Point{X: 40, Y: 50}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if frame, ok := window.Frame(); !ok || frame != (gfx.Rect{X: 40, Y: 50, Width: 300, Height: 200}) {
		t.Fatalf("frame %+v, %v", frame, ok)
	}
	window.Close()
	if _, ok := window.Frame(); ok {
		t.Fatal("a closed window reports a frame")
	}
	var none *Window
	if _, ok := none.Frame(); ok {
		t.Fatal("a nil window reports a frame")
	}
}

func TestSetDockBadgeMarksTheApplicationIconAndAnEmptyTextClearsIt(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	application.SetDockBadge("DEV")
	if host.badge != "DEV" {
		t.Fatalf("badge = %q", host.badge)
	}
	application.SetDockBadge("")
	if host.badge != "" {
		t.Fatalf("badge after clearing = %q", host.badge)
	}
	// A program outside a running application has no Dock tile to ask.
	var stopped *Application
	stopped.SetDockBadge("DEV")
}

// The application icon belongs to the program, not a window: it reaches a host
// that can change it before any window exists, owns its pixels, and is refused
// where the desktop has no application-level icon.
func TestSetIconReachesTheHostWithItsOwnCopy(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	icon := WindowIcon{Size: 1, RGBA: []byte{20, 100, 220, 255}}
	if err := application.SetIcon(icon); err != nil {
		t.Fatal(err)
	}
	icon.RGBA[0] = 0
	if got := host.icon; got.Size != 1 || !bytes.Equal(got.RGBA, []byte{20, 100, 220, 255}) {
		t.Fatalf("application icon = %d %v", got.Size, got.RGBA)
	}
	if err := application.SetIcon(WindowIcon{}); err == nil {
		t.Fatal("an empty application icon was accepted")
	}
	if err := application.SetIcon(WindowIcon{Size: 2, RGBA: []byte{1, 2, 3, 4}}); err == nil {
		t.Fatal("a malformed application icon was accepted")
	}
	var stopped *Application
	if err := stopped.SetIcon(icon); err == nil {
		t.Fatal("a stopped application accepted an icon")
	}
	unsupported := &Application{host: hostWithoutApplicationIcon{Host: host}}
	if err := unsupported.SetIcon(WindowIcon{Size: 1, RGBA: []byte{1, 2, 3, 255}}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a host without application icons: %v, want ErrUnsupported", err)
	}
}

// hostWithoutApplicationIcon is a host that does not implement SetIcon.
type hostWithoutApplicationIcon struct{ Host }

// The Dock icon is made at 512 pixels and set once at startup; the call copies
// its pixels once and allocates nothing else.
func BenchmarkApplicationSetIcon(b *testing.B) {
	host := &fakeHost{}
	application := &Application{host: host}
	icon := WindowIcon{Size: 512, RGBA: make([]byte, 512*512*4)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := application.SetIcon(icon); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSetProgressReportsTheFractionAndClampsWhatIsTooMuch(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	application.SetProgress(0.25)
	if host.progress != 0.25 {
		t.Fatalf("progress = %v", host.progress)
	}
	// A fraction past the whole is the whole: the desktop is not asked to draw
	// a bar longer than its icon.
	application.SetProgress(3)
	if host.progress != 1 {
		t.Fatalf("progress past the whole = %v", host.progress)
	}
	// A negative fraction is how a program takes the bar away, and it travels
	// as it was given rather than as zero, which is a bar at its start.
	application.SetProgress(-1)
	if host.progress >= 0 {
		t.Fatalf("progress after clearing = %v", host.progress)
	}
	var stopped *Application
	stopped.SetProgress(0.5)
}

type capturingWindow struct {
	fakeWindow
	captures []bool
}

func (window *capturingWindow) CaptureSystemShortcuts(capture bool) error {
	window.captures = append(window.captures, capture)
	return nil
}

// A platform that cannot take the system's shortcuts says so in a way an application can tell
// from a failure, and one that can is asked exactly what the application asked.
func TestCaptureSystemShortcutsReachesThePlatformThatCanTakeThem(t *testing.T) {
	plain := &Window{control: &fakeWindow{}}
	if err := plain.CaptureSystemShortcuts(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a platform without it: %v, want ErrUnsupported", err)
	}
	native := &capturingWindow{}
	window := &Window{control: native}
	if err := window.CaptureSystemShortcuts(true); err != nil {
		t.Fatal(err)
	}
	if err := window.CaptureSystemShortcuts(false); err != nil {
		t.Fatal(err)
	}
	if len(native.captures) != 2 || !native.captures[0] || native.captures[1] {
		t.Fatalf("the platform was asked %v, want true then false", native.captures)
	}
	window.closed.Store(true)
	if err := window.CaptureSystemShortcuts(true); err == nil || errors.Is(err, ErrUnsupported) {
		t.Fatalf("a closed window: %v, want a plain error", err)
	}
	if len(native.captures) != 2 {
		t.Fatal("a closed window was still asked")
	}
}

// The application's Delivery hands the work to the host's event loop.
func TestApplicationDeliveryRunsOnTheHost(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	ran := false
	if !application.Delivery().Post(func() { ran = true }) {
		t.Fatal("a running application refused an update")
	}
	if !ran {
		t.Fatal("the host did not run the posted work")
	}
	if application.Delivery().Post(nil) {
		t.Fatal("a nil update was accepted")
	}
	var nilApplication *Application
	if nilApplication.Delivery().Post(func() { t.Fatal("a nil application ran work") }) {
		t.Fatal("a nil application accepted an update")
	}
}

// PostAfter hands the work to the host's loop once the delay has passed, not on
// the caller's goroutine.
func TestPostAfterRunsTheWorkOnTheHost(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	ran := make(chan struct{}, 1)
	stop := application.PostAfter(time.Millisecond, func() { ran <- struct{}{} })
	select {
	case <-ran:
	case <-time.After(time.Second):
		t.Fatal("the host did not run the delayed work")
	}
	stop() // idempotent
	stop()
}

// Stop takes back a call that has not started: the loop never runs it.
func TestPostAfterStopPreventsTheWork(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	ran := make(chan struct{}, 1)
	stop := application.PostAfter(50*time.Millisecond, func() { ran <- struct{}{} })
	stop()
	select {
	case <-ran:
		t.Fatal("stopped work ran")
	case <-time.After(150 * time.Millisecond):
	}

	var nilApplication *Application
	stop = nilApplication.PostAfter(time.Millisecond, func() { t.Fatal("a nil application ran work") })
	stop()
}

func BenchmarkPostAfterStop(b *testing.B) {
	application := &Application{host: &fakeHost{}}
	b.ReportAllocs()
	for b.Loop() {
		stop := application.PostAfter(time.Hour, func() {})
		stop()
	}
}
