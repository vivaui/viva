//go:build windows

package app

import "testing"

// Config.StartHidden opens a window the way Hide leaves it: Hidden reports
// true, Hide is already satisfied, and the first Show runs OnShow and shows the
// window. A second Show only raises it.
func TestStartHiddenWindowBeginsHiddenAndShowRunsOnShow(t *testing.T) {
	host := &fakeHost{}
	useHost(t, host)
	var window *Window
	var onShow []int // the native shows already made when OnShow ran
	if err := RunApplication(func(application *Application) error {
		var err error
		window, err = application.OpenWindow(Config{Title: "main", StartHidden: true, OnShow: func() {
			onShow = append(onShow, host.windows[0].shows)
		}}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !window.Hidden() {
		t.Fatal("a StartHidden window did not begin hidden")
	}
	if host.windows[0].hides != 0 || host.windows[0].shows != 0 {
		t.Fatalf("opening a StartHidden window drove the native window: hides=%d shows=%d", host.windows[0].hides, host.windows[0].shows)
	}
	window.Hide()
	if !window.Hidden() || host.windows[0].hides != 0 {
		t.Fatalf("Hide of a window opened hidden was not a no-op: hidden=%t hides=%d", window.Hidden(), host.windows[0].hides)
	}
	window.Show()
	if window.Hidden() || len(onShow) != 1 || onShow[0] != 0 || host.windows[0].shows != 1 {
		t.Fatalf("first Show: hidden=%t OnShow=%v shows=%d, want visible, OnShow before the show, one show", window.Hidden(), onShow, host.windows[0].shows)
	}
	window.Show()
	if window.Hidden() || len(onShow) != 1 || host.windows[0].shows != 2 {
		t.Fatalf("second Show: hidden=%t OnShow=%v shows=%d, want visible, one OnShow, two shows", window.Hidden(), onShow, host.windows[0].shows)
	}
}

// Transient windows are always shown when opened, so StartHidden leaves them
// on screen and Window.Hidden false.
func TestStartHiddenIsIgnoredForTransientWindows(t *testing.T) {
	for _, mode := range []WindowMode{WindowPanel, WindowNotification, windowPreview} {
		host := &fakeHost{}
		useHost(t, host)
		var window *Window
		if err := RunApplication(func(application *Application) error {
			var err error
			window, err = application.OpenWindow(Config{Title: "popup", WindowMode: mode, StartHidden: true}, nil)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if window.Hidden() {
			t.Fatalf("WindowMode %d: a window opened with StartHidden began hidden", mode)
		}
	}
}
