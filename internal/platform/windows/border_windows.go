package windows

import (
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

const (
	// dwmBorderColor is DWMWA_BORDER_COLOR, Windows 11 21H2 (build 22000) and
	// later. The system draws a window's border in this color; without one it
	// blends the border with what is behind the window.
	dwmBorderColor = 34
	// dwmColorDefault is DWMWA_COLOR_DEFAULT: the system's own border color.
	dwmColorDefault = 0xFFFFFFFF
	// DWMWA_COLOR_NONE suppresses the system border instead of resetting its color.
	dwmColorNone = 0xFFFFFFFE
	// borderColorBuild is the first Windows build whose DWM colors a window's
	// border with DWMWA_BORDER_COLOR.
	borderColorBuild = 22000
	// windowBorderEdges is the number of strips an inner window border draws.
	windowBorderEdges = 4
)

// colorRef is a color as the COLORREF DwmSetWindowAttribute takes, a
// 0x00BBGGRR word. Components outside 0..1 clamp to the nearest byte.
func colorRef(color platform.Color) uint32 {
	channel := func(value float64) uint32 {
		return uint32(math.Round(min(max(value, 0), 1) * 255))
	}
	return channel(color.Red) | channel(color.Green)<<8 | channel(color.Blue)<<16
}

// nativeWindowBorderColor reports whether the system colors a custom-titlebar
// window's border itself. Windows 11 21H2 and later do; older systems leave a
// window that extends its frame over the client area without an edge, so the
// renderer draws it inside the content edge instead.
var nativeWindowBorderColor = sync.OnceValue(func() bool {
	return windowBorderColorNative(windowsBuild(), dwmSetWindowAttribute.Find() == nil)
})

func windowBorderColorNative(build uint32, dwm bool) bool {
	return build >= borderColorBuild && dwm
}

// applyBorderColor gives a custom-titlebar window an edge in the color of the
// window's own content. Windows 11 and later color the system border with it;
// the system composites that over the desktop, not over the window, so the
// window needs an opaque color there to keep the desktop from showing through.
// Older Windows builds have no system border color, so the renderer draws the
// opaque edge one device pixel inside the content area, as macOS draws its
// one-point edge. Material-backed windows and ones that name no opaque color
// keep the system's border unless explicitly hidden. Only changes to the
// renderer's inner edge require an application repaint.
func (state *windowState) applyBorderColor() bool {
	if state.window == 0 {
		return false
	}
	if !nativeWindowBorderColor() {
		color, colored := windowBorder(state.config, state.customFrame(), state.backdropActive)
		visible := colored && !state.fullscreen.Load() && !state.zoomed()
		return state.renderer.configureWindowBorder(color, visible)
	}
	value, override := windowBorderColor(state.config, state.customFrame(), state.backdropActive)
	if state.borderColored == override && (!override || state.borderColor == value) {
		return false
	}
	status, _, _ := dwmSetWindowAttribute.Call(state.window, dwmBorderColor, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	if status == 0 {
		state.borderColored, state.borderColor = override, value
	}
	return false
}

// windowBorder is the color a window asks for its border to have, and whether
// it asks for one at all: a custom-titlebar window that is not backed by a
// material and whose edge color is opaque.
func windowBorder(config platform.Config, customFrame, backdropActive bool) (platform.Color, bool) {
	if !customFrame || backdropActive || (config.WindowChrome != nil && config.WindowChrome.HideBorder) {
		return platform.Color{}, false
	}
	color := config.ClearColor
	if config.WindowBorderColor != nil {
		color = config.WindowBorderColor()
	}
	if color.Alpha < 1 {
		return platform.Color{}, false
	}
	return color, true
}

// windowBorderColor returns the DWM value and whether it overrides the default.
func windowBorderColor(config platform.Config, customFrame, backdropActive bool) (uint32, bool) {
	if customFrame && config.WindowChrome != nil && config.WindowChrome.HideBorder {
		return dwmColorNone, true
	}
	color, colored := windowBorder(config, customFrame, backdropActive)
	if !colored {
		return dwmColorDefault, false
	}
	return colorRef(color), true
}

// A change to the inner edge repaints the whole window, whose outer row and
// column it occupies, even if the scene itself did not change.
func (renderer *renderer) configureWindowBorder(color platform.Color, visible bool) bool {
	var next [4]float32
	if visible {
		next = [4]float32{float32(color.Red), float32(color.Green), float32(color.Blue), float32(color.Alpha)}
	}
	if renderer.border.visible == visible && (!visible || renderer.border.color == next) {
		return false
	}
	renderer.border.visible = visible
	if visible {
		renderer.border.color = next
	}
	renderer.markDamageAll()
	return true
}

// ensureWindowBorderBuffer makes the small structured buffer the border's
// edge instances are drawn from.
func (renderer *renderer) ensureWindowBorderBuffer() error {
	if renderer.borderBuffer != 0 && renderer.borderView != 0 {
		return nil
	}
	release(&renderer.borderView)
	release(&renderer.borderBuffer)
	const bytes = windowBorderEdges * rectangleInstanceBytes
	description := bufferDesc{Bytes: bytes, Bind: 8, Misc: 0x40, Stride: rectangleInstanceBytes}
	if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&renderer.borderBuffer)))); err != nil {
		if renderer.lowMemoryUploads {
			err = lowMemoryUploadError(err)
		}
		return fmt.Errorf("create window border buffer: %w", err)
	}
	view := resourceViewDesc{Dimension: 1, Fields: [4]uint32{0, windowBorderEdges}}
	if err := hresult(comCall3(renderer.device, 7, renderer.borderBuffer, uintptr(unsafe.Pointer(&view)), uintptr(unsafe.Pointer(&renderer.borderView)))); err != nil {
		release(&renderer.borderBuffer)
		if renderer.lowMemoryUploads {
			err = lowMemoryUploadError(err)
		}
		return fmt.Errorf("create window border buffer view: %w", err)
	}
	return nil
}

// writeWindowBorderInstances uploads the four edge instances of the border.
func (renderer *renderer) writeWindowBorderInstances() error {
	const bytes = windowBorderEdges * rectangleInstanceBytes
	if !renderer.lowMemoryUploads {
		comCall6(renderer.context, 48, renderer.borderBuffer, 0, 0, uintptr(unsafe.Pointer(&renderer.borderInstances[0])), 0, 0)
		return nil
	}
	if bytes > renderer.uploadCapacity {
		description := bufferDesc{Bytes: bytes, Usage: dynamicUsage, Bind: 1, CPU: cpuWriteAccess}
		var upload uintptr
		if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&upload)))); err != nil {
			return lowMemoryUploadError(fmt.Errorf("create window border upload buffer: %w", err))
		}
		release(&renderer.upload)
		renderer.upload, renderer.uploadCapacity = upload, bytes
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.upload, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return lowMemoryUploadError(fmt.Errorf("map window border upload buffer: %w", err))
	}
	copy(unsafe.Slice((*rectangleInstance)(mapped.Data), windowBorderEdges), renderer.borderInstances[:])
	comCall2(renderer.context, 15, renderer.upload, 0)
	region := box{Right: bytes, Bottom: 1, Back: 1}
	comCall8(renderer.context, 46, renderer.borderBuffer, 0, 0, 0, 0, renderer.upload, 0, uintptr(unsafe.Pointer(&region)))
	return nil
}

// drawWindowBorder paints the inner border over the scene, clipped to clip.
// Its outermost row and column of device pixels are the border, so it stays
// one crisp device pixel thick at every display scale.
func (renderer *renderer) drawWindowBorder(width, height int, scale float32, clip scissorRect) error {
	if !renderer.border.visible || width < 1 || height < 1 || scale <= 0 {
		return nil
	}
	if clip.Left > 0 && clip.Top > 0 && clip.Right < int32(width) && clip.Bottom < int32(height) {
		return nil
	}
	if err := renderer.ensureWindowBorderBuffer(); err != nil {
		return err
	}
	pixel := 1 / scale
	spanWidth, spanHeight := float32(width)/scale, float32(height)/scale
	right, bottom := float32(width-1)/scale, float32(height-1)/scale
	color := renderer.border.color
	renderer.borderInstances = [windowBorderEdges]rectangleInstance{
		{Bounds: [4]float32{0, 0, spanWidth, pixel}, Color: color},
		{Bounds: [4]float32{0, bottom, spanWidth, pixel}, Color: color},
		{Bounds: [4]float32{0, 0, pixel, spanHeight}, Color: color},
		{Bounds: [4]float32{right, 0, pixel, spanHeight}, Color: color},
	}
	scratch := &renderer.drawScratch
	comCall3(renderer.context, 33, 1, uintptr(unsafe.Pointer(&renderer.target)), 0)
	comCall3(renderer.context, 35, 0, 0, uintptr(^uint32(0))) // default blend: replace the target
	comCall1(renderer.context, 43, renderer.raster)
	scratch.viewport = viewport{Width: float32(width), Height: float32(height), MaxDepth: 1}
	comCall2(renderer.context, 44, 1, uintptr(unsafe.Pointer(&scratch.viewport)))
	comCall1(renderer.context, 24, 4)
	frame := &scratch.frame
	*frame = frameConstants{Width: spanWidth, Height: spanHeight, PixelSize: pixel}
	if err := renderer.writeFrame(frame); err != nil {
		return err
	}
	comCall3(renderer.context, 7, 0, 1, uintptr(unsafe.Pointer(&renderer.constants)))
	comCall3(renderer.context, 16, 0, 1, uintptr(unsafe.Pointer(&renderer.constants)))
	comCall3(renderer.context, 11, renderer.rectangleVertex, 0, 0)
	comCall3(renderer.context, 9, renderer.rectangleFragment, 0, 0)
	comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&renderer.borderView)))
	renderer.setScissor(clip)
	if err := renderer.writeWindowBorderInstances(); err != nil {
		return err
	}
	comCall4(renderer.context, 21, 6, windowBorderEdges, 0, 0)
	scratch.empty = 0
	comCall3(renderer.context, 8, 1, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	return nil
}
