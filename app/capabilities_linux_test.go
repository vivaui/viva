//go:build linux && !android

package app

import "testing"

// Run and RunCanvas normalize the first window before GTK opens a display.
// Both the default and vivagtk builds must keep its request for Wayland.
func TestLinuxKeepsTransparencyBeforeDisplaySelection(t *testing.T) {
	if !Supports(CapabilityTransparentWindow) {
		t.Fatal("the Linux build cannot request a transparent Wayland window")
	}
	config, err := (Config{WindowMode: WindowCustomTitlebar, Transparent: true}).normalize()
	if err != nil {
		t.Fatal(err)
	}
	if !config.Transparent || config.ClearColor != (Color{}) {
		t.Fatalf("transparency lost before display selection: transparent=%t, clear=%+v", config.Transparent, config.ClearColor)
	}
}
