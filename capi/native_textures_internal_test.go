//go:build darwin || linux || windows

package capi

import "testing"

func TestHostFeaturesAdvertiseNativeTextures(t *testing.T) {
	advertised := HostFeatures()&featureNativeTextures != 0
	if advertised != nativeTexturesSupported {
		t.Fatalf("HostFeatures native textures = %v, want %v", advertised, nativeTexturesSupported)
	}
}
