package media_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/host"
	hostmedia "github.com/vivaui/viva/host/media"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/video"
)

type stubEngine struct {
	source  hostmedia.Source
	picture hostmedia.Picture
	changed bool
	hasPic  bool
	state   hostmedia.State
	err     error
	playing bool
	loop    bool
	muted   bool
	volume  float64
	rate    float64
	pos     time.Duration
	dur     time.Duration
	wake    func()
	closed  bool
}

func (e *stubEngine) SetWake(wake func()) { e.wake = wake }
func (e *stubEngine) Frame() (hostmedia.Picture, bool, bool) {
	ch := e.changed
	e.changed = false
	return e.picture, ch, e.hasPic
}
func (e *stubEngine) Interval() time.Duration         { return time.Second / 60 }
func (e *stubEngine) State() (hostmedia.State, error) { return e.state, e.err }
func (e *stubEngine) Size() (int, int)                { return e.picture.W, e.picture.H }
func (e *stubEngine) Duration() time.Duration         { return e.dur }
func (e *stubEngine) Position() time.Duration         { return e.pos }
func (e *stubEngine) Playing() bool                   { return e.playing }
func (e *stubEngine) Play()                           { e.playing = true }
func (e *stubEngine) Pause()                          { e.playing = false }
func (e *stubEngine) Seek(d time.Duration)            { e.pos = d }
func (e *stubEngine) SetLoop(loop bool)               { e.loop = loop }
func (e *stubEngine) SetRate(rate float64)            { e.rate = rate }
func (e *stubEngine) SetVolume(volume float64)        { e.volume = volume }
func (e *stubEngine) SetMuted(muted bool)             { e.muted = muted }
func (e *stubEngine) Close() error {
	e.closed = true
	return nil
}

type textureCaptureBackend struct {
	run func(host.Config) error
}

func (b *textureCaptureBackend) Run(c host.Config) error                  { return b.run(c) }
func (*textureCaptureBackend) RunApplication(host.ApplicationStart) error { return app.ErrUnsupported }
func (*textureCaptureBackend) TextEngine() gfx.TextEngine                 { return gfx.ReferenceTextEngine() }
func (*textureCaptureBackend) Services() host.Services                    { return host.Services{} }

func TestUseFactoryDrivesVideoPlayerAndNativeTextures(t *testing.T) {
	var opened []*stubEngine
	release := hostmedia.UseFactory(func(source hostmedia.Source) (hostmedia.Engine, error) {
		eng := &stubEngine{
			source: source,
			picture: hostmedia.Picture{
				Handle: uintptr(0x1234),
				ID:     77,
				W:      640,
				H:      360,
			},
			changed: true,
			hasPic:  true,
			state:   hostmedia.Ready,
			dur:     5 * time.Second,
			volume:  1,
			rate:    1,
		}
		opened = append(opened, eng)
		return eng, nil
	})
	t.Cleanup(release)

	pURL, err := video.OpenURL("https://example.com/demo.mp4")
	if err != nil {
		t.Fatalf("OpenURL: %v", err)
	}
	if len(opened) != 1 || opened[0].source.URL != "https://example.com/demo.mp4" {
		t.Fatalf("opened URL source = %+v", opened)
	}
	pURL.Play()
	pURL.Seek(2 * time.Second)
	pURL.SetLoop(true)
	pURL.SetMuted(true)
	pURL.SetVolume(0.5)
	pURL.SetRate(1.5)
	if !pURL.Playing() || pURL.Position() != 2*time.Second || pURL.Duration() != 5*time.Second || pURL.State() != video.Ready {
		t.Fatalf("unexpected player state: playing=%v pos=%v dur=%v state=%v", pURL.Playing(), pURL.Position(), pURL.Duration(), pURL.State())
	}

	raw := []byte("fake-mp4-bytes")
	pData, err := video.OpenData(raw)
	if err != nil {
		t.Fatalf("OpenData: %v", err)
	}
	if len(opened) != 2 || !bytes.Equal(opened[1].source.Data, raw) {
		t.Fatalf("opened data source mismatch")
	}

	// Verify framebuild emits the shared native texture label into host.Config
	// even on platforms (or -tags viva_host) where platform.NativeTextures is false.
	var sawTexture bool
	if err := host.Use(&textureCaptureBackend{run: func(c host.Config) error {
		for _, label := range c.TextLabels {
			if label.TextureID == 77 && label.TextureHandle == uintptr(0x1234) {
				sawTexture = true
			}
		}
		c.OnClosed()
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })

	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{
		Theme: &theme,
		View: func(c ui.C) {
			video.View(c, "Demo", pURL).Size(320, 180)
		},
	})
	if err := app.RunCanvas(app.Config{
		Width:  320,
		Height: 240,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			page.Paint(canvas, size)
		},
	}, nil); err != nil {
		t.Fatalf("RunCanvas: %v", err)
	}
	if !sawTexture {
		t.Fatal("host frame did not include shared native texture from external media engine")
	}

	if err := pURL.Close(); err != nil || !opened[0].closed {
		t.Fatalf("Close URL player: err=%v closed=%v", err, opened[0].closed)
	}
	if err := pData.Close(); err != nil || !opened[1].closed {
		t.Fatalf("Close data player: err=%v closed=%v", err, opened[1].closed)
	}

	// Older release must not clear a newer registration.
	boom := errors.New("codec unavailable")
	release2 := hostmedia.UseFactory(func(hostmedia.Source) (hostmedia.Engine, error) {
		return nil, boom
	})
	t.Cleanup(release2)
	release()
	release()
	if _, err := video.OpenURL("https://example.com/2.mp4"); !errors.Is(err, boom) {
		t.Fatalf("OpenURL with newer factory = %v, want %v", err, boom)
	}

	// Nil engine without error becomes ErrUnsupported.
	release3 := hostmedia.UseFactory(func(hostmedia.Source) (hostmedia.Engine, error) {
		return nil, nil
	})
	t.Cleanup(release3)
	if _, err := video.OpenURL("https://example.com/3.mp4"); !errors.Is(err, video.ErrUnsupported) {
		t.Fatalf("OpenURL returning (nil, nil) = %v, want ErrUnsupported", err)
	}

	// After releasing the active factory on builds without built-in native textures
	// (such as -tags viva_host), framebuild stops emitting native textures.
	release3()
	if !host.NativeTextures {
		sawTexture = false
		if err := app.RunCanvas(app.Config{
			Width:  320,
			Height: 240,
			Paint: func(canvas *gfx.Canvas, size gfx.Size) {
				canvas.DrawTexture(&gfx.NativeTexture{ID: 77, Handle: uintptr(0x1234), Width: 64, Height: 64, Version: 1}, gfx.Rect{Width: 64, Height: 64}, 1)
			},
		}, nil); err != nil {
			t.Fatalf("RunCanvas after release: %v", err)
		}
		if sawTexture {
			t.Fatal("native texture was still emitted after releasing media factory")
		}
	}
}
