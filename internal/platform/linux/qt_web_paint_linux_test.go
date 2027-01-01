//go:build linux && vivagtk

package linux

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestQtWebEnginePaintsInGTKWindow(t *testing.T) {
	if os.Getenv("DISPLAY") == "" || (os.Getenv("VIVA_QT_WEBENGINE_ADAPTER") == "" &&
		os.Getenv("VIVA_TEST_LINUX_WEB_ENGINE") != "qt") {
		t.Skip("requires the Qt adapter and an X11 desktop")
	}
	api, err := loadXCB()
	if err != nil {
		t.Fatal(err)
	}
	var screen int32
	connection := api.connect(nil, &screen)
	if connection == 0 {
		t.Fatal("could not connect to X11")
	}
	defer api.disconnect(connection)
	if api.connectionHasError(connection) != 0 {
		t.Fatal("could not use the X11 display")
	}
	var result error
	err = RunGTKApplication(func(application platform.Application) error {
		a := application.(*gtkApplication)
		var xid func(uintptr) uintptr
		if !a.g.lookup(&xid, "gdk_x11_window_get_xid") {
			return fmt.Errorf("could not look up the GTK window's X11 drawable")
		}
		var window *gtkWindow
		var host platform.WebHost
		host.Ready = func() {
			page, err := host.Open(platform.WebViewConfig{
				ID: 1, Ephemeral: true,
				HTML: `<!doctype html><body style="background:#e923a4">`,
			})
			if err != nil {
				result = err
				window.Close()
				return
			}
			deadline := time.Now().Add(5 * time.Second)
			native := xid(a.g.widgetGetWindow(window.toplevel))
			want := [3]byte{0xa4, 0x23, 0xe9}
			var check func()
			check = func() {
				bytes, depth := readX11Pixels(api, connection, uint32(native), 80, 75, 1, 1)
				var pixel [3]byte
				copy(pixel[:], bytes)
				if pixel == want || time.Now().After(deadline) {
					if pixel != want {
						result = fmt.Errorf("embedded webpage pixel = %v at depth %d, want %v", pixel, depth, want)
					}
					page.Close()
					window.Close()
					return
				}
				time.AfterFunc(30*time.Millisecond, func() { a.enqueue(check) })
			}
			check()
		}
		control, err := a.OpenWindow(platform.Config{
			Title: "Qt WebEngine paint test", Width: 360, Height: 220, Web: &host,
			NativeViews: []platform.NativeView{{ID: 1, Bounds: gfx.Rect{
				X: 16, Y: 16, Width: 240, Height: 140,
			}}},
		})
		if err != nil {
			return err
		}
		window = control.(*gtkWindow)
		return nil
	})
	if err != nil || result != nil {
		t.Fatalf("embedded Qt paint: application=%v page=%v", err, result)
	}
}
