//go:build !android

package linux

import (
	"testing"
)

// imeEnv returns a getenv stub with the given variables set.
func imeEnv(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestIMECursorScaleOnX11(t *testing.T) {
	// X11 panels live in the same X root coordinate space as the app, so the
	// device-pixel rectangle is already what they want, whatever the scale.
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		got := imeCursorScale(scale, imeEnv(map[string]string{"DISPLAY": ":0"}))
		if got != 1 {
			t.Errorf("scale=%g on X11: factor=%g, want 1", scale, got)
		}
	}
}

func TestIMECursorScaleOnWayland(t *testing.T) {
	cases := []struct {
		name  string
		vars  map[string]string
		scale float32
		want  float64
	}{
		{"no scaling", map[string]string{"XDG_SESSION_TYPE": "wayland"}, 1, 1},
		{"125 percent", map[string]string{"XDG_SESSION_TYPE": "wayland"}, 1.25, 1 / 1.25},
		{"150 percent", map[string]string{"XDG_SESSION_TYPE": "wayland"}, 1.5, 1 / 1.5},
		{"200 percent", map[string]string{"XDG_SESSION_TYPE": "wayland"}, 2, 0.5},
		{"wayland display only", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, 2, 0.5},
		{"mixed case session", map[string]string{"XDG_SESSION_TYPE": "Wayland"}, 2, 0.5},
		{"x11 session wins", map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": ""}, 2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := imeCursorScale(tc.scale, imeEnv(tc.vars)); got != tc.want {
				t.Errorf("scale=%g vars=%v: factor=%g, want %g", tc.scale, tc.vars, got, tc.want)
			}
		})
	}
}

func TestIMECursorScaleOverride(t *testing.T) {
	base := map[string]string{"XDG_SESSION_TYPE": "wayland"}
	for _, tc := range []struct {
		override string
		want     float64
	}{
		{"", 0.5},
		{"1", 1},
		{"0.75", 0.75},
		{"2", 2},
		{"0", 0.5},    // invalid: ignored
		{"-1", 0.5},   // invalid: ignored
		{"junk", 0.5}, // invalid: ignored
	} {
		vars := map[string]string{}
		for k, v := range base {
			vars[k] = v
		}
		vars["VIVA_LINUX_IME_COORD_SCALE"] = tc.override
		if got := imeCursorScale(2, imeEnv(vars)); got != tc.want {
			t.Errorf("override=%q: factor=%g, want %g", tc.override, got, tc.want)
		}
	}
}
