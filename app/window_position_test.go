package app

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

type positioningWindow struct {
	WindowControl
	x, y int
	err  error
}

func (window *positioningWindow) SetPosition(x, y int) error {
	window.x, window.y = x, y
	return window.err
}

func TestWindowSetPositionReachesTheNativeWindow(t *testing.T) {
	native := &positioningWindow{}
	window := &Window{control: native}
	if err := window.SetPosition(320, 180); err != nil {
		t.Fatal(err)
	}
	if native.x != 320 || native.y != 180 {
		t.Fatalf("SetPosition = %d,%d", native.x, native.y)
	}
	if err := window.SetPosition(-1920, -200); err != nil {
		t.Fatalf("negative multi-monitor coordinates were rejected: %v", err)
	}
	if native.x != -1920 || native.y != -200 {
		t.Fatalf("SetPosition = %d,%d", native.x, native.y)
	}
	if err := window.SetPosition(-32768, 32767); err != nil {
		t.Fatalf("boundary coordinates were rejected: %v", err)
	}
	for _, pos := range [][2]int{{-32769, 0}, {32768, 0}, {0, -32769}, {0, 32768}} {
		if err := window.SetPosition(pos[0], pos[1]); err == nil {
			t.Fatalf("invalid position %d,%d was accepted", pos[0], pos[1])
		}
	}
	window.closed.Store(true)
	if err := window.SetPosition(100, 100); err == nil || errors.Is(err, ErrUnsupported) {
		t.Fatalf("closed window error = %v", err)
	}
	var nilWindow *Window
	if err := nilWindow.SetPosition(100, 100); err == nil {
		t.Fatal("nil window accepted SetPosition")
	}
}

func TestWindowSetPositionReportsUnsupportedHosts(t *testing.T) {
	window := &Window{control: struct{ WindowControl }{}}
	if err := window.SetPosition(100, 100); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported host error = %v", err)
	}

	window.control = &positioningWindow{err: platform.ErrWindowPositionUnsupported}
	if err := window.SetPosition(100, 100); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported native window error = %v", err)
	}

	failure := errors.New("native move failed")
	window.control = &positioningWindow{err: failure}
	if err := window.SetPosition(100, 100); !errors.Is(err, failure) || errors.Is(err, ErrUnsupported) {
		t.Fatalf("native move error = %v", err)
	}
}

func TestContentWindowForwardsSetPosition(t *testing.T) {
	native := &positioningWindow{}
	content := &ContentWindow{window: &Window{control: native}}
	if err := content.SetPosition(240, 160); err != nil {
		t.Fatal(err)
	}
	if native.x != 240 || native.y != 160 {
		t.Fatalf("SetPosition = %d,%d", native.x, native.y)
	}
	var nilContent *ContentWindow
	if err := nilContent.SetPosition(240, 160); err == nil {
		t.Fatal("nil content window accepted SetPosition")
	}
}
