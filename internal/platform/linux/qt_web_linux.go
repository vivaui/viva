package linux

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/internal/platform"
)

// These values are the adapter ABI in tools/qtwebengine/webview.cpp.
const (
	qtStarted = iota
	qtAddressChanged
	qtFinished
	qtTerminated
	qtMessage
	qtFocusChanged
	qtNavigate
)

const (
	qtReload = iota
	qtBack
	qtForward
	qtFocus
	qtBlur
)

const (
	qtLoading = 1 << iota
	qtCanGoBack
	qtCanGoForward
)

type qtWebBridge struct {
	init   func(appName *byte) int32
	run    func()
	quit   func()
	open   func(parent, callback, token uintptr, ephemeral, topFrameOnly int32) uintptr
	place  func(handle uintptr, width, height int32, zoom float64, shown int32)
	load   func(handle uintptr, data, base *byte, html int32)
	eval   func(handle uintptr, script *byte)
	state  func(handle uintptr) int32
	title  func(handle uintptr) uintptr
	action func(handle uintptr, action int32)
	close  func(handle uintptr)

	callback uintptr
}

var qtWebLoad struct {
	once sync.Once
	api  *qtWebBridge
	err  error
}

func loadQtWebBridge(path string) (*qtWebBridge, error) {
	qtWebLoad.once.Do(func() {
		qtWebLoad.api, qtWebLoad.err = openQtWebBridge(path)
	})
	return qtWebLoad.api, qtWebLoad.err
}

func openQtWebBridge(path string) (*qtWebBridge, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("%w: the Qt WebEngine adapter path must be absolute", platform.ErrWebViewUnsupported)
	}
	library, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("%w: load Qt WebEngine adapter: %v", platform.ErrWebViewUnsupported, err)
	}
	bridge := new(qtWebBridge)
	var version func() int32
	for _, entry := range []struct {
		name string
		bind any
	}{
		{"abi", &version}, {"init", &bridge.init}, {"run", &bridge.run}, {"quit", &bridge.quit}, {"open", &bridge.open},
		{"place", &bridge.place},
		{"load", &bridge.load}, {"eval", &bridge.eval}, {"state", &bridge.state},
		{"title", &bridge.title}, {"action", &bridge.action}, {"close", &bridge.close},
	} {
		symbol, err := purego.Dlsym(library, "viva_qt_webengine_"+entry.name)
		if err != nil {
			_ = purego.Dlclose(library)
			return nil, fmt.Errorf("%w: Qt WebEngine adapter lacks %s", platform.ErrWebViewUnsupported, entry.name)
		}
		purego.RegisterFunc(entry.bind, symbol)
	}
	if version() != 3 {
		_ = purego.Dlclose(library)
		return nil, fmt.Errorf("%w: incompatible Qt WebEngine adapter ABI", platform.ErrWebViewUnsupported)
	}
	bridge.callback = purego.NewCallback(qtWebEvent)
	return bridge, nil
}

// A package opts into the fallback by installing the adapter beside its
// executable. Do not search the working directory or system library paths.
func bundledQtWebAdapter() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(executable), "libviva-qtwebengine.so")
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}

// Like the other GTK views, the GTK window thread owns these objects and callbacks.
var qtWebViews = make(map[uintptr]*qtWebView)
var qtWebNext uintptr

type qtWebView struct {
	w      *gtkWindow
	bridge *qtWebBridge
	config platform.WebViewConfig

	token, widget, handle uintptr
	at                    viewPlace
	zoom                  float64
	shown                 bool
	failure               platform.WebProcessFailure
}

func (w *gtkWindow) openQtWebView(c platform.WebViewConfig, path string) (platform.WebView, error) {
	if c.Proxy != "" || c.Scheme != nil || c.Partition != "" || c.TopCornerRadius != 0 ||
		c.UserAgentSuffix != "" || c.NewWindow != nil || c.Download != nil || c.DownloadDestination != nil {
		return nil, fmt.Errorf("%w: the Qt WebEngine adapter does not support the requested page options", platform.ErrWebViewUnsupported)
	}
	bridge := w.app.qtWeb
	if bridge == nil {
		var err error
		bridge, err = loadQtWebBridge(path)
		if err != nil {
			return nil, err
		}
		name := cString(w.app.class)
		if bridge.init(&name[0]) == 0 {
			return nil, fmt.Errorf("%w: Qt WebEngine requires an X11 Qt event dispatcher with GLib support", platform.ErrWebViewUnsupported)
		}
	}
	g := w.g
	var xid, display func(uintptr) uintptr
	var syncDisplay func(uintptr)
	var reorder func(uintptr, uintptr, int32)
	if !g.lookup(&xid, "gdk_x11_window_get_xid") || !g.lookup(&display, "gdk_window_get_display") ||
		!g.lookup(&syncDisplay, "gdk_display_sync") || !g.lookup(&reorder, "gtk_overlay_reorder_overlay") {
		return nil, platform.ErrWebViewUnsupported
	}
	widget := g.drawingAreaNew()
	g.widgetSetHAlign(widget, 1)
	g.widgetSetVAlign(widget, 1)
	g.overlayAdd(w.overlay, widget)
	// Web pages are below the overlay pieces already drawn by Viva.
	reorder(w.overlay, widget, 0)
	g.widgetRealize(widget)
	native := g.widgetGetWindow(widget)
	if native == 0 {
		g.widgetDestroy(widget)
		return nil, fmt.Errorf("%w: could not realize the GTK host window", platform.ErrWebViewUnsupported)
	}
	g.gdkWindowNative(native)
	parent := xid(native)
	// QWidget reparents over Qt's own XCB connection. Make the GDK window
	// visible to the server before letting the other connection use its ID.
	syncDisplay(display(native))
	if parent == 0 {
		g.widgetDestroy(widget)
		return nil, platform.ErrWebViewUnsupported
	}
	qtWebNext++
	v := &qtWebView{w: w, bridge: bridge, config: c, token: qtWebNext, widget: widget}
	v.handle = bridge.open(parent, bridge.callback, v.token, qtBool(c.Ephemeral), qtBool(c.BridgeMainFrameOnly))
	if v.handle == 0 {
		g.widgetDestroy(widget)
		return nil, fmt.Errorf("%w: Qt WebEngine did not create its X11 child window", platform.ErrWebViewUnsupported)
	}
	if w.app.qtWeb == nil {
		w.app.qtWeb = bridge
		// Let the current GTK callback finish. runMain switches dispatchers
		// after gtk_main returns, without entering a nested event loop here.
		if w.app.quitMain != nil {
			w.app.quitMain()
		}
	}
	qtWebViews[v.token] = v
	w.views = append(w.views, v)
	w.layoutViews()
	if c.HTML != "" {
		v.LoadHTML(c.HTML, c.BaseURL)
	} else if c.URL != "" {
		v.Load(c.URL)
	}
	return v, nil
}

func qtBool(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

func qtWebEvent(token uintptr, event, detail int32, text, title uintptr) int32 {
	v := qtWebViews[token]
	if v == nil {
		return 0
	}
	if event == qtNavigate {
		if v.config.Navigate == nil {
			return 1
		}
		return qtBool(v.config.Navigate(platform.WebNavigation{
			URL: goString(text), MainFrame: detail&1 != 0, UserGesture: detail&2 != 0,
		}) && v.handle != 0)
	}
	// An application callback can close the page or its GTK window. Copy the
	// engine-owned data and wait until Qt has returned from emitting the signal.
	value, pageTitle := goString(text), goString(title)
	v.w.app.enqueue(func() {
		if v.handle != 0 {
			v.deliver(event, detail, value, pageTitle)
		}
	})
	return 1
}

func (v *qtWebView) deliver(event, detail int32, value, title string) {
	switch event {
	case qtStarted, qtAddressChanged, qtFinished:
		switch event {
		case qtStarted:
			v.failure = platform.WebProcessNoFailure
			if notify := v.config.OnLoad; notify != nil {
				notify(platform.WebLoad{Phase: platform.WebLoadStarted, URL: value, Title: title})
			}
		case qtFinished:
			if notify := v.config.OnLoad; notify != nil {
				code := platform.WebLoadUnknownError
				if detail != 0 {
					// Qt 5 has no commit signal. A successful load establishes
					// the committed document before the finished event.
					code = platform.WebLoadNoError
					notify(platform.WebLoad{Phase: platform.WebLoadCommitted, URL: value, Title: title})
				}
				if v.handle != 0 {
					notify(platform.WebLoad{Phase: platform.WebLoadFinished, URL: value, Title: title, Code: code})
				}
			}
		}
	case qtTerminated:
		v.failure = platform.WebProcessUnknown
		if detail == 2 {
			v.failure = platform.WebProcessCrashed
		} else if detail == 3 {
			v.failure = platform.WebProcessKilled
		}
		if notify := v.config.OnProcessFailed; notify != nil {
			notify(v.failure)
		}
	case qtMessage:
		if notify := v.config.OnMessage; notify != nil {
			notify(value)
		}
	case qtFocusChanged:
		v.w.webFocusChanged(v.widget, detail != 0)
	}
}

func (v *qtWebView) viewID() uint32 { return v.config.ID }

func (v *qtWebView) place(at viewPlace, found bool) {
	if !found {
		if v.shown {
			v.bridge.place(v.handle, 0, 0, 1, 0)
			v.w.g.widgetHide(v.widget)
			v.shown = false
		}
		return
	}
	zoom := float64(v.w.ratio)
	if !v.shown || v.at != at || v.zoom != zoom {
		g := v.w.g
		g.widgetSetMarginX(v.widget, at.x)
		g.widgetSetMarginY(v.widget, at.y)
		g.widgetSetSize(v.widget, at.width, at.height)
		if !v.shown {
			g.widgetShow(v.widget)
		}
		v.bridge.place(v.handle, at.width, at.height, zoom, 1)
		v.at, v.zoom, v.shown = at, zoom, true
	}
}

func (v *qtWebView) Load(url string) { v.load(url, "", 0) }

func (v *qtWebView) LoadHTML(html string, base string) { v.load(html, base, 1) }

func (v *qtWebView) load(data, base string, html int32) {
	if v.handle != 0 {
		text, address := cString(data), cString(base)
		v.bridge.load(v.handle, &text[0], &address[0], html)
	}
}

func (v *qtWebView) Reload()  { v.act(qtReload) }
func (v *qtWebView) Back()    { v.act(qtBack) }
func (v *qtWebView) Forward() { v.act(qtForward) }
func (v *qtWebView) Focus() {
	if v.shown {
		v.act(qtFocus)
	}
}

func (v *qtWebView) act(action int32) {
	if v.handle != 0 {
		v.bridge.action(v.handle, action)
	}
}

func (v *qtWebView) Eval(script string) {
	if v.handle != 0 {
		text := cString(script)
		v.bridge.eval(v.handle, &text[0])
	}
}

func (v *qtWebView) PostMessage(text string) {
	encoded, err := json.Marshal(text)
	if err == nil {
		v.Eval("window.viva && window.viva.deliver(" + string(encoded) + ");")
	}
}

func (v *qtWebView) Title() string {
	if v.handle == 0 {
		return ""
	}
	return goString(v.bridge.title(v.handle))
}

func (v *qtWebView) IsLoading() bool    { return v.hasState(qtLoading) }
func (v *qtWebView) CanGoBack() bool    { return v.hasState(qtCanGoBack) }
func (v *qtWebView) CanGoForward() bool { return v.hasState(qtCanGoForward) }

func (v *qtWebView) hasState(mask int32) bool {
	return v.handle != 0 && v.bridge.state(v.handle)&mask != 0
}

func (v *qtWebView) ProcessFailure() platform.WebProcessFailure { return v.failure }

func (v *qtWebView) release() {
	handle := v.handle
	v.handle = 0
	delete(qtWebViews, v.token)
	v.bridge.close(handle)
	v.w.webFocusChanged(v.widget, false)
}

func (v *qtWebView) Close() {
	if v.handle == 0 {
		return
	}
	v.release()
	v.w.removeWebView(v)
	v.w.g.widgetDestroy(v.widget)
	v.w.layoutViews()
}
