//go:build !android

package linux

import (
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestDisplayModeInterval(t *testing.T) {
	if unsafe.Sizeof(randrMode{}) != 32 || unsafe.Sizeof(randrResources{}) != 32 || unsafe.Sizeof(randrCRTC{}) != 32 {
		t.Fatal("XCB header size mismatch")
	}
	for _, tc := range []struct {
		clock, flags uint32
		hz           float64
	}{{148500000, 0, 60}, {297000000, 0, 120}, {356400000, 0, 144}, {148350000, 0, 59.939393939}, {74250000, 16, 60}, {297000000, 32, 60}, {0, 0, 0}, {1, 0, 0}} {
		m := randrMode{HTotal: 2200, VTotal: 1125, DotClock: tc.clock, Flags: tc.flags}
		d := m.interval()
		if tc.hz == 0 {
			if d != 0 {
				t.Fatal(d)
			}
			continue
		}
		if delta := float64(d) - 1e9/tc.hz; delta > 1 || delta < -1 {
			t.Errorf("%+v: %v", tc, d)
		}
	}
}

func TestDisplayModeSwitchWithoutScaleChange(t *testing.T) {
	var seen []time.Duration
	r := &refreshTracker{active: []scanout{{-1920, 0, 1920, 1080, time.Second / 144}, {0, 0, 1920, 1080, time.Second / 120}}}
	w := &window{hasCachedRoot: true, width: 400, height: 400}
	s := linuxWindowState{refresh: r, win: w, config: platform.Config{SetFrameInterval: func(d time.Duration) { seen = append(seen, d) }}}
	for _, x := range []int32{-800, -400, -200, 0, 50} {
		w.cachedRootX = x
		s.selectRefresh()
	}
	r.active[1].interval = time.Second / 75
	s.selectRefresh()
	r.active = nil
	s.selectRefresh()
	if len(seen) != 4 || seen[0] != time.Second/144 || seen[1] != time.Second/120 || seen[2] != time.Second/75 || seen[3] != fallbackFrameInterval {
		t.Fatal(seen)
	}
}

func TestNativeDisplayTiming(t *testing.T) {
	api, err := loadXCB()
	if err != nil {
		t.Skip(err)
	}
	var index int32
	c := api.connect(nil, &index)
	if c == 0 {
		t.Skip("no X server")
	}
	defer api.disconnect(c)
	if api.connectionHasError(c) != 0 {
		t.Skip("no X server")
	}
	it := api.rootsIterator(api.getSetup(c))
	for i := int32(0); i < index; i++ {
		api.screenNext(&it)
	}
	tracker := newScaleTracker(api, c, it.Data, index)
	defer tracker.close()
	if tracker.randr == nil {
		t.Skip("no RandR")
	}
	var got time.Duration
	s := linuxWindowState{win: &window{api: api, connection: c, screen: it.Data, tracker: tracker, hasCachedRoot: true}, config: platform.Config{SetFrameInterval: func(d time.Duration) { got = d }}}
	s.trackRefresh()
	if got <= 0 {
		t.Fatal("no frame interval")
	}
	t.Logf("active scanouts %+v, selected %v", s.refresh.active, got)
}
