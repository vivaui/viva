package app

import (
	"fmt"

	"github.com/vivaui/viva/gfx"
)

// ContentWindow is an independent native window for application-owned content.
// It uses normal system chrome on Windows, macOS and Linux. Config supplies the
// content and close policy; the helper owns UI-thread delivery and lifetime.
// It is suitable for document viewers, inspectors and detached tool panels.
type ContentWindow struct {
	window         *Window
	invalidator    Invalidator
	closeRequest   func(func())
	concealed      bool
	restoreVisible bool
}

// OpenContentWindow opens a resizable system window. Call it on the application
// thread, like OpenWindow. The helper owns the window's Invalidator; work from
// background workers reaches the application thread through
// Application.Delivery.
func (application *Application) OpenContentWindow(config Config, canvas *gfx.Canvas) (*ContentWindow, error) {
	content := &ContentWindow{closeRequest: config.OnCloseRequest}
	if config.Width <= 0 {
		config.Width = 960
	}
	if config.Height <= 0 {
		config.Height = 720
	}
	config.Invalidator = &content.invalidator
	window, err := application.OpenWindow(config, canvas)
	if err != nil {
		return nil, err
	}
	content.window = window
	return content, nil
}

func (content *ContentWindow) Invalidate() {
	if content != nil {
		content.invalidator.Invalidate()
	}
}
func (content *ContentWindow) Show() {
	if content != nil && !content.concealed {
		content.window.Show()
	}
}

// SetConcealed temporarily hides the native window and suppresses Show requests.
// Restoring visibility preserves closed windows and unsaved editor contents.
// Call on the UI thread, for example when locking all of an application's windows.
func (content *ContentWindow) SetConcealed(conceal bool) {
	if content.Closed() || content.concealed == conceal {
		return
	}
	content.concealed = conceal
	if conceal {
		content.restoreVisible = !content.window.Hidden()
		content.window.Hide()
	} else if content.restoreVisible {
		content.restoreVisible = false
		content.window.Show()
	}
}

// SetSize asks the window manager for a new content size, as Window.SetSize
// does. Config.OnResize reports the size actually granted.
func (content *ContentWindow) SetSize(width, height int) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.SetSize(width, height)
}

// SetPosition asks the window manager to move the window's content area, as
// Window.SetPosition does. Config.OnFrameChange reports the frame granted.
func (content *ContentWindow) SetPosition(x, y int) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.SetPosition(x, y)
}

// SetTitle changes the native window's title, as Window.SetTitle does.
func (content *ContentWindow) SetTitle(title string) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.SetTitle(title)
}
func (content *ContentWindow) Closed() bool {
	return content == nil || content.window == nil || content.window.Closed()
}

// Frame reports where the content area is on screen, as Window.Frame does: a
// drag that ends over another of the application's windows finds it by comparing
// its pointer with their frames. The second result is false once the window is
// closed.
func (content *ContentWindow) Frame() (gfx.Rect, bool) {
	if content == nil || content.window == nil {
		return gfx.Rect{}, false
	}
	return content.window.Frame()
}

// Minimized reports whether the window manager has the window minimized, as
// Window.Minimized does. A minimized window covers no screen point.
func (content *ContentWindow) Minimized() bool {
	return content != nil && content.window.Minimized()
}

// Close force-closes the window, as application teardown does. RequestClose is
// the ordinary UI action and honors unsaved-content confirmation.
func (content *ContentWindow) Close() {
	if content != nil {
		content.window.Close()
	}
}

// RequestClose must run on the window thread; the application's close policy
// may call allow synchronously or after its own confirmation UI.
func (content *ContentWindow) RequestClose() {
	if content.Closed() {
		return
	}
	if content.closeRequest != nil {
		content.closeRequest(content.Close)
	} else {
		content.Close()
	}
}

// SetWatermark updates the content window's native overlay, as Window.SetWatermark.
func (content *ContentWindow) SetWatermark(value Watermark) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.SetWatermark(value)
}

// SetAlwaysOnTop keeps this window above ordinary windows until disabled, as
// Window.SetAlwaysOnTop does. It is safe from any goroutine; on Windows the
// call waits for the window thread, so do not hold a lock the window's
// callbacks also take. A detached panel that offers a pin toggle calls this
// with the level it wants and reads AlwaysOnTop back, so a host that cannot
// guarantee the level leaves the toggle at its old side.
func (content *ContentWindow) SetAlwaysOnTop(enabled bool) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.SetAlwaysOnTop(enabled)
}

// AlwaysOnTop reports the window's last successful level request, as
// Window.AlwaysOnTop does. It does not track changes the user makes outside
// the application.
func (content *ContentWindow) AlwaysOnTop() bool {
	return content != nil && content.window != nil && content.window.AlwaysOnTop()
}

// BeginMove hands the window to the platform to move interactively, as
// Window.BeginMove does.
func (content *ContentWindow) BeginMove() error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.BeginMove()
}

// BeginResize hands the window to the platform to resize interactively from
// edge, as Window.BeginResize does.
func (content *ContentWindow) BeginResize(edge WindowEdge) error {
	if content == nil || content.window == nil {
		return fmt.Errorf("app: content window is closed")
	}
	return content.window.BeginResize(edge)
}
