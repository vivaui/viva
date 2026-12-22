//go:build linux && !android

package linux

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestGTKWaylandClientDecorations(t *testing.T) {
	for _, test := range []struct {
		name         string
		wayland      bool
		mode         platform.WindowMode
		wantRealize  bool
		wantAnnounce bool
	}{
		{"custom titlebar", true, platform.WindowCustomTitlebar, true, true},
		{"frameless", true, platform.WindowFrameless, true, true},
		{"notification", true, platform.WindowNotification, true, true},
		{"panel", true, platform.WindowPanel, true, true},
		{"titled", true, platform.WindowTitled, false, false},
		{"X11 custom titlebar", false, platform.WindowCustomTitlebar, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var realized, announced bool
			var announcedWindow uintptr
			g := &gtkLibrary{
				widgetRealize: func(widget uintptr) {
					if widget != 17 {
						t.Fatalf("realized widget = %d, want 17", widget)
					}
					realized = true
				},
				widgetGetWindow: func(widget uintptr) uintptr {
					if widget != 17 {
						t.Fatalf("read window of widget = %d, want 17", widget)
					}
					return 23
				},
				gdkWaylandWindowAnnounceCSD: func(window uintptr) {
					if !realized {
						t.Fatal("client decorations announced before the window was realized")
					}
					announced, announcedWindow = true, window
				},
			}
			app := &gtkApplication{g: g, wayland: test.wayland}
			window := &gtkWindow{app: app, g: g, toplevel: 17, config: platform.Config{WindowMode: test.mode}}
			window.announceWaylandClientDecorations()
			if realized != test.wantRealize {
				t.Errorf("realized = %t, want %t", realized, test.wantRealize)
			}
			if announced != test.wantAnnounce {
				t.Errorf("announced client decorations = %t, want %t", announced, test.wantAnnounce)
			}
			if announced && announcedWindow != 23 {
				t.Errorf("announced window = %d, want 23", announcedWindow)
			}
		})
	}
}
