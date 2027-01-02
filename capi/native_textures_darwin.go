//go:build darwin

package capi

// nativeTexturesSupported reports whether the platform renderer composites
// shared GPU textures, matching internal/platform.NativeTextures.
const nativeTexturesSupported = true
