package windows

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

func TestDesktopMinimizeReachesTheNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := RunApplication(func(application platform.Application) error {
		control, err := application.OpenWindow(platform.Config{Title: "Viva minimize test", Width: 300, Height: 200, OnResize: func(platform.Size) (platform.Frame, error) {
			return platform.Frame{Update: render.Update{Rebuild: true}}, nil
		}})
		if err != nil {
			return err
		}
		defer control.Close()
		window := control.(*nativeWindow)
		if err := window.Minimize(); err != nil {
			return err
		}
		pumpWindowMessages()
		if !window.state.iconic() {
			t.Fatal("native minimize did not make the window iconic")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
