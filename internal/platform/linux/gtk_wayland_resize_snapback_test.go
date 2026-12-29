//go:build linux && !android

package linux

import (
	"testing"
	"time"
	"unsafe"
)

func TestWaylandResizeSnapBackRecovery(t *testing.T) {
	var resizedTo [][2]int32
	var queued []uintptr
	g := &gtkLibrary{
		windowResize: func(window uintptr, width, height int32) {
			resizedTo = append(resizedTo, [2]int32{width, height})
		},
		idleAdd: func(function, data uintptr) uint32 {
			queued = append(queued, data)
			return 1
		},
	}
	drain := func(app *gtkApplication) {
		for len(queued) > 0 {
			id := queued[0]
			queued = queued[1:]
			if fn := app.tasks.take(id); fn != nil {
				fn()
			}
		}
	}

	t.Run("single-step resize reverts snap-back to initial size", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 1400, height: 900, ratio: 1}

		w.beginWaylandResize()
		if w.handleWaylandResizeAllocated(1400, 680) {
			t.Fatal("active drag resize should not be suppressed")
		}
		w.endWaylandResizeGrab()
		if !w.handleWaylandResizeAllocated(1400, 900) {
			t.Fatal("expected snap-back to previous configure size to be intercepted")
		}
		drain(app)
		if len(resizedTo) != 1 || resizedTo[0] != [2]int32{1400, 680} {
			t.Fatalf("resizedTo = %v, want [[1400 680]]", resizedTo)
		}
	})

	t.Run("reverse drag back to previous snap-back size is not swallowed", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		// Recover a snap-back from 720 to 710.
		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 710)
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()
		if !w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("expected one-step snap-back (720 -> 710) to be intercepted")
		}
		drain(app)
		if len(resizedTo) != 1 || resizedTo[0] != [2]int32{900, 720} {
			t.Fatalf("resizedTo = %v, want [[900 720]]", resizedTo)
		}

		// Later, a real single-step drag back to 710 must pass through.
		w.width, w.height = 900, 720
		w.beginWaylandResize()
		if w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("reverse single-step drag back to 710 must not be swallowed")
		}
		w.endWaylandResizeGrab()
		if w.waylandResize.prevW != 900 || w.waylandResize.prevH != 720 || w.waylandResize.lastW != 900 || w.waylandResize.lastH != 710 {
			t.Fatalf("unexpected resize state after reverse drag: %+v", w.waylandResize)
		}
	})

	t.Run("newer allocation before idle invalidates queued restore", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 710)
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()
		if !w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("expected snap-back (720 -> 710) to queue a restore")
		}

		// A newer allocation arrives before the idle callback executes.
		if w.handleWaylandResizeAllocated(1100, 800) {
			t.Fatal("newer allocation after drag end must not be suppressed")
		}
		drain(app)
		if len(resizedTo) != 0 {
			t.Fatalf("queued restore should have been invalidated by newer allocation, got resizedTo = %v", resizedTo)
		}
	})

	t.Run("multi-step resize reverts one-configure-behind snap-back", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 710)
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()
		if !w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("expected one-step snap-back (720 -> 710) to be intercepted")
		}
		drain(app)
		if len(resizedTo) != 1 || resizedTo[0] != [2]int32{900, 720} {
			t.Fatalf("resizedTo = %v, want [[900 720]]", resizedTo)
		}
	})

	t.Run("expired grab end does not intercept later resize", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()
		w.waylandResize.endedAt = time.Now().Add(-300 * time.Millisecond)
		if w.handleWaylandResizeAllocated(900, 600) {
			t.Fatal("expired resize state must not intercept later allocation")
		}
		if w.waylandResize.active {
			t.Fatal("expired resize state should be cleared")
		}
	})

	t.Run("newer real allocation before delayed snap-back clears ending state", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 710)
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()

		// A real newer size arrives before the stale snap-back does.
		if w.handleWaylandResizeAllocated(1100, 800) {
			t.Fatal("newer real allocation must pass through")
		}
		if w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("delayed snap-back after a newer real allocation must not be intercepted")
		}
		drain(app)
		if len(resizedTo) != 0 {
			t.Fatalf("no restore should be queued, got %v", resizedTo)
		}
	})

	t.Run("no-op allocation at last size keeps ending state armed", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.handleWaylandResizeAllocated(900, 710)
		w.handleWaylandResizeAllocated(900, 720)
		w.endWaylandResizeGrab()
		if w.handleWaylandResizeAllocated(900, 720) {
			t.Fatal("allocation at last size must not be intercepted")
		}
		if !w.handleWaylandResizeAllocated(900, 710) {
			t.Fatal("expected snap-back after no-op allocation to be intercepted")
		}
		drain(app)
		if len(resizedTo) != 1 || resizedTo[0] != [2]int32{900, 720} {
			t.Fatalf("resizedTo = %v, want [[900 720]]", resizedTo)
		}
	})

	t.Run("only ungrab crossing ends a resize drag", func(t *testing.T) {
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1, area: 7}
		w.beginWaylandResize()
		e := gdkEventCrossing{Type: gdkEnterNotify, Mode: gdkCrossingGrab}
		w.handleEvent(w.area, uintptr(unsafe.Pointer(&e)))
		if w.waylandResize.ending {
			t.Fatal("grab crossing must not end the resize drag")
		}
		e = gdkEventCrossing{Type: gdkEnterNotify, Mode: gdkCrossingUngrab}
		w.handleEvent(w.area, uintptr(unsafe.Pointer(&e)))
		if !w.waylandResize.ending {
			t.Fatal("ungrab crossing should end the resize drag")
		}
	})

	t.Run("maximize clears active resize tracking", func(t *testing.T) {
		resizedTo = nil
		queued = nil
		app := &gtkApplication{g: g, wayland: true}
		w := &gtkWindow{app: app, g: g, toplevel: 1, width: 900, height: 600, ratio: 1}

		w.beginWaylandResize()
		w.maximized = true
		if w.handleWaylandResizeAllocated(1920, 1080) {
			t.Fatal("maximized allocation must not be intercepted")
		}
		if w.waylandResize.active {
			t.Fatal("resize tracking should clear on maximize")
		}
	})
}
