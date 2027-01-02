//go:build darwin || windows || linux

package app

import (
	"runtime"

	"github.com/vivaui/viva/internal/platform"
)

// Run starts the native application loop and blocks until the final window
// closes. It must be called from the program's main goroutine.
// On macOS, call runtime.LockOSThread in an init function in package main to
// keep that goroutine on the process main thread for AppKit.
func Run(config Config) error {
	attendFaults()
	normalized, err := config.normalize()
	if err != nil {
		return err
	}

	if normalized.Watermark.Text != "" && !Supports(CapabilityWindowWatermark) {
		reportUnsupportedWatermark()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Run has no painter, so the opening frame is the only snapshot.
	var chrome *WindowChrome
	if normalized.WindowMode == WindowCustomTitlebar && normalized.WindowChrome != nil {
		initial := normalized.WindowChrome()
		chrome = &initial
	}
	return runNative(platform.Config{
		Watermark:           normalized.Watermark.platform(),
		Title:               normalized.Title,
		Class:               normalized.Class,
		TaskbarRelaunchName: normalized.TaskbarRelaunchName,
		Icon:                normalized.Icon.platform(),
		Width:               normalized.Width,
		Height:              normalized.Height,
		MinWidth:            normalized.MinWidth,
		MinHeight:           normalized.MinHeight,
		Maximized:           normalized.Maximized,
		WindowMode:          platform.WindowMode(normalized.WindowMode),
		WindowMaterials:     normalized.windowMaterials(),
		Transparent:         normalized.Transparent,
		WindowTransparency:  normalized.WindowTransparency,
		OnTransparentChange: normalized.OnTransparentChange,
		WindowBlur:          blurRadius(normalized.WindowBlur),
		TitlebarHeight:      normalized.TitlebarHeight,
		TrafficLightScale:   normalized.TrafficLightScale,
		ClearColor: platform.Color{
			Red:   normalized.ClearColor.Red,
			Green: normalized.ClearColor.Green,
			Blue:  normalized.ClearColor.Blue,
			Alpha: normalized.ClearColor.Alpha,
		},
		WindowChrome:       chrome,
		WindowBorderColor:  borderColorHandler(normalized.WindowBorderColor),
		Renderer:           platform.Renderer(normalized.Renderer),
		D3D11LegacyUploads: normalized.D3D11LegacyUploads,
	})
}
