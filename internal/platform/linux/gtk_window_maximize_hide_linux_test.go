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

func TestGTKX11HideAndShowIgnoresSynthesizedUnwithdrawMaximize(t *testing.T) {
	var maximizeEvents []bool
	visible := int32(1)
	g := &gtkLibrary{
		widgetHide:      func(uintptr) { visible = 0 },
		widgetIsVisible: func(uintptr) int32 { return visible },
		windowMaximize:  func(uintptr) {},
		widgetShowAll:   func(uintptr) { visible = 1 },
	}
	w := &gtkWindow{
		app:       &gtkApplication{g: g, wayland: false},
		g:         g,
		toplevel:  17,
		maximized: true,
		config: platform.Config{
			OnMaximize: func(maximized bool) { maximizeEvents = append(maximizeEvents, maximized) },
		},
	}

	w.hide()
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateWithdrawn | gdkWindowStateMaximized,
		New:     gdkWindowStateWithdrawn,
	})
	w.show()

	// On GNOME/X11, the first event clearing WITHDRAWN already carries a
	// synthesized MAXIMIZED bit before the WM's _NET_WM_STATE updates arrive.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateWithdrawn | gdkWindowStateMaximized,
		New:     gdkWindowStateMaximized,
	})
	if !w.maximized || len(maximizeEvents) != 0 || !w.maximizePending {
		t.Fatalf("after synthesized unwithdraw: maximized=%t events=%v pending=%t, want true, no events, pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Transient WM clear right after the synthesized unwithdraw must be suppressed.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateMaximized,
		New:     0,
	})
	if !w.maximized || len(maximizeEvents) != 0 || !w.maximizePending {
		t.Fatalf("after transient WM clear: maximized=%t events=%v pending=%t, want true, no events, pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Real post-map WM confirmation clears the pending guard.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateMaximized,
		New:     gdkWindowStateMaximized,
	})
	if !w.maximized || len(maximizeEvents) != 0 || w.maximizePending {
		t.Fatalf("after WM confirm: maximized=%t events=%v pending=%t, want true, no events, not pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Subsequent user/desktop unmaximize is honored.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateMaximized,
		New:     0,
	})
	if w.maximized || !slices.Equal(maximizeEvents, []bool{false}) {
		t.Fatalf("after desktop unmaximize: maximized=%t events=%v, want false and [false]",
			w.maximized, maximizeEvents)
	}
}

func TestGTKWaylandHideAndShowAllowsDesktopUnmaximizeWhenMaximizedSurvives(t *testing.T) {
	var maximizeEvents []bool
	visible := int32(1)
	g := &gtkLibrary{
		widgetHide:      func(uintptr) { visible = 0 },
		widgetIsVisible: func(uintptr) int32 { return visible },
		windowMaximize:  func(uintptr) {},
		widgetShowAll:   func(uintptr) { visible = 1 },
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
	// On Wayland, MAXIMIZED can survive withdrawal in GDK's state mask.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateWithdrawn,
		New:     gdkWindowStateWithdrawn | gdkWindowStateMaximized,
	})
	w.show()

	// Unwithdrawing with MAXIMIZED still set releases the guard even though GDK
	// emits no separate Changed: MAXIMIZED confirmation event.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateWithdrawn,
		New:     gdkWindowStateMaximized,
	})
	if !w.maximized || len(maximizeEvents) != 0 || w.maximizePending {
		t.Fatalf("after unwithdraw with MAXIMIZED set: maximized=%t events=%v pending=%t, want true, no events, not pending",
			w.maximized, maximizeEvents, w.maximizePending)
	}

	// Next real desktop unmaximize must not be discarded.
	w.stateChanged(&gdkEventWindowState{
		Changed: gdkWindowStateMaximized,
		New:     0,
	})
	if w.maximized || !slices.Equal(maximizeEvents, []bool{false}) {
		t.Fatalf("after desktop unmaximize: maximized=%t events=%v, want false and [false]",
			w.maximized, maximizeEvents)
	}
}
