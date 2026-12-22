//go:build windows

package app

import "testing"

func TestWindowsReportsDynamicWindowTransparency(t *testing.T) {
	if !Supports(CapabilityTransparentWindow) || !Supports(CapabilityDynamicWindowTransparency) {
		t.Fatal("Windows reports no dynamic window transparency")
	}
}
