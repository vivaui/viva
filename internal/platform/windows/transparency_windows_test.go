package windows

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestDynamicWindowTransparencyNeedsComposition(t *testing.T) {
	config := platform.Config{
		WindowMode: platform.WindowCustomTitlebar,
		ClearColor: platform.Color{Red: 0.1, Green: 0.2, Blue: 0.3, Alpha: 1},
		WindowTransparency: func() bool {
			return false
		},
	}
	state := &windowState{window: 1, config: config}
	state.transparency = config.DynamicTransparency()
	if !state.transparency.Enabled() {
		t.Fatal("a dynamic transparency window did not enable dynamic transparency")
	}
	if style := state.backdropWindowStyle(); style&wsExNoRedirectionBitmap != 0 {
		t.Fatalf("a dynamic transparency window dropped its redirection surface: style %#x", style)
	}
	state.configureBackdropRenderer()
	if !state.renderer.usesComposition() {
		t.Fatal("a dynamic transparency window did not select the composition renderer")
	}
	config.WindowMode = platform.WindowPanel
	if (&windowState{window: 1, config: config}).backdropWindowStyle() != 0 {
		t.Fatal("a panel accepted dynamic transparency")
	}
}

// OBS captures windows outside its WGC list with BitBlt, which reads only the
// DWM redirection surface: a material window that also shows the desktop
// through must keep that surface while staying composed.
func TestDynamicTransparencyWithMaterialKeepsRedirectionSurface(t *testing.T) {
	config := platform.Config{
		WindowMode: platform.WindowCustomTitlebar,
		WindowMaterials: platform.WindowMaterials{
			WindowBackdrop: func() platform.BackdropStyle {
				return platform.BackdropStyle{Kind: platform.BackdropMica}
			},
		},
		WindowTransparency: func() bool { return false },
	}
	state := &windowState{window: 1, config: config}
	state.transparency = config.DynamicTransparency()
	if !state.transparency.Enabled() {
		t.Fatal("dynamic transparency was not enabled")
	}
	if style := state.backdropWindowStyle(); style&wsExNoRedirectionBitmap != 0 {
		t.Fatalf("a material with dynamic transparency dropped its redirection surface: style %#x", style)
	}
	state.configureBackdropRenderer()
	if !state.renderer.usesComposition() {
		t.Fatal("a material with dynamic transparency did not select the composition renderer")
	}
}

func TestDynamicWindowTransparencySwitchesClearAndTextCoverage(t *testing.T) {
	active := false
	var notifications []bool
	config := platform.Config{
		WindowMode:          platform.WindowCustomTitlebar,
		ClearColor:          platform.Color{Red: 0.05, Green: 0.1, Blue: 0.15, Alpha: 1},
		WindowTransparency:  func() bool { return active },
		OnTransparentChange: func(on bool) { notifications = append(notifications, on) },
	}
	state := &windowState{window: 1, config: config}
	state.transparency = config.DynamicTransparency()
	state.transparencyChanged = config.OnTransparentChange
	state.renderer.composition = true
	state.renderer.color = state.transparency.Clear()
	state.config.ClearColor = state.renderer.color
	state.renderer.labels = []labelTexture{
		{label: platform.TextLabel{Value: "plain"}, scale: 1},
		{label: platform.TextLabel{Value: "image", Bitmap: []byte{1}}, scale: 1},
	}
	if !state.renderer.allowClearType() {
		t.Fatal("an opaque composed window did not allow ClearType")
	}

	active = true
	if !state.applyTransparency() {
		t.Fatal("enabling transparency did not report a change")
	}
	if state.renderer.color != (platform.Color{}) || state.config.ClearColor != (platform.Color{}) {
		t.Fatalf("transparent composition kept clear %+v", state.renderer.color)
	}
	if state.renderer.allowClearType() {
		t.Fatal("a transparent target allowed ClearType")
	}
	if state.renderer.labels[0].scale != 0 || state.renderer.labels[1].scale != 1 {
		t.Fatal("switching transparency did not rasterize text again")
	}
	if state.applyTransparency() {
		t.Fatal("an unchanged request reported a change")
	}

	active = false
	if !state.applyTransparency() {
		t.Fatal("disabling transparency did not report a change")
	}
	if state.renderer.color != config.ClearColor || state.config.ClearColor != config.ClearColor {
		t.Fatalf("opaque composition clear = %+v, want %+v", state.renderer.color, config.ClearColor)
	}
	if !state.renderer.allowClearType() {
		t.Fatal("opaque composition did not restore ClearType")
	}
	if want := []bool{true, false}; len(notifications) != len(want) || notifications[0] != want[0] || notifications[1] != want[1] {
		t.Fatalf("composition notifications = %v, want %v", notifications, want)
	}

	// Without composition the desktop cannot show through: the window stays opaque.
	state.renderer.composition = false
	active = true
	if !state.applyTransparency() {
		t.Fatal("a transparency change without composition did not report a change")
	}
	if state.renderer.color != config.ClearColor || !state.renderer.allowClearType() {
		t.Fatal("a window without composition became transparent")
	}
	if got := notifications[len(notifications)-1]; got {
		t.Fatal("composition was reported without a compositor")
	}
}

func TestMaterialKeepsClearTransparentDuringDynamicTransparency(t *testing.T) {
	active := false
	config := platform.Config{
		WindowMode:         platform.WindowCustomTitlebar,
		ClearColor:         platform.Color{Red: 0.05, Green: 0.1, Blue: 0.15, Alpha: 1},
		WindowTransparency: func() bool { return active },
	}
	state := &windowState{window: 1, config: config}
	state.transparency = config.DynamicTransparency()
	state.renderer.composition = true
	state.backdropActive = true
	state.renderer.labels = []labelTexture{{label: platform.TextLabel{Value: "text"}, scale: 1}}
	state.applyTransparency()
	if state.renderer.color != (platform.Color{}) {
		t.Fatal("an active material lost its transparent clear")
	}
	active = true
	if !state.applyTransparency() {
		t.Fatal("enabling transparency under a material did not report a change")
	}
	if state.renderer.color != (platform.Color{}) {
		t.Fatal("enabling transparency under a material dropped its transparent clear")
	}
	if state.renderer.allowClearType() {
		t.Fatal("text over an active material allowed ClearType")
	}
	if state.renderer.labels[0].scale != 0 {
		t.Fatal("switching transparency under a material did not rasterize text again")
	}
}

func TestAllowClearTypeByTarget(t *testing.T) {
	ordinary := &renderer{window: 1, color: platform.Color{}}
	if !ordinary.allowClearType() {
		t.Fatal("an ordinary window did not allow ClearType")
	}
	composed := &renderer{window: 1}
	composed.composition = true
	composed.color = platform.Color{Alpha: 1}
	if !composed.allowClearType() {
		t.Fatal("an opaque composed window did not allow ClearType")
	}
	composed.color = platform.Color{}
	if composed.allowClearType() {
		t.Fatal("a transparent composed window allowed ClearType")
	}
	offscreen := &renderer{color: platform.Color{Alpha: 1}}
	if !offscreen.allowClearType() {
		t.Fatal("an opaque offscreen target did not allow ClearType")
	}
}

// Windows can preserve the old client rectangle at a different position when
// maximizing. A dynamic window must have a clean bitmap even before its first
// transparent frame, and erasure must respect the update region.
func TestEraseRedirectedBackground(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	bitmap, err := newTextBitmap(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer bitmap.close()
	if region, _, _ := graphics.NewProc("IntersectClipRect").Call(bitmap.dc, 1, 0, 2, 1); region < 2 {
		t.Fatal("could not clip the erase DC")
	}
	for _, test := range []struct {
		name     string
		config   platform.Config
		fallback bool
		erase    bool
	}{
		{"static", platform.Config{Transparent: true}, false, true},
		{"dynamic opaque", platform.Config{WindowTransparency: func() bool { return false }}, false, true},
		{"ordinary", platform.Config{}, false, false},
		{"preview", platform.Config{WindowMode: platform.WindowPreview, Transparent: true}, false, false},
		{"fallback", platform.Config{Transparent: true}, true, false},
	} {
		state := windowState{config: test.config, transparency: test.config.DynamicTransparency()}
		state.configureBackdropRenderer()
		if test.fallback {
			state.renderer.composition = false
		}
		for i := range bitmap.Pixels {
			bitmap.Pixels[i] = 255
		}
		if state.eraseBackground(bitmap.dc) == 0 {
			t.Fatalf("%s: erase failed", test.name)
		}
		gdiFlush.Call()
		for i, got := range bitmap.Pixels {
			want := byte(255)
			if test.erase && i/4 == 1 {
				want = 0
			}
			if got != want {
				t.Fatalf("%s: BGRA byte %d = %d, want %d", test.name, i, got, want)
			}
		}
	}
}

func BenchmarkEraseRedirectedBackground(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	bitmap, err := newTextBitmap(960, 620)
	if err != nil {
		b.Fatal(err)
	}
	defer bitmap.close()
	state := windowState{config: platform.Config{Transparent: true}}
	state.configureBackdropRenderer()
	b.ReportAllocs()
	for b.Loop() {
		state.eraseBackground(bitmap.dc)
		gdiFlush.Call()
	}
}
