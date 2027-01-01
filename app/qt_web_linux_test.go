//go:build linux && vivagtk && !vivahead

package app_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestQtWebEngineRoundTrip(t *testing.T) {
	expected := os.Getenv("VIVA_TEST_LINUX_WEB_ENGINE")
	if expected == "" && os.Getenv("VIVA_QT_WEBENGINE_ADAPTER") != "" {
		expected = "qt"
	}
	if expected == "" || os.Getenv("DISPLAY") == "" {
		t.Skip("requires a selected Linux web engine and an X11 desktop")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<h1>Qt WebEngine</h1><script>
			window.viva.onmessage = event => window.viva.postMessage('reply:' + event.data);
			window.viva.postMessage('ready');
		</script>`)
	}))
	defer site.Close()

	var canvas gfx.Canvas
	var window *app.Window
	var page *app.WebView
	var result error
	var received bool
	var deadline *time.Timer
	var host app.WebHost
	host.OnReady = func() {
		libraries, err := os.ReadFile("/proc/self/maps")
		if err != nil || strings.Contains(string(libraries), "libQt5WebEngineCore.so") {
			result = errors.New("Qt must stay unloaded until the first page is opened")
			window.Close()
			return
		}
		if expected == "qt" {
			if _, err := host.Open(app.WebViewConfig{URL: site.URL, Proxy: "127.0.0.1:1"}); !errors.Is(err, app.ErrUnsupported) {
				result = errors.New("Qt backend accepted an unsupported page proxy")
				window.Close()
				return
			}
		}
		page, result = host.Open(app.WebViewConfig{
			URL: site.URL, Ephemeral: true, BridgeMainFrameOnly: true,
			OnMessage: func(text string) {
				switch text {
				case "ready":
					page.PostMessage("Viva")
				case "reply:Viva":
					received = true
					page.Close()
					window.Close()
				}
			},
		})
		if result != nil {
			if expected == "none" && errors.Is(result, app.ErrUnsupported) {
				result = nil
			}
			window.Close()
		}
	}
	err := app.RunApplication(func(application *app.Application) error {
		var err error
		window, err = application.OpenWindow(app.Config{
			Title: "Qt WebEngine integration", Width: 480, Height: 300, Web: &host,
			Paint: func(canvas *gfx.Canvas, size gfx.Size) {
				if page != nil {
					canvas.NativeView(page.ID(), gfx.Rect{Width: size.Width, Height: size.Height})
				}
			},
		}, &canvas)
		if err == nil {
			deadline = time.AfterFunc(12*time.Second, window.Close)
		}
		return err
	})
	if deadline != nil {
		deadline.Stop()
	}
	if err != nil || result != nil || received != (expected != "none") {
		t.Fatalf("%s round trip: application=%v page=%v reply=%t", expected, err, result, received)
	}
	libraries, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		t.Fatal(err)
	}
	loadedQt := strings.Contains(string(libraries), "libQt5WebEngineCore.so")
	loadedWebKit := strings.Contains(string(libraries), "libwebkit2gtk-")
	if loadedQt != (expected == "qt") || loadedWebKit != (expected == "webkitgtk") {
		t.Fatalf("selected libraries: Qt=%t WebKitGTK=%t, want %s", loadedQt, loadedWebKit, expected)
	}
}
