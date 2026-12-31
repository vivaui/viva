//go:build darwin || windows || linux

package headless

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

// A window opened with StartHidden is listed hidden until Show, matching the
// app runtime's Window.Hidden on a build that honors Config.StartHidden.
func TestStartHiddenWindowIsListedHiddenUntilShown(t *testing.T) {
	if !app.Supports(app.CapabilityWindowStartHidden) {
		t.Skip("only Windows honors Config.StartHidden")
	}
	host := newApplicationSession(Options{Scale: 1})
	t.Cleanup(host.closeAll)
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	t.Cleanup(func() { app.UseApplicationRunner(nil) })
	var main *app.Window
	if err := app.RunApplication(func(application *app.Application) error {
		var err error
		main, err = application.OpenWindow(app.Config{Title: "main", Width: 200, Height: 100, StartHidden: true}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !main.Hidden() {
		t.Fatal("StartHidden window did not begin hidden")
	}
	text := run(t, host, "windows\n")
	if !strings.Contains(text, `id=1 active=true panel=false hidden=true title="main"`) {
		t.Fatalf("StartHidden window not reported hidden:\n%s", text)
	}
	main.Show()
	text = run(t, host, "windows\n")
	if !strings.Contains(text, "hidden=false") {
		t.Fatalf("shown window still hidden:\n%s", text)
	}
}
