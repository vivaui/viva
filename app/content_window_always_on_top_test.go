package app

import "testing"

type topmostContentControl struct {
	WindowControl
	requests []bool
}

func (control *topmostContentControl) SetAlwaysOnTop(enabled bool) error {
	control.requests = append(control.requests, enabled)
	return nil
}

func TestContentWindowForwardsAlwaysOnTop(t *testing.T) {
	native := &topmostContentControl{}
	content := &ContentWindow{window: &Window{control: native}}
	if content.AlwaysOnTop() {
		t.Fatal("a new content window starts topmost")
	}
	if err := content.SetAlwaysOnTop(true); err != nil {
		t.Fatal(err)
	}
	if len(native.requests) != 1 || !native.requests[0] {
		t.Fatalf("SetAlwaysOnTop(true) reached the host as %v", native.requests)
	}
	if !content.AlwaysOnTop() {
		t.Fatal("AlwaysOnTop did not follow an accepted request")
	}
	if err := content.SetAlwaysOnTop(false); err != nil {
		t.Fatal(err)
	}
	if len(native.requests) != 2 || native.requests[1] {
		t.Fatalf("SetAlwaysOnTop(false) reached the host as %v", native.requests)
	}
	if content.AlwaysOnTop() {
		t.Fatal("AlwaysOnTop stayed topmost after a cleared request")
	}

	closed := &ContentWindow{window: &Window{control: native}}
	closed.window.closed.Store(true)
	if err := closed.SetAlwaysOnTop(true); err == nil {
		t.Fatal("a closed content window accepted SetAlwaysOnTop")
	}

	var nilContent *ContentWindow
	if err := nilContent.SetAlwaysOnTop(true); err == nil {
		t.Fatal("nil content window accepted SetAlwaysOnTop")
	}
	if nilContent.AlwaysOnTop() {
		t.Fatal("nil content window reported topmost")
	}
}
