//go:build !android

package linux

import (
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// PutImage is not presentation paced. Cache the active scanout timings at
// open and at RandR CRTC changes. Moving a window only selects a cached mode.
const fallbackFrameInterval = time.Second / 60

type scanout struct {
	x, y, width, height int
	interval            time.Duration
}

type refreshTracker struct {
	notify         uint8
	active         []scanout
	current        time.Duration
	resources      func(uintptr, uint32) xcbVoidCookie
	resourcesReply func(uintptr, xcbVoidCookie, *unsafe.Pointer) *randrResources
	crtcs          func(*randrResources) *uint32
	modes          func(*randrResources) *randrMode
	crtc           func(uintptr, uint32, uint32) xcbVoidCookie
	crtcReply      func(uintptr, xcbVoidCookie, *unsafe.Pointer) *randrCRTC
}

// Fixed-size XCB reply headers. Variable lists are addressed through the
// generated libxcb-randr accessors, never through Go struct padding.
type randrResources struct {
	_                            [8]byte
	Timestamp, ConfigTimestamp   uint32
	CRTCs, Outputs, Modes, Names uint16
	_                            [8]byte
}
type randrCRTC struct {
	Response, Status uint8
	_                [10]byte
	X, Y             int16
	Width, Height    uint16
	Mode             uint32
	_                [8]byte
}
type randrMode struct {
	ID                               uint32
	Width, Height                    uint16
	DotClock                         uint32
	HStart, HEnd, HTotal, HSkew      uint16
	VStart, VEnd, VTotal, NameLength uint16
	Flags                            uint32
}

func (m randrMode) interval() time.Duration {
	const interlace, doubleScan = 16, 32
	if m.DotClock == 0 || m.HTotal == 0 || m.VTotal == 0 {
		return 0
	}
	pixels := float64(m.HTotal) * float64(m.VTotal)
	if m.Flags&interlace != 0 {
		pixels /= 2
	}
	if m.Flags&doubleScan != 0 {
		pixels *= 2
	}
	hz := float64(m.DotClock) / pixels
	// Some virtual outputs advertise a dummy clock. Never schedule a
	// sub-millisecond wake loop or stall input for seconds on such a mode.
	if hz < 1 || hz > 1000 {
		return 0
	}
	return time.Duration(float64(time.Second)/hz + .5)
}

func (r *refreshTracker) intervalAt(x, y int) time.Duration {
	for _, s := range r.active {
		if x >= s.x && y >= s.y && x < s.x+s.width && y < s.y+s.height {
			return s.interval
		}
	}
	return fallbackFrameInterval
}

func (state *linuxWindowState) trackRefresh() {
	w := state.win
	if w.tracker == nil || w.tracker.randr == nil {
		state.config.SetFrameInterval(fallbackFrameInterval)
		return
	}
	api := w.tracker.randr
	r := &refreshTracker{notify: api.firstEvent + 1} // RRNotify
	state.refresh = r
	purego.RegisterLibFunc(&r.resources, api.library, "xcb_randr_get_screen_resources_current")
	purego.RegisterLibFunc(&r.resourcesReply, api.library, "xcb_randr_get_screen_resources_current_reply")
	purego.RegisterLibFunc(&r.crtcs, api.library, "xcb_randr_get_screen_resources_current_crtcs")
	purego.RegisterLibFunc(&r.modes, api.library, "xcb_randr_get_screen_resources_current_modes")
	purego.RegisterLibFunc(&r.crtc, api.library, "xcb_randr_get_crtc_info")
	purego.RegisterLibFunc(&r.crtcReply, api.library, "xcb_randr_get_crtc_info_reply")
	var listen func(uintptr, uint32, uint16) xcbVoidCookie
	purego.RegisterLibFunc(&listen, api.library, "xcb_randr_select_input")
	listen(w.connection, w.screen.Root, 2) // CRTC_CHANGE, including refresh-only changes
	state.reloadRefresh()
}

func (state *linuxWindowState) reloadRefresh() {
	r, w := state.refresh, state.win
	r.active = r.active[:0]
	var nativeError unsafe.Pointer
	reply := r.resourcesReply(w.connection, r.resources(w.connection, w.screen.Root), &nativeError)
	if nativeError != nil {
		w.api.free(nativeError)
	}
	if reply != nil {
		defer w.api.free(unsafe.Pointer(reply))
		modes := unsafe.Slice(r.modes(reply), int(reply.Modes))
		ids := unsafe.Slice(r.crtcs(reply), int(reply.CRTCs))
		// Submit all queries before waiting for the first reply.
		requests := make([]xcbVoidCookie, len(ids))
		for i, id := range ids {
			requests[i] = r.crtc(w.connection, id, reply.ConfigTimestamp)
		}
		for _, request := range requests {
			nativeError = nil
			c := r.crtcReply(w.connection, request, &nativeError)
			if nativeError != nil {
				w.api.free(nativeError)
			}
			if c == nil {
				continue
			}
			if c.Status == 0 && c.Mode != 0 {
				for _, m := range modes {
					if m.ID != c.Mode {
						continue
					}
					if dt := m.interval(); dt > 0 {
						r.active = append(r.active, scanout{int(c.X), int(c.Y), int(c.Width), int(c.Height), dt})
					}
					break
				}
			}
			w.api.free(unsafe.Pointer(c))
		}
	}
	state.selectRefresh()
}

func (state *linuxWindowState) selectRefresh() {
	r, w := state.refresh, state.win
	interval := fallbackFrameInterval
	if len(r.active) == 1 {
		interval = r.active[0].interval
	} else if len(r.active) > 1 {
		x, y := w.configureRootOrigin()
		interval = r.intervalAt(int(x)+int(w.width)/2, int(y)+int(w.height)/2)
	}
	if r.current != interval {
		r.current = interval
		state.config.SetFrameInterval(interval)
	}
}
