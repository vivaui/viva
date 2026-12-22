package windows

import (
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
	if !state.transparency.Enabled() || state.backdropWindowStyle() != wsExNoRedirectionBitmap {
		t.Fatal("a dynamic transparency window did not opt into composition at creation")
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
