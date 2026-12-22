//go:build darwin && cgo && (amd64 || arm64)

package media

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform/darwin/mainpump"
)

func TestMain(m *testing.M) {
	os.Exit(mainpump.Run(m))
}

func waitNextFrame(t *testing.T, engine Engine, timeout time.Duration) (Picture, bool) {
	t.Helper()
	woken := make(chan struct{}, 1)
	engine.SetWake(func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	})
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if pic, changed, ok := engine.Frame(); ok && changed {
			return pic, true
		}
		select {
		case <-woken:
		case <-time.After(10 * time.Millisecond):
		}
	}
	return Picture{}, false
}

func TestEngineTrackRotation(t *testing.T) {
	data, err := os.ReadFile("testdata/colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	// Change only the v0 track matrix, keeping the encoded frames at 640x360.
	tkhd := bytes.Index(data, []byte("tkhd"))
	if tkhd < 0 || tkhd+88 > len(data) || data[tkhd+4] != 0 {
		t.Fatal("expected a v0 track header in colors.mp4")
	}
	for _, tc := range []struct {
		name   string
		matrix [8]int32
		w, h   int
	}{
		{"0", [8]int32{1, 0, 0, 0, 1, 0, 0, 0}, 640, 360},
		{"90", [8]int32{0, 1, 0, -1, 0, 0, 360, 0}, 360, 640},
		{"180", [8]int32{-1, 0, 0, 0, -1, 0, 640, 360}, 640, 360},
		{"270", [8]int32{0, -1, 0, 1, 0, 0, 0, 640}, 360, 640},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i, v := range tc.matrix {
				binary.BigEndian.PutUint32(data[tkhd+44+i*4:], uint32(v)<<16)
			}
			engine, err := Open(Source{Data: data})
			if err != nil {
				t.Fatal(err)
			}
			defer engine.Close()
			pic, ok := waitNextFrame(t, engine, 5*time.Second)
			w, h := engine.Size()
			if !ok || pic.Handle == 0 || pic.W != tc.w || pic.H != tc.h || w != tc.w || h != tc.h {
				t.Fatalf("first frame %dx%d, engine %dx%d, want %dx%d", pic.W, pic.H, w, h, tc.w, tc.h)
			}
		})
	}
}

func TestEngineSeekBeforeFirstFrame(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/colors.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	// A caller can restore playback position before the item is attached.
	engine.Seek(time.Second)
	engine.Seek(2 * time.Second)
	engine.Play()
	if _, ok := waitNextFrame(t, engine, 5*time.Second); !ok || engine.Position() < 2*time.Second {
		t.Fatalf("expected the last seek to take effect before the first frame, position %v", engine.Position())
	}
}

func TestEnginePlaysColorVideo(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/colors.mp4"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer engine.Close()
	woken := make(chan struct{}, 1)
	engine.SetWake(func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	})
	engine.Play()
	var picture Picture
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var ok bool
		if picture, _, ok = engine.Frame(); ok {
			break
		}
		select {
		case <-woken:
		case <-time.After(10 * time.Millisecond):
		}
	}
	if picture.Handle == 0 {
		t.Fatal("no picture in 10s")
	}
	if picture.ID == 0 || picture.W != 640 || picture.H != 360 {
		t.Fatalf("picture = %+v, want 640x360", picture)
	}
	if w, h := engine.Size(); w != picture.W || h != picture.H {
		t.Errorf("Size = %dx%d, picture %dx%d", w, h, picture.W, picture.H)
	}
	if d := engine.Duration(); d < 5*time.Second || d > 6*time.Second {
		t.Errorf("Duration = %v, want 5s", d)
	}
	engine.Pause()
	if engine.Playing() {
		t.Error("a paused engine reports playing")
	}
	engine.Seek(0)
	engine.Play()
	if state, err := engine.State(); err != nil || state == Failed {
		t.Fatalf("after seek: %v, %v", state, err)
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
	if err := engine.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// Methods called after Close must be safe no-ops.
	engine.Play()
	engine.Pause()
	engine.Seek(time.Second)
	engine.SetLoop(true)
	engine.SetRate(1.5)
	engine.SetVolume(0.5)
	engine.SetMuted(true)
	if engine.Playing() || engine.Duration() != 0 || engine.Position() != 0 {
		t.Fatal("closed engine still reported playback activity")
	}
	if _, _, ok := engine.Frame(); ok {
		t.Fatal("closed engine returned a frame")
	}
	if state, err := engine.State(); state != Ended || err != nil {
		t.Fatalf("closed engine State = (%v, %v), want (Ended, nil)", state, err)
	}
}

func TestEnginePausedFirstFrameAndSeek(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/colors.mp4"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer engine.Close()
	pic, ok := waitNextFrame(t, engine, 5*time.Second)
	if !ok {
		state, serr := engine.State()
		t.Fatalf("no paused first frame in 5s: state=%v err=%v", state, serr)
	}
	if pic.W != 640 || pic.H != 360 || pic.Handle == 0 || pic.ID == 0 {
		t.Fatalf("paused first frame = %+v, want 640x360", pic)
	}
	if engine.Playing() {
		t.Fatal("paused engine reports playing")
	}
	if state, serr := engine.State(); state != Ready || serr != nil {
		t.Fatalf("state after first frame = (%v, %v), want (Ready, nil)", state, serr)
	}

	// Paused seek to middle, exact end, and past end must land and keep the stable texture ID.
	for _, target := range []time.Duration{2500 * time.Millisecond, 5 * time.Second, 10 * time.Second} {
		engine.Seek(target)
		next, ok := waitNextFrame(t, engine, 5*time.Second)
		if !ok {
			t.Fatalf("paused Seek(%v) produced no frame", target)
		}
		if next.ID != pic.ID {
			t.Fatalf("Seek(%v) changed texture ID %d -> %d", target, pic.ID, next.ID)
		}
	}
}

func TestEngineOpenDataPlays(t *testing.T) {
	data, err := os.ReadFile("testdata/colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := Open(Source{Data: data})
	if err != nil {
		t.Fatalf("OpenData: %v", err)
	}
	defer engine.Close()
	pic, ok := waitNextFrame(t, engine, 5*time.Second)
	if !ok {
		state, serr := engine.State()
		t.Fatalf("OpenData: no frame in 5s: state=%v err=%v", state, serr)
	}
	if pic.W != 640 || pic.H != 360 {
		t.Fatalf("OpenData frame = %+v, want 640x360", pic)
	}
}

func TestEngineSeekWhilePlayingReplayLoopAndRate(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/colors.mp4"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer engine.Close()
	if _, ok := waitNextFrame(t, engine, 5*time.Second); !ok {
		t.Fatal("no initial frame")
	}

	// Play to the end (non-looping).
	engine.SetLoop(false)
	engine.Seek(4600 * time.Millisecond)
	if _, ok := waitNextFrame(t, engine, 5*time.Second); !ok {
		t.Fatal("seek to 4.6s failed")
	}
	engine.Play()
	deadline := time.Now().Add(4 * time.Second)
	reachedEnd := false
	for time.Now().Before(deadline) {
		engine.Frame()
		if state, _ := engine.State(); state == Ended {
			reachedEnd = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !reachedEnd {
		state, serr := engine.State()
		t.Fatalf("did not reach Ended: state=%v err=%v pos=%v", state, serr, engine.Position())
	}
	if engine.Playing() {
		t.Fatal("ended engine still reports playing")
	}

	// Play() after Ended must seek back to 0 and actively advance frames and position.
	engine.Play()
	changedCount := 0
	for range 12 {
		time.Sleep(50 * time.Millisecond)
		if _, changed, ok := engine.Frame(); ok && changed {
			changedCount++
		}
	}
	if pos := engine.Position(); pos < 250*time.Millisecond {
		t.Fatalf("Play() after Ended did not advance playback: pos=%v", pos)
	}
	if changedCount == 0 {
		t.Fatal("Play() after Ended did not deliver new frames")
	}

	// Seek while playing must land and continue advancing frames and position.
	engine.Seek(1500 * time.Millisecond)
	changedCount = 0
	for range 12 {
		time.Sleep(50 * time.Millisecond)
		if _, changed, ok := engine.Frame(); ok && changed {
			changedCount++
		}
	}
	if pos := engine.Position(); pos < 1750*time.Millisecond {
		t.Fatalf("Seek while playing did not advance: pos=%v", pos)
	}
	if changedCount == 0 {
		t.Fatal("Seek while playing did not deliver new frames")
	}

	// SetLoop(true) must wrap past the end and keep playing.
	engine.SetLoop(true)
	engine.Seek(4600 * time.Millisecond)
	wrapped := false
	changedAfterWrap := 0
	for range 24 {
		time.Sleep(50 * time.Millisecond)
		_, changed, ok := engine.Frame()
		pos := engine.Position()
		if pos < 2*time.Second {
			wrapped = true
			if ok && changed {
				changedAfterWrap++
			}
		}
	}
	if !wrapped || engine.Position() < 200*time.Millisecond || engine.Position() > 2*time.Second {
		t.Fatalf("SetLoop(true) did not wrap and continue playing: wrapped=%v pos=%v", wrapped, engine.Position())
	}
	if changedAfterWrap == 0 {
		t.Fatal("SetLoop(true) did not deliver new frames after wrapping")
	}

	// SetRate(2.0) must advance faster than real time.
	engine.SetLoop(false)
	engine.Seek(0)
	time.Sleep(150 * time.Millisecond)
	engine.Frame()
	engine.SetRate(2.0)
	start := engine.Position()
	time.Sleep(500 * time.Millisecond)
	engine.Frame()
	if delta := engine.Position() - start; delta < 750*time.Millisecond {
		t.Fatalf("SetRate(2.0) advanced %v in 500ms, want >= 750ms", delta)
	}
}

// TestWatcherParksWithoutAConsumer checks the watcher's reason to poll: a
// paused player has none, and a seek is watched only for a player a view has
// drawn.
func TestWatcherParksWithoutAConsumer(t *testing.T) {
	for _, test := range []struct {
		name                       string
		playing, seeking, consumed bool
		want                       bool
	}{
		{"paused, no view", false, false, false, false},
		{"paused after a view", false, false, true, false},
		{"playing, no view", true, false, false, true},
		{"playing after a view", true, false, true, true},
		{"seek with a view", false, true, true, true},
		{"seek with no view", false, true, false, false},
		{"seek while playing", true, true, false, true},
	} {
		if got := watcherActive(test.playing, test.seeking, test.consumed); got != test.want {
			t.Errorf("%s: watcherActive(%v, %v, %v) = %v, want %v",
				test.name, test.playing, test.seeking, test.consumed, got, test.want)
		}
	}
}

// A player no view has drawn has nothing to wait for: it lets the watcher
// park even when its item becomes ready. A seek from it does not start a poll
// loop either, while playback keeps the watcher looking for pictures.
func TestEngineWithoutAViewStaysIdle(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/colors.mp4"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer engine.Close()
	e := engine.(*avEngine)

	// Nothing draws: the watcher looks, learns it has nothing to wait for,
	// and parks.
	start := e.watchPolls.Load()
	time.Sleep(300 * time.Millisecond)
	if looks := e.watchPolls.Load() - start; looks > 2 {
		t.Fatalf("a player with no view looked %d times in 300ms", looks)
	}

	// A seek on a player no view has drawn has no picture to land in.
	engine.Seek(500 * time.Millisecond)
	start = e.watchPolls.Load()
	time.Sleep(400 * time.Millisecond)
	if looks := e.watchPolls.Load() - start; looks > 2 {
		t.Fatalf("a seek on a player with no view looked %d times in 400ms", looks)
	}

	// A view pulls its first picture; a paused player has nothing to wait for
	// again.
	deadline := time.Now().Add(5 * time.Second)
	pulled := false
	for !pulled && time.Now().Before(deadline) {
		if _, _, pulled = engine.Frame(); !pulled {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if !pulled {
		t.Fatal("no picture in 5s")
	}
	time.Sleep(100 * time.Millisecond)
	start = e.watchPolls.Load()
	time.Sleep(300 * time.Millisecond)
	if looks := e.watchPolls.Load() - start; looks > 2 {
		t.Fatalf("a paused player looked %d times in 300ms", looks)
	}

	// Playback keeps looking: it must see the frames after the seek and the
	// end, to loop.
	engine.Play()
	start = e.watchPolls.Load()
	time.Sleep(300 * time.Millisecond)
	if looks := e.watchPolls.Load() - start; looks < 5 {
		t.Fatalf("a playing player looked %d times in 300ms", looks)
	}
}

func TestEngineInvalidFileFails(t *testing.T) {
	engine, err := Open(Source{Path: "testdata/does_not_exist.mp4"})
	if err != nil {
		return
	}
	defer engine.Close()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if state, serr := engine.State(); state == Failed {
			if serr == nil {
				t.Fatal("Failed state returned nil error")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	state, serr := engine.State()
	t.Fatalf("missing file did not fail in 5s: state=%v err=%v", state, serr)
}
