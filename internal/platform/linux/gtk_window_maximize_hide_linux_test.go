//go:build linux && vivagtk

package linux

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestGTKHideAndShowPreservesMaximizedState(t *testing.T) {
	var calls []string
	var maximizeEvents []bool
	visible := int32(1)
	g := &gtkLibrary{
		widgetHide: func(uintptr) {
			visible = 0
			calls = append(calls, "hide")
		},
		widgetIsVisible: func(uintptr) int32 { return visible },
		windowMaximize:  func(uintptr) { calls = append(calls, "maximize") },
		widgetShowAll: func(uintptr) {
			visible = 1
			calls = append(calls, "show")
		},
	}
	w := &gtkWindow{
		app:       &gtkApplication{g: g, wayland: true},
		g:         g,
		toplevel:  17,
		maximized: true,
		config: platform.Config{
			OnMaximize: func(maximized bool) { maximizeEvents = append(maximizeEvents, maximized) },
		},
	}

	w.hide()
	// GTK/WM withdrawing the window clears the maximized flag; keep the state
	// while hidden so the application does not lose it.
	w.stateChanged(&gdkEventWindowState{Changed: gdkWindowStateMaximized, New: 0})
	if !w.maximized || len(maximizeEvents) != 0 {
		t.Fatalf("while hidden: maximized=%t events=%v, want true and no events", w.maximized, maximizeEvents)
	}
	// A second hide must not overwrite restoreMaximized.
	w.hide()

	w.show()
	wantCalls := []string{"hide", "hide", "maximize", "show"}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", calls, wantCalls)
	}
	if !w.maximized || w.hidden || w.restoreMaximized || !w.maximizePending || !w.maximizeTarget {
		t.Fatalf("after show: maximized=%t hidden=%t restoreMaximized=%t pending=%t target=%t",
			w.maximized, w.hidden, w.restoreMaximized, w.maximizePending, w.maximizeTarget)
	}

	// A delayed state event clearing maximized right after show() must be
	// ignored until the compositor confirms the pending maximize.
	w.stateChanged(&gdkEventWindowState{Changed: gdkWindowStateMaximized, New: 0})
	if !w.maximized || len(maximizeEvents) != 0 || !w.maximizePending {
		t.Fatalf("after stale clear post-show: maximized=%t events=%v pending=%t, want true, no events, pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Confirming maximized clears the pending guard.
	w.stateChanged(&gdkEventWindowState{Changed: gdkWindowStateMaximized, New: gdkWindowStateMaximized})
	if !w.maximized || len(maximizeEvents) != 0 || w.maximizePending {
		t.Fatalf("after confirm: maximized=%t events=%v pending=%t, want true, no events, not pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Once confirmed, a later unmaximize from the compositor is honored.
	w.stateChanged(&gdkEventWindowState{Changed: gdkWindowStateMaximized, New: 0})
	if w.maximized || !slices.Equal(maximizeEvents, []bool{false}) {
		t.Fatalf("after unmaximize: maximized=%t events=%v, want false and [false]", w.maximized, maximizeEvents)
	}
}

func TestGTKHideAndShowDoesNotMaximizeNormalWindow(t *testing.T) {
	var calls []string
	visible := int32(1)
	g := &gtkLibrary{
		widgetHide: func(uintptr) {
			visible = 0
			calls = append(calls, "hide")
		},
		widgetIsVisible: func(uintptr) int32 { return visible },
		windowMaximize:  func(uintptr) { calls = append(calls, "maximize") },
		widgetShowAll: func(uintptr) {
			visible = 1
			calls = append(calls, "show")
		},
	}
	w := &gtkWindow{
		app:       &gtkApplication{g: g, wayland: true},
		g:         g,
		toplevel:  17,
		maximized: false,
	}

	w.hide()
	w.show()
	wantCalls := []string{"hide", "show"}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", calls, wantCalls)
	}
}
