package platform

import "testing"

func TestDynamicWindowTransparency(t *testing.T) {
	var requested bool
	base := Color{Red: 0.3, Alpha: 1}
	config := Config{WindowMode: WindowCustomTitlebar, ClearColor: base, WindowTransparency: func() bool { return requested }}
	state := config.DynamicTransparency()
	if !state.Enabled() || state.Active() || state.Clear() != base || state.Opaque() != base || state.Update() {
		t.Fatal("new window did not stay opaque with its configured clear")
	}
	requested = true
	if !state.Update() || !state.Active() || state.Clear() != (Color{}) || state.Opaque() != base || state.Update() {
		t.Fatal("request did not change to a transparent clear exactly once")
	}
	if initial := config.DynamicTransparency(); !initial.Active() || initial.Clear() != (Color{}) || initial.Opaque() != base {
		t.Fatal("saved transparency was unavailable before the first frame")
	}
	requested = false
	if !state.Update() || state.Active() || state.Clear() != base || state.Opaque() != base || state.Update() {
		t.Fatal("disabling transparency did not restore the opaque clear exactly once")
	}
	config.WindowMode = WindowPanel
	if config.DynamicTransparency().Enabled() {
		t.Fatal("panel accepted a titled-window composition policy")
	}
}

func BenchmarkDynamicWindowTransparencyUnchanged(b *testing.B) {
	var active bool
	state := (Config{WindowMode: WindowTitled, WindowTransparency: func() bool { return active }}).DynamicTransparency()
	b.ReportAllocs()
	for b.Loop() {
		if state.Update() {
			b.Fatal("unchanged policy reported a transition")
		}
	}
}
