//go:build !viva_host && linux && (amd64 || arm64)

package media

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

func openTestGStreamer(t *testing.T, source Source) Engine {
	t.Helper()
	e, err := Open(source)
	if errors.Is(err, ErrUnsupported) {
		if os.Getenv("VIVA_REQUIRE_GSTREAMER") == "1" {
			t.Fatal(err)
		}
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
				if os.Getenv("VIVA_REQUIRE_GSTREAMER") == "1" {
					t.Fatal(err)
				}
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

func TestGStreamerBufferingRespectsPlaybackIntent(t *testing.T) {
	e := openTestGStreamer(t, Source{Path: "testdata/colors.mp4"}).(*gstEngine)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok })
	e.SetLoop(true) // Buffering must not accidentally rewind a looping source.
	e.Seek(2 * time.Second)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() >= time.Second })
	lib, err := purego.Dlopen("libgstreamer-1.0.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var message func(unsafe.Pointer, int32) unsafe.Pointer
	var post func(unsafe.Pointer, unsafe.Pointer) int32
	var getState func(unsafe.Pointer, *int32, *int32, uint64) int32
	purego.RegisterLibFunc(&message, lib, "gst_message_new_buffering")
	purego.RegisterLibFunc(&post, lib, "gst_element_post_message")
	purego.RegisterLibFunc(&getState, lib, "gst_element_get_state")
	waitState := func(want int32) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			var state, pending int32
			getState(e.pipeline, &state, &pending, 0)
			if state == want && pending == 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("native state=%d pending=%d; want %d", state, pending, want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	e.Play()
	waitState(gstPlaying)
	post(e.pipeline, message(e.pipeline, 10))
	waitState(gstPaused)
	if state, _ := e.State(); state != Buffering {
		t.Fatalf("buffering state=%d", state)
	}
	e.Pause()
	post(e.pipeline, message(e.pipeline, 100))
	// Let the asynchronous completion execute before checking that the user's
	// Pause won over the older buffer-resume request.
	time.Sleep(100 * time.Millisecond)
	waitState(gstPaused)
	if e.Playing() || e.Position() < time.Second {
		t.Fatal("buffer completion resumed or rewound a paused source")
	}
	e.Play()
	waitState(gstPlaying)
	post(e.pipeline, message(e.pipeline, 10))
	waitState(gstPaused)
	post(e.pipeline, message(e.pipeline, 100))
	waitState(gstPlaying)
	// A queued buffer callback must also be harmless when Close wins.
	post(e.pipeline, message(e.pipeline, 10))
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestGStreamerImmediateErrorPreservesCause(t *testing.T) {
	if err := loadGStreamer(); err != nil {
		if os.Getenv("VIVA_REQUIRE_GSTREAMER") == "1" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	e, err := Open(Source{Path: filepath.Join(t.TempDir(), "missing.mp4")})
	if err == nil {
		defer e.Close()
		awaitGStreamer(t, e, func() bool { state, _ := e.State(); return state == Failed })
		_, err = e.State()
	}
	if err == nil || strings.Contains(err.Error(), "GStreamer could not load the source") {
		t.Fatalf("lost the native failure: %v", err)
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
	e.SetRate(1.5)
	clear(data)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() >= time.Second })
	path := e.(*gstEngine).temp
	position := e.Position()
	e.SetLoop(true)
	e.Play()
	awaitGStreamer(t, e, func() bool { return e.Playing() && e.Position() > position+100*time.Millisecond })
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary source not removed: %v", err)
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

func TestGStreamerWakeSetAfterAsyncFailure(t *testing.T) {
	requested := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case requested <- struct{}{}:
		default:
		}
		<-release
		_, _ = w.Write([]byte("not a movie"))
	}))
	defer server.Close()
	e := openTestGStreamer(t, Source{URL: server.URL + "/broken.mp4"})
	select {
	case <-requested:
	case <-time.After(5 * time.Second):
		t.Fatal("GStreamer did not request the source")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if state, _ := e.State(); state == Failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("broken source did not fail before wake was bound")
		}
		time.Sleep(time.Millisecond)
	}
	wake := make(chan struct{}, 1)
	e.SetWake(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("binding a wake after failure did not notify the view")
	}
}

func TestGStreamerPendingSeekSurvivesRateChange(t *testing.T) {
	data, err := os.ReadFile("testdata/colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	requested := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requested <- struct{}{}:
		default:
		}
		<-release
		http.ServeContent(w, r, "colors.mp4", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	e := openTestGStreamer(t, Source{URL: server.URL + "/colors.mp4"}).(*gstEngine)
	select {
	case <-requested:
	case <-time.After(5 * time.Second):
		t.Fatal("GStreamer did not request the source")
	}
	e.mu.Lock()
	sequence := e.sequence
	e.mu.Unlock()
	if sequence != 0 {
		t.Fatal("delayed source produced a frame before it was released")
	}
	e.Seek(2 * time.Second)
	e.SetRate(1.5)
	close(release)
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok && e.Position() >= 1500*time.Millisecond })
}

func TestGStreamerControlsCloseConcurrently(t *testing.T) {
	e := openTestGStreamer(t, Source{Path: "testdata/colors.mp4"})
	awaitGStreamer(t, e, func() bool { _, _, ok := e.Frame(); return ok })
	e.Play()
	start := make(chan struct{})
	started := make(chan struct{}, 4)
	run := make(chan struct{})
	var workers sync.WaitGroup
	for i := 0; i < cap(started); i++ {
		workers.Add(1)
		go func(worker int) {
			defer workers.Done()
			<-start
			started <- struct{}{}
			<-run
			for j := 0; j < 200; j++ {
				switch (worker + j) % 7 {
				case 0:
					e.Duration()
				case 1:
					e.Position()
				case 2:
					e.SetVolume(.5)
				case 3:
					e.SetMuted(j%2 == 0)
				case 4:
					e.SetRate(1 + float64(j%2)/2)
				case 5:
					e.Seek(time.Duration(j) * time.Millisecond)
				case 6:
					e.Pause()
					e.Play()
				}
			}
		}(i)
	}
	close(start)
	for i := 0; i < cap(started); i++ {
		<-started
	}
	close(run)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	workers.Wait()
}

func TestGStreamerOpaqueBGRXCopy(t *testing.T) {
	src := []byte{
		1, 2, 3, 0, 4, 5, 6, 0, 90, 91, 92, 93,
		7, 8, 9, 0, 10, 11, 12, 0,
	}
	dst := make([]byte, 16)
	copyOpaqueBGRX(dst, src, 2, 2, 12)
	want := []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255, 10, 11, 12, 255}
	if !bytes.Equal(dst, want) {
		t.Fatalf("opaque frame = %v, want %v", dst, want)
	}
}

func BenchmarkGStreamerOpaqueFrameCopy(b *testing.B) {
	for _, size := range []struct {
		name          string
		width, height int
	}{
		{name: "1080p", width: 1920, height: 1080},
		{name: "4K", width: 3840, height: 2160},
	} {
		b.Run(size.name, func(b *testing.B) {
			rowBytes := size.width * 4
			src := make([]byte, rowBytes*size.height)
			dst := make([]byte, len(src))
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copyOpaqueBGRX(dst, src, size.width, size.height, rowBytes)
			}
		})
	}
}
