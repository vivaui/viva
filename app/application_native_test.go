//go:build darwin || windows || linux

package app

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestResultWindowForwardsSetSize(t *testing.T) {
	native := &sizingWindow{}
	window := &Window{control: resultWindow{WindowControl: native}}
	if err := window.SetSize(1280, 720); err != nil {
		t.Fatal(err)
	}
	if native.width != 1280 || native.height != 720 {
		t.Fatalf("SetSize = %dx%d", native.width, native.height)
	}

	unsupported := &Window{control: resultWindow{WindowControl: struct{ WindowControl }{}}}
	if err := unsupported.SetSize(800, 600); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("wrapped unsupported window error = %v", err)
	}
}

func TestResultWindowForwardsSetPosition(t *testing.T) {
	native := &positioningWindow{}
	window := &Window{control: resultWindow{WindowControl: native}}
	if err := window.SetPosition(240, 180); err != nil {
		t.Fatal(err)
	}
	if native.x != 240 || native.y != 180 {
		t.Fatalf("SetPosition = %d,%d", native.x, native.y)
	}

	unsupported := &Window{control: resultWindow{WindowControl: struct{ WindowControl }{}}}
	if err := unsupported.SetPosition(240, 180); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("wrapped unsupported window error = %v", err)
	}
}

func TestResultWindowForwardsAlwaysOnTop(t *testing.T) {
	native := &topmostTestControl{}
	window := &Window{control: resultWindow{WindowControl: native}}
	if err := window.SetAlwaysOnTop(true); err != nil {
		t.Fatal(err)
	}
	if !window.AlwaysOnTop() || len(native.requests) != 1 || !native.requests[0] {
		t.Fatalf("always-on-top request did not reach the native window: requests=%v", native.requests)
	}

	unsupported := &Window{control: resultWindow{WindowControl: &fakeWindow{}}}
	if err := unsupported.SetAlwaysOnTop(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("wrapped unsupported window error = %v", err)
	}
}

func TestResultWindowForwardsSetTitle(t *testing.T) {
	native := &titleTestControl{}
	window := &Window{control: resultWindow{WindowControl: native}}
	if err := window.SetTitle("project – main.go"); err != nil {
		t.Fatal(err)
	}
	if len(native.titles) != 1 || native.titles[0] != "project – main.go" {
		t.Fatalf("titles = %q", native.titles)
	}

	unsupported := &Window{control: resultWindow{WindowControl: &fakeWindow{}}}
	if err := unsupported.SetTitle("x"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("wrapped unsupported window error = %v", err)
	}
}

func TestResultWindowForwardsSetDecorated(t *testing.T) {
	native := &decorationTestControl{decorated: true}
	window := &Window{control: resultWindow{WindowControl: native}}
	called := false
	if err := window.SetDecorated(false, func(error) { called = true }); err != nil || native.decorated || native.done == nil || called {
		t.Fatalf("decorations did not reach the native control: %v", err)
	}
	native.done(nil)
	if !called {
		t.Fatal("native completion did not reach caller")
	}
	unsupported := &Window{control: resultWindow{WindowControl: &fakeWindow{}}}
	if err := unsupported.SetDecorated(false, func(error) {}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("wrapped unsupported native error = %v", err)
	}
}

type nativeTitleStatusItem struct {
	platform.StatusItem
	titles []string
}

func (item *nativeTitleStatusItem) SetTitle(title string) {
	item.titles = append(item.titles, title)
}

func TestNativeStatusItemForwardsSetTitle(t *testing.T) {
	supported := &nativeTitleStatusItem{}
	item := &StatusItem{control: nativeStatusItem{item: supported}}
	item.SetTitle("3")
	item.SetTitle("")
	if len(supported.titles) != 2 || supported.titles[0] != "3" || supported.titles[1] != "" {
		t.Fatalf("forwarded titles = %q, want [\"3\" \"\"]", supported.titles)
	}

	// Native platforms without SetTitle ignore the call without panicking.
	unsupported := &StatusItem{control: nativeStatusItem{item: struct{ platform.StatusItem }{}}}
	unsupported.SetTitle("3")
}
