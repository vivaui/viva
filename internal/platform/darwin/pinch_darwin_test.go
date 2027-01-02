//go:build darwin && !ios

package darwin

import (
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
)

func TestPinchEventSanitizationAndCallbackBridge(t *testing.T) {
	// Zero handle must not panic.
	vivaPinchEvent(0, nil, 1, 1, 1, 10, 20, 0)

	cases := []struct {
		name      string
		in        gfx.PinchEvent
		wantOK    bool
		wantScale float32
		wantDelta float32
	}{
		{
			name:      "begin resets scale and delta",
			in:        gfx.PinchEvent{Phase: gfx.PinchBegin, Scale: 3, Delta: 2},
			wantOK:    true,
			wantScale: 1,
			wantDelta: 1,
		},
		{
			name:      "change keeps positive finite values",
			in:        gfx.PinchEvent{Phase: gfx.PinchChange, Scale: 1.5, Delta: 1.25},
			wantOK:    true,
			wantScale: 1.5,
			wantDelta: 1.25,
		},
		{
			name:      "change clamps negative and zero to positive floor",
			in:        gfx.PinchEvent{Phase: gfx.PinchChange, Scale: -2, Delta: 0},
			wantOK:    true,
			wantScale: 1e-4,
			wantDelta: 1e-4,
		},
		{
			name:      "change sanitizes NaN and Inf",
			in:        gfx.PinchEvent{Phase: gfx.PinchChange, Scale: float32(math.NaN()), Delta: float32(math.Inf(1))},
			wantOK:    true,
			wantScale: 1,
			wantDelta: 1,
		},
		{
			name:      "end forces delta 1 and clamps non-positive scale",
			in:        gfx.PinchEvent{Phase: gfx.PinchEnd, Scale: -0.5, Delta: 2},
			wantOK:    true,
			wantScale: 1e-4,
			wantDelta: 1,
		},
		{
			name:   "unknown phase rejected",
			in:     gfx.PinchEvent{Phase: 0, Scale: 1, Delta: 1},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := sanitizePinchEvent(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.Scale != tc.wantScale || got.Delta != tc.wantDelta {
				t.Fatalf("scale/delta = %v/%v, want %v/%v", got.Scale, got.Delta, tc.wantScale, tc.wantDelta)
			}
		})
	}

	// deliverPinch routes sanitized events to state.pinchHandler and skips nil/closed.
	var received []gfx.PinchEvent
	state := &runState{
		pinchHandler: func(phase gfx.PinchPhase, x, y, scale, delta float32, modifiers input.Modifiers) (Frame, error) {
			received = append(received, gfx.PinchEvent{Phase: phase, X: x, Y: y, Scale: scale, Delta: delta, Modifiers: gfx.Modifiers(modifiers)})
			return Frame{}, nil
		},
	}
	deliverPinch(state, nil, gfx.PinchEvent{Phase: gfx.PinchBegin, Scale: 2, Delta: 2, X: 40, Y: 60, Modifiers: gfx.ModifierControl})
	deliverPinch(state, nil, gfx.PinchEvent{Phase: gfx.PinchChange, Scale: 1.5, Delta: 1.5, X: 42, Y: 64})
	deliverPinch(state, nil, gfx.PinchEvent{Phase: gfx.PinchEnd, Scale: 1.5, Delta: 1.5, X: 42, Y: 64})
	if len(received) != 3 {
		t.Fatalf("received %d pinch events, want 3", len(received))
	}
	if received[0].Phase != gfx.PinchBegin || received[0].Scale != 1 || received[0].Delta != 1 || received[0].Modifiers != gfx.ModifierControl {
		t.Fatalf("begin event = %+v", received[0])
	}
	if received[1].Phase != gfx.PinchChange || received[1].Scale != 1.5 || received[1].Delta != 1.5 {
		t.Fatalf("change event = %+v", received[1])
	}
	if received[2].Phase != gfx.PinchEnd || received[2].Scale != 1.5 || received[2].Delta != 1 {
		t.Fatalf("end event = %+v", received[2])
	}
	state.closed = true
	deliverPinch(state, nil, gfx.PinchEvent{Phase: gfx.PinchBegin, X: 1, Y: 2})
	if len(received) != 3 {
		t.Fatalf("closed state delivered %d events, want 3", len(received))
	}
}

func TestNativePinchGesture(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "pinch")
	command := exec.Command("xcrun", "clang", "-fno-objc-arc", "-Werror",
		"-Wno-deprecated-declarations", "testdata/pinch.m", "language_font.m", "-o", executable,
		"-framework", "Cocoa", "-framework", "CoreText", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "IOSurface")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile native pinch test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native pinch gesture: %v\n%s", err, output)
	} else {
		t.Logf("%s", output)
	}
}
