//go:build darwin || windows || linux

package app

import (
	"runtime"
	"testing"
)

func TestDesktopCapabilitiesKeepSynchronousIntegrations(t *testing.T) {
	if !Supports(CapabilityMultiWindow) {
		t.Fatal("desktop reports no multi-window support")
	}
	if !Supports(CapabilityClipboardText) {
		t.Fatal("desktop reports no synchronous clipboard text")
	}
	if !Supports(CapabilityClipboardSensitive) {
		t.Fatal("desktop reports no sensitive clipboard support")
	}
	if Supports(CapabilityNotificationPermission) {
		t.Fatal("desktop reports a browser-style notification permission request")
	}
	if Supports(CapabilitySchemeSettings) != (runtime.GOOS == "windows") {
		t.Fatalf("CapabilitySchemeSettings = %t on %s", Supports(CapabilitySchemeSettings), runtime.GOOS)
	}
	if Supports(CapabilityWindowStartHidden) != (runtime.GOOS == "windows") {
		t.Fatalf("CapabilityWindowStartHidden = %t on %s", Supports(CapabilityWindowStartHidden), runtime.GOOS)
	}
}
