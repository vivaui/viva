package windows

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

// A window opened with StartHidden stays off screen until Show: opening it
// neither shows it nor takes the foreground, and the painter is told the
// window is invisible so wakes are held back. Show puts it on screen and
// reports it visible; Hide takes it off again.
func TestStartHiddenWindowStaysOffScreenUntilShown(t *testing.T) {
	var mu sync.Mutex
	var visibility []bool
	record := func(visible bool) {
		mu.Lock()
		visibility = append(visibility, visible)
		mu.Unlock()
	}
	reported := func() []bool {
		mu.Lock()
		defer mu.Unlock()
		return append([]bool(nil), visibility...)
	}
	ready := make(chan *nativeWindow, 1)
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		done <- RunApplication(func(application platform.Application) error {
			opened, err := application.OpenWindow(platform.Config{
				Title: "Viva start hidden test", Width: 640, Height: 400,
				StartHidden: true,
				OnResize: func(platform.Size) (platform.Frame, error) {
					return platform.Frame{Update: render.Update{Rebuild: true}}, nil
				},
				OnVisibility: record,
			})
			if err != nil {
				return err
			}
			ready <- opened.(*nativeWindow)
			return nil
		})
	}()
	var window *nativeWindow
	select {
	case window = <-ready:
	case err := <-done:
		t.Fatalf("opening window: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the window never opened")
	}
	finish := func() error {
		window.Close()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			return fmt.Errorf("the window did not close")
		}
	}
	fail := func(format string, args ...any) {
		if err := finish(); err != nil {
			t.Errorf("closing window: %v", err)
		}
		t.Fatalf(format, args...)
	}
	hwnd := window.state.window
	isVisible := func() bool {
		visible, _, _ := decorationIsVisible.Call(hwnd)
		return visible != 0
	}
	waitFor := func(condition func() bool) bool {
		deadline := time.Now().Add(3 * time.Second)
		for !condition() {
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(10 * time.Millisecond)
		}
		return true
	}
	if isVisible() {
		fail("a window opened with StartHidden is visible")
	}
	if foreground, _, _ := getForegroundWindow.Call(); foreground == hwnd {
		fail("a window opened with StartHidden took the foreground")
	}
	if got := reported(); len(got) != 1 || got[0] {
		fail("OnVisibility before Show = %v, want [false]", got)
	}
	window.Show()
	if !waitFor(func() bool { return isVisible() && len(reported()) >= 2 }) {
		fail("Show did not put the window on screen and report it visible")
	}
	if got := reported(); len(got) != 2 || !got[1] {
		fail("OnVisibility after Show = %v, want [false true]", got)
	}
	window.Hide()
	if !waitFor(func() bool { return !isVisible() && len(reported()) >= 3 }) {
		fail("Hide did not take the window off screen and report it invisible")
	}
	if got := reported(); len(got) != 3 || got[2] {
		fail("OnVisibility after Hide = %v, want [false true false]", got)
	}
	if err := finish(); err != nil {
		t.Fatal(err)
	}
}

// A window opened with both StartHidden and Maximized opens zoomed on its
// first Show, as a window opened with Maximized does at creation, and reports
// the state through OnMaximize and OnVisibility then.
func TestStartHiddenMaximizedWindowOpensZoomedOnFirstShow(t *testing.T) {
	var mu sync.Mutex
	var maximizes, visibility []bool
	record := func(maximized bool) {
		mu.Lock()
		maximizes = append(maximizes, maximized)
		mu.Unlock()
	}
	recordVisibility := func(visible bool) {
		mu.Lock()
		visibility = append(visibility, visible)
		mu.Unlock()
	}
	reported := func() (maximized, visible []bool) {
		mu.Lock()
		defer mu.Unlock()
		return append([]bool(nil), maximizes...), append([]bool(nil), visibility...)
	}
	ready := make(chan *nativeWindow, 1)
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		done <- RunApplication(func(application platform.Application) error {
			opened, err := application.OpenWindow(platform.Config{
				Title: "Viva start hidden maximized test", Width: 640, Height: 400,
				StartHidden: true, Maximized: true,
				OnResize: func(platform.Size) (platform.Frame, error) {
					return platform.Frame{Update: render.Update{Rebuild: true}}, nil
				},
				OnMaximize:   record,
				OnVisibility: recordVisibility,
			})
			if err != nil {
				return err
			}
			window := opened.(*nativeWindow)
			if zoomed, _, _ := isZoomed.Call(window.state.window); zoomed != 0 {
				return fmt.Errorf("a hidden window is zoomed before Show")
			}
			ready <- window
			return nil
		})
	}()
	var window *nativeWindow
	select {
	case window = <-ready:
	case err := <-done:
		t.Fatalf("opening window: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the window never opened")
	}
	hwnd := window.state.window
	zoomed := func() bool {
		state, _, _ := isZoomed.Call(hwnd)
		return state != 0
	}
	t.Cleanup(func() {
		window.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("the window did not close")
		}
	})
	if maximized, visible := reported(); len(maximized) != 0 || len(visible) != 1 || visible[0] {
		t.Fatalf("before first Show: OnMaximize=%v OnVisibility=%v, want [] [false]", maximized, visible)
	}
	window.Show()
	deadline := time.Now().Add(3 * time.Second)
	for {
		maximized, visible := reported()
		shown, _, _ := decorationIsVisible.Call(hwnd)
		if shown != 0 && zoomed() && len(maximized) == 1 && maximized[0] && len(visible) == 2 && !visible[0] && visible[1] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after first Show: visible=%t zoomed=%t OnMaximize=%v OnVisibility=%v, want true true [true] [false true]",
				shown != 0, zoomed(), maximized, visible)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
