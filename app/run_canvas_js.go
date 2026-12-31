//go:build js && wasm

package app

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform/web"
)

// RunCanvas mounts the application into the browser page and blocks until the
// page unloads, so a program that runs natively can also be deployed for
// GOOS=js GOARCH=wasm. The Canvas2D backend is a release target with the same
// component, input, focus, text and accessibility semantics as the native
// renderers, not a visual preview.
//
// The page is the window: WindowMode, MinWidth, MinHeight, Origin, Icon,
// TitlebarHeight, WindowControls and the other native window options are
// ignored. OnResize reports viewport changes; OnMinimize reports the page
// becoming hidden or visible; OnFullscreen reports the browser's fullscreen
// mode, which RequestFullscreen asks for; OnCloseRequest gates unloading, but
// allow must be called synchronously;
// OnClosed runs on pagehide. OnFileDrop reports drops from the page's outside,
// with FileRef values instead of paths; OnFrameChange, OnMaximize and the
// native frame hooks have no browser counterpart and are ignored. Text input
// works through Config.TextInput.
func RunCanvas(config Config, canvas *gfx.Canvas) error {
	normalized, err := config.normalize()
	if err != nil {
		return err
	}
	normalized.attachDelivery()
	defer normalized.closeDelivery()
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	if normalized.Tree != nil {
		canvas.SetTree(normalized.Tree)
	}
	// The wake function is built once: it is what drains the Delivery and
	// runs OnWake, and the page calls it on every wake.
	var onWake func()
	if wake := normalized.wakeFunc(); wake != nil {
		onWake = func() { wake() }
	}
	page := web.Config{
		Title: normalized.Title, Width: normalized.Width, Height: normalized.Height,
		ClearColor: gfx.Color{
			Red: float32(normalized.ClearColor.Red), Green: float32(normalized.ClearColor.Green),
			Blue: float32(normalized.ClearColor.Blue), Alpha: float32(normalized.ClearColor.Alpha),
		},
		Paint: normalized.Paint, OnPointer: normalized.OnPointer, OnKey: normalized.OnKey,
		OnShortcut: normalized.OnShortcut, OnScroll: normalized.OnScroll, OnModifierTap: normalized.OnModifierTap, OnModifierRelease: normalized.OnModifierRelease,
		OnFileDrop: normalized.OnFileDrop, ForwardWheel: normalized.ForwardWheel,
		OnResize: normalized.OnResize, OnMinimize: normalized.OnMinimize,
		OnFullscreen: normalized.OnFullscreen, OnCloseRequest: normalized.OnCloseRequest,
		OnClosed: normalized.OnClosed, OnActivate: normalized.OnActivate,
		TextInput: webTextInput(normalized.TextInput),
		Canvas:    canvas,
		OnWake:    onWake,
	}
	if normalized.Invalidator != nil {
		page.Waker = &normalized.Invalidator.waker
	}
	return runWeb(page)
}
