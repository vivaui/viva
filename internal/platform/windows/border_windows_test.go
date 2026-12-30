package windows

import (
	"errors"
	"image"
	"runtime"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestColorRefPacksWindowsChannelOrder(t *testing.T) {
	color := platform.Color{Red: 0.1, Green: 0.2, Blue: 0.3, Alpha: 1}
	if got, want := colorRef(color), uint32(0x004D331A); got != want {
		t.Fatalf("colorRef(%v) = %#08x, want %#08x", color, got, want)
	}
	clamped := platform.Color{Red: 2, Green: -1, Blue: 0.5, Alpha: 1}
	if got, want := colorRef(clamped), uint32(0x008000FF); got != want {
		t.Fatalf("colorRef(%v) = %#08x, want %#08x", clamped, got, want)
	}
}

func TestWindowBorderColorFollowsTheWindowEdge(t *testing.T) {
	clear := platform.Color{Red: 0.94, Green: 0.94, Blue: 0.95, Alpha: 1}
	tests := []struct {
		name        string
		config      platform.Config
		custom      bool
		backdrop    bool
		wantColor   uint32
		wantColored bool
	}{
		{
			name:        "custom titlebar uses the clear color",
			config:      platform.Config{ClearColor: clear},
			custom:      true,
			wantColor:   colorRef(clear),
			wantColored: true,
		},
		{
			name: "the application's color wins over the clear color",
			config: platform.Config{
				ClearColor:        clear,
				WindowBorderColor: func() platform.Color { return platform.Color{Red: 1, Green: 0, Blue: 0, Alpha: 1} },
			},
			custom:      true,
			wantColor:   0x000000FF,
			wantColored: true,
		},
		{
			name:      "a material keeps the system border",
			config:    platform.Config{ClearColor: clear},
			custom:    true,
			backdrop:  true,
			wantColor: dwmColorDefault,
		},
		{
			name:      "a transparent window keeps the system border",
			config:    platform.Config{ClearColor: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 0.5}},
			custom:    true,
			wantColor: dwmColorDefault,
		},
		{
			name:      "a system frame keeps its own border",
			config:    platform.Config{ClearColor: clear},
			wantColor: dwmColorDefault,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			color, colored := windowBorderColor(test.config, test.custom, test.backdrop)
			if color != test.wantColor || colored != test.wantColored {
				t.Fatalf("windowBorderColor = %#08x, %v; want %#08x, %v", color, colored, test.wantColor, test.wantColored)
			}
		})
	}
}

func TestNativeWindowDecorationHiddenBorder(t *testing.T) {
	chrome := platform.WindowChrome{HideBorder: true}
	config := platform.Config{WindowChrome: &chrome, ClearColor: platform.Color{Red: 1, Alpha: 1}}
	var renderer renderer
	if !renderer.configureWindowBorder(config.ClearColor, true) {
		t.Fatal("missing initial border repaint")
	}
	if !renderer.configureWindowBorder(windowBorder(config, true, false)) || renderer.border.visible {
		t.Fatal("hiding the inner edge alone must trigger a repaint")
	}
	if renderer.configureWindowBorder(windowBorder(config, true, false)) {
		t.Fatal("unchanged hidden border requested another repaint")
	}
	for _, backdrop := range []bool{false, true} {
		if value, override := windowBorderColor(config, true, backdrop); !override || value != 0xfffffffe {
			t.Fatalf("hidden DWM border = %#x, override=%t", value, override)
		}
	}
	if value, override := windowBorderColor(config, false, false); override || value != dwmColorDefault {
		t.Fatal("changed a system titlebar")
	}
	chrome.HideBorder = false
	if !renderer.configureWindowBorder(windowBorder(config, true, false)) || !renderer.border.visible {
		t.Fatal("failed to restore the renderer's border")
	}
	if value, override := windowBorderColor(config, true, true); override || value != dwmColorDefault {
		t.Fatal("failed to restore the system color")
	}
	if value, override := windowBorderColor(config, true, false); !override || value != colorRef(config.ClearColor) {
		t.Fatal("failed to restore the application color")
	}
}

func TestNativeWindowDecorationBorderRoundTrip(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	var chrome platform.WindowChrome
	state := &windowState{window: staticWindow(t), config: platform.Config{
		WindowMode: platform.WindowCustomTitlebar, WindowChrome: &chrome,
		ClearColor: platform.Color{Blue: 1, Alpha: 1},
	}}
	for _, hidden := range []bool{false, true, false} {
		chrome.HideBorder = hidden
		repaint := state.applyBorderColor()
		if nativeWindowBorderColor() {
			want := colorRef(state.config.ClearColor)
			if hidden {
				want = dwmColorNone
			}
			// The cache only advances when DwmSetWindowAttribute succeeds.
			if !state.borderColored || state.borderColor != want || repaint {
				t.Fatalf("hidden=%t: DWM override=%t color=%#x repaint=%t", hidden, state.borderColored, state.borderColor, repaint)
			}
		} else if !repaint || state.renderer.border.visible == hidden {
			t.Fatalf("hidden=%t: renderer visible=%t repaint=%t", hidden, state.renderer.border.visible, repaint)
		}
	}
}

func TestNativeWindowBorderColorNeedsWindows11(t *testing.T) {
	for _, test := range []struct {
		build uint32
		dwm   bool
		want  bool
	}{
		{19045, true, false},
		{20348, true, false},
		{21999, true, false},
		{22000, true, true},
		{22621, true, true},
		{0, true, false},
		{22000, false, false},
	} {
		if got := windowBorderColorNative(test.build, test.dwm); got != test.want {
			t.Errorf("windowBorderColorNative(build %d, dwm %v) = %v, want %v", test.build, test.dwm, got, test.want)
		}
	}
}

func newBorderScreen(t *testing.T, width, height int, scale float64, clear platform.Color, lowMemory bool) *Offscreen {
	t.Helper()
	screen, err := NewOffscreenWithConfig(platform.Config{Width: width, Height: height, ClearColor: clear, D3D11LowMemoryUploads: lowMemory}, scale)
	if errors.Is(err, platform.ErrNoGraphics) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Close)
	return screen
}

func assertPixelColor(t *testing.T, pixels *image.RGBA, x, y int, want [3]uint8, what string) {
	t.Helper()
	got := pixels.RGBAAt(x, y)
	for channel, value := range [3]uint8{got.R, got.G, got.B} {
		if diff := int(value) - int(want[channel]); diff < -1 || diff > 1 {
			t.Fatalf("%s at (%d,%d) = %v, want rgb%v", what, x, y, got, want)
		}
	}
	if got.A != 255 {
		t.Fatalf("%s at (%d,%d) alpha = %d, want opaque", what, x, y, got.A)
	}
}

func TestOffscreenWindowBorderDrawsOnOuterDevicePixels(t *testing.T) {
	clear := platform.Color{Red: 51.0 / 255, Green: 77.0 / 255, Blue: 102.0 / 255, Alpha: 1}
	clearRGB := [3]uint8{51, 77, 102}
	first := platform.Color{Red: 230.0 / 255, Green: 26.0 / 255, Blue: 51.0 / 255, Alpha: 1}
	firstRGB := [3]uint8{230, 26, 51}
	second := platform.Color{Red: 20.0 / 255, Green: 200.0 / 255, Blue: 90.0 / 255, Alpha: 1}
	secondRGB := [3]uint8{20, 200, 90}
	for _, test := range []struct {
		name      string
		width     int
		height    int
		scale     float64
		lowMemory bool
	}{
		{"at 100%", 53, 31, 1, false},
		{"at 125%", 53, 31, 1.25, false},
		{"at 150%", 53, 31, 1.5, false},
		{"at 200%", 53, 31, 2, false},
		{"through the low-memory upload path", 53, 31, 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			screen := newBorderScreen(t, test.width, test.height, test.scale, clear, test.lowMemory)
			screen.renderer.configureWindowBorder(first, true)
			pixels, err := screen.Image()
			if err != nil {
				t.Fatal(err)
			}
			width, height := pixels.Bounds().Dx(), pixels.Bounds().Dy()
			if width < 4 || height < 4 {
				t.Fatalf("device target = %dx%d, want at least 4x4", width, height)
			}
			for x := 0; x < width; x++ {
				assertPixelColor(t, pixels, x, 0, firstRGB, "top border")
				assertPixelColor(t, pixels, x, height-1, firstRGB, "bottom border")
			}
			for y := 0; y < height; y++ {
				assertPixelColor(t, pixels, 0, y, firstRGB, "left border")
				assertPixelColor(t, pixels, width-1, y, firstRGB, "right border")
			}
			for _, at := range [][2]int{{1, 1}, {width - 2, 1}, {1, height - 2}, {width / 2, height / 2}} {
				assertPixelColor(t, pixels, at[0], at[1], clearRGB, "inside border")
			}

			screen.renderer.configureWindowBorder(second, true)
			if pixels, err = screen.Image(); err != nil {
				t.Fatal(err)
			}
			assertPixelColor(t, pixels, 0, 0, secondRGB, "recolored border")
			assertPixelColor(t, pixels, width-1, height-1, secondRGB, "recolored border")
			assertPixelColor(t, pixels, width/2, height/2, clearRGB, "scene after recolor")

			screen.renderer.configureWindowBorder(platform.Color{}, false)
			if pixels, err = screen.Image(); err != nil {
				t.Fatal(err)
			}
			for _, at := range [][2]int{{0, 0}, {width - 1, 0}, {0, height - 1}, {width - 1, height - 1}, {width / 2, 0}} {
				assertPixelColor(t, pixels, at[0], at[1], clearRGB, "hidden border")
			}
		})
	}
}
