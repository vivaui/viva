//go:build darwin || windows || linux

package headless

import (
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestDesktopHeadlessRecordsMetadataMenusAndMinimizeWithoutSystemActions(t *testing.T) {
	host := newApplicationSession(Options{ReferenceText: true})
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	defer app.UseApplicationRunner(nil)
	defer host.closeAll()
	var window *app.Window
	selected := 0
	err := app.RunApplication(func(application *app.Application) error {
		var err error
		window, err = application.OpenWindow(app.Config{Title: "Document", Width: 300, Height: 200}, nil)
		if err != nil {
			return err
		}
		if err := application.SetDockMenu([]app.MenuBarItem{{Title: "New Window", OnSelect: func() gfx.EventResult { selected++; return gfx.EventResult{} }}}); err != nil {
			return err
		}
		return application.SetJumpList(app.JumpList{Recent: true, Tasks: []app.JumpListTask{{Title: "New Window", Arguments: []string{"--new-window"}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	identity := app.DocumentIdentity{Path: filepath.Join(t.TempDir(), "中文 notes.md"), Edited: true}
	if err := window.SetDocumentIdentity(identity); err != nil {
		t.Fatal(err)
	}
	if err := window.Minimize(); err != nil {
		t.Fatal(err)
	}
	entry := host.windows[1]
	if entry.document != identity || len(host.dockMenu) != 1 || len(host.jumpList.Tasks) != 1 || !host.jumpList.Recent {
		t.Fatal("headless desktop state was not recorded")
	}
	host.dockMenu[0].OnSelect()
	if selected != 1 {
		t.Fatalf("Dock selected=%d", selected)
	}
	if err := entry.session.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if !window.Minimized() || window.Hidden() || window.Closed() {
		t.Fatal("headless minimize lost window state or lifetime")
	}
}
