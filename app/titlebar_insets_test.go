//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
)

func TestWindowChromeUsesOneSnapshotForLayoutAndNativeFrame(t *testing.T) {
	var next WindowChrome
	var reads int
	config := Config{Width: 600, Height: 300, WindowMode: WindowCustomTitlebar,
		WindowChrome: func() WindowChrome { reads++; return next },
		Paint:        func(*gfx.Canvas, gfx.Size) {},
	}
	next = WindowChrome{HideControls: true, HideBorder: true}
	p := newTestPainter(t, &gfx.Canvas{}, config)
	native, frames := nativeWindowConfig(&config, p)
	defer frames.stop()
	if native.WindowChrome == nil || *native.WindowChrome != next || p.canvas.TitlebarHeight() != 0 || reads != 1 {
		t.Fatalf("initial chrome=%+v height=%v reads=%d", native.WindowChrome, p.canvas.TitlebarHeight(), reads)
	}
	next = WindowChrome{}
	if !native.WindowChrome.HideBorder || !native.WindowChrome.HideControls {
		t.Fatal("a preference change must not alter the last painted frame")
	}
	native.OnFullscreen(true)
	if _, err := native.OnRedraw(); err != nil {
		t.Fatal(err)
	}
	if p.canvas.TitlebarHeight() != 0 {
		t.Fatal("controls appeared in fullscreen")
	}
	native.OnFullscreen(false)
	if _, err := native.OnRedraw(); err != nil {
		t.Fatal(err)
	}
	if *native.WindowChrome != next || p.canvas.TitlebarHeight() == 0 || reads != 3 {
		t.Fatalf("restored chrome=%+v height=%v reads=%d", native.WindowChrome, p.canvas.TitlebarHeight(), reads)
	}
	config.WindowMode = WindowTitled
	newTestPainter(t, &gfx.Canvas{}, config)
	if reads != 3 {
		t.Fatal("a system titlebar sampled custom chrome")
	}
}

// The page reads how much of its titlebar strip the window buttons cover from
// the window it paints: the platform's buttons in a custom titlebar, nothing in
// full screen, where they leave the strip, and nothing under a system titlebar.
func TestTitlebarInsetsFollowTheWindow(t *testing.T) {
	read := func(mode WindowMode, fullscreen bool) (float32, float32) {
		var canvas gfx.Canvas
		var leading, trailing float32
		config := Config{Title: "insets", Width: 400, Height: 300, WindowMode: mode, TitlebarHeight: 36}
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) { leading, trailing = canvas.TitlebarInsets() }
		painter := newTestPainter(t, &canvas, config)
		painter.fullscreenHandler(nil)(fullscreen)
		if _, err := painter.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
		return leading, trailing
	}
	wantLeading, wantTrailing := platformTitlebarInsets()
	if leading, trailing := read(WindowCustomTitlebar, false); leading != wantLeading || trailing != wantTrailing {
		t.Fatalf("custom titlebar: insets %v, %v, want the platform's %v, %v", leading, trailing, wantLeading, wantTrailing)
	}
	if leading, trailing := read(WindowCustomTitlebar, true); leading != 0 || trailing != 0 {
		t.Fatalf("full screen: insets %v, %v, want none", leading, trailing)
	}
	if leading, trailing := read(WindowTitled, false); leading != 0 || trailing != 0 {
		t.Fatalf("system titlebar: insets %v, %v, want none", leading, trailing)
	}
}
