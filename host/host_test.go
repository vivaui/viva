//go:build darwin || windows || linux || viva_host

package host_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/host"
)

type externalBackend struct {
	services         host.Services
	run              func(host.Config) error
	externallyDriven bool
}

func (b *externalBackend) Run(c host.Config) error { return b.run(c) }
func (*externalBackend) RunApplication(start host.ApplicationStart) error {
	return app.ErrUnsupported
}
func (*externalBackend) TextEngine() gfx.TextEngine { return gfx.ReferenceTextEngine() }
func (b *externalBackend) Services() host.Services  { return b.services }
func (b *externalBackend) ExternallyDriven() bool   { return b.externallyDriven }

type nilEngineBackend struct{ externalBackend }

func (*nilEngineBackend) TextEngine() gfx.TextEngine { return nil }

func TestUseRejectsNilTextEngine(t *testing.T) {
	if err := host.Use(&nilEngineBackend{}); err == nil {
		t.Fatal("host.Use accepted backend with nil TextEngine")
	}
}

func TestExternalBackendReceivesProductionFrames(t *testing.T) {
	frames := 0
	b := &externalBackend{run: func(c host.Config) error {
		if c.Width != 320 || len(c.Rectangles) == 0 || len(c.TextLabels) == 0 {
			t.Fatalf("incomplete initial frame: %+v", c)
		}
		if c.OnResize == nil || c.OnRedraw == nil {
			t.Fatal("missing retained painter callbacks")
		}
		f, err := c.OnResize(host.Size{Width: 640, Height: 360, Scale: 2})
		if err != nil || len(f.Rectangles) == 0 || f.Update.Empty() {
			t.Fatalf("resize frame: %+v, %v", f, err)
		}
		frames++
		c.OnClosed()
		return nil
	}}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })
	err := app.RunCanvas(app.Config{Width: 320, Height: 240, Paint: func(c *gfx.Canvas, s gfx.Size) {
		c.Fill(gfx.Rect{Width: s.Width, Height: s.Height}, gfx.RGB(20, 30, 40))
		c.Label("host backend", gfx.Rect{Width: 200, Height: 30}, gfx.TextStyle{Size: 16, Color: gfx.RGB(255, 255, 255)})
	}}, nil)
	if err != nil || frames != 1 {
		t.Fatalf("host RunCanvas: frames=%d err=%v", frames, err)
	}
}

func TestHostedBackendExternallyDrivenDefersCleanupUntilOnClosed(t *testing.T) {
	var onClosed func()
	closed := false
	b := &externalBackend{
		externallyDriven: true,
		run: func(c host.Config) error {
			onClosed = c.OnClosed
			return nil
		},
	}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })
	err := app.RunCanvas(app.Config{
		Width:  200,
		Height: 100,
		OnClosed: func() {
			closed = true
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if closed {
		t.Fatal("OnClosed ran before the externally-driven host ended the window")
	}
	if onClosed == nil {
		t.Fatal("missing OnClosed callback")
	}
	onClosed()
	if !closed {
		t.Fatal("OnClosed did not run when host signaled close")
	}
}

func TestSelectedBackendOwnsServices(t *testing.T) {
	clipboard := "external"
	var gotMulti []bool
	b := &externalBackend{services: host.Services{
		ClipboardText:      func() (string, error) { return clipboard, nil },
		SetClipboardText:   func(s string) error { clipboard = s; return nil },
		PreferredLanguages: func() []string { return []string{"zh-CN", "en"} },
		OpenDirectories: func(options app.OpenDirectoryOptions, multiple bool) ([]string, error) {
			gotMulti = append(gotMulti, multiple)
			if multiple {
				return []string{"/a", "/b"}, nil
			}
			return []string{"/a"}, nil
		},
	}}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })
	if err := app.SetClipboardText("custom"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.ClipboardText(); got != "custom" || err != nil {
		t.Fatal(got, err)
	}
	if languages := app.PreferredLanguages(); len(languages) != 2 || languages[0] != "zh-CN" {
		t.Fatal(languages)
	}
	if dir, err := app.OpenDirectory(app.OpenDirectoryOptions{}); err != nil || dir != "/a" {
		t.Fatalf("OpenDirectory = %q, %v", dir, err)
	}
	if dirs, err := app.OpenDirectories(app.OpenDirectoryOptions{}); err != nil || len(dirs) != 2 {
		t.Fatalf("OpenDirectories = %v, %v", dirs, err)
	}
	if !reflect.DeepEqual(gotMulti, []bool{false, true}) {
		t.Fatalf("OpenDirectories multiple flags = %v", gotMulti)
	}
	if err := app.OpenURL("https://example.com"); !errors.Is(err, app.ErrUnsupported) {
		t.Fatalf("missing external service fell through to the built-in platform: %v", err)
	}
	if _, err := app.PreventSleep("test"); !errors.Is(err, app.ErrSleepPreventionUnavailable) {
		t.Fatalf("missing PreventSleep fell through: %v", err)
	}
	if _, err := app.SetSensitiveClipboardText("secret"); !errors.Is(err, app.ErrUnsupported) {
		t.Fatalf("missing SetSensitiveClipboardText fell through: %v", err)
	}
	if err := app.StartElevated("--check"); !errors.Is(err, app.ErrUnsupported) {
		t.Fatalf("missing StartElevated fell through: %v", err)
	}
}

func TestBackendAutostartServices(t *testing.T) {
	entry := app.Autostart{ID: "dev.viva.backend-test", Name: "Backend test", Args: []string{"--hidden", "two words"}}
	on, sets, queries := false, 0, 0
	var serviceErr error
	b := &externalBackend{services: host.Services{
		SetAutostart: func(got app.Autostart, enabled bool) error {
			sets++
			if !reflect.DeepEqual(got, entry) {
				t.Fatalf("SetAutostart entry = %+v, want %+v", got, entry)
			}
			on = enabled
			return serviceErr
		},
		AutostartEnabled: func(id string) (bool, error) {
			queries++
			if id != entry.ID {
				t.Fatalf("AutostartEnabled id = %q", id)
			}
			return on, serviceErr
		},
	}}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })
	for _, enabled := range []bool{true, false} {
		if err := app.SetAutostart(entry, enabled); err != nil {
			t.Fatal(err)
		}
		if got, err := app.AutostartEnabled(entry.ID); got != enabled || err != nil {
			t.Fatalf("AutostartEnabled = %v, %v; want %v, nil", got, err, enabled)
		}
	}
	for _, id := range []string{"", "bad/id", "bad\x00id", "bad id"} {
		if err := app.SetAutostart(app.Autostart{ID: id}, true); err == nil {
			t.Errorf("accepted autostart id %q", id)
		}
		if _, err := app.AutostartEnabled(id); err == nil {
			t.Errorf("queried autostart id %q", id)
		}
	}
	if err := app.SetAutostart(app.Autostart{ID: entry.ID, Args: []string{"bad\narg"}}, true); err == nil {
		t.Error("accepted invalid autostart argument")
	}
	if sets != 2 || queries != 2 {
		t.Fatalf("invalid requests reached backend: sets=%d queries=%d", sets, queries)
	}
	serviceErr = errors.New("backend autostart error")
	if err := app.SetAutostart(entry, true); !errors.Is(err, serviceErr) {
		t.Errorf("SetAutostart error = %v", err)
	}
	if _, err := app.AutostartEnabled(entry.ID); !errors.Is(err, serviceErr) {
		t.Errorf("AutostartEnabled error = %v", err)
	}
	b.services = host.Services{}
	if err := app.SetAutostart(entry, true); !errors.Is(err, app.ErrUnsupported) {
		t.Errorf("missing SetAutostart service = %v", err)
	}
	if enabled, err := app.AutostartEnabled(entry.ID); enabled || !errors.Is(err, app.ErrUnsupported) {
		t.Errorf("missing AutostartEnabled service = %v, %v", enabled, err)
	}
}

func TestBackendWindowControlsAndTitlebarInsets(t *testing.T) {
	b := &externalBackend{}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })
	for _, test := range []struct {
		name     string
		services host.Services
		buttons  bool
		leading  float32
		trailing float32
	}{
		{name: "missing"},
		{name: "host controls", services: host.Services{
			DrawsWindowControls: func() bool { return false },
			TitlebarInsets:      func() (float32, float32) { return 42, 7 },
		}, leading: 42, trailing: 7},
		{name: "Viva controls", services: host.Services{
			DrawsWindowControls: func() bool { return true },
			TitlebarInsets:      func() (float32, float32) { return 0, 3 * app.WindowControlWidth },
		}, buttons: true, trailing: 3 * app.WindowControlWidth},
	} {
		t.Run(test.name, func(t *testing.T) {
			b.services = test.services
			if leading, trailing := app.TitlebarInsets(); leading != test.leading || trailing != test.trailing {
				t.Errorf("TitlebarInsets = %g, %g; want %g, %g", leading, trailing, test.leading, test.trailing)
			}
			for _, mode := range []app.WindowMode{app.WindowCustomTitlebar, app.WindowTitled} {
				driver, err := app.NewDriver(app.Config{
					Title: "controls", Width: 300, Height: 200, WindowMode: mode,
					Paint: func(*gfx.Canvas, gfx.Size) {},
				}, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, hit := driver.HitTest(280, 16)
				driver.Close()
				if want := test.buttons && mode == app.WindowCustomTitlebar; hit != want {
					t.Errorf("mode %v: window control hit = %v, want %v", mode, hit, want)
				}
			}
		})
	}
}

func TestExternalBackendLockKeysUserDataAndShowHiddenFiles(t *testing.T) {
	var sawFileHidden, sawDirHidden bool
	b := &externalBackend{
		services: host.Services{
			LockKeys: func() gfx.LockKeys {
				return gfx.LockKeys{CapsLock: true, NumLock: true}
			},
			ProtectUserData: func(data []byte) ([]byte, error) {
				out := make([]byte, len(data)+4)
				copy(out, "seal")
				copy(out[4:], data)
				return out, nil
			},
			UnprotectUserData: func(sealed []byte) ([]byte, error) {
				return append([]byte(nil), sealed[4:]...), nil
			},
			OpenFiles: func(o app.OpenFileOptions) ([]string, error) {
				sawFileHidden = o.ShowHiddenFiles
				return []string{"/tmp/a"}, nil
			},
			OpenDirectories: func(o app.OpenDirectoryOptions, multiple bool) ([]string, error) {
				sawDirHidden = o.ShowHiddenFiles
				return []string{"/tmp"}, nil
			},
		},
	}
	if err := host.Use(b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Use(nil) })

	if got := app.LockKeys(); !got.CapsLock || !got.NumLock || got.ScrollLock {
		t.Fatalf("LockKeys = %+v, want CapsLock+NumLock", got)
	}
	sealed, err := app.ProtectUserData([]byte("secret"))
	if err != nil {
		t.Fatalf("ProtectUserData: %v", err)
	}
	plain, err := app.UnprotectUserData(sealed)
	if err != nil || !bytes.Equal(plain, []byte("secret")) {
		t.Fatalf("UnprotectUserData = (%q, %v), want secret", plain, err)
	}
	if _, err := app.OpenFiles(app.OpenFileOptions{ShowHiddenFiles: true}); err != nil {
		t.Fatalf("OpenFiles: %v", err)
	}
	if _, err := app.OpenDirectories(app.OpenDirectoryOptions{ShowHiddenFiles: true}); err != nil {
		t.Fatalf("OpenDirectories: %v", err)
	}
	if !sawFileHidden || !sawDirHidden {
		t.Fatalf("ShowHiddenFiles forwarding = (files:%v, dirs:%v), want both true", sawFileHidden, sawDirHidden)
	}
}
