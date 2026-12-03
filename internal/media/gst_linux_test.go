//go:build linux && (amd64 || arm64)

package media

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func openTestGStreamer(t *testing.T, source Source) Engine {
	t.Helper()
	e, err := Open(source)
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func awaitGStreamer(t *testing.T, e Engine, check func() bool) {
	t.Helper()
	wake := make(chan struct{}, 1)
	e.SetWake(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	for !check() {
		if state, err := e.State(); state == Failed {
			if errors.Is(err, ErrUnsupported) {
				t.Skipf("system codec unavailable: %v", err)
			}
			t.Fatalf("playback failed: %v", err)
		}
		select {
		case <-wake:
		case <-deadline.C:
			t.Fatal("timed out waiting for GStreamer")
		}
	}
}

func TestGStreamerPrerollPlaybackAndLifetime(t *testing.T) {
	e := openTestGStreamer(t, Source{Path: "testdata/colors.mp4"})
	var first Picture
	awaitGStreamer(t, e, func() bool { var ok bool; first, _, ok = e.Frame(); return ok })
	if first.W != 640 || first.H != 360 || first.Handle != 0 || len(first.Pix) != 640*360*4 {
		t.Fatalf("picture metadata: %dx%d, stride=%d, bytes=%d", first.W, first.H, first.Stride, len(first.Pix))
	}
	if e.Playing() {
		t.Fatal("Open played automatically")
	}
	if d := e.Duration(); d < 5*time.Second || d > 6*time.Second {
		t.Fatalf("duration %v", d)
	}
	// A paused preview must park, without streaming frames or timer wakes.
	var wakeCount atomic.Int64
	e.SetWake(func() { wakeCount.Add(1) })
	time.Sleep(100 * time.Millisecond)
	before := wakeCount.Load()
	time.Sleep(120 * time.Millisecond)
	if wakeCount.Load() != before {
		t.Fatal("a paused preview kept waking")
	}
	original := bytes.Clone(first.Pix)
	e.Play()
	awaitGStreamer(t, e, func() bool { _, changed, ok := e.Frame(); return changed && ok })
	e.Pause()
	if e.Playing() {
		t.Fatal("Pause did not stop playback")
	}
	e.Seek(2 * time.Second)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() >= time.Second })
	if pos := e.Position(); pos < time.Second || pos > 3*time.Second {
		t.Fatalf("seek position %v", pos)
	}
	if len(original) == 0 {
		t.Fatal("empty copied frame")
	}
	e.SetRate(1.5)
	e.SetVolume(.3)
	e.SetMuted(true)
	e.SetLoop(true)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	e.Play()
	e.Pause()
	e.Seek(time.Second)
	e.SetRate(2)
	e.SetMuted(false)
	if _, _, ok := e.Frame(); ok || e.Playing() || e.Position() != 0 || e.Duration() != 0 {
		t.Fatal("closed engine retained playback")
	}
}

func TestGStreamerOpenDataOwnsBytesAndRemovesTemporaryFile(t *testing.T) {
	data, err := os.ReadFile("testdata/colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	e := openTestGStreamer(t, Source{Data: data})
	e.Seek(time.Second)
	clear(data)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() >= time.Second })
	path := e.(*gstEngine).temp
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary source not removed: %v", err)
	}
}

func TestGStreamerPublicABILayouts(t *testing.T) {
	if unsafe.Offsetof(gstVideoMeta{}.offset) != 48 || unsafe.Offsetof(gstVideoMeta{}.stride) != 80 {
		t.Fatal("unexpected GstVideoMeta ABI")
	}
	if unsafe.Sizeof(gstMapInfo{}) != 104 || unsafe.Offsetof(gstVideoInfo{}.stride) != 104 || unsafe.Sizeof(gstSinkCallbacks{}) != 56 || unsafe.Offsetof(gstMessage{}.kind) != 64 {
		t.Fatal("unexpected 64-bit GStreamer ABI")
	}
}

func TestGStreamerURLLoopAndErrors(t *testing.T) {
	server := httptest.NewServer(http.FileServer(http.Dir("testdata")))
	defer server.Close()
	e := openTestGStreamer(t, Source{URL: server.URL + "/colors.mp4"})
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok })
	e.SetLoop(true)
	e.SetRate(2)
	e.Seek(e.Duration() - 100*time.Millisecond)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() > 4*time.Second })
	e.Play()
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() < time.Second })
	if state, err := e.State(); state == Ended || err != nil {
		t.Fatalf("loop stopped: %v %v", state, err)
	}
	_ = e.Close()
	bad := filepath.Join(t.TempDir(), "broken.mp4")
	if err := os.WriteFile(bad, []byte("not a movie"), 0600); err != nil {
		t.Fatal(err)
	}
	broken, err := Open(Source{Path: bad})
	if err == nil {
		defer broken.Close()
		wake := make(chan struct{}, 1)
		broken.SetWake(func() {
			select {
			case wake <- struct{}{}:
			default:
			}
		})
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		for {
			state, failure := broken.State()
			if state == Failed {
				if failure == nil {
					t.Fatal("failed without an error")
				}
				break
			}
			select {
			case <-wake:
			case <-deadline.C:
				t.Fatal("broken source did not report failure")
			}
		}
	}
}
