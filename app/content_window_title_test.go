package app

import "testing"

type titledWindow struct {
	WindowControl
	title string
}

func (window *titledWindow) SetTitle(title string) error {
	window.title = title
	return nil
}

func TestContentWindowForwardsSetTitle(t *testing.T) {
	native := &titledWindow{}
	content := &ContentWindow{window: &Window{control: native}}
	if err := content.SetTitle("Remote X11"); err != nil {
		t.Fatal(err)
	}
	if native.title != "Remote X11" {
		t.Fatalf("SetTitle = %q", native.title)
	}
	var nilContent *ContentWindow
	if err := nilContent.SetTitle("ignored"); err == nil {
		t.Fatal("nil content window accepted SetTitle")
	}
}
