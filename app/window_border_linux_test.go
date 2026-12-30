package app

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

func TestPainterDrawsWindowBorderOnLinux(t *testing.T) {
	if !windowBorderDrawnByViva {
		t.Fatal("windowBorderDrawnByViva = false on linux")
	}
	if windowBorderLayer >= windowControlsLayer {
		t.Fatalf("windowBorderLayer (%d) must be below windowControlsLayer (%d)", windowBorderLayer, windowControlsLayer)
	}

	current := Color{Red: 0.8, Green: 0.8, Blue: 0.82, Alpha: 1}
	var chrome WindowChrome
	config := Config{
		WindowChrome:      func() WindowChrome { return chrome },
		Width:             800,
		Height:            600,
		WindowMode:        WindowCustomTitlebar,
		TitlebarHeight:    36,
		WindowBorderColor: func() Color { return current },
		Paint:             func(*gfx.Canvas, gfx.Size) {},
	}
	normalized, err := config.normalize()
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	var canvas gfx.Canvas
	p, err := newPainter(&canvas, &normalized)
	if err != nil {
		t.Fatalf("newPainter: %v", err)
	}

	// Windowed at 100%.
	p.size = gfx.Size{Width: 800, Height: 600}
	p.scale = 1
	p.repaint(frametrace.Resize)
	rects := borderRects(p.canvas)
	if len(rects) != 4 {
		t.Fatalf("windowed 100%%: got %d border rects, want 4", len(rects))
	}
	if math.Abs(float64(rects[0].Bounds.Height-1)) > 1e-3 {
		t.Fatalf("windowed 100%% height = %v, want 1", rects[0].Bounds.Height)
	}

	// Windowed at 200%: canvas.BorderWidth(1) is 1 logical pixel (2 device pixels).
	p.scale = 2
	p.repaint(frametrace.Resize)
	rects = borderRects(p.canvas)
	if len(rects) != 4 {
		t.Fatalf("windowed 200%%: got %d border rects, want 4", len(rects))
	}
	if math.Abs(float64(rects[0].Bounds.Height-1)) > 1e-3 {
		t.Fatalf("windowed 200%% logical height = %v, want 1 (2 device pixels)", rects[0].Bounds.Height)
	}
	if deviceHeight := rects[0].Bounds.Height * p.scale; math.Abs(float64(deviceHeight-2)) > 1e-3 {
		t.Fatalf("windowed 200%% device height = %v, want 2", deviceHeight)
	}

	chrome.HideBorder = true
	p.repaint(frametrace.Invalidate)
	if len(borderRects(p.canvas)) != 0 || p.canvas.TitlebarHeight() != 36 {
		t.Fatal("hiding just the border must leave the controls in place")
	}
	chrome = WindowChrome{HideControls: true}
	p.repaint(frametrace.Invalidate)
	if len(borderRects(p.canvas)) != 4 || p.canvas.TitlebarHeight() != 0 {
		t.Fatal("hiding just the controls must leave the border in place")
	}
	chrome = WindowChrome{}

	// Maximized hides border; unmaximize restores it.
	maxHandler := p.maximizeHandler(nil)
	maxHandler(true)
	p.repaint(frametrace.Resize)
	if got := len(borderRects(p.canvas)); got != 0 {
		t.Fatalf("maximized: got %d border rects, want 0", got)
	}
	maxHandler(false)
	p.repaint(frametrace.Resize)
	if got := len(borderRects(p.canvas)); got != 4 {
		t.Fatalf("restored: got %d border rects, want 4", got)
	}

	// Fullscreen hides border; leaving fullscreen restores it.
	fullHandler := p.fullscreenHandler(nil)
	fullHandler(true)
	p.repaint(frametrace.Resize)
	if got := len(borderRects(p.canvas)); got != 0 {
		t.Fatalf("fullscreen: got %d border rects, want 0", got)
	}
	fullHandler(false)
	p.repaint(frametrace.Resize)
	if got := len(borderRects(p.canvas)); got != 4 {
		t.Fatalf("left fullscreen: got %d border rects, want 4", got)
	}

	// Nil WindowBorderColor draws no border.
	nilCfg := Config{Width: 800, Height: 600, WindowMode: WindowCustomTitlebar, TitlebarHeight: 36, Paint: func(*gfx.Canvas, gfx.Size) {}}
	normNil, _ := nilCfg.normalize()
	var nilCanvas gfx.Canvas
	pNil, err := newPainter(&nilCanvas, &normNil)
	if err != nil {
		t.Fatalf("newPainter nil: %v", err)
	}
	pNil.size = gfx.Size{Width: 800, Height: 600}
	pNil.repaint(frametrace.Resize)
	if got := len(borderRects(pNil.canvas)); got != 0 {
		t.Fatalf("nil WindowBorderColor: got %d border rects, want 0", got)
	}

	// Maximized at open hides border.
	openMaxCfg := Config{
		Width: 800, Height: 600, WindowMode: WindowCustomTitlebar, TitlebarHeight: 36, Maximized: true,
		WindowBorderColor: func() Color { return current }, Paint: func(*gfx.Canvas, gfx.Size) {},
	}
	normOpenMax, _ := openMaxCfg.normalize()
	var openMaxCanvas gfx.Canvas
	pOpenMax, err := newPainter(&openMaxCanvas, &normOpenMax)
	if err != nil {
		t.Fatalf("newPainter openMax: %v", err)
	}
	pOpenMax.size = gfx.Size{Width: 800, Height: 600}
	pOpenMax.repaint(frametrace.Resize)
	if got := len(borderRects(pOpenMax.canvas)); got != 0 {
		t.Fatalf("open maximized: got %d border rects, want 0", got)
	}

	// WindowTitled draws no border.
	titledCfg := Config{
		Width: 800, Height: 600, WindowMode: WindowTitled,
		WindowBorderColor: func() Color { return current }, Paint: func(*gfx.Canvas, gfx.Size) {},
	}
	normTitled, _ := titledCfg.normalize()
	var titledCanvas gfx.Canvas
	pTitled, err := newPainter(&titledCanvas, &normTitled)
	if err != nil {
		t.Fatalf("newPainter titled: %v", err)
	}
	pTitled.size = gfx.Size{Width: 800, Height: 600}
	pTitled.repaint(frametrace.Resize)
	if got := len(borderRects(pTitled.canvas)); got != 0 {
		t.Fatalf("WindowTitled: got %d border rects, want 0", got)
	}

	// Sanity check actions.Maximized() also hides the border.
	p.controls.actions = &platform.WindowActions{Maximized: func() bool { return true }}
	p.repaint(frametrace.Resize)
	if got := len(borderRects(p.canvas)); got != 0 {
		t.Fatalf("actions.Maximized: got %d border rects, want 0", got)
	}
}

func TestDriverWindowBorderFollowsMaximizeAndRestore(t *testing.T) {
	for _, initial := range []bool{false, true} {
		var canvas gfx.Canvas
		driver, err := NewDriver(Config{
			Width: 640, Height: 480, WindowMode: WindowCustomTitlebar,
			Maximized:         initial,
			WindowBorderColor: func() Color { return Color{Red: 1, Alpha: 1} },
			Paint:             func(*gfx.Canvas, gfx.Size) {},
		}, &canvas)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		for _, maximized := range []bool{initial, !initial, initial} {
			if err := driver.SetMaximized(maximized); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			if visible := len(borderRects(&canvas)) > 0; visible == maximized {
				t.Errorf("initially maximized=%t, maximized=%t, border visible=%t", initial, maximized, visible)
			}
		}
	}
}
